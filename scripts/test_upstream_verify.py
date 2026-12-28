"""Verify plans guard tests and only executes them when asked."""

import json

from test_upstream import GitRepoCase
from upstream_verify import build_plan, package_of, run_plan


class PlanTests(GitRepoCase):
    def test_plan_covers_registry_integrity_and_named_guard_tests(self):
        plan = build_plan([{"id": "keep-budget", "matched_files": ["internal/agent/old name.go"],
                            "tests": ["TestBudget", "TestKeep"]}])
        self.assertEqual(plan["commands"][0]["command"], ["go", "test", "./internal/forkguard", "-count=1"])
        self.assertEqual(plan["commands"][1]["command"],
                         ["go", "test", "./internal/agent", "-run", "^(TestBudget|TestKeep)$", "-count=1"])
        self.assertEqual(plan["commands"][1]["reason"], "Guard tests for divergence keep-budget.")

    def test_plan_runs_the_package_suite_when_no_guard_test_is_named(self):
        plan = build_plan([{"id": "unnamed", "matched_files": ["internal/session/turn.go"], "tests": []}])
        self.assertEqual(plan["commands"][1]["command"], ["go", "test", "./internal/session", "-count=1"])

    def test_package_of_maps_paths_to_go_packages(self):
        self.assertEqual(package_of("internal/agent/old name.go"), "./internal/agent")
        self.assertEqual(package_of("top.go"), ".")

    def test_run_plan_classifies_pass_failure_missing_and_no_tests(self):
        plan = build_plan([{"id": "keep-budget", "matched_files": ["internal/agent/x.go"], "tests": ["TestBudget"]}])
        outcomes = {
            "passed": (0, "ok\n", ""),
            "no_tests": (0, "testing\n\tno tests to run\n", ""),
            "failed": (1, "", "FAIL: TestBudget"),
        }
        for expected, outcome in outcomes.items():
            with self.subTest(status=expected):
                results = run_plan(plan["commands"], self.root, runner=lambda cmd, o=outcome: o)
                self.assertTrue(all(item["status"] == expected for item in results))

    def test_run_plan_handles_packages_without_tests_in_a_suite(self):
        empty = "?   \texample.org/docs\t[no test files]\n"
        passed = "ok  \texample.org/agent\t0.027s\n"
        cached = "ok  \texample.org/agent\t(cached)\n"
        for command in (["make", "test"], ["go", "test", "./docs", "./agent"]):
            for code, output, expected in (
                (0, empty + passed, "passed"),
                (0, cached + empty, "passed"),
                (0, empty, "no_tests"),
                (0, empty + passed.rstrip() + " [no tests to run]\n", "no_tests"),
                (1, empty + passed, "failed"),
            ):
                with self.subTest(command=command, output=output, code=code):
                    result = run_plan([{"command": command}], self.root, runner=lambda _: (code, output, ""))
                    self.assertEqual(result[0]["status"], expected)

        guard = {"command": ["go", "test", "./docs", "./agent", "-run", "TestGuard"], "tests": ["TestGuard"]}
        result = run_plan([guard], self.root, runner=lambda _: (0, passed + empty, ""))
        self.assertEqual(result[0]["status"], "no_tests")

    def test_run_plan_reports_an_unavailable_tool(self):
        results = run_plan([{"command": ["definitely-not-a-tool", "test"], "packages": [], "tests": [],
                             "reason": "Probe."}], self.root)
        self.assertEqual(results[0]["status"], "unavailable")

    def test_cli_plans_without_running_and_reports_execution_results(self):
        report = json.loads(self.run_script("verify", "--base", self.base, "--format", "json").stdout)
        self.assertFalse(report["tests_executed"])
        self.assertEqual(report["commands"][0]["packages"], ["./internal/forkguard"])
        self.assertIn("does not run tests by default", report["warnings"][0])
        # The fixture repository holds no Go module, so a real run cannot pass.
        result = self.run_script("verify", "--base", self.base, "--run", "--format", "json", expected=1)
        executed = json.loads(result.stdout)
        self.assertTrue(executed["tests_executed"])
        self.assertEqual(executed["result"], "failed")
        self.assertTrue(executed["commands"])
        self.assertTrue(all(item["status"] in {"failed", "unavailable"} for item in executed["commands"]))

    def test_explicit_guard_command_replaces_only_its_inferred_command(self):
        divergences = [
            {"id": "keep-budget", "matched_files": ["internal/agent/old name.go"], "tests": ["TestBudget"]},
            {"id": "other", "matched_files": ["internal/session/turn.go"], "tests": ["TestTurn"]},
        ]
        guards = {"guards": [{"id": "keep-budget", "commands": [{
            "command": ["npm", "test"], "cwd": "external/ui", "platforms": ["windows", "linux"],
            "timeout_seconds": 30, "reason": "Run the real UI guard."}]}]}
        plan = build_plan(divergences, guards)["commands"]
        self.assertEqual(plan[1]["command"], ["npm", "test"])
        self.assertEqual(plan[1]["cwd"], "external/ui")
        self.assertEqual(plan[1]["tests"], ["TestBudget"])
        self.assertEqual(plan[2]["command"][0:2], ["go", "test"])

    def test_run_plan_marks_another_platform_as_not_applicable(self):
        import platform
        other = "linux" if platform.system().lower() != "linux" else "windows"
        results = run_plan([{"command": ["ignored"], "platforms": [other], "packages": [], "tests": [],
                             "reason": "Platform-specific guard."}], self.root,
                           runner=lambda command: self.fail("must not execute"))
        self.assertEqual(results[0]["status"], "skipped")
        self.assertFalse(results[0]["applicable"])

    def test_run_plan_classifies_timeout(self):
        from unittest.mock import patch
        import subprocess
        with patch("upstream_verify.subprocess.run", side_effect=subprocess.TimeoutExpired("cmd", 1)):
            results = run_plan([{"command": ["slow"], "timeout_seconds": 1, "packages": [], "tests": [],
                                 "reason": "Timeout probe."}], self.root)
        self.assertEqual(results[0]["status"], "timeout")

    def test_guard_manifest_rejects_duplicate_ids_and_shell_strings(self):
        from upstream_verify import load_guards
        self.write("guards.yaml", """version: 1
guards:
  - id: keep-budget
    commands:
      - command: 'go test ./...'
        reason: A shell string is not an argv array.
""")
        with self.assertRaisesRegex(ValueError, "string array"):
            load_guards(self.root / "guards.yaml", required=True)
        self.write("guards.yaml", """version: 1
guards:
  - id: keep-budget
    commands: [{command: [go, test], reason: first}]
  - id: keep-budget
    commands: [{command: [go, test], reason: duplicate}]
""")
        with self.assertRaisesRegex(ValueError, "Duplicate guard id"):
            load_guards(self.root / "guards.yaml", required=True)

    def test_guard_manifest_rejects_an_empty_platforms_list(self):
        from upstream_verify import load_guards
        self.write("guards.yaml", """version: 1
guards:
  - id: keep-budget
    commands:
      - command: [go, test]
        platforms: []
        reason: An empty list must not mean every platform.
""")
        with self.assertRaisesRegex(ValueError, "platforms"):
            load_guards(self.root / "guards.yaml", required=True)

    def test_run_plan_classifies_an_unbuildable_package_as_no_tests(self):
        results = run_plan([{"command": ["go", "test", "./cmd/tools"], "packages": [], "tests": [],
                             "reason": "Directory with only build-ignored Go files."}], self.root,
                           runner=lambda command: (0, "build constraints exclude all Go files", ""))
        self.assertEqual(results[0]["status"], "no_tests")

    def test_run_plan_classifies_a_test_only_directory_as_no_tests(self):
        results = run_plan([{"command": ["go", "test", "./spec"], "packages": [], "tests": [],
                             "reason": "Directory with only _test.go files."}], self.root,
                           runner=lambda command: (0, "no non-test Go files in ./spec", ""))
        self.assertEqual(results[0]["status"], "no_tests")
