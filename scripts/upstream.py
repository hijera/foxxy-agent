#!/usr/bin/env python3
"""Plan, preview, prepare and record upstream ports; Python 3.10+, Git and PyYAML."""

from __future__ import annotations

import argparse
from functools import lru_cache
import json
from pathlib import Path
import re
import subprocess
import sys
from urllib.parse import urlsplit

from upstream_ledger import OPEN_STATUSES, PortError, SHA, ledger_from_text, load_ledger
from upstream_ledger import STATUSES
from upstream_state import DEFAULT_STATE, load_state, public_state, state_from_text
from upstream_actions import prepare, record, record_batch
from upstream_apply import annotate_preview, apply_markdown, apply_preview
from upstream_branding import BRAND_REPLACEMENTS, MODULE_REPLACEMENTS, REPOSITORY_REPLACEMENTS, fork_path
from upstream_campaign import campaign_markdown, close_wave, resume_report, state_tag_warnings, status_from_state
from upstream_equivalence import build_equivalence, equivalence_markdown
from upstream_overlap import build_overlap, overlap_markdown
from upstream_imports import IMPORTS
from upstream_packages import audit, packages_markdown, pin_imports, source_changes
from upstream_policy import DEFAULT_POLICY, disposition, load_policy
from upstream_preview import build_preview, bundle_path, preview_markdown, read_blobs, tree, write_bundle
from upstream_rebrand import build_report as build_rebrand, rebrand_markdown
from upstream_verify import build_plan, run_plan, verify_markdown
from upstream_tags import UPSTREAM_TAG_PREFIX, exact_ref
from upstream_wave import build_waves, commit_log, numstat_rows, wave_markdown
from upstream_wave_verify import build_wave_verification, wave_verification_markdown


REGISTRY = ".cursor/rules/upstream-divergences.mdc"
MARKER = re.compile(r"//[^\n]*?fork\(([a-z0-9-]+)\)")



def git(repo: Path, *args: str, env: dict | None = None) -> str:
    result = subprocess.run(["git", "-C", str(repo), *args], capture_output=True, env=env)
    if result.returncode:
        raise PortError(result.stderr.decode("utf-8", errors="replace").strip())
    return result.stdout.decode("utf-8", errors="replace")


def resolve(repo: Path, ref: str, *, upstream: bool = False) -> str:
    # Only an upstream release argument may prefer the mirrored tag. Never
    # reinterpret a fork revision, an explicit ref, HEAD or a pinned commit.
    if upstream and ref == "upstream/main":
        ref = "refs/remotes/upstream/main"
    elif upstream and ref not in {"HEAD", "@"} and not ref.startswith("refs/") and not SHA.fullmatch(ref):
        # An exact ref lookup cannot reinterpret HEAD~1 or tag^{commit}
        # relative to a different object in the mirror. Peel annotated tags below.
        ref = exact_ref(repo, UPSTREAM_TAG_PREFIX + ref, git) or ref
    try:
        return git(repo, "rev-parse", "--verify", "--end-of-options", ref + "^{commit}").strip()
    except PortError as exc:
        raise PortError(f"Cannot resolve {ref!r}. Check the ref and remote; fetch it explicitly first.") from exc


def resolve_pinned_upstream(repo: Path, state: dict, ref: str, what: str) -> str:
    # A pinned upstream commit the checkout never fetched reads as an unknown revision.
    # Name the upstream the state pins and the fetch that brings it in, so the operator
    # is not left guessing which remote to add from a generic resolve failure.
    try:
        return resolve(repo, ref)
    except PortError as exc:
        raise PortError(
            f"Cannot resolve state {what} {ref[:12]}: the pinned upstream commit is not"
            f" in this repository. Run python scripts/upstream.py fetch to retrieve"
            f" {display_repository(state['upstream'])} with its tags in the upstream namespace."
            f" If the commit is still missing, run git fetch --no-tags --no-prune --no-prune-tags --refmap= upstream {ref}"
            " or fetch the branch containing it."
        ) from exc


@lru_cache(maxsize=8192)
def blob(repo: Path, rev: str, path: str) -> str:
    # Paths come from Git or the fixed registry path, never from a shell expression.
    result = subprocess.run(["git", "-C", str(repo), "show", f"{rev}:{path}"], capture_output=True)
    if result.returncode:
        return ""
    return result.stdout.decode("utf-8", errors="replace")


def ledger_for(repo: Path, args, fork_ref: str | None = None) -> dict:
    requested = getattr(args, "ledger", None) or Path("ports.yaml")
    ref = getattr(args, "ledger_ref", None) or fork_ref
    if ref is None:
        path = requested if requested.is_absolute() else repo / requested
        required = getattr(args, "ledger", None) is not None or args.command == "ledger-check"
        return load_ledger(path, required=required)
    if requested.is_absolute() or ".." in requested.parts:
        raise PortError("A ledger read from a Git ref needs a relative path inside the repository")
    resolved = resolve(repo, ref)
    text = blob(repo, resolved, requested.as_posix())
    if not text:
        if getattr(args, "ledger", None) is not None or getattr(args, "ledger_ref", None) is not None:
            raise PortError(f"Cannot read ledger {requested.as_posix()} at {ref}")
        return {"path": f"{resolved}:{requested.as_posix()}", "present": False, "ports": []}
    return ledger_from_text(text, f"{resolved}:{requested.as_posix()}")


def state_for(repo: Path, args, fork_ref: str | None = None, required: bool = True) -> dict:
    requested = getattr(args, "state", None) or Path(DEFAULT_STATE)
    ref = fork_ref
    if ref is None:
        path = requested if requested.is_absolute() else repo / requested
        return load_state(path, required=required)
    if requested.is_absolute() or ".." in requested.parts:
        raise PortError("A state read from a Git ref needs a relative path inside the repository")
    resolved = resolve(repo, ref)
    text = blob(repo, resolved, requested.as_posix())
    if not text:
        if required:
            raise PortError(f"Cannot read state {requested.as_posix()} at {ref}")
        return {"path": f"{resolved}:{requested.as_posix()}", "present": False}
    return state_from_text(text, f"{resolved}:{requested.as_posix()}")


