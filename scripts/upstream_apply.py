"""Write clean preview dispositions into the checkout, never staging or committing."""

import json
import os

from upstream_policy import glob_match, strictest_disposition
from upstream_preview import build_preview, classify_path_conflicts, tree
from upstream_branding import fork_path


# Textual merges with no conflict and no structural surprise; anything else stays manual.
APPLYABLE = {"clean", "add_clean", "delete_clean", "add_add_equal"}


def row_paths(row: dict) -> set[str]:
    """Every path a row touches; a rename keeps its source in both spaces.

    `old_path` is the upstream source, while `fork_path(old_path)` is the same
    file under the fork's rebranded tree. When the fork moved the file as well,
    `ours_path` collapses to the destination, so the rebranded source would
    otherwise drop out and a policy or divergence gate on that directory would
    miss the rename.
    """
    paths = {row["path"], row["fork_path"], row["ours_path"]}
    if "old_path" in row:
        paths.add(row["old_path"])
        paths.add(fork_path(row["old_path"]))
    return paths


def annotate_preview(report: dict, policy: dict, divergences: list[dict]) -> None:
    for row in report["files"]:
        paths = row_paths(row)
        row["divergences"] = [entry["id"] for entry in divergences if paths.intersection(entry["matched_files"])]
        # A rename leaves a gated directory; the gate follows every path the row
        # touches, not only the destination.
        row["policy"] = strictest_disposition(policy, paths)


def selected_path(row: dict, include: list[str], exclude: list[str]) -> bool:
    paths = row_paths(row)
    if include and not any(glob_match(pattern, path) for pattern in include for path in paths):
        return False
    return not any(glob_match(pattern, path) for pattern in exclude for path in paths)


def apply_preview(repo, base: str, target: str, fork: str, git, changes, fork_path,
                  dry_run: bool = False, policy: dict | None = None, divergences: list[dict] | None = None,
                  include: list[str] | None = None, exclude: list[str] | None = None,
                  review_warnings: list[str] | None = None) -> dict:
    if fork != git(repo, "rev-parse", "HEAD").strip():
        raise ValueError("apply requires --fork-base to match the checkout's current HEAD")
    report, artifacts = build_preview(repo, base, target, fork, git, changes, fork_path)
    annotate_preview(report, policy or {"rules": []}, divergences or [])
    include = include or []
    exclude = exclude or []
    warnings = [
        "Writes the working tree only: nothing is staged, committed or pushed.",
        "Clean dispositions are mechanical candidates; review semantic values,"
        " compatibility aliases and provenance after applying.",
        "Conflicted and structural rows are skipped for manual review, never"
        " written with conflict markers.",
        "Skipped paths with uncommitted local edits are left untouched.",
        "Path policy and every matched fork divergence gate application even when the textual merge is clean.",
        "Include/exclude filters select paths only; they never override a manual, generated or divergence skip.",
    ] + (review_warnings or [])
    if dry_run:
        warnings.insert(0, "Dry run: the checkout was not modified.")
    applied, skipped, ready = [], [], []
    for row in report["files"]:
        destination = row["fork_path"]
        sources = [destination]
        if "old_path" in row:
            sources.append(fork_path(row["old_path"]))
        if not selected_path(row, include, exclude):
            skipped.append({"path": destination, "reason": "not_selected"})
            continue
        if row["status"] not in APPLYABLE:
            skipped.append({"path": destination, "reason": row["status"]})
            continue
        if row["divergences"]:
            skipped.append({"path": destination, "reason": "divergence", "divergences": row["divergences"]})
            continue
        if row["policy"]["action"] != "clean":
            skipped.append({"path": destination, "reason": "policy_" + row["policy"]["action"],
                            "policy": row["policy"]})
            continue
        if any((repo / path).resolve() != repo / path or (repo / path).is_symlink()
               for path in sources):
            skipped.append({"path": destination, "reason": "unsafe_path"})
            continue
        dirty = [path for path in sources if git(repo, "status", "--porcelain", "--ignored",
                                                "--untracked-files=all", "--", ":(literal)" + path).strip()]
        if dirty:
            skipped.append({"path": destination, "reason": "local_edits", "paths": dirty})
            continue
        ready.append(row)
    # A skipped deletion/rename must not make its source look vacant to a write.
    classify_path_conflicts(ready, tree(repo, fork), artifacts)
    ready_rows = []
    for row in ready:
        if row["status"] not in APPLYABLE:
            skipped.append({"path": row["fork_path"], "reason": row["status"]})
        else:
            ready_rows.append(row)
    if not dry_run:
        # All inputs are in memory and local edits have been checked. Remove the
        # old shapes before creating destinations, including rename sources.
        removals = {row["ours_path"] for row in ready_rows if row["status"] == "delete_clean" or
                    (row["objects"]["ours"] and row["ours_path"] != row["fork_path"])}
        for path in sorted(removals, key=lambda name: (-name.count("/"), name)):
            remove(repo / path)
    for row in ready_rows:
        destination = row["fork_path"]
        if row["status"] == "delete_clean":
            action, mode = "delete", None
        else:
            action, mode = "write", row.get("merged_mode")
        if not dry_run and action == "write":
            target_file = repo / destination
            target_file.parent.mkdir(parents=True, exist_ok=True)
            target_file.write_bytes(artifacts[row["artifacts"]["merged"]])
            if mode:
                os.chmod(target_file, 0o755 if mode == "100755" else 0o644)
        applied.append({"path": destination, "action": action, "mode": mode,
                        "status": row["status"]})
    counts = {}
    for item in applied:
        counts[item["action"]] = counts.get(item["action"], 0) + 1
    for item in skipped:
        key = "skipped_" + item["reason"]
        counts[key] = counts.get(key, 0) + 1
    return {"schema_version": 1, "command": "apply", "dry_run": dry_run,
            "base": base, "target": target, "fork_head": fork,
            "include": include, "exclude": exclude, "policy": (policy or {}).get("path"),
            "divergences": sorted({ident for row in report["files"] for ident in row["divergences"]}),
            "applied": applied, "skipped": skipped,
            "counts": dict(sorted(counts.items())), "tests_executed": False,
            "warnings": warnings}


