"""Whole-wave verification planning and baseline comparison."""

import json
import subprocess
import sys

from test_upstream import GitRepoCase, SCRIPT
from upstream_wave_verify import compare_baseline, existing_go_packages


class WaveVerificationTests(GitRepoCase):
    def at(self, root, *args, expected=0):
        result = subprocess.run([sys.executable, str(SCRIPT), "--repo", str(root), *args],
                                capture_output=True, text=True, encoding="utf-8")
        self.assertEqual(result.returncode, expected, result.stderr)
        return result

    def prepared_wave(self):
        self.write("internal/agent/old name.go", "// upstream change\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        fork_base = self.git("rev-parse", "HEAD").strip()
        self.run_script("prepare", "--wave", "verify", "--from", self.base, "--to", target,
                        "--fork-base", fork_base, "--worktree", "wave")
        return self.root / "wave"

    def test_affected_plan_uses_manifest_guards_and_shipped_tags(self):
        wave = self.prepared_wave()
        report = json.loads(self.at(wave, "verify-wave", "--level", "affected", "--format", "json").stdout)
        self.assertFalse(report["tests_executed"])
        self.assertEqual(report["result"], "planned")
        self.assertIn("keep-budget", report["divergences"])
        commands = [item["command"] for item in report["commands"]]
        go = next(command for command in commands if "./internal/agent" in command and
                  "-tags=http,ui,scheduler,memory,cli,browser,gateway,swarm" in command)
        self.assertIn("^(TestBudget)$", next(command for command in commands if "^(TestBudget)$" in command))
        self.assertFalse(any(command[:2] == ["make", "test"] for command in commands))

    def test_full_plan_contains_standard_close_gates(self):
        wave = self.prepared_wave()
        report = json.loads(self.at(wave, "verify-wave", "--level", "full", "--format", "json").stdout)
        commands = [item["command"] for item in report["commands"]]
        for expected in (["make", "test"], ["make", "lint"], ["make", "docs-check"]):
            self.assertIn(expected, commands)

    def test_baseline_marks_new_and_preexisting_failures_without_passing(self):
        baseline = {"command": "verify-wave", "base": "a", "target": "b", "tests_executed": True, "commands": [
            {"command": ["go", "test", "./old"], "status": "failed"},
            {"command": ["go", "test", "./fixed"], "status": "failed"},
        ]}
        current = [
            {"command": ["go", "test", "./old"], "status": "failed"},
            {"command": ["go", "test", "./fixed"], "status": "passed"},
            {"command": ["go", "test", "./new"], "status": "failed"},
        ]
        summary = compare_baseline(current, baseline, "a", "b")
        self.assertEqual(summary, {"new_failures": 1, "preexisting_failures": 1, "fixed": 1, "commands": 3})
        self.assertFalse(current[0]["regression"])
        self.assertTrue(current[2]["regression"])

    def test_baseline_counts_compared_commands_not_baseline_entries(self):
        baseline = {"command": "verify-wave", "base": "a", "target": "b", "tests_executed": True, "commands": [
            {"command": ["go", "test", "./old"], "status": "passed"},
            {"command": ["go", "test", "./dropped"], "status": "passed"},
        ]}
        current = [{"command": ["go", "test", "./old"], "status": "passed"}]
        summary = compare_baseline(current, baseline, "a", "b")
        self.assertEqual(summary["commands"], 1)

    def test_existing_go_packages_include_the_repository_root(self):
        self.write("root.go", "package root\n")
        self.write("internal/agent/new.go", "package agent\n")
        self.assertEqual(existing_go_packages(self.root, ["root.go", "internal/agent/new.go", "docs/page.md"]),
                         [".", "./internal/agent"])

    def test_affected_plan_warns_when_the_guard_manifest_is_absent(self):
        wave = self.prepared_wave()
        report = json.loads(self.at(wave, "verify-wave", "--level", "affected", "--format", "json").stdout)
        self.assertTrue(any("upstream-guards.yaml" in item for item in report["warnings"]),
                        report["warnings"])
