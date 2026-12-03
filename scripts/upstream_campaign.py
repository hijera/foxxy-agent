"""Resumable wave inspection and evidence-gated checkpoint closure."""

import json
import os
from pathlib import Path
import shlex
from tempfile import TemporaryDirectory

from upstream_actions import (build_entry, ledger_path, read_batch_entries, record_entries, write_ledger)
from upstream_ledger import OPEN_STATUSES, PortError, SHA, STATUSES, load_ledger
from upstream_state import DEFAULT_STATE, load_state, public_state, validate_state


def read_json(path: Path) -> dict:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except OSError as exc:
        raise ValueError(f"Cannot read JSON report {path}: {exc}") from exc
    except json.JSONDecodeError as exc:
        raise ValueError(f"Invalid JSON in {path}: {exc}") from exc
    if not isinstance(value, dict):
        raise ValueError(f"JSON report must be an object: {path}")
    return value


def tag_commit(repo: Path, tag: str, git) -> str | None:
    """The commit a tag names, or None when this checkout does not carry the tag."""
    try:
        return git(repo, "rev-parse", "--verify", "--end-of-options",
                   f"refs/tags/{tag}^{{commit}}").strip()
    except PortError:
        return None


def state_tag_warnings(repo: Path, state: dict, git) -> list[str]:
    """Hold a pin's tags to its commits; a tag this checkout lacks is reported, not fatal.

    A tag that names another commit is a broken pin and always an error: the
    checkpoint written at closure carries the state's own tag, so an unverified
    one would record a checkpoint tag no commit answers to.
    """
    warnings = []
    for name in ("checkpoint", "target"):
        pinned = state[name]
        resolved = tag_commit(repo, pinned["tag"], git)
        if resolved is None:
            warnings.append(f"State {name}.tag {pinned['tag']!r} is not a tag in this checkout;"
                            " fetch the upstream tags to verify the pin.")
        elif resolved != pinned["upstream_sha"]:
            raise ValueError(f"State {name}.tag {pinned['tag']!r} names {resolved[:12]}, not the"
                             f" pinned commit {pinned['upstream_sha'][:12]}; correct the pin.")
    return warnings


def manifest_file(worktree: Path, git) -> Path:
    if not worktree.is_dir():
        raise ValueError(f"Worktree does not exist: {worktree}")
    root = Path(git(worktree, "rev-parse", "--show-toplevel").strip()).resolve()
    if root != worktree.resolve():
        raise ValueError(f"Not a worktree root: {worktree}")
    git_dir = Path(git(worktree, "rev-parse", "--absolute-git-dir").strip())
    return git_dir / "upstream-port" / "manifest.json"


def load_manifest(repo: Path, args, git) -> tuple[dict, Path, Path]:
    requested = getattr(args, "manifest", None)
    worktree = getattr(args, "worktree", None) or repo
    if not worktree.is_absolute():
        worktree = repo / worktree
    if requested:
        path = requested if requested.is_absolute() else repo / requested
    else:
        path = manifest_file(worktree, git)
    manifest = read_json(path)
    required = {"fork_base", "upstream_base", "upstream_target"}
    if not required <= set(manifest):
        raise ValueError(f"Manifest {path} lacks: " + ", ".join(sorted(required - set(manifest))))
    for key in required:
        if not isinstance(manifest[key], str) or not SHA.fullmatch(manifest[key]):
            raise ValueError(f"Manifest {key} must be a full lowercase Git SHA")
    return manifest, worktree.resolve(), path


def wave_commits(repo: Path, base: str, target: str, git) -> list[dict]:
    shas = git(repo, "rev-list", "--reverse", "--topo-order", f"{base}..{target}").splitlines()
    result = []
    for sha in shas:
        fields = git(repo, "rev-list", "--parents", "-n", "1", sha).split()
        result.append({"sha": sha, "parents": fields[1:],
                       "subject": git(repo, "show", "-s", "--format=%s", sha).strip()})
    return result