def policy_for(repo: Path, args) -> dict:
    requested = getattr(args, "policy", None) or Path(DEFAULT_POLICY)
    path = requested if requested.is_absolute() else repo / requested
    return load_policy(path, required=getattr(args, "policy", None) is not None)


def make_wave_cost(repo: Path, fork_ref: str, policy: dict, measure_conflicts: bool):
    media_suffixes = {".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico", ".icns"}
    cache = {}

    def review_path(path: str) -> bool:
        return not path.lower().endswith(tuple(media_suffixes)) and disposition(policy, fork_path(path))["cost"]

    def cost(base: str, target: str) -> dict:
        if (base, target) in cache:
            return cache[(base, target)]
        delta = changes(repo, base, target)
        files = paths_in(delta)
        review_files = {path for path in files if review_path(path)}
        changed_lines = 0
        stats = git(repo, "diff", "--numstat", "-z", "-M", "--no-ext-diff", "--no-textconv",
                    base, target, "--")
        for lines, paths in numstat_rows(stats):
            if all(path in review_files for path in paths):
                changed_lines += lines
        matched, _ = risks(repo, sorted(files | {fork_path(path) for path in files}), base, target, fork_ref)
        conflicts = None
        if measure_conflicts:
            preview, _ = build_preview(repo, base, target, fork_ref, git, changes, fork_path)
            conflicts = sum(row["conflicts"] for row in preview["files"] if review_path(row["fork_path"]))
        result = {"files": len(files), "review_files": len(review_files), "changed_lines": changed_lines,
                  "conflict_blocks": conflicts, "divergences": [entry["id"] for entry in matched]}
        cache[(base, target)] = result
        return result

    return cost


def local_text(repo: Path, path: str) -> str:
    file = repo / path
    # Do not follow checkout symlinks out of the repository during inspection.
    if not file.resolve().is_relative_to(repo) or not file.is_file():
        return ""
    return file.read_text(encoding="utf-8", errors="replace")


def local_bytes(repo: Path, path: str) -> bytes | None:
    file = repo / path
    if not file.resolve().is_relative_to(repo) or not file.is_file():
        return None
    return file.read_bytes()


@lru_cache(maxsize=2048)
def committed_changes(repo: Path, base: str, target: str) -> list[dict]:
    return parse_changes(git(repo, "diff", "--no-ext-diff", "--no-textconv", "--name-status",
                             "-z", "-M", base, target, "--"))


def changes(repo: Path, *args: str) -> list[dict]:
    if len(args) == 2 and all(SHA.fullmatch(value) for value in args):
        return [dict(item) for item in committed_changes(repo, *args)]
    return parse_changes(git(repo, "diff", "--no-ext-diff", "--no-textconv", "--name-status", "-z", "-M", *args, "--"))


def parse_changes(raw: str) -> list[dict]:
    fields = raw.split("\0")
    result = []
    cursor = 0
    while cursor < len(fields) and fields[cursor]:
        status, path = fields[cursor:cursor + 2]
        cursor += 2
        item = {"status": status, "path": path}
        if status.startswith(("R", "C")):
            item["old_path"] = path
            item["path"] = fields[cursor]
            cursor += 1
        result.append(item)
    return result


def paths_in(items: list[dict]) -> set[str]:
    return {item[key] for item in items for key in ("path", "old_path") if key in item}


def registry_entries(text: str) -> dict[str, dict]:
    entries = {}
    for line in text.splitlines():
        if not re.match(r"^\|\s*`[a-z0-9-]+`\s*\|", line):
            continue
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if len(cells) != 7:
            raise PortError("Unexpected divergence registry row; expected seven columns: " + line)
        ident = cells[0].strip("`")
        entries[ident] = {
            "id": ident, "kind": cells[1],
            "sites": re.findall(r"`([^`]+)`", cells[4]),
            "tests": re.findall(r"`(Test\w+)`", cells[5]),
            "next_change": cells[6],
        }
    return entries


def risks(repo: Path, files: list[str], base: str, target: str | None,
          fork_ref: str | None = None) -> tuple[list[dict], list[str]]:
    old = blob(repo, base, REGISTRY)
    current = blob(repo, fork_ref, REGISTRY) if fork_ref else local_text(repo, REGISTRY)
    if not old and not current:
        raise PortError(f"Missing divergence registry: {REGISTRY}")
    # Retain old sites and tests if a port deleted or rewrote the registry itself.
    entries = registry_entries(old)
    for ident, entry in registry_entries(current).items():
        previous = entries.get(ident, {})
        entry["sites"] = sorted(set(entry["sites"] + previous.get("sites", [])))
        entry["tests"] = sorted(set(entry["tests"] + previous.get("tests", [])))
        entries[ident] = entry
    markers: dict[str, set[str]] = {}
    production = [p for p in files if p.endswith(".go") and not p.endswith("_test.go")]
    # Large upgrades may touch thousands of files. Read each revision in one batch.
    revisions = {}
    if len(production) > 8:
        for ref in filter(None, (base, fork_ref, target)):
            objects = tree(repo, ref)
            blobs = read_blobs(repo, [objects.get(p) for p in production])
            revisions[ref] = {p: blobs.get(objects.get(p, {}).get("oid"), b"").decode("utf-8", "replace")
                              for p in production}
    for path in production:
        texts = [revisions[ref][path] if ref in revisions else
                 blob(repo, ref, path) if ref else local_text(repo, path)
                 for ref in ([base, fork_ref, target] if target else [base, fork_ref])]
        for ident in MARKER.findall("\n".join(texts)):
            markers.setdefault(ident, set()).add(path)
    touched = []
    for ident, entry in entries.items():
        hits = set(entry["sites"]).intersection(files) | markers.pop(ident, set())
        if hits:
            touched.append({**entry, "matched_files": sorted(hits)})
    warnings = [f"Unknown fork marker {ident}: {', '.join(sorted(paths))}" for ident, paths in sorted(markers.items())]
    if old and not current:
        warnings.append("Working-tree registry is missing; using the base revision for review.")
    deferred = [ident for ident, entry in entries.items() if entry["kind"] == "deferred"]
    if deferred:
        warnings.append("Review deferred entries manually (no file mapping): " + ", ".join(sorted(deferred)))
    return sorted(touched, key=lambda entry: entry["id"]), warnings


