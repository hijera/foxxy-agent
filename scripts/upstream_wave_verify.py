"""Guard, affected and full verification plans for a prepared upstream wave."""

from pathlib import Path

from upstream_campaign import load_manifest, read_json
from upstream_imports import PACKAGES
from upstream_verify import build_plan, load_guards, run_plan

FULL_TAGS = "http,ui,scheduler,memory,cli,browser,gateway,swarm"
LEVELS = {"guards", "affected", "full"}


def specification(command: list[str], reason: str, timeout: int = 1800) -> dict:
    return {"command": command, "packages": [], "tests": [], "reason": reason, "timeout_seconds": timeout}


def existing_go_packages(repo: Path, files: list[str]) -> list[str]:
    packages = set()
    for path in files:
        if not path.endswith(".go"):
            continue
        parent = path.rsplit("/", 1)[0] if "/" in path else "."
        directory = repo / parent
        if not directory.is_dir() or (parent != "." and directory.is_symlink()):
            continue
        try:
            if not directory.resolve().is_relative_to(repo.resolve()):
                continue
        except OSError:
            continue
        if any(child.suffix == ".go" for child in directory.iterdir() if child.is_file()):
            packages.add("./" + parent if parent != "." else ".")
    return sorted(packages)


def affected_commands(repo: Path, files: list[str], level: str) -> list[dict]:
    if level == "guards":
        return []
    commands = []
    paths = set(files)
    ui = any(path.startswith("external/ui/") for path in paths)
    helpers = any(path.startswith("scripts/upstream") or path.startswith("scripts/test_upstream") for path in paths)
    docs = any(path.startswith("docs/") for path in paths)
    schema = "internal/config/config.schema.json" in paths or "docs/config.schema.json" in paths
    # Profile checks are keyed by path, not by build constraints: a shared .go
    # file that only adds a `//go:build windows` block under an existing name is
    # caught by the full CI matrix, not by this inner-loop shortcut.
    windows = any("_windows" in path or path.startswith("internal/platform/") for path in paths)
    intellij = any(path.startswith("editors/intellij/") for path in paths)
    vscode = any(path.startswith("editors/vscode/") for path in paths)
    if level == "affected":
        # Direct imports have no local directory for existing_go_packages to discover.
        if any(path.rpartition("/")[0] in PACKAGES for path in paths):
            commands.append(specification(["make", "test-imports"], "Test the pinned upstream packages."))
        packages = existing_go_packages(repo, sorted(paths))
        # FULL_TAGS includes ui even for Go-only waves. A fresh worktree has
        # none of the generated files required by external/ui's go:embed.
        if ui or packages:
            commands.append(specification(["make", "ui-build"], "Rebuild embedded assets before tagged Go tests."))
        if packages:
            commands.append(specification(
                ["go", "test", "-tags=" + FULL_TAGS, *packages, "-count=1"],
                "Go packages touched by the upstream wave, compiled with the shipped tag set."))
        if ui:
            commands.append(specification(["make", "ui-test"], "SPA type checking and Vitest suite.", 3600))
        if docs:
            commands.append(specification(["make", "docs-check"], "Documentation changed in the wave.", 3600))
    else:
        commands.extend([
            specification(["make", "test"], "Required full shipped-tag regression.", 7200),
            specification(["make", "lint"], "Required full lint and type-check gate.", 7200),
            specification(["make", "docs-check"], "Required generated documentation and link gate.", 3600),
        ])
    if helpers:
        commands.append(specification(
            ["python", "-m", "unittest", "discover", "-s", "scripts", "-p", "test_upstream*.py", "-v"],
            "Offline upstream-helper integration tests.", 1800))
    if schema:
        commands.append(specification(["make", "site-schema-check"], "Published and embedded config schemas must match."))
    if windows:
        commands.extend([
            specification(["make", "check-windows"], "Windows cross-build and vet boundary.", 7200),
            specification(["make", "lint-windows"], "Windows lint boundary.", 7200),
        ])
    if intellij:
        commands.append(specification(["make", "intellij-test"], "IntelliJ plugin tests.", 3600))
    if vscode:
        commands.extend([
            specification(["npm", "--prefix", "editors/vscode", "install", "--no-fund", "--no-audit"],
                          "Install the VS Code extension's pinned dependencies.", 1800),
            specification(["npm", "--prefix", "editors/vscode", "run", "typecheck"], "VS Code extension type checking."),
            specification(["npm", "--prefix", "editors/vscode", "test"], "VS Code extension Vitest suite."),
        ])
    return commands


def deduplicate(commands: list[dict]) -> list[dict]:
    result, seen = [], set()
    for item in commands:
        key = (tuple(item["command"]), item.get("cwd", "."))
        if key not in seen:
            seen.add(key)
            result.append(item)
    return result


def command_key(item: dict) -> tuple:
    return tuple(item.get("command", [])), item.get("cwd", ".")