def redundant_constituents(repo: Path, item: dict, in_range: set[str], git) -> list[str]:
    if len(item["parents"]) != 2:
        return []
    first, second = item["parents"]
    side = git(repo, "rev-list", f"{first}..{second}").splitlines()
    if not side or not set(side) <= in_range:
        return []
    objects = Path(git(repo, "rev-parse", "--path-format=absolute", "--git-path", "objects").strip())
    actual = git(repo, "rev-parse", item["sha"] + "^{tree}").strip()
    # merge-tree writes result trees and blobs. Keep them out of the repository.
    with TemporaryDirectory(prefix="upstream-merge-") as directory:
        info = Path(directory) / "info"
        info.mkdir()
        (info / "alternates").write_text(objects.as_posix() + "\n", encoding="utf-8", newline="\n")
        try:
            merged = git(repo, "merge-tree", "--write-tree", "--no-messages", first, second,
                         env={**os.environ, "GIT_OBJECT_DIRECTORY": directory}).strip()
        except PortError:
            # Conflicts and unsupported Git versions both require a manual decision.
            return []
    return side if merged == actual else []


def resume_report(repo: Path, args, git) -> dict:
    manifest, worktree, path = load_manifest(repo, args, git)
    head = git(worktree, "rev-parse", "HEAD").strip()
    try:
        git(worktree, "merge-base", "--is-ancestor", manifest["fork_base"], head)
    except PortError as exc:
        raise ValueError("Prepared wave base is not an ancestor of the worktree HEAD;"
                         " the wave branch moved on.") from exc
    ledger = load_ledger(ledger_path(worktree, getattr(args, "ledger", None)))
    recorded = {entry["upstream_sha"]: entry for entry in ledger["ports"]}
    commits = wave_commits(worktree, manifest["upstream_base"], manifest["upstream_target"], git)
    pending = [item["sha"] for item in commits if item["sha"] not in recorded or
               recorded[item["sha"]]["status"] in OPEN_STATUSES]
    dirty = bool(git(worktree, "status", "--porcelain").strip())
    prefix = ["python", "scripts/upstream.py", "--repo", str(worktree)]
    base, target = manifest["upstream_base"], manifest["upstream_target"]
    # The sequence is a checklist, not a script: fill the draft and commit the port
    # before the verification run, which must report the closing HEAD. `--repo`
    # already names the prepared worktree, so `--worktree` would only repeat it.
    commands = [
        prefix + ["apply", "--from", base, "--to", target, "--fork-base", "HEAD", "--dry-run"],
        prefix + ["close-wave", "--draft", "reviewed.json"],
        prefix + ["verify-wave", "--level", "full", "--run",
                  "--format", "json", "--output", "verification.json"],
        prefix + ["close-wave", "--decisions", "reviewed.json",
                  "--verification", "verification.json", "--dry-run"],
        prefix + ["close-wave", "--decisions", "reviewed.json",
                  "--verification", "verification.json"],
    ]
    return {"schema_version": 1, "command": "resume", "worktree": str(worktree),
            "manifest": str(path), "base": base, "target": target,
            "fork_base": manifest["fork_base"], "fork_head": head,
            "preview": manifest.get("preview"), "dirty": dirty,
            "remaining_commits": len(pending), "pending_commits": pending,
            "next_commands": commands, "tests_executed": False,
            "warnings": ["Resume is read-only: no branch, worktree, patch, ledger or state was created or changed.",
                         "A clean preview and existing ledger entries still require behavioral verification.",
                         "Fill the draft and commit the port between the commands below;"
                         " verification must report the HEAD the wave closes at."]}