def obligations(files: list[str]) -> list[str]:
    result = [
        "Review packages and upstream-policy.yaml before sync-sources. Keep fork extensions separate and review skipped paths.",
        "Preserve local key order and formatting in dictionaries and schemas. Check parsed values, reuse fixtures "
        "and review the diff against the PR base for unrelated rewrites.",
        "Rebrand fork code and paths. Preserve the listed direct Go imports and their module identity in go.mod and go.sum.",
        "For a module update, preview pin-imports at the reviewed SHA and run make test-imports after updating. "
        "A selective port must account for the whole module change before advancing its pin.",
        "Run go test ./internal/forkguard -count=1 (registry integrity, not behavior).",
        "Run the listed guard tests in their owning packages with the required build tags; verify they actually execute.",
        "Finish with make test, make lint and make docs-check; report unavailable checks explicitly.",
    ]
    groups = [
        (("external/httpserver/",), "HTTP: align handlers, OpenAPI and docs/reference/http-api.md; add BDD coverage for changed behavior."),
        (("external/ui/",), 'UI: preserve i18n, follow DESIGN.md, rebuild with make build TAGS="http ui", and capture changed surfaces. Keep generated output including chunks/ out of Git.'),
        (("internal/config/",), "Config: review schema, defaults, aliases, example, UI schema and bundled configuration skill; follow the schema publication rule."),
        (("cmd/foxxycode/", "internal/serve/"), "CLI: reconcile help, man page, completions and usage tests when commands or flags change."),
        (("internal/tools/fs/", "internal/textenc/"), "Encoding: preserve textenc.Decode/Encode and the original file encoding."),
        (("internal/mcp/", "internal/hooks/", "internal/subagents/"), "Trust: preserve project-scope gates and receipts; subagents cannot widen parent permissions."),
        (("editors/",), "Editors: run the affected plugin's own tests/build in addition to core checks."),
    ]
    for prefixes, instruction in groups:
        if any(path.startswith(prefixes) for path in files):
            result.append(instruction)
    if any("_windows" in path or path.startswith("internal/platform/") for path in files):
        result.append("Windows: run make check-windows and make lint-windows, plus applicable native tests.")
    result.append("Inspect build-tag and shared OS-signature changes manually; path hints do not cover every dependency.")
    return result


def build_report(repo: Path, args: argparse.Namespace) -> dict:
    fork_ref = getattr(args, "fork_ref", None)
    if fork_ref is None and getattr(args, "fork_base", None):
        fork_ref = resolve(repo, args.fork_base)
    ledger = ledger_for(repo, args, fork_ref)
    if "upstream" in ledger:
        ledger = {**ledger, "upstream": display_repository(ledger["upstream"])}
    if args.command == "ledger-check":
        return {"command": args.command, "ledger": ledger, "entries": len(ledger["ports"])}
    recorded = {entry["upstream_sha"]: entry for entry in ledger["ports"]}
    base = resolve(repo, args.from_ref, upstream=True) if args.command == "scan" else resolve(repo, args.base)
    commits = []
    if args.command == "scan":
        target = resolve(repo, args.to, upstream=True)
        try:
            git(repo, "merge-base", "--is-ancestor", base, target)
        except PortError as exc:
            raise PortError("--from must be an ancestor of --to; choose an explicit upstream range.") from exc
        files = set()
        for item in commit_log(repo, base, target, git):
            sha, parents = item["sha"], item["parents"]
            if parents:
                delta = changes(repo, parents[0], sha)
            else:
                # A merged unrelated history can introduce another root commit.
                delta = parse_changes(git(repo, "diff-tree", "--root", "--no-commit-id",
                                          "--name-status", "-r", "-z", sha, "--"))
            files.update(paths_in(delta))
            commits.append({"sha": sha, "subject": item["subject"],
                            "merge": len(parents) > 1, "changes": delta})
        warning = "Ledger status is recorded evidence, not automatic verification. Unreviewed does not necessarily mean unported."
    else:
        target = None
        files = paths_in(changes(repo, base))
        files.update(filter(None, git(repo, "ls-files", "--others", "--exclude-standard", "-z").split("\0")))
        warning = "Review plan only: no tests executed. Includes committed, staged, unstaged and non-ignored untracked paths."
    ordered_files = sorted(files)
    for commit in commits:
        commit["port"] = recorded.get(commit["sha"], {"status": "unreviewed"})
    pending = [commit["sha"] for commit in commits if commit["port"]["status"] in OPEN_STATUSES | {"unreviewed"}]
    in_range = {commit["sha"] for commit in commits}
    backlog = [entry for entry in ledger["ports"] if entry["status"] in OPEN_STATUSES and entry["upstream_sha"] not in in_range]
    mappings = [{"upstream": path, "fork": fork_path(path)} for path in ordered_files
                if fork_path(path) != path]
    fork_files = sorted({fork_path(path) for path in ordered_files})
    review_files = sorted(files | set(fork_files))
    divergences, warnings = risks(repo, review_files, base, target, fork_ref)
    warnings.insert(0, warning)
    if not ledger["present"]:
        warnings.append("No ports.yaml found; port status has not been recorded.")
    if ledger.get("notes"):
        warnings.append(ledger["notes"])
    if backlog:
        warnings.append("Backlog includes all open ledger entries outside this range; relevance to the target must be reviewed manually.")
    if args.command == "scan":
        warnings.append("Brand path mappings are review targets, not file edits. Inspect other renames, repository/module owners and mapping collisions manually.")
        warnings.append("Merge commits use their first-parent diff; related commits can overlap. Do not apply every listed patch blindly.")
    return {"schema_version": 1, "command": args.command, "base": base,
            "target": target, "fork_head": fork_ref or resolve(repo, "HEAD"), "commits": commits,
            "ledger": ledger, "pending_commits": pending, "backlog": backlog,
            "files": ordered_files, "fork_files": fork_files, "path_mappings": mappings,
            "branding": {"replacements": BRAND_REPLACEMENTS, "scope": "code and paths", "preserve_imports": list(IMPORTS),
                         "module_replacements": MODULE_REPLACEMENTS, "repository_replacements": REPOSITORY_REPLACEMENTS},
            "divergences": divergences,
            "obligations": obligations(review_files), "warnings": warnings,
            "tests_executed": False}


