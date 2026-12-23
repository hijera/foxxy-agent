"""Pull-request CI keeps an inner loop and a full ready-for-review gate."""

from pathlib import Path
import unittest
from unittest.mock import patch

import yaml

from test_upstream import GitRepoCase


ROOT = Path(__file__).resolve().parents[1]


class WorkflowTests(unittest.TestCase):
    def workflow(self, name):
        return (ROOT / ".github" / "workflows" / name).read_text(encoding="utf-8")

    def test_tests_on_pr_cancels_stale_runs_and_rechecks_a_ready_draft(self):
        text = self.workflow("tests-on-pr.yaml")
        self.assertIn("ready_for_review", text)
        self.assertIn("cancel-in-progress: true", text)
        self.assertIn("github.event.pull_request.draft", text)
        self.assertNotIn("needs.plan.outputs.packages", text)
        job = yaml.safe_load(text)["jobs"]["test"]
        runner = next(step for step in job["steps"] if step["name"] == "Run tests")
        self.assertEqual(runner["run"], "python3 scripts/ci_go_tests.py")
        self.assertIn("matrix.tags", runner["env"]["GO_TAGS"])

    def test_plugin_release_builds_cannot_cancel_each_other(self):
        groups = set()
        for plugin in ("intellij", "vscode"):
            config = yaml.safe_load(self.workflow(plugin + "-plugin.yaml"))["concurrency"]
            self.assertIn("github.event_name == 'pull_request'", config["cancel-in-progress"])
            self.assertIn("github.run_id", config["group"])
            groups.add(config["group"])
        self.assertEqual(len(groups), 2)

    def test_helper_cancels_stale_pr_runs(self):
        self.assertIn("cancel-in-progress: true", self.workflow("upstream-helper.yaml"))

    def test_only_pr_security_scans_can_cancel_each_other(self):
        config = yaml.safe_load(self.workflow("security.yaml"))["concurrency"]
        self.assertEqual(config["cancel-in-progress"], "${{ github.event_name == 'pull_request' }}")
        self.assertIn("github.event.pull_request.number", config["group"])
        self.assertIn("|| github.run_id", config["group"])

    def test_helper_watches_workflows_and_manual_fetch_instructions(self):
        triggers = yaml.load(self.workflow("upstream-helper.yaml"), Loader=yaml.BaseLoader)["on"]
        paths = triggers["pull_request"]["paths"]
        for name in ("tests-on-pr", "upstream-helper", "intellij-plugin", "vscode-plugin", "security"):
            self.assertIn(f".github/workflows/{name}.yaml", paths)
        for path in ("docs/contributing/build.md", "docs/ru/contributing/build.md",
                     ".claude/skills/upstream-port/SKILL.md"):
            self.assertIn(path, paths)

    def test_expensive_plugin_builds_wait_for_a_ready_draft(self):
        for name in ("intellij-plugin.yaml", "vscode-plugin.yaml", "security.yaml"):
            with self.subTest(workflow=name):
                text = self.workflow(name)
                self.assertIn("ready_for_review", text)
                self.assertIn("github.event.pull_request.draft", text)