def status_from_state(repo: Path, report: dict, ledger: dict, args, git) -> dict:
    report = {**report, "command": "status"}
    recorded = {entry["upstream_sha"]: entry for entry in ledger["ports"]}
    shas = git(repo, "rev-list", f"{report['base']}..{report['target']}").splitlines()
    pending = [sha for sha in shas if sha not in recorded or recorded[sha]["status"] in OPEN_STATUSES]
    in_range = set(shas)
    backlog = [entry for entry in ledger["ports"] if entry["status"] in OPEN_STATUSES and
               entry["upstream_sha"] not in in_range]
    report.update({"pending_commits": pending, "unreviewed_or_open": len(pending),
                   "backlog": backlog, "ledger_entries": len(ledger["ports"])})
    report["complete"] = report["base"] == report["target"] and not pending and not backlog
    if getattr(args, "worktree", None):
        try:
            report["wave"] = resume_report(repo, args, git)
        except (PortError, ValueError) as exc:
            report["wave_error"] = str(exc)
    report["warnings"] = report.get("warnings", []) + [
        "Complete requires the target checkpoint, no unreviewed/open commits in range and no open ledger backlog."]
    return report


def write_draft(repo: Path, destination: Path, manifest: dict, git) -> Path:
    if not destination.is_absolute():
        destination = repo / destination
    if destination.exists() or destination.is_symlink():
        raise ValueError(f"Draft already exists: {destination}")
    destination = destination.resolve()
    if not destination.is_relative_to(repo):
        raise ValueError("Draft must be created inside the inspected repository")
    commits = wave_commits(repo, manifest["upstream_base"], manifest["upstream_target"], git)
    in_range = {item["sha"] for item in commits}
    entries = []
    for item in commits:
        redundant = redundant_constituents(repo, item, in_range, git)
        entries.append({"upstream_sha": item["sha"],
                        "status": "skipped" if redundant else "",
                        "fork_commits": [],
                        "reason": "Redundant merge; every constituent is accounted for in this wave." if redundant else "",
                        "remaining": []})
    destination.parent.mkdir(parents=True, exist_ok=True)
    with destination.open("x", encoding="utf-8", newline="\n") as stream:
        json.dump(entries, stream, ensure_ascii=False, indent=2)
        stream.write("\n")
    return destination


def verification_evidence(repo: Path, source: Path, manifest: dict, head: str) -> tuple[dict, Path]:
    if not source.is_absolute():
        source = repo / source
    report = read_json(source)
    if (report.get("command") != "verify-wave" or report.get("level") != "full" or
            not report.get("tests_executed") or report.get("result") != "passed"):
        raise ValueError("close-wave requires a passed full verify-wave report")
    if report.get("tracked_tree_verified") is not True:
        raise ValueError("Verification report has no clean tracked tree check; rerun full verify-wave")
    if report.get("base") != manifest["upstream_base"] or report.get("target") != manifest["upstream_target"]:
        raise ValueError("Verification report range does not match the wave manifest")
    if report.get("fork_head") != head:
        raise ValueError("Verification report must belong to the current HEAD; rerun it after the port commit")
    commands = report.get("commands")
    if not isinstance(commands, list) or not commands or any(not isinstance(item, dict) for item in commands):
        raise ValueError("Verification evidence must contain a nonempty array of command objects")
    if any(item.get("status") != "passed" and not
           (item.get("status") == "skipped" and item.get("applicable") is False) for item in commands):
        raise ValueError("Verification evidence contains a missing, failed, unavailable or no-tests command")
    return report, source