def remove(path) -> None:
    path.unlink()
    parent = path.parent
    while parent != parent.parent and not any(parent.iterdir()):
        parent.rmdir()
        parent = parent.parent


def apply_markdown(report: dict) -> str:
    lines = ["# Upstream apply report", "", f"Base: `{report['base']}`",
             f"Target: `{report['target']}`", f"Fork HEAD: `{report['fork_head']}`",
             f"Dry run: `{report['dry_run']}`", ""]
    lines.extend("- " + warning for warning in report["warnings"])
    lines.extend(["", "## Counts", "", "| Disposition | Files |", "| --- | ---: |"])
    lines.extend(f"| {name} | {count} |" for name, count in report["counts"].items())
    lines.extend(["", "## Applied", ""])
    for item in report["applied"]:
        lines.append(f"- {item['action']}: {json.dumps(item['path'], ensure_ascii=False)}"
                     + (f" (mode {item['mode']})" if item["mode"] else ""))
    if not report["applied"]:
        lines.append("None.")
    lines.extend(["", "## Skipped", ""])
    for item in report["skipped"]:
        detail = ""
        if item.get("divergences"):
            detail = " (" + ", ".join(item["divergences"]) + ")"
        elif item.get("policy"):
            detail = " (" + item["policy"]["reason"] + ")"
        lines.append(f"- {json.dumps(item['path'], ensure_ascii=False)}: {item['reason']}{detail}")
    if not report["skipped"]:
        lines.append("None.")
    if report.get("outside_scope"):
        lines.extend(["", "## Outside source synchronization", ""])
        lines.extend("- " + json.dumps(path, ensure_ascii=False) for path in report["outside_scope"])
    return "\n".join(lines) + "\n"
