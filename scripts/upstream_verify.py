"""Plan guard-test runs for a port review; executes them only on request."""

import platform
from pathlib import Path
import re
import subprocess
import time

from upstream_ledger import load_yaml

NO_TESTS = re.compile(
    r"no tests to run|build constraints exclude all Go files|no non-test Go files",
    re.IGNORECASE)
GO_PACKAGE_PASSED = re.compile(r"^ok[ \t]+\S+[ \t]+(?:\d+(?:\.\d+)?s|\(cached\))(?:\s|$)", re.MULTILINE)


def no_tests(item: dict, output: str) -> bool:
    if NO_TESTS.search(output):
        return True
    if "no test files" not in output.lower():
        return False
    # A package without tests is normal in a suite. Keep named guards strict
    # and require evidence that at least one Go package ran tests.
    command = item["command"]
    suite = command == ["make", "test"] or command[:2] == ["go", "test"]
    return not (suite and not item.get("tests") and GO_PACKAGE_PASSED.search(output))


def package_of(path: str) -> str:
    directory = path.replace("\\", "/").rsplit("/", 1)[0] if "/" in path else ""
    return "./" + directory if directory else "."


def load_guards(path: Path, required: bool = False) -> dict:
    if not path.exists() and not required:
        return {"path": str(path), "present": False, "version": 1, "guards": []}
    document = load_yaml(path.read_text(encoding="utf-8"), str(path))
    if not isinstance(document, dict) or set(document) != {"version", "guards"}:
        raise ValueError("Guard manifest requires exactly: version, guards")
    if type(document.get("version")) is not int or document["version"] != 1:
        raise ValueError("Guard manifest version must be 1")
    if not isinstance(document.get("guards"), list):
        raise ValueError("Guard manifest guards must be a list")
    seen = set()
    for number, guard in enumerate(document["guards"], 1):
        if not isinstance(guard, dict) or set(guard) != {"id", "commands"}:
            raise ValueError(f"Guard {number} requires exactly: id, commands")
        if not isinstance(guard["id"], str) or not re.fullmatch(r"[a-z0-9-]+", guard["id"]):
            raise ValueError(f"Guard {number} has an invalid id")
        if guard["id"] in seen:
            raise ValueError("Duplicate guard id: " + guard["id"])
        seen.add(guard["id"])
        if not isinstance(guard["commands"], list) or not guard["commands"]:
            raise ValueError(f"Guard {guard['id']} needs at least one command")
        for command in guard["commands"]:
            if not isinstance(command, dict) or not set(command) <= {
                    "command", "cwd", "platforms", "timeout_seconds", "reason"}:
                raise ValueError(f"Guard {guard['id']} has unknown command fields")
            required_fields = {"command", "reason"}
            if not required_fields <= set(command):
                raise ValueError(f"Guard {guard['id']} commands require command and reason")
            if not isinstance(command["command"], list) or not command["command"] or any(
                    not isinstance(part, str) or not part for part in command["command"]):
                raise ValueError(f"Guard {guard['id']} command must be a nonempty string array")
            if not isinstance(command["reason"], str) or not command["reason"].strip():
                raise ValueError(f"Guard {guard['id']} command reason is required")
            if "cwd" in command and (not isinstance(command["cwd"], str) or Path(command["cwd"]).is_absolute() or
                                     ".." in Path(command["cwd"]).parts):
                raise ValueError(f"Guard {guard['id']} cwd must be relative to the repository")
            if "platforms" in command and (not isinstance(command["platforms"], list) or
                                           not command["platforms"] or any(
                    item not in {"windows", "linux", "darwin"} for item in command["platforms"])):
                # An empty list is not "every platform": the key omitted already
                # means that, and run_plan would treat [] as unrestricted.
                raise ValueError(f"Guard {guard['id']} platforms must be a nonempty list of"
                                 " windows, linux or darwin")
            if "timeout_seconds" in command and (type(command["timeout_seconds"]) is not int or
                                                 command["timeout_seconds"] < 1):
                raise ValueError(f"Guard {guard['id']} timeout_seconds must be positive")
    return {"path": str(path), "present": True, **document}