def canonical_repository(url: str) -> str:
    # Only GitHub has the alias rules below. Local paths and other servers
    # can have distinct repositories named project and project.git.
    github = re.fullmatch(
        r"(?:https://(?:[^/@?#\s]+@)?github\.com(?::443)?/|ssh://git@github\.com(?::22)?/|git@github\.com:)"
        r"([\w.-]+)/([\w.-]+)/?", url, re.I | re.ASCII)
    if not github:
        return url
    return f"https://github.com/{github[1]}/{github[2].removesuffix('.git')}".lower()


def display_repository(url: str) -> str:
    """Keep credentials and signed query strings out of reports, never rewrite saved state."""
    # Explicit filesystem paths can contain literal URL punctuation. A leading
    # double slash is ambiguous with a network address without a scheme.
    if url.startswith(("./", "../", "~/", ".\\", "..\\", "~\\", "\\\\")) or re.match(r"^/(?!/)", url):
        return url
    # Git's <transport>::<address> payload belongs to the helper. It may
    # contain an entire second URL or arbitrary authentication arguments.
    if re.match(r"^[^/:\s\[]+::", url.lstrip()):
        return "[remote helper URL]"
    if not re.match(r"^[A-Za-z][A-Za-z0-9+.-]*://", url):
        if re.match(r"^[A-Za-z]:[\\/]", url):
            return url
        # Git's [user@]host:path syntax has no scheme. Only return the host
        # and path when the path itself doesn't resemble embedded credentials.
        scp = re.match(r"^(?:[^/@:?#\s]+@)?(\[[^\]]+\]|[^/@:?#\s]+):", url)
        if scp and "@" not in url[scp.end():]:
            path = re.split(r"[?#]", url[scp.end():], maxsplit=1)[0]
            return f"{scp[1]}:{path}"
        # Don't try to enumerate misspelled schemes. An ambiguous relative
        # path may actually carry userinfo or a signed query.
        if "@" in url or re.search(r"[?#][^?#]*=", url):
            return "[invalid remote URL]"
        return url
    try:
        parts = urlsplit(url)
        if not parts.scheme or (parts.scheme != "file" and not parts.hostname):
            return "[invalid remote URL]"
        # urlsplit defers validation of a non-numeric or out-of-range port.
        _ = parts.port
    except ValueError:
        return "[invalid remote URL]"
    return parts._replace(netloc=parts.netloc.rpartition("@")[2], query="", fragment="").geturl()


def check_remote(repo: Path, configured: str, *, add_missing: bool = False) -> None:
    """Compare Git's effective remote without exposing either address or Git diagnostics."""
    try:
        remote = git(repo, "remote", "get-url", "upstream").rstrip("\r\n")
    except PortError:
        if not add_missing:
            raise PortError("Cannot read upstream. Check the remote configuration.") from None
        try:
            git(repo, "remote", "add", "upstream", configured)
            # Git applies url.*.insteadOf even to a newly configured remote.
            remote = git(repo, "remote", "get-url", "upstream").rstrip("\r\n")
        except PortError:
            raise PortError("Cannot configure upstream. Check the state URL and Git configuration.") from None
    if not remote or canonical_repository(remote) != canonical_repository(configured):
        raise PortError("Remote upstream does not match the expected repository. Check both addresses before fetching.")


def fetch_upstream(repo: Path, args) -> dict:
    state = state_for(repo, args, required=True)
    configured = state["upstream"]
    check_remote(repo, configured, add_missing=True)
    try:
        git(repo, "fetch", "--prune", "--no-tags", "--no-prune-tags", "--refmap=", "upstream",
            "+refs/heads/main:refs/remotes/upstream/main",
            f"+refs/tags/*:{UPSTREAM_TAG_PREFIX}*")
    except PortError:
        # Git and its transport helpers can echo the original URL in stderr.
        raise PortError("Cannot fetch upstream. Check access to the remote and its main branch.") from None
    main = resolve(repo, "refs/remotes/upstream/main")
    tag_count = git(repo, "for-each-ref", UPSTREAM_TAG_PREFIX, "--format=%(refname)").count("\n")
    warnings = [f"Upstream tags are stored under {UPSTREAM_TAG_PREFIX}*. Fork tags are left unchanged."]
    # A selective port can live only on a side branch. Fetch missing pins
    # individually, without mirroring every branch or overwriting FETCH_HEAD.
    for entry in state.get("selective_ports", []):
        sha = entry["upstream_sha"]
        try:
            resolve(repo, sha)
        except PortError:
            try:
                git(repo, "fetch", "--no-tags", "--no-prune", "--no-write-fetch-head", "--refmap=",
                    "upstream", f"{sha}:refs/upstream/pins/{sha}")
            except PortError:
                warnings.append(f"Could not fetch selective port {sha}. Fetch its containing branch explicitly.")
    return {"schema_version": 1, "command": "fetch", "upstream": display_repository(configured),
            "upstream_main": main, "tags": tag_count, "tests_executed": False,
            "warnings": warnings}


def state_report(repo: Path, args) -> dict:
    fork_ref = getattr(args, "fork_base", None)
    fork_head = resolve(repo, fork_ref or "HEAD")
    state = state_for(repo, args, fork_head if fork_ref else None, required=True)
    base = resolve_pinned_upstream(repo, state, state["checkpoint"]["upstream_sha"], "checkpoint")
    target = resolve_pinned_upstream(repo, state, state["target"]["upstream_sha"], "target")
    if base != state["checkpoint"]["upstream_sha"] or target != state["target"]["upstream_sha"]:
        raise PortError("State refs must name the pinned full upstream commits")
    try:
        git(repo, "merge-base", "--is-ancestor", base, target)
    except PortError as exc:
        raise PortError("State target must descend from the state checkpoint;"
                        " the pinned upstream range is not an ancestor chain.") from exc
    try:
        git(repo, "merge-base", "--is-ancestor", state["checkpoint"]["fork_commit"], fork_head)
    except PortError as exc:
        raise PortError(f"State checkpoint fork commit {state['checkpoint']['fork_commit'][:12]}"
                        f" is not in the selected fork history ({fork_head[:12]});"
                        " pick the --fork-base it belongs to.") from exc
    for entry in state.get("selective_ports", []):
        resolve_pinned_upstream(repo, state, entry["upstream_sha"], "selective port")
        for commit in entry["fork_commits"]:
            resolve(repo, commit)
            try:
                git(repo, "merge-base", "--is-ancestor", commit, fork_head)
            except PortError as exc:
                raise PortError(f"Selective port {entry['upstream_sha'][:12]} evidence {commit[:12]}"
                                f" is not in the selected fork history ({fork_head[:12]}).") from exc
    # The pin's tags are held to its commits; a tag naming another commit is a
    # broken pin, while a tag this checkout never fetched is only reported.
    warnings = state_tag_warnings(repo, state, git)
    warnings.insert(0, "State is a pinned plan, not proof that a port is complete.")
    snapshot = public_state(state)
    snapshot["upstream"] = display_repository(state["upstream"])
    return {"schema_version": 1, "command": "state", "state": snapshot,
            "state_path": state["path"], "fork_head": fork_head,
            "base": base, "target": target, "complete": base == target,
            "remaining_commits": len(git(repo, "rev-list", f"{base}..{target}").splitlines()),
            "tests_executed": False, "warnings": warnings}