def close_wave(repo: Path, args, git, resolve) -> dict:
    manifest, worktree, manifest_path = load_manifest(repo, args, git)
    if worktree != repo:
        raise ValueError("close-wave must run with --repo set to the prepared worktree")
    if args.draft:
        destination = write_draft(repo, args.draft, manifest, git)
        return {"schema_version": 1, "command": "close-wave", "dry_run": True,
                "base": manifest["upstream_base"], "target": manifest["upstream_target"],
                "draft": str(destination), "changed": 0, "tests_executed": False,
                "warnings": ["Draft only: fill every non-automatic decision; no ledger or state was changed."]}
    head = resolve(repo, "HEAD")
    try:
        git(repo, "merge-base", "--is-ancestor", manifest["fork_base"], head)
    except PortError as exc:
        raise ValueError("Prepared wave base is not an ancestor of the worktree HEAD;"
                         " the wave branch moved on.") from exc
    if git(repo, "status", "--porcelain", "--untracked-files=no").strip():
        raise ValueError("close-wave requires all tracked port changes to be committed before verification")
    verification, verification_path = verification_evidence(repo, args.verification, manifest, head)
    state_path = ledger_path(repo, args.state or Path(DEFAULT_STATE))
    state = load_state(state_path, required=True)
    # Ordering is on the pinned sha, not the checkpoint tag: `state` and `status`
    # already hold that tag to its commit, and only the sha gates progression.
    if state["checkpoint"]["upstream_sha"] != manifest["upstream_base"]:
        raise ValueError("Wave base does not match the current full-sync checkpoint; close waves in order")
    try:
        git(repo, "merge-base", "--is-ancestor", manifest["upstream_target"], state["target"]["upstream_sha"])
    except PortError as exc:
        raise ValueError("Wave target is not within the pinned state target; close waves in order.") from exc
    try:
        git(repo, "merge-base", "--is-ancestor", state["checkpoint"]["fork_commit"], head)
    except PortError as exc:
        raise ValueError("The pinned checkpoint's fork commit is not in the current fork history;"
                         " advance the state pin first.") from exc
    decisions = read_batch_entries(repo, args.decisions, git, resolve)
    commits = wave_commits(repo, manifest["upstream_base"], manifest["upstream_target"], git)
    in_range = {item["sha"] for item in commits}
    supplied = {entry["upstream_sha"]: entry for entry in decisions}
    if len(supplied) != len(decisions) or not set(supplied) <= in_range:
        raise ValueError("Decision entries must be unique and belong to the manifest range")
    ledger = load_ledger(ledger_path(repo, args.ledger), required=True)
    existing = {entry["upstream_sha"]: entry for entry in ledger["ports"]}
    final = dict(existing)
    final.update(supplied)
    entries, missing = [], []
    for item in commits:
        sha = item["sha"]
        if sha in supplied:
            entries.append(supplied[sha])
            continue
        if sha in existing:
            continue
        redundant = redundant_constituents(repo, item, in_range, git)
        if redundant and all(sha in final and final[sha]["status"] not in OPEN_STATUSES for sha in redundant):
            entries.append(build_entry(repo, sha, "skipped", args.fork_commit,
                                       "Redundant merge; every constituent is accounted for in this wave.",
                                       [], git, resolve))
            final[sha] = entries[-1]
        else:
            missing.append(sha)
    if missing:
        raise ValueError("Wave has unreviewed commits; generate/fill --draft: " + ", ".join(missing))
    selected = [final[item["sha"]] for item in commits]
    for entry in selected:
        if entry["upstream_sha"] not in supplied:
            # Validation only: the record stays in the ledger untouched, but every
            # evidence commit must still belong to the history being closed.
            build_entry(repo, entry["upstream_sha"], entry["status"], entry["fork_commits"],
                        entry["reason"], entry["remaining"], git, resolve)
    invalid = [entry["upstream_sha"] for entry in selected if entry["status"] not in STATUSES]
    open_entries = [entry["upstream_sha"] for entry in selected if entry["status"] in OPEN_STATUSES]
    if invalid:
        raise ValueError("Fill every draft status before closing: " + ", ".join(invalid))
    if open_entries:
        raise ValueError("Cannot advance a checkpoint with partial/deferred entries: " + ", ".join(open_entries))
    # Resolve and validate the checkpoint before either write, so an untagged wave
    # target fails with the ledger and the state file untouched. The dry run takes
    # the same branch: a preview that hides the refusal is worse than none.
    if manifest["upstream_target"] == state["target"]["upstream_sha"]:
        tag = state["target"]["tag"]
    else:
        try:
            tag = git(repo, "describe", "--tags", "--exact-match", manifest["upstream_target"]).strip()
        except PortError as exc:
            raise ValueError("Wave target " + manifest["upstream_target"][:12] + " is not exactly"
                             " tagged; close waves at tagged checkpoints, or pin it as the state"
                             " target.") from exc
    # The tag is about to be written into the checkpoint, so it is verified
    # against Git in both branches: the state's own tag included.
    tagged = tag_commit(repo, tag, git)
    if tagged is None:
        raise ValueError("Checkpoint tag " + repr(tag) + " is not in this checkout; fetch the"
                         " upstream tags, or pin a tag that names the wave target.")
    if tagged != manifest["upstream_target"]:
        raise ValueError("Checkpoint tag " + repr(tag) + " names " + tagged[:12] + ", not the wave"
                         " target " + manifest["upstream_target"][:12] + ".")
    checkpoint = {"upstream_sha": manifest["upstream_target"], "tag": tag, "fork_commit": head}
    document = public_state(state)
    document["checkpoint"] = checkpoint
    validate_state(document)
    recorded = record_entries(repo, args, git, resolve, entries)
    if not args.dry_run:
        try:
            write_ledger(state_path, document)
        except (OSError, ValueError) as exc:
            raise ValueError(f"Ledger was recorded, but state was not advanced; resolve {state_path}: {exc}") from exc
    return {"schema_version": 1, "command": "close-wave", "dry_run": args.dry_run,
            "base": manifest["upstream_base"], "target": manifest["upstream_target"],
            "fork_head": head, "manifest": str(manifest_path), "decisions": str(args.decisions),
            "verification": str(verification_path), "verification_result": verification["result"],
            "changed": recorded["changed"], "entries": entries, "checkpoint": checkpoint,
            "tests_executed": False,
            "warnings": ["close-wave consumed the verification evidence; it did not execute the tests itself."]}