def build_plan(divergences: list[dict], guards: dict | None = None) -> dict:
    overrides = {entry["id"]: entry["commands"] for entry in (guards or {}).get("guards", [])}
    commands = [{"command": ["go", "test", "./internal/forkguard", "-count=1"],
                 "packages": ["./internal/forkguard"], "tests": [],
                 "reason": "Registry integrity, not behavior."}]
    for entry in divergences:
        packages = sorted({package_of(path) for path in entry["matched_files"]})
        if entry["id"] in overrides:
            for specification in overrides[entry["id"]]:
                command = dict(specification)
                command.update({"packages": [], "tests": list(entry["tests"]),
                                "reason": f"Divergence {entry['id']}: {specification['reason']}"})
                commands.append(command)
            continue
        if not entry["tests"]:
            commands.append({"command": ["go", "test", *packages, "-count=1"],
                             "packages": packages, "tests": [],
                             "reason": f"Divergence {entry['id']} names no guard tests; run the package suite."})
            continue
        pattern = "^(" + "|".join(entry["tests"]) + ")$"
        commands.append({"command": ["go", "test", *packages, "-run", pattern, "-count=1"],
                         "packages": packages, "tests": list(entry["tests"]),
                         "reason": f"Guard tests for divergence {entry['id']}."})
    return {"commands": commands}


def run_plan(commands: list[dict], repo, runner=None) -> list[dict]:
    results = []
    current_platform = platform.system().lower()
    for item in commands:
        started = time.monotonic()
        platforms = item.get("platforms")
        if platforms and current_platform not in platforms:
            results.append({**item, "status": "skipped", "applicable": False,
                            "duration_seconds": 0, "output": "Not applicable on " + current_platform})
            continue
        cwd = repo / item.get("cwd", ".")
        if not cwd.resolve().is_relative_to(repo.resolve()):
            results.append({**item, "status": "failed", "duration_seconds": 0, "output": "Command cwd escapes the repository"})
            continue
        if runner is None:
            try:
                done = subprocess.run(item["command"], cwd=str(cwd), capture_output=True, text=True,
                                      encoding="utf-8", errors="replace", timeout=item.get("timeout_seconds"))
                outcome = (done.returncode, done.stdout, done.stderr)
            except subprocess.TimeoutExpired as exc:
                parts = [value.decode("utf-8", errors="replace") if isinstance(value, bytes) else (value or "")
                         for value in (exc.stdout, exc.stderr)]
                output = "".join(parts) or str(exc)
                results.append({**item, "status": "timeout", "applicable": True,
                                "duration_seconds": time.monotonic() - started, "output": output[-2000:]})
                continue
            except OSError as exc:
                results.append({**item, "status": "unavailable", "applicable": True,
                                "duration_seconds": time.monotonic() - started, "output": str(exc)})
                continue
        else:
            outcome = runner(item["command"])
        code, out, err = outcome
        output = (out or "") + (err or "")
        if code == 0 and no_tests(item, output):
            status = "no_tests"
        elif code == 0:
            status = "passed"
        else:
            status = "failed"
        results.append({**item, "status": status, "applicable": True,
                        "duration_seconds": time.monotonic() - started, "output": output[-2000:]})
    return results


def verify_markdown(report: dict) -> str:
    lines = ["# Upstream guard-test plan", "", f"Base: `{report['base']}`", ""]
    lines.extend("- " + warning for warning in report["warnings"])
    lines.extend(["", f"Divergences in scope: "
                  + (", ".join(report["divergences"]) or "none"), ""])
    lines.extend(["## Commands", ""])
    for item in report["commands"]:
        status = f" [{item['status']}]" if "status" in item else ""
        lines.append(f"- `{ ' '.join(item['command']) }`{status}")
        lines.append(f"  {item['reason']}")
        if item.get("tests"):
            lines.append("  Tests: " + ", ".join(item["tests"]))
    if report.get("tests_executed"):
        lines.extend(["", f"Result: **{report['result']}**"])
    else:
        lines.extend(["", "No tests were executed; run the commands above before accepting the port."])
    return "\n".join(lines) + "\n"