def state_markdown(report: dict) -> str:
    state = report["state"]
    lines = ["# Upstream synchronization state", "",
             f"Checkpoint: `{state['checkpoint']['tag']}` (`{report['base']}`)",
             f"Target: `{state['target']['tag']}` (`{report['target']}`)",
             f"Fork HEAD: `{report['fork_head']}`",
             f"Remaining upstream commits: `{report['remaining_commits']}`",
             f"Complete: `{str(report['complete']).lower()}`", "",
             "Selective ports do not advance the full checkpoint.", ""]
    for entry in state.get("selective_ports", []):
        lines.append(f"- `{entry['upstream_sha']}`: {entry['reason']}")
    return "\n".join(lines) + "\n"


def markdown(report: dict) -> str:
    if report["command"] == "check-remote":
        return "Remote upstream matches the expected repository.\n"
    if report["command"] == "fetch":
        lines = ["# Upstream fetch", "", f"Upstream: {report['upstream']}",
                 f"Main: `{report['upstream_main']}`", f"Namespaced tags: `{report['tags']}`", ""]
        lines.extend("- " + warning for warning in report["warnings"])
        return "\n".join(lines) + "\n"
    if report["command"] == "pin-imports":
        state = "Written" if report["written"] else "Would update" if report["changed"] else "Already pinned"
        return f"{state} Coddy imports at {report['version']} ({report['target']})\n"
    if report["command"] == "packages":
        return packages_markdown(report)
    if report["command"] == "state":
        return state_markdown(report)
    if report["command"] in {"status", "resume", "close-wave"}:
        return campaign_markdown(report)
    if report["command"] == "equivalence":
        return equivalence_markdown(report)
    if report["command"] == "preview":
        return preview_markdown(report)
    if report["command"] in {"apply", "sync-sources"}:
        return apply_markdown(report)
    if report["command"] == "overlap":
        return overlap_markdown(report)
    if report["command"] == "wave":
        return wave_markdown(report)
    if report["command"] == "rebrand-check":
        return rebrand_markdown(report)
    if report["command"] == "verify":
        return verify_markdown(report)
    if report["command"] == "verify-wave":
        return wave_verification_markdown(report)
    if report["command"] in {"prepare", "record"}:
        return "```json\n" + json.dumps(report, ensure_ascii=False, indent=2) + "\n```\n"
    if report["command"] == "ledger-check":
        return f"Ledger valid: {report['entries']} entries. Commit existence and behavior were not verified.\n"
    lines = ["# Upstream " + report["command"], "", f"Base: `{report['base']}`",
             f"Target: `{report['target'] or 'working tree'}`", f"Fork HEAD: `{report['fork_head']}`", ""]
    for warning in report["warnings"]:
        lines.append("- " + warning)
    lines.extend(["", "## Candidate commits", ""])
    for item in report["commits"]:
        lines.append(f"- `{item['sha']}` [{item['port']['status']}] {'[merge] ' if item['merge'] else ''}{item['subject']}")
        if item["port"].get("reason"):
            lines.append("  Decision: " + item["port"]["reason"])
        for remaining in item["port"].get("remaining", []):
            lines.append("  Remaining: " + remaining)
    lines.extend(["", "## Open ledger entries outside this range", ""])
    for entry in report["backlog"]:
        lines.append(f"- `{entry['upstream_sha']}` [{entry['status']}]: {entry['reason']}")
        lines.extend("  Remaining: " + item for item in entry["remaining"])
    lines.extend(["", "## Changed paths", ""])
    lines.extend("- " + json.dumps(path, ensure_ascii=False) for path in report["files"])
    lines.extend(["", "## Branding in code and paths", "",
                  "Apply when porting: " + ", ".join(f"`{old}` -> `{new}`" for old, new in report["branding"]["replacements"].items()), ""])
    for item in report["path_mappings"]:
        lines.append(f"- {json.dumps(item['upstream'], ensure_ascii=False)} -> {json.dumps(item['fork'], ensure_ascii=False)}")
    lines.extend(["", "Content owner mappings (preview and prepared UTF-8 hunks):", ""])
    for mapping in (report["branding"]["module_replacements"], report["branding"]["repository_replacements"]):
        lines.extend(f"- `{source}` -> `{destination}`" for source, destination in mapping.items())
    lines.extend(["", "Preserve these exact Go imports. Subpackages are reviewed separately.", ""])
    lines.extend(f"- `{path}`" for path in report["branding"]["preserve_imports"])
    lines.extend(["", "## Divergences to review", ""])
    if not report["divergences"]:
        lines.append("No direct match. This does not prove behavioral equivalence.")
    for entry in report["divergences"]:
        lines.extend([f"- **{entry['id']}**: {entry['next_change']}",
                      "  Files: " + ", ".join(entry["matched_files"]),
                      "  Guard tests: " + ", ".join(entry["tests"])])
    lines.extend(["", "## Required follow-up", ""])
    lines.extend("- [ ] " + item for item in report["obligations"])
    return "\n".join(lines) + "\n"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", type=Path, default=Path(__file__).resolve().parents[1])
    commands = parser.add_subparsers(dest="command", required=True)
    remote = commands.add_parser("check-remote", help="Check the effective upstream URL without printing it or fetching")
    remote.add_argument("expected", help="Expected repository address without credentials")
    fetch = commands.add_parser("fetch", help="Fetch upstream main and tags into the collision-free upstream namespace")
    fetch.add_argument("--state", type=Path, help="State path (default: upstream-state.yaml)")
    packages = commands.add_parser("packages", help="Audit Go package boundaries and isolate the fork's source patches")
    packages.add_argument("--upstream", required=True, help="Fetched upstream revision")
    packages.add_argument("--fork-base", default="HEAD")
    packages.add_argument("--export", type=Path, help="New directory for inventory.json, extensions.zip and shared.diff")
    pin = commands.add_parser("pin-imports", help="Resolve independent packages to an exact upstream revision via Go")
    pin.add_argument("--to", required=True)
    pin.add_argument("--write", action="store_true", help="Update the dependency and checksums (default: preview)")
    sync = commands.add_parser("sync-sources", help="Replay fork changes on a new Go and UI source tree")
    sync.add_argument("--from", dest="from_ref", required=True)
    sync.add_argument("--to", required=True)
    sync.add_argument("--write", action="store_false", dest="dry_run", help="Write clean results (default: preview)")
    sync.set_defaults(fork_base="HEAD", include=[], exclude=[])
    scan = commands.add_parser("scan", help="Inventory an explicit upstream range without fetching or applying it")
    scan.add_argument("--from", dest="from_ref", required=True)
    scan.add_argument("--to", default="upstream/main")
    scan.add_argument("--fork-base", help="Read the fork registry and default ledger from this committed ref")
    state_command = commands.add_parser("state", help="Show the pinned full-sync checkpoint and target")
    state_command.add_argument("--fork-base", help="Fork ref used to read state and validate its checkpoint")
    state_command.add_argument("--state", type=Path, help="State path (default: upstream-state.yaml)")
    status_command = commands.add_parser("status", help="Show full-sync and ledger progress, optionally for a prepared wave")
    status_command.add_argument("--fork-base", help="Fork ref used to read state and validate its checkpoint")
    status_command.add_argument("--state", type=Path, help="State path (default: upstream-state.yaml)")
    status_command.add_argument("--worktree", type=Path, help="Also inspect this prepared worktree")
    status_command.add_argument("--manifest", type=Path, help="Explicit wave manifest for the worktree")
    resume = commands.add_parser("resume", help="Read an existing prepared wave without creating anything")
    resume.add_argument("--worktree", type=Path, help="Prepared worktree (default: --repo)")
    resume.add_argument("--manifest", type=Path, help="Explicit manifest path")
    close = commands.add_parser("close-wave", help="Record a reviewed wave and advance its checkpoint after full verification")
    close.add_argument("--worktree", type=Path, help="Prepared worktree (default: --repo)")
    close.add_argument("--manifest", type=Path, help="Explicit manifest path")
    close.add_argument("--state", type=Path, help="State path (default: upstream-state.yaml)")
    close.add_argument("--decisions", type=Path, help="Reviewed JSON ledger decisions")
    close.add_argument("--verification", type=Path, help="Passed full verify-wave JSON report")
    close.add_argument("--draft", type=Path, help="Create a new decision draft instead of closing the wave")
    close.add_argument("--fork-commit", action="append", default=[], help="Evidence for automatic redundant-merge records")
    close.add_argument("--update", action="store_true", help="Allow complete replacement of existing decisions")
    preview = commands.add_parser("preview", help="Preview normalized three-way merges of committed blobs; never applies results")
    preview.add_argument("--from", dest="from_ref", required=True)
    preview.add_argument("--to", default="upstream/main")
    preview.add_argument("--fork-base", default="HEAD")
    preview.add_argument("--bundle", type=Path, help="Save inputs, merged candidates and reports in a new directory")
    apply_command = commands.add_parser("apply", help="Write clean preview dispositions into the working tree; never stages or commits")
    apply_command.add_argument("--from", dest="from_ref", required=True)
    apply_command.add_argument("--to", default="upstream/main")
    apply_command.add_argument("--fork-base", default="HEAD")
    apply_command.add_argument("--dry-run", action="store_true")
    for command in (preview, apply_command):
        command.add_argument("--policy", type=Path, help="Path policy for manual/generated/skip dispositions")
    apply_command.add_argument("--include", action="append", default=[], help="Glob to select paths; repeatable")
    apply_command.add_argument("--exclude", action="append", default=[], help="Glob to leave out; repeatable")
    overlap = commands.add_parser("overlap", help="Report which net-range files already match the fork")
    overlap.add_argument("--from", dest="from_ref", required=True)
    overlap.add_argument("--to", default="upstream/main")
    overlap.add_argument("--fork-base", default="HEAD")
    equivalence = commands.add_parser("equivalence", help="Recommend upstream adaptation or strict 1:1 equivalence for one commit")
    equivalence.add_argument("--commit", required=True, help="Upstream commit to compare against its first parent")
    equivalence.add_argument("--fork-base", default="HEAD")
    wave = commands.add_parser("wave", help="Partition an upstream range into reviewable waves at release boundaries")
    wave.add_argument("--from", dest="from_ref", required=True)
    wave.add_argument("--to", default="upstream/main")
    wave.add_argument("--fork-base", help="Read the fork registry and default ledger from this committed ref")
    wave.add_argument("--max-commits", type=int, default=60, help="Cut at a release tag once a wave reaches this many commits")
    wave.add_argument("--max-tags", type=int, default=5, help="Cut at a release tag once a wave covers this many tags")
    wave.add_argument("--max-files", type=int, help="Cut at a release tag once the net changed-file budget is reached")
    wave.add_argument("--max-changed-lines", type=int, help="Cut at a release tag once the net changed-line budget is reached")
    wave.add_argument("--max-conflict-blocks", type=int, help="Measure and budget textual conflict blocks")
    wave.add_argument("--max-divergences", type=int, help="Cut at a release tag once this many divergence IDs are contacted")
    wave.add_argument("--policy", type=Path, help="Path policy used for review-cost classification")
    rebrand = commands.add_parser("rebrand-check", help="Flag leftover upstream branding; exit 1 on structural errors")
    rebrand.add_argument("--base", dest="from_ref", help="Scan the files changed since this fork revision")
    rebrand.add_argument("--all", action="store_true", help="Scan every tracked file")
    rebrand.add_argument("--strict", action="store_true", help="Also fail on notes, not only structural errors")
    rebrand.add_argument("paths", nargs="*", help="Files or directories to scan")
    verify = commands.add_parser("verify", help="Plan guard tests for a port review; --run executes them")
    verify.add_argument("--base", required=True)
    verify.add_argument("--run", action="store_true", help="Execute the planned go test commands")
    verify_wave = commands.add_parser("verify-wave", help="Plan or execute guards, affected checks or the full wave gate")
    verify_wave.add_argument("--worktree", type=Path, help="Prepared worktree (default: --repo)")
    verify_wave.add_argument("--manifest", type=Path, help="Explicit manifest path")
    verify_wave.add_argument("--level", choices=("guards", "affected", "full"), default="affected")
    verify_wave.add_argument("--guards", type=Path, help="Explicit guard command manifest")
    verify_wave.add_argument("--baseline-report", type=Path, help="Earlier verify-wave JSON for the same range")
    verify_wave.add_argument("--run", action="store_true", help="Execute the plan; otherwise only report it")
    check = commands.add_parser("check", help="Plan review and checks for changes since a fork base; does not run tests")
    check.add_argument("--base", required=True)
    ledger_check = commands.add_parser("ledger-check", help="Validate ledger structure without fetching or verifying commits")
    for command in (remote, fetch, scan, check, ledger_check, preview, apply_command, packages, pin, sync,
                    overlap, equivalence, wave, rebrand, verify, verify_wave, state_command, status_command, resume, close):
        command.add_argument("--format", choices=("markdown", "json"), default="markdown")
        command.add_argument("--output", type=Path, help="Create a UTF-8 report; refuse to overwrite an existing file")
    for command in (scan, check, ledger_check, wave, status_command):
        command.add_argument("--ledger", type=Path, help="Ledger path relative to the inspected repository (default: ports.yaml)")
        command.add_argument("--ledger-ref", help="Read the ledger from this Git ref instead of the working tree")
    close.add_argument("--ledger", type=Path, help="Ledger path relative to the prepared worktree")
    close.add_argument("--dry-run", action="store_true")
    prep = commands.add_parser("prepare", help="Create a new worktree and save original/adapted review patches; never applies them")
    prep.add_argument("--wave", required=True)
    prep.add_argument("--from", dest="from_ref", required=True)
    prep.add_argument("--to", default="upstream/main")
    prep.add_argument("--fork-base", default="HEAD")
    prep.add_argument("--worktree", type=Path, required=True)
    prep.add_argument("--policy", type=Path, help="Path policy embedded in the preview bundle")
    rec = commands.add_parser("record", help="Atomically record reviewed commits in an existing ledger")
    rec.add_argument("--batch", type=Path, help="JSON array of ledger entries to record in one atomic write")
    rec.add_argument("--upstream-commit")
    rec.add_argument("--status", choices=sorted(STATUSES))
    rec.add_argument("--fork-commit", action="append", default=[])
    rec.add_argument("--reason")
    rec.add_argument("--remaining", action="append", default=[])
    rec.add_argument("--update", action="store_true", help="Replace existing entries using all supplied fields")
    for command in (prep, rec):
        command.add_argument("--ledger", type=Path)
        command.add_argument("--dry-run", action="store_true")
        command.add_argument("--format", choices=("markdown", "json"), default="markdown")
    args = parser.parse_args()
    status = 0
    try:
        repo = Path(git(args.repo.resolve(), "rev-parse", "--show-toplevel").strip()).resolve()
        if getattr(args, "output", None):
            output = args.output if args.command == "verify-wave" else args.output.absolute()
            args.output = bundle_path(repo, output, git, "Report")
        if args.command == "check-remote":
            check_remote(repo, args.expected)
            report = {"schema_version": 1, "command": "check-remote", "matches": True}
        elif args.command == "fetch":
            report = fetch_upstream(repo, args)
        elif args.command == "pin-imports":
            report = pin_imports(repo, resolve(repo, args.to, upstream=True), git, args.write)
        elif args.command == "packages":
            destination = bundle_path(repo, args.export, git, "Source export") if args.export else None
            report = audit(repo, resolve(repo, args.upstream, upstream=True), resolve(repo, args.fork_base), destination)
        elif args.command == "state":
            report = state_report(repo, args)
        elif args.command == "status":
            report = state_report(repo, args)
            fork_ref = resolve(repo, args.fork_base) if args.fork_base else None
            report = status_from_state(repo, report, ledger_for(repo, args, fork_ref), args, git)
        elif args.command == "resume":
            report = resume_report(repo, args, git)
        elif args.command == "close-wave":
            if not args.draft and (not args.decisions or not args.verification):
                raise PortError("close-wave needs --decisions and --verification, or --draft")
            report = close_wave(repo, args, git, resolve)
        elif args.command in {"preview", "apply", "overlap", "sync-sources"}:
            base, target = (resolve(repo, ref, upstream=True) for ref in (args.from_ref, args.to))
            fork = resolve(repo, args.fork_base)
            try:
                git(repo, "merge-base", "--is-ancestor", base, target)
            except PortError as exc:
                raise PortError("--from must be an ancestor of --to; choose an explicit upstream range.") from exc
            if args.command in {"apply", "preview", "sync-sources"}:
                delta = changes(repo, base, target)
                if args.command == "sync-sources":
                    selected = source_changes(delta)
                    outside = sorted(paths_in(delta) - paths_in(selected))
                    delta = selected
                files = paths_in(delta)
                review_files = sorted(files | {fork_path(path) for path in files})
                divergences, review_warnings = risks(repo, review_files, base, target, fork)
                path_policy = policy_for(repo, args)
            if args.command in {"apply", "sync-sources"}:
                report = apply_preview(repo, base, target, fork, git, lambda *_: delta, fork_path, dry_run=args.dry_run,
                                       policy=path_policy, divergences=divergences,
                                       include=args.include, exclude=args.exclude, review_warnings=review_warnings)
                if args.command == "sync-sources":
                    report["command"] = args.command
                    report["outside_scope"] = outside
                    report["warnings"].append("Only Go and UI sources are selected. Review skipped paths, dependencies and non-source changes separately.")
            elif args.command == "overlap":
                report = build_overlap(repo, base, target, fork, changes, fork_path)
            else:
                destination = bundle_path(repo, args.bundle, git) if args.bundle else None
                report, artifacts = build_preview(repo, base, target, fork, git, changes, fork_path)
                annotate_preview(report, path_policy, divergences)
                report["policy"] = path_policy["path"]
                report["warnings"].extend(review_warnings)
                if destination:
                    write_bundle(destination, report, artifacts)
                else:
                    for row in report["files"]:
                        row.pop("artifacts")
        elif args.command == "equivalence":
            commit, fork = resolve(repo, args.commit, upstream=True), resolve(repo, args.fork_base)
            report = build_equivalence(repo, commit, fork, git, changes, fork_path)
        elif args.command == "wave":
            base, target = (resolve(repo, ref, upstream=True) for ref in (args.from_ref, args.to))
            try:
                git(repo, "merge-base", "--is-ancestor", base, target)
            except PortError as exc:
                raise PortError("--from must be an ancestor of --to; choose an explicit upstream range.") from exc
            ledger_fork = resolve(repo, args.fork_base) if args.fork_base else None
            ledger = ledger_for(repo, args, ledger_fork)
            recorded = {entry["upstream_sha"]: entry for entry in ledger["ports"]}
            cost_based = any(value is not None for value in
                             (args.max_files, args.max_conflict_blocks, args.max_divergences,
                              args.max_changed_lines))
            cost_fork = ledger_fork or (resolve(repo, "HEAD") if cost_based else None)
            path_policy = policy_for(repo, args)
            cost_for = make_wave_cost(repo, cost_fork, path_policy,
                                      args.max_conflict_blocks is not None) if cost_based else None
            report = build_waves(repo, base, target, args.max_commits, args.max_tags, git, changes,
                                 paths_in, risks, recorded, cost_fork,
                                 args.max_files, args.max_conflict_blocks, args.max_divergences,
                                 args.max_changed_lines, cost_for)
            report["policy"] = path_policy["path"]
        elif args.command == "rebrand-check":
            report, status = rebrand_check(repo, args)
        elif args.command == "verify":
            report, status = verify_checks(repo, args)
        elif args.command == "verify-wave":
            report, status = build_wave_verification(repo, args, git)
        elif args.command == "prepare":
            report = prepare(repo, args, git, resolve, build_report, markdown, BRAND_REPLACEMENTS, fork_path, changes)
        elif args.command == "record":
            if args.batch:
                report = record_batch(repo, args, git, resolve)
            else:
                missing = [name for name, value in (("--upstream-commit", args.upstream_commit),
                                                    ("--status", args.status), ("--reason", args.reason))
                           if not value]
                if missing:
                    raise PortError("record needs --batch or " + ", ".join(missing))
                report = record(repo, args, git, resolve)
        else:
            report = build_report(repo, args)
        content = json.dumps(report, ensure_ascii=False, indent=2) + "\n" if args.format == "json" else markdown(report)
        if getattr(args, "output", None):
            with args.output.open("x", encoding="utf-8", newline="\n") as stream:
                stream.write(content)
        else:
            sys.stdout.write(content)
        return status
    except (PortError, OSError, ValueError) as exc:
        print(f"upstream: {exc}", file=sys.stderr)
        return 2


