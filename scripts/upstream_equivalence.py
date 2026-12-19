"""Upstream-first equivalence assessment for one reviewed source commit."""

import json

from upstream_imports import PACKAGES


def is_test_path(path: str) -> bool:
    name = path.rsplit("/", 1)[-1]
    return (path.startswith("features/") or "/tests/" in "/" + path or "/testdata/" in "/" + path or
            name.startswith("test_") or name.endswith("_test.go") or ".test." in name or ".spec." in name)


def build_equivalence(repo, commit: str, fork: str, git, changes, fork_path) -> dict:
    parents = git(repo, "rev-list", "--parents", "-n", "1", commit).split()[1:]
    if not parents:
        raise ValueError("Equivalence needs a commit with a parent")
    base = parents[0]
    from upstream_overlap import build_overlap
    overlap = build_overlap(repo, base, commit, fork, changes, fork_path)
    implementation, tests, editorial = [], [], []
    touches_import = False
    for row in overlap["files"]:
        path = row["fork_path"]
        # A rename can move a file out of an imported package into an editorial directory.
        if any(name.rpartition("/")[0] in PACKAGES for name in (path, row.get("old_path", ""))):
            touches_import = True
        elif path.startswith(("docs/", ".github/", "packaging/")):
            editorial.append(row)
            continue
        if is_test_path(path):
            tests.append(row)
        else:
            implementation.append(row)
    compared = implementation + tests
    if not compared:
        raise ValueError("The commit has no implementation or test files to compare")
    # The fork tree cannot prove what files the pinned module contains.
    identical = not touches_import and all(row["status"] in {"identical", "already_absent"} for row in compared)
    recommendation = "identical_upstream" if identical else "adapt_upstream"
    status = "ported" if identical else "adapted"
    rationale = (
        "Every implementation and test file changed by the commit matches after the repository's normal "
        "branding/line-ending normalization, including renames, deletions and executable modes. Keep the upstream behavior "
        "and run the tests before recording ported; no new fork divergence is justified."
        if identical else
        "Take the upstream implementation with the minimum necessary fork modifications and adapt its tests. "
        "A similar fork feature is not sufficient evidence for skipped; preserve only registered, intentional "
        "divergences. Record the reviewed result as adapted."
    )
    warnings = [
        "The recommendation is upstream-first; it never records a decision or retires a divergence automatically.",
        "identical_upstream compares the commit's complete implementation and test file set, not editorial files; "
        "behavioral guards still have to pass.",
        "adapt_upstream is the default whenever any compared file differs, is binary, non-UTF-8 or structurally undecided.",
        "A merge commit is compared against its first parent; review its constituent commits separately.",
    ]
    if touches_import:
        rationale = ("The file statuses describe only the fork. Manually verify the imported packages at the "
                     "revision pinned in go.mod, even for files marked already_absent. Preview any pin change "
                     "with pin-imports and run make test-imports. Review the remaining files separately.")
    return {"schema_version": 1, "command": "equivalence", "base": base, "target": commit,
            "fork_head": fork, "recommendation": recommendation, "suggested_status": status,
            "identical": identical, "rationale": rationale, "counts": overlap["counts"],
            "implementation_files": implementation, "test_files": tests, "editorial_files": editorial,
            "tests_executed": False, "warnings": warnings}


def equivalence_markdown(report: dict) -> str:
    lines = ["# Upstream equivalence assessment", "", f"Base: `{report['base']}`",
             f"Target: `{report['target']}`", f"Fork HEAD: `{report['fork_head']}`",
             f"Recommendation: **{report['recommendation']}**",
             f"Suggested ledger status after verification: **{report['suggested_status']}**", "",
             report["rationale"], ""]
    lines.extend("- " + warning for warning in report["warnings"])
    for title, key in (("Implementation", "implementation_files"), ("Tests", "test_files"),
                       ("Editorial, not compared for identity", "editorial_files")):
        lines.extend(["", f"## {title}", ""])
        for row in report[key]:
            lines.append(f"- {json.dumps(row['fork_path'], ensure_ascii=False)}: {row['status']}")
        if not report[key]:
            lines.append("None.")
    lines.extend(["", "No tests were executed; the ledger was not changed."])
    return "\n".join(lines) + "\n"
