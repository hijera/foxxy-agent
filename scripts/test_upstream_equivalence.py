"""Upstream-first equivalence recommendations."""

import json

from test_upstream import GitRepoCase


class EquivalenceTests(GitRepoCase):
    def test_absence_only_proves_deletion_for_local_packages(self):
        for path, local in (("external/cli/tui/keys.go", False),
                            ("external/cli/markup/xwindow/view.go", True)):
            with self.subTest(path=path):
                self.write(path, "package example\n")
                self.commit("upstream file")
                self.git("rm", path)
                self.commit("upstream deletion")
                report = json.loads(self.run_script(
                    "equivalence", "--commit", "HEAD", "--fork-base", self.base, "--format", "json").stdout)
                self.assertEqual(report["implementation_files"][0]["status"], "already_absent")
                self.assertEqual(report["identical"], local)
                self.assertEqual(report["recommendation"], "identical_upstream" if local else "adapt_upstream")
                self.assertEqual(report["suggested_status"], "ported" if local else "adapted")
                if not local:
                    self.assertIn("pin-imports", report["rationale"])

    def test_import_moved_to_docs_still_requires_pin_review(self):
        self.write("external/cli/tui/keys.go", "package tui\n")
        self.commit("upstream file")
        self.write("docs/example.md", "package tui\n")
        self.git("rm", "external/cli/tui/keys.go")
        self.commit("move imported code into docs")
        report = json.loads(self.run_script(
            "equivalence", "--commit", "HEAD", "--fork-base", self.base, "--format", "json").stdout)
        self.assertFalse(report["identical"])
        self.assertIn("pin-imports", report["rationale"])

    def test_equivalence_requires_the_rename_in_the_fork(self):
        body = "package example\n"
        self.write("old.go", body)
        self.commit("before rename")
        base = self.git("rev-parse", "HEAD").strip()
        self.git("mv", "old.go", "new.go")
        self.commit("upstream rename")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("checkout", "-q", "--detach", base)
        for state in ("source only", "both paths", "destination only"):
            with self.subTest(state=state):
                if state == "both paths":
                    self.write("new.go", body)
                    self.commit("fork has both files")
                elif state == "destination only":
                    self.git("rm", "old.go")
                    self.commit("fork completes rename")
                report = json.loads(self.run_script(
                    "equivalence", "--commit", target, "--format", "json").stdout)
                expected = "identical_upstream" if state == "destination only" else "adapt_upstream"
                self.assertEqual(report["recommendation"], expected)

    def upstream_and_fork(self):
        self.write("cmd/coddy/feature.go", "package coddy\n\nfunc Value() string { return \"Coddy old\" }\n")
        self.write("cmd/coddy/feature_test.go", "package coddy\n\n// TestValue checks Coddy old.\n")
        self.write("docs/features/example.md", "old documentation\n")
        self.commit("source base")
        source_base = self.git("rev-parse", "HEAD").strip()
        self.write("cmd/coddy/feature.go", "package coddy\n\nfunc Value() string { return \"Coddy upstream\" }\n")
        self.write("cmd/coddy/feature_test.go", "package coddy\n\n// TestValue checks Coddy upstream.\n")
        self.write("docs/features/example.md", "upstream documentation\n")
        self.commit("feat: upstream behavior (#9)")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("checkout", "-q", "--detach", source_base)
        self.git("mv", "cmd/coddy", "cmd/foxxycode")
        for name in ("feature.go", "feature_test.go"):
            path = self.root / "cmd/foxxycode" / name
            content = path.read_text().replace("coddy", "foxxycode").replace("Coddy", "FoxxyCode")
            path.write_text(content.replace("old", "upstream"))
        self.commit("fork equivalent")
        return target, self.git("rev-parse", "HEAD").strip()

    def test_equivalence_requires_the_whole_code_and_test_set_to_match(self):
        target, fork = self.upstream_and_fork()
        report = json.loads(self.run_script(
            "equivalence", "--commit", target, "--fork-base", fork, "--format", "json").stdout)
        self.assertTrue(report["identical"])
        self.assertEqual(report["recommendation"], "identical_upstream")
        self.assertEqual(report["suggested_status"], "ported")
        self.assertEqual(len(report["implementation_files"]), 1)
        self.assertEqual(len(report["test_files"]), 1)
        self.assertEqual(report["editorial_files"][0]["status"], "differs")
        self.assertFalse(report["tests_executed"])

    def test_equivalence_defaults_to_adapting_upstream_and_its_tests(self):
        target, fork = self.upstream_and_fork()
        path = self.root / "cmd/foxxycode/feature.go"
        path.write_text(path.read_text() + "\nfunc ForkOnly() {}\n")
        self.commit("fork extension")
        report = json.loads(self.run_script(
            "equivalence", "--commit", target, "--fork-base", "HEAD", "--format", "json").stdout)
        self.assertFalse(report["identical"])
        self.assertEqual(report["recommendation"], "adapt_upstream")
        self.assertEqual(report["suggested_status"], "adapted")
        self.assertIn("adapt its tests", report["rationale"])
        self.assertEqual(report["test_files"][0]["status"], "identical")