def rebrand_check(repo: Path, args) -> tuple[dict, int]:
    paths = []
    if args.paths:
        for name in args.paths:
            found = git(repo, "ls-files", "--", name).splitlines()
            if not found:
                raise PortError(f"No tracked files under {name!r}")
            paths.extend(found)
    elif args.from_ref:
        base = resolve(repo, args.from_ref)
        paths = sorted(paths_in(changes(repo, base)))
        paths.extend(filter(None, git(repo, "ls-files", "--others", "--exclude-standard", "-z").split("\0")))
    elif args.all:
        paths = [path for path in git(repo, "ls-files", "-z").split("\0") if path]
    else:
        raise PortError("rebrand-check needs explicit paths, --base <rev> or --all")
    warnings = [
        "Structural errors are paths, URLs and import/module references that keep upstream branding.",
        "Notes are bare mentions of the upstream name, including compatibility values such as"
        " `engine: coddy`, the compaction engine and provenance citations; review them by hand.",
        "Allowlisted paths keep naming the upstream project on purpose: the ledger, journal,"
        " registry rules, helper scripts, docs, README attribution and changelogs.",
        "Semantic values, aliases and repository owners outside the explicit mappings still need review.",
    ]
    report = build_rebrand(lambda path: local_bytes(repo, path), sorted(set(paths)),
                           scope=args.all and "all tracked files" or
                           (f"changes since {args.from_ref}" if args.from_ref else "explicit paths"),
                           warnings=warnings)
    failing = report["findings"] if args.strict else report["errors"]
    return report, 1 if failing else 0


