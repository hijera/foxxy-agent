"""Pull-request CI keeps an inner loop and a full ready-for-review gate."""

from pathlib import Path
import unittest
from unittest.mock import patch

import yaml

from test_upstream import GitRepoCase


ROOT = Path(__file__).resolve().parents[1]


class WorkflowTests(unittest.TestCase):
    def workflow(self, name):
        # BaseLoader keeps the Actions key "on" and all conditions as strings.
        text = (ROOT / ".github" / "workflows" / name).read_text(encoding="utf-8")
        return yaml.load(text, Loader=yaml.BaseLoader)

    def test_draft_runs_the_selector_for_each_tag_set(self):
        job = self.workflow("tests-on-pr.yaml")["jobs"]["test"]
        self.assertNotIn("if", job)
        self.assertEqual(job["strategy"]["matrix"]["tags"], "${{ fromJSON(needs.plan.outputs.sets) }}")
        runner = next(step for step in job["steps"] if step["name"] == "Run tests")
        self.assertNotIn("if", runner)
        self.assertEqual(runner["run"], "python3 scripts/ci_go_tests.py")
        self.assertEqual(runner["env"]["GO_TAGS"], "${{ matrix.tags }}")
        self.assertEqual(runner["env"]["IS_DRAFT"], "${{ github.event.pull_request.draft }}")
        self.assertEqual(runner["env"]["BASE_SHA"], "${{ github.event.pull_request.base.sha }}")

    def test_release_builds_and_non_pr_scans_cannot_cancel_each_other(self):
        for name in ("intellij-plugin", "vscode-plugin", "security"):
            with self.subTest(workflow=name):
                config = self.workflow(name + ".yaml")["concurrency"]
                self.assertEqual(config["cancel-in-progress"], "${{ github.event_name == 'pull_request' }}")
                self.assertEqual(config["group"], name + "-${{ github.event_name == 'pull_request' && "
                                 "format('pr-{0}', github.event.pull_request.number) || github.run_id }}")

    def test_test_workflows_cancel_stale_runs_per_pr(self):
        for name in ("tests-on-pr.yaml", "upstream-helper.yaml"):
            with self.subTest(workflow=name):
                config = self.workflow(name)["concurrency"]
                self.assertEqual(config["cancel-in-progress"], "true")
                self.assertEqual(config["group"], "${{ github.workflow }}-${{ github.event.pull_request.number || github.ref }}")

    def test_helper_watches_workflows_and_manual_fetch_instructions(self):
        triggers = self.workflow("upstream-helper.yaml")["on"]
        paths = triggers["pull_request"]["paths"]
        for name in ("tests-on-pr", "upstream-helper", "intellij-plugin", "vscode-plugin", "security"):
            self.assertIn(f".github/workflows/{name}.yaml", paths)
        for path in ("docs/contributing/build.md", "docs/ru/contributing/build.md",
                     ".claude/skills/upstream-port/SKILL.md"):
            self.assertIn(path, paths)

    def test_expensive_jobs_wait_for_a_ready_draft(self):
        ready = "github.event_name != 'pull_request' || !github.event.pull_request.draft"
        gated = {
            "tests-on-pr.yaml": ("telegram-stand", "cross-build-windows", "cross-build-android", "test-windows",
                                 "race", "test-macos", "packages", "image", "lint"),
            "intellij-plugin.yaml": ("build",),
            "vscode-plugin.yaml": ("universal",),
            "security.yaml": ("security-scan",),
        }
        for name, jobs in gated.items():
            workflow = self.workflow(name)
            with self.subTest(workflow=name):
                self.assertCountEqual(workflow["on"]["pull_request"]["types"],
                                      ["opened", "synchronize", "reopened", "ready_for_review"])
            for job in jobs:
                with self.subTest(workflow=name, job=job):
                    self.assertEqual(workflow["jobs"][job].get("if"), ready)
        platform = self.workflow("vscode-plugin.yaml")["jobs"]["platform-specific"]
        self.assertEqual(platform.get("if"), "(needs.resolve-version.outputs.mode == 'platform-specific' || "
                         f"needs.resolve-version.outputs.mode == 'both') && ({ready})")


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