def compare_baseline(commands: list[dict], baseline: dict, base: str, target: str) -> dict:
    if (baseline.get("command") != "verify-wave" or baseline.get("base") != base or
            baseline.get("target") != target or not baseline.get("tests_executed")):
        raise ValueError("Baseline report must be an executed verification of the same upstream wave")
    previous = {command_key(item): item.get("status") for item in baseline.get("commands", [])}
    new_failures, preexisting, fixed = [], [], []
    for item in commands:
        key = command_key(item)
        status = item.get("status")
        old = previous.get(key)
        if old:
            item["baseline_status"] = old
        failed = status in {"failed", "no_tests", "unavailable", "timeout"}
        if failed and old in {"failed", "no_tests", "unavailable", "timeout"}:
            item["regression"] = False
            preexisting.append(item)
        elif failed:
            item["regression"] = True
            new_failures.append(item)
        if status == "passed" and old in {"failed", "no_tests", "unavailable", "timeout"}:
            fixed.append(item)
    return {"new_failures": len(new_failures), "preexisting_failures": len(preexisting),
            "fixed": len(fixed), "commands": len({command_key(item) for item in commands})}


def build_wave_verification(repo: Path, args, git) -> tuple[dict, int]:
    if args.level not in LEVELS:
        raise ValueError("Unknown verification level: " + args.level)
    manifest, worktree, manifest_path = load_manifest(repo, args, git)
    if worktree != repo:
        raise ValueError("verify-wave must run with --repo set to the prepared worktree")
    scan = read_json(manifest_path.parent / "scan.json")
    guards_path = args.guards or Path("upstream-guards.yaml")
    if not guards_path.is_absolute():
        guards_path = repo / guards_path
    guards = load_guards(guards_path, required=args.guards is not None)
    guard_warnings = []
    if args.guards is None and not guards.get("present"):
        guard_warnings.append("No upstream-guards.yaml in the worktree; using registry-derived defaults."
                              " Commit a guard manifest to pin real runners, cwd, platforms and timeouts for this wave.")
    guard_commands = build_plan(scan.get("divergences", []), guards)["commands"]
    files = sorted(set(scan.get("files", [])) | set(scan.get("fork_files", [])))
    commands = deduplicate(guard_commands + affected_commands(repo, files, args.level))
    head = git(repo, "rev-parse", "HEAD").strip()
    report = {"schema_version": 1, "command": "verify-wave", "level": args.level,
              "base": manifest["upstream_base"], "target": manifest["upstream_target"],
              "fork_base": manifest["fork_base"], "fork_head": head,
              "manifest": str(manifest_path), "guards": str(guards_path),
              "divergences": [entry["id"] for entry in scan.get("divergences", [])],
              "commands": commands, "tests_executed": False, "result": "planned",
              "warnings": guard_warnings + ["Planning only unless --run is given; a plan never closes a wave.",
                                            "full includes the standard test/lint/docs gates; affected is an inner-loop check.",
                                            "Commands execute directly without a shell; unavailable, timeout and no-tests are not passes."]}
    if not args.run:
        if args.baseline_report:
            raise ValueError("--baseline-report requires --run")
        return report, 0
    if args.level == "full" and git(repo, "status", "--porcelain", "--untracked-files=no").strip():
        raise ValueError("Full verification requires a clean tracked tree; commit the port first")
    report["commands"] = run_plan(commands, repo)
    report["tests_executed"] = True
    if args.level == "full":
        if git(repo, "rev-parse", "HEAD").strip() != head:
            raise ValueError("HEAD changed during full verification; rerun on the closing commit")
        if git(repo, "status", "--porcelain", "--untracked-files=no").strip():
            raise ValueError("Tracked files changed during full verification; rerun with a clean tracked tree")
        report["tracked_tree_verified"] = True
    passed = all(item["status"] == "passed" or
                 (item["status"] == "skipped" and item.get("applicable") is False)
                 for item in report["commands"])
    report["result"] = "passed" if passed else "failed"
    if args.baseline_report:
        source = args.baseline_report if args.baseline_report.is_absolute() else repo / args.baseline_report
        report["baseline"] = compare_baseline(report["commands"], read_json(source),
                                              manifest["upstream_base"], manifest["upstream_target"])
    return report, 0 if passed else 1


def wave_verification_markdown(report: dict) -> str:
    lines = ["# Upstream wave verification", "", f"Base: `{report['base']}`",
             f"Target: `{report['target']}`", f"Fork HEAD: `{report['fork_head']}`",
             f"Level: `{report['level']}`", f"Result: **{report['result']}**", ""]
    lines.extend("- " + warning for warning in report["warnings"])
    lines.extend(["", "## Commands", ""])
    for item in report["commands"]:
        status = item.get("status", "planned")
        lines.append(f"- `{ ' '.join(item['command']) }` [{status}]")
        lines.append("  " + item["reason"])
        if "baseline_status" in item:
            lines.append(f"  Baseline: {item['baseline_status']}; regression: {str(item.get('regression', False)).lower()}")
    if report.get("baseline"):
        baseline = report["baseline"]
        lines.extend(["", f"Baseline comparison: {baseline['new_failures']} new failures; "
                      f"{baseline['preexisting_failures']} pre-existing; {baseline['fixed']} fixed."])
    if not report["tests_executed"]:
        lines.extend(["", "No tests were executed."])
    return "\n".join(lines) + "\n"