def verify_checks(repo: Path, args) -> tuple[dict, int]:
    base = resolve(repo, args.base)
    files = paths_in(changes(repo, base))
    files.update(filter(None, git(repo, "ls-files", "--others", "--exclude-standard", "-z").split("\0")))
    matched, warnings = risks(repo, sorted(files | {fork_path(path) for path in files}), base, None, None)
    plan = build_plan(matched)
    report = {"schema_version": 1, "command": "verify", "base": base,
              "divergences": [entry["id"] for entry in matched],
              "commands": plan["commands"], "tests_executed": False,
              "warnings": ["Planning only unless --run is given; the helper does not run tests by default.",
                           "A successful go test that matched no tests is not validation; check no_tests results.",
                           "Registry integrity is not behavior: run the full regression before accepting a port."]
              + warnings}
    if not args.run:
        return report, 0
    report["commands"] = run_plan(plan["commands"], repo)
    report["tests_executed"] = True
    report["result"] = "passed" if all(item["status"] == "passed" for item in report["commands"]) else "failed"
    report["warnings"] = ["Executed commands report what actually ran; read the status of each command."]
    return report, 0 if report["result"] == "passed" else 1


if __name__ == "__main__":
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
        sys.stderr.reconfigure(encoding="utf-8")
    raise SystemExit(main())