def campaign_markdown(report: dict) -> str:
    if report["command"] == "close-wave":
        return "```json\n" + json.dumps(report, ensure_ascii=False, indent=2) + "\n```"
    label = "Upstream commits after checkpoint" if report["command"] == "status" else "Pending/open commits"
    lines = ["# Upstream " + report["command"], "", f"Base: `{report['base']}`",
             f"Target: `{report['target']}`"]
    if report["command"] == "status":
        state = report["state"]
        lines.extend([f"Checkpoint: `{state['checkpoint']['tag']}`",
                      f"Complete: `{str(report['complete']).lower()}`"])
    lines.extend([f"{label}: `{report['remaining_commits']}`", ""])
    if report["command"] == "status":
        lines.extend([f"Unreviewed/open in range: `{report['unreviewed_or_open']}`",
                      f"Open backlog outside the range: `{len(report['backlog'])}`", ""])
    if report.get("wave_error"):
        lines.extend(["## Prepared wave", "", f"Error: {report['wave_error']}", ""])
    # A status report nests the prepared-wave evidence under "wave"; a resume
    # report carries the same fields at the top level.
    wave = report.get("wave") if report["command"] == "status" else report
    if wave and wave.get("worktree"):
        if wave is not report:
            lines.extend(["## Prepared wave", ""])
        lines.extend([f"Worktree: `{wave['worktree']}`", f"Manifest: `{wave['manifest']}`",
                      f"Dirty: `{str(wave['dirty']).lower()}`", ""])
        if wave is not report:
            lines.extend([f"Pending commits: `{wave['remaining_commits']}`", ""])
    lines.extend("- " + warning for warning in report.get("warnings", []))
    next_commands = (wave or {}).get("next_commands")
    if next_commands:
        lines.extend(["", "## Next commands", "", "```bash"])
        lines.extend(shlex.join(command) for command in next_commands)
        lines.append("```")
    return "\n".join(lines) + "\n"