class DraftTests(GitRepoCase):
    def test_direct_test_inputs_select_only_their_buildable_readers(self):
        from ci_go_tests import selected_packages

        self.git("rm", "-q", "internal/agent/old name.go")
        self.write("go.mod", "module example.org/sample\n\ngo 1.22\n")
        for package in ("brand", "update", "forkguard", "rules", "config", "platform", "docsgen", "unrelated"):
            self.write(f"internal/{package}/pkg.go", f"package {package}\n")
        self.write("app/app.go", 'package app\nimport _ "example.org/sample/internal/config"\n')
        self.write("external/scheduler/tools/pkg.go", "//go:build scheduler\n\npackage tools\n")
        self.commit("packages")
        for path, readers in (
            (".dockerignore", ["internal/update"]),
            ("docker-compose.yml", ["internal/update"]),
            ("UPSTREAM_SYNC.md", ["internal/forkguard"]),
            (".cursor/rules/upstream-divergences.mdc", ["internal/forkguard", "internal/rules"]),
            (".claude/rules/upstream-divergences.md", ["internal/forkguard", "internal/rules"]),
            ("docs/config.schema.json", ["internal/config"]),
            ("external/ui/src/ui/i18n/__fixtures__/ui-schema.json", ["internal/config"]),
            ("docs/assets/brand.lock.json", ["internal/brand", "internal/update"]),
            ("docs/assets/foxxycode-logo-wordmark.svg", ["internal/brand", "internal/update"]),
            ("external/ui/public/favicon-32.png", ["internal/brand"]),
            ("docs/ru/README.md", ["internal/docsgen"]),
            ("internal/unrelated/new.go", ["internal/forkguard", "internal/platform", "internal/unrelated"]),
        ):
            with self.subTest(path=path):
                base = self.git("rev-parse", "HEAD").strip()
                self.write(path, "package unrelated\n" if path.endswith(".go") else "changed\n")
                self.commit("direct input")
                self.assertEqual(selected_packages(self.root, "", base), ["./" + p for p in readers])
        base = self.git("rev-parse", "HEAD").strip()
        self.write("external/ui/src/ui/i18n/messages/en.ts", "export default {}\n")
        self.commit("localization")
        self.assertEqual(selected_packages(self.root, "", base), ["./internal/update"])
        self.assertEqual(selected_packages(self.root, "scheduler", base),
                         ["./external/scheduler/tools", "./internal/update"])

    def test_provider_proxy_guard_reads_login_sources_even_without_http_tag(self):
        from ci_go_tests import selected_packages

        self.git("rm", "-q", "internal/agent/old name.go")
        self.write("go.mod", "module example.org/sample\n\ngo 1.22\n")
        self.write("internal/llm/pkg.go", "package llm\n")
        self.write("app/app.go", 'package app\nimport _ "example.org/sample/internal/llm"\n')
        self.commit("packages")
        for path in ("cmd/foxxycode/codex.go", "cmd/foxxycode/devin.go", "cmd/foxxycode/providers.go",
                     "external/httpserver/codex_auth_http.go", "external/httpserver/providers_models_http.go"):
            with self.subTest(path=path):
                base = self.git("rev-parse", "HEAD").strip()
                if path.startswith("cmd/"):
                    self.write(path, "package main\n")
                    expected = ["./cmd/foxxycode", "./internal/llm"]
                else:
                    self.write(path, "//go:build http\n\npackage httpserver\n")
                    expected = ["./internal/llm"]
                self.commit("login source")
                self.assertEqual(selected_packages(self.root, "", base), expected)

    def test_untracked_by_go_list_inputs_trigger_full_suite(self):
        from ci_go_tests import selected_packages

        self.git("rm", "-q", "internal/agent/old name.go")
        self.write("go.mod", "module example.org/sample\n\ngo 1.22\n")
        self.write("pkg/pkg.go", "package pkg\n")
        self.commit("Go module")
        for path in ("internal/mention/testdata/grammar_cases.json", "features/config_migration_safety.feature",
                     "pkg/native.c", "pkg/arch.S", "pkg/include/common.h", "packaging/windows/product.wxs",
                     "Makefile", "Dockerfile", ".github/workflows/site.yaml", "scripts/build-homebrew-cask.sh",
                     "editors/vscode/scripts/prepare-binary.mjs"):
            with self.subTest(path=path):
                base = self.git("rev-parse", "HEAD").strip()
                self.write(path, "fixture\n")
                self.commit("input")
                with patch("ci_go_tests.build_packages", return_value=[]):
                    self.assertEqual(selected_packages(self.root, "http", base), ["./..."])

    def test_test_importer_survives_a_hidden_or_deleted_dependency(self):
        from ci_go_tests import selected_packages

        self.git("rm", "-q", "internal/agent/old name.go")
        self.write("go.mod", "module example.org/sample\n\ngo 1.22\n")
        self.write("dep/dep.go", "package dep\n")
        self.write("app/app.go", "package app\n")
        self.write("app/app_test.go", 'package app_test\nimport _ "example.org/sample/dep"\n')
        self.write("unrelated/other.go", "package unrelated\n")
        self.commit("test import")
        base = self.git("rev-parse", "HEAD").strip()
        self.write("dep/dep.go", "//go:build cli\n\npackage dep\n")
        self.commit("gate dependency")
        self.assertEqual(selected_packages(self.root, "", base), ["./app"])
        self.assertEqual(selected_packages(self.root, "cli", base), ["./app", "./dep"])
        self.git("rm", "-q", "dep/dep.go")
        self.commit("delete dependency")
        self.assertEqual(selected_packages(self.root, "cli", base), ["./app"])

    def test_run_passes_each_package_as_one_argument(self):
        from ci_go_tests import main

        paths = ["./with spaces", "./second"]
        with patch("ci_go_tests.os.environ", {"GO_TAGS": "http,ui", "IS_DRAFT": "true", "BASE_SHA": self.base}), \
                patch("ci_go_tests.selected_packages", return_value=paths) as select, \
                patch("ci_go_tests.subprocess.run") as run:
            main()
            select.assert_called_once_with(Path.cwd(), "http,ui", self.base)
            run.assert_called_once_with(["go", "test", "-tags=http,ui", *paths], check=True)

    def test_test_embed_inputs_select_their_package(self):
        from ci_go_tests import selected_packages

        self.git("rm", "-q", "internal/agent/old name.go")
        self.write("go.mod", "module example.org/sample\n\ngo 1.22\n")
        self.write("asset/data.go", "package asset\n")
        self.write("app/app.go", 'package app\nimport _ "example.org/sample/asset"\n')
        self.write("asset/data_test.go", 'package asset\nimport _ "embed"\n//go:embed data/*.txt\nvar text string\n')
        self.write("other/data.go", "package other\n")
        self.write("other/public_test.go", 'package other_test\nimport "embed"\n//go:embed all:public\nvar fs embed.FS\n')
        self.write("asset/data/a.txt", "before")
        self.write("other/public/nested/_file", "before")
        self.commit("test embeds")
        for path, package in (("asset/data/a.txt", "./asset"), ("other/public/nested/_file", "./other")):
            with self.subTest(path=path):
                base = self.git("rev-parse", "HEAD").strip()
                self.write(path, "after")
                self.commit("change test resource")
                self.assertEqual(selected_packages(self.root, "", base), [package])
        base = self.git("rev-parse", "HEAD").strip()
        self.git("rm", "-q", "asset/data/a.txt")
        self.commit("remove last match")
        self.assertEqual(selected_packages(self.root, "", base), ["./asset"])

    def test_deleted_embed_input_still_selects_its_package(self):
        from ci_go_tests import selected_packages

        self.git("rm", "-q", "internal/agent/old name.go")
        self.write("go.mod", "module example.org/sample\n\ngo 1.22\n")
        self.write("asset/data.go", 'package asset\nimport "embed"\n//go:embed data\nvar files embed.FS\n')
        self.write("asset/data/one", "one")
        self.write("asset/data/two", "two")
        self.commit("assets")
        base = self.git("rev-parse", "HEAD").strip()
        self.git("rm", "-q", "asset/data/two")
        self.commit("remove embedded input")
        self.assertEqual(selected_packages(self.root, "", base), ["./asset"])

    def test_selection_for_each_build_and_dependency_changes(self):
        from ci_go_tests import selected_packages

        self.git("rm", "-q", "internal/agent/old name.go")
        self.write("go.mod", "module example.org/sample\n\ngo 1.22\n")
        self.write("gone/gone.go", "package gone\n")
        self.write("asset/data.go", 'package asset\nimport _ "embed"\n//go:embed data.txt\nvar data string\n')
        self.write("asset/data.txt", "before")
        self.write("cmd/main.go", 'package main\nimport _ "example.org/sample/asset"\nfunc main() {}\n')
        self.commit("baseline packages")
        base = self.git("rev-parse", "HEAD").strip()
        self.git("rm", "-q", "gone/gone.go")
        self.write("cli/cli.go", "//go:build cli\n\npackage cli\n")
        self.write("asset/data.txt", "after")
        self.write("notes/space & punctuation.txt", "ignored")
        self.commit("draft")
        self.assertEqual(selected_packages(self.root, "http", base), ["./asset", "./cmd"])
        self.assertEqual(selected_packages(self.root, "cli", base), ["./asset", "./cli", "./cmd"])
        self.assertEqual(selected_packages(self.root, "cli", None), ["./..."])
        previous = self.git("rev-parse", "HEAD").strip()
        self.write("go.mod", "module example.org/sample\n\ngo 1.23\n")
        self.commit("dependencies")
        self.assertEqual(selected_packages(self.root, "", previous), ["./..."])


if __name__ == "__main__":
    unittest.main()
