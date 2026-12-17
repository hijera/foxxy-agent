"""Whole-wave verification planning and baseline comparison."""

import json
import subprocess
import sys
from types import SimpleNamespace
from unittest.mock import patch

from test_upstream import GitRepoCase, SCRIPT
from upstream import git
from upstream_campaign import verification_evidence
from upstream_wave_verify import affected_commands, build_wave_verification, compare_baseline, existing_go_packages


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
        self.assertLess(commands.index(["make", "ui-build"]), commands.index(go))
        self.assertNotIn(["make", "ui-test"], commands)
        self.assertIn("^(TestBudget)$", next(command for command in commands if "^(TestBudget)$" in command))
        self.assertFalse(any(command[:2] == ["make", "test"] for command in commands))

    def test_affected_ui_build_is_shared_and_only_scheduled_when_needed(self):
        for paths, builds, suites in (
            (["external/ui/src/main.tsx"], 1, 1),
            (["external/ui/src/main.tsx", "internal/agent/old name.go"], 1, 1),
            (["scripts/upstream.py"], 0, 0),
        ):
            with self.subTest(paths=paths):
                commands = [item["command"] for item in affected_commands(self.root, paths, "affected")]
                self.assertEqual(commands.count(["make", "ui-build"]), builds)
                self.assertEqual(commands.count(["make", "ui-test"]), suites)

    def test_affected_runs_import_tests_once_for_direct_packages_only(self):
        from upstream_imports import PACKAGES

        def commands(files, level="affected"):
            return [item["command"] for item in affected_commands(self.root, files, level)]

        imported = [f"{package}/editor_test.go" for package in PACKAGES]
        for path in imported:
            self.assertEqual(commands([path]), [["make", "test-imports"]])
        child = "external/cli/markup/xwindow/view.go"
        self.write(child, "package xwindow\n")
        local = commands([child])
        self.assertEqual(local[0], ["make", "ui-build"])
        self.assertIn("./external/cli/markup/xwindow", local[1])
        self.assertNotIn(["make", "test-imports"], local)
        self.assertCountEqual(commands(imported + [child]), local + [["make", "test-imports"]])
        for level in ("full", "guards"):
            self.assertNotIn(["make", "test-imports"], commands(imported, level))

    def test_full_plan_contains_standard_close_gates(self):
        wave = self.prepared_wave()
        report = json.loads(self.at(wave, "verify-wave", "--level", "full", "--format", "json").stdout)
        commands = [item["command"] for item in report["commands"]]
        for expected in (["make", "test"], ["make", "lint"], ["make", "docs-check"]):
            self.assertIn(expected, commands)

    def test_wave_report_output_is_relative_to_the_worktree_and_exclusive(self):
        wave = self.prepared_wave()
        args = ("verify-wave", "--level", "guards", "--format", "json", "--output", "plan.json")
        # The CLI starts in the parent checkout, while --repo selects the worktree.
        result = subprocess.run([sys.executable, str(SCRIPT.resolve()), "--repo", str(wave), *args],
                                cwd=self.root, capture_output=True, text=True, encoding="utf-8")
        self.assertEqual(result.returncode, 0, result.stderr)
        destination = wave / "plan.json"
        original = destination.read_bytes()
        self.assertFalse((self.root / "plan.json").exists())
        self.assertEqual(json.loads(original)["result"], "planned")
        refused = self.at(wave, *args, expected=2)
        self.assertIn("Report already exists", refused.stderr)
        self.assertEqual(destination.read_bytes(), original)

    def test_full_run_requires_clean_tracked_tree_before_and_after_commands(self):
        wave = self.prepared_wave().resolve()
        tracked = wave / "internal" / "agent" / "old name.go"
        args = SimpleNamespace(level="full", run=True, baseline_report=None, guards=None)
        tracked.write_text("uncommitted fix\n", encoding="utf-8")
        with patch("upstream_wave_verify.run_plan") as run:
            with self.assertRaisesRegex(ValueError, "requires a clean tracked tree"):
                build_wave_verification(wave, args, git)
            run.assert_not_called()
        git(wave, "restore", str(tracked))

        def mutate_tree(commands, repo):
            tracked.write_text("changed by commands\n", encoding="utf-8")
            return [{**command, "status": "passed"} for command in commands]

        with patch("upstream_wave_verify.run_plan", side_effect=mutate_tree):
            with self.assertRaisesRegex(ValueError, "Tracked files changed"):
                build_wave_verification(wave, args, git)

    def test_full_run_rejects_a_changed_head(self):
        wave = self.prepared_wave().resolve()
        args = SimpleNamespace(level="full", run=True, baseline_report=None, guards=None)

        def change_head(commands, repo):
            git(repo, "commit", "--allow-empty", "-qm", "move HEAD during verification")
            return [{**command, "status": "passed"} for command in commands]

        with patch("upstream_wave_verify.run_plan", side_effect=change_head):
            with self.assertRaisesRegex(ValueError, "HEAD changed"):
                build_wave_verification(wave, args, git)

    def test_full_run_records_clean_tree_evidence_and_requires_it_for_closure(self):
        wave = self.prepared_wave().resolve()
        (wave / "reviewed.json").write_text("[]", encoding="utf-8")
        args = SimpleNamespace(level="full", run=True, baseline_report=None, guards=None)

        def pass_commands(commands, repo):
            return [{**command, "status": "passed"} for command in commands]

        with patch("upstream_wave_verify.run_plan", side_effect=pass_commands):
            report, code = build_wave_verification(wave, args, git)
        self.assertEqual(code, 0)
        self.assertIs(report["tracked_tree_verified"], True)
        manifest = {"upstream_base": report["base"], "upstream_target": report["target"]}
        evidence = wave / "verification.json"
        evidence.write_text(json.dumps(report), encoding="utf-8")
        verification_evidence(wave, evidence, manifest, report["fork_head"])
        del report["tracked_tree_verified"]
        evidence.write_text(json.dumps(report), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "rerun full verify-wave"):
            verification_evidence(wave, evidence, manifest, report["fork_head"])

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
