"""Package boundaries and patch replay, exercised with local Git history."""

import json

from test_upstream import GitRepoCase
from upstream_branding import normalize
from upstream_rebrand import scan_text


class PackageTests(GitRepoCase):
    def test_import_tests_ignore_workspace_replacements(self):
        import os
        import subprocess
        import sys
        from pathlib import Path
        from upstream_imports import MODULE, PACKAGES

        self.write("go.mod", f"module example.org/fork\n\ngo 1.22\nrequire {MODULE} v0.0.0\n"
                             f"replace {MODULE} => ./pinned\n")
        self.write("go.work", f"go 1.22\nuse .\nreplace {MODULE} => ./override\n")
        for directory in ("pinned", "override"):
            self.write(f"{directory}/go.mod", f"module {MODULE}\n\ngo 1.22\n")
            for package in PACKAGES:
                body = 't.Fatal("workspace override")' if directory == "override" else ""
                self.write(f"{directory}/{package}/pin_test.go",
                           'package sample\nimport "testing"\n' + f'func TestPin(t *testing.T) {{ {body} }}\n')
        env = {**os.environ, "GOWORK": str(self.root / "go.work"), "GOPROXY": "off", "GOFLAGS": ""}
        script = Path(__file__).resolve().with_name("upstream_imports.py")
        result = subprocess.run([sys.executable, str(script)], cwd=self.root, env=env,
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        for package in PACKAGES:
            self.assertIn(f"{MODULE}/{package}", result.stdout)

    def test_imports_are_exercised_in_platform_jobs(self):
        from pathlib import Path
        import yaml

        root = Path(__file__).resolve().parents[1]
        from upstream_imports import IMPORTS
        dependencies = (root / "scripts/upstreamimports/dependencies.go").read_text(encoding="utf-8")
        for name in IMPORTS:
            self.assertIn(f'_ "{name}"', dependencies)
        jobs = yaml.safe_load((root / ".github/workflows/tests-on-pr.yaml").read_text(encoding="utf-8"))["jobs"]
        for job in ("test", "test-windows", "test-macos"):
            self.assertTrue(any("scripts/upstream_imports.py" in step.get("run", "")
                                for step in jobs[job]["steps"]), job)

    def test_exact_import_boundary(self):
        for suffix, owner in (("tui", "EvilFreelancer/coddy-agent"),
                              ("tui2", "hijera/foxxycode-agent"),
                              ("markup/xwindow", "hijera/foxxycode-agent")):
            line = f'import "github.com/EvilFreelancer/coddy-agent/external/cli/{suffix}"\n'
            adapted = normalize(line.encode(), True, ("external/cli/app.go",))
            self.assertEqual(adapted, f'import "github.com/{owner}/external/cli/{suffix}"\n'.encode())
            self.assertFalse(scan_text("external/cli/app.go", adapted))
            self.assertFalse(scan_text("external/cli/app.go", adapted.rstrip() + b" // rendering\n"))
        commented = b'import "github.com/EvilFreelancer/coddy-agent/external/cli/tui" // https://github.com/coddy-project/coddy-agent'
        self.assertEqual([item["kind"] for item in scan_text("external/cli/app.go", commented)], ["link"])
        self.assertEqual(scan_text("other.go", b'import "github.com/EvilFreelancer/coddy-agent/internal/llm"')[0]["severity"], "error")

    def test_packages_cover_all_platforms_and_local_extensions(self):
        self.write("internal/core/core.go", "package core\n")
        self.write("external/cli/tui/keys.go", "package tui\n")
        self.write("external/example/only_windows.go",
                   'package example\nimport "github.com/EvilFreelancer/coddy-agent/internal/core"\n')
        self.commit("upstream")
        ref = self.git("rev-parse", "HEAD").strip()
        self.git("rm", "-q", "external/cli/tui/keys.go")
        self.write("internal/ide/bridge.go", "package ide\n")
        self.commit("fork")
        report = json.loads(self.run_script("packages", "--upstream", ref, "--format", "json").stdout)
        modes = {row["path"]: row["mode"] for row in report["packages"]}
        self.assertEqual(modes["external/cli/tui"], "import")
        self.assertEqual(modes["internal/core"], "internal")
        self.assertEqual(modes["external/example"], "coupled")
        self.assertEqual(modes["internal/ide"], "extension")

    def test_sync_replays_local_edits_and_skips_imported_and_fork_code(self):
        self.write("internal/core/core.go", "package core\n// Coddy\n\nconst Up = 1\n")
        self.write("external/cli/tui/keys.go", "package tui\n")
        self.commit("upstream base")
        base = self.git("rev-parse", "HEAD").strip()
        self.write("internal/core/core.go", "package core\n// Coddy\n\nconst Up = 2\n")
        self.write("external/cli/tui/new.go", "package tui\n")
        self.write("internal/ide/bridge.go", "package ide\n// unrelated\n")
        self.commit("upstream release")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("checkout", "-q", "--detach", base)
        self.git("rm", "-q", "external/cli/tui/keys.go")
        self.write("internal/core/core.go", "package core\n// local extension\n\nconst Up = 1\n")
        self.write("internal/ide/bridge.go", "package ide\n// local\n")
        self.commit("fork")
        args = ("sync-sources", "--from", base, "--to", target, "--format", "json")
        self.run_script(*args)
        self.assertEqual(self.git("status", "--porcelain"), "")
        self.run_script(*args, "--write")
        self.assertEqual((self.root / "internal/core/core.go").read_text(),
                         "package core\n// local extension\n\nconst Up = 2\n")
        self.assertFalse((self.root / "external/cli/tui/new.go").exists())
        self.assertIn("// local", (self.root / "internal/ide/bridge.go").read_text())

    def test_export_keeps_shared_and_extension_files_separate(self):
        from zipfile import ZipFile

        self.write("pkg/file.go", "package pkg\n// Coddy\n")
        self.write("external/ui/package.json", '{"dependencies":{"common":"1","old":"2"}}')
        self.commit("upstream")
        ref = self.git("rev-parse", "HEAD").strip()
        self.write("pkg/file.go", "package pkg\n// FoxxyCode\n// local\n")
        self.write("pkg/local.go", "package pkg\n")
        self.write("external/ui/package.json", '{"dependencies":{"common":"1","new":"3"}}')
        self.commit("fork")
        self.run_script("packages", "--upstream", ref, "--export", "bundle")
        bundle = self.root / "bundle"
        report = json.loads((bundle / "inventory.json").read_text())
        self.assertEqual(report["patches"], ["pkg/file.go"])
        self.assertEqual(report["npm"][0]["local"], ["new"])
        self.assertEqual(report["npm"][0]["upstream"], ["old"])
        with ZipFile(bundle / "extensions.zip") as archive:
            self.assertEqual(archive.namelist(), ["pkg/local.go"])
            self.assertEqual(archive.read("pkg/local.go"), b"package pkg\n")
        self.git("apply", "--reverse", "--check", "bundle/shared.diff")
        self.run_script("packages", "--upstream", ref, "--export", "bundle", expected=2)

    def test_pin_validates_revision_and_preserves_unrelated_dependencies(self):
        from upstream_imports import MODULE, REPOSITORY
        from upstream_packages import updated_pin

        target = "a" * 40
        mod = f"require {MODULE} v1.0.0 // pinned\nreplace {MODULE} => {REPOSITORY} v1.0.0 // mirror\n".encode()
        sums = f"other v1 h1:s\n{REPOSITORY} v1.0.0 h1:x\n{REPOSITORY} v1.0.0/go.mod h1:y\n".encode()
        info = {"Path": REPOSITORY, "Version": "v1.1.0", "Origin": {"Hash": target},
                "Sum": "h1:a", "GoModSum": "h1:b"}
        result = updated_pin(mod, sums, target, info)
        self.assertEqual(result[0].count(b"v1.1.0"), 2)
        self.assertEqual(result[0], mod.replace(b"v1.0.0", b"v1.1.0"))
        self.assertFalse(scan_text("go.mod", result[0]))
        self.assertTrue(result[1].startswith(b"other v1 h1:s\n"))
        self.assertEqual(updated_pin(*result, target, info), result)
        with self.assertRaises(ValueError):
            updated_pin(*result, "b" * 40, info)
        with self.assertRaises(ValueError):
            updated_pin(*result, target, dict(info, Sum="h1:other"))

    def test_pin_preserves_both_files_on_partial_write_or_failed_replace(self):
        import errno
        import os
        from pathlib import Path
        from unittest.mock import patch
        from upstream import git
        from upstream_packages import write_pin

        paths = [self.root / name for name in ("go.mod", "go.sum")]
        before = [b"old module\n", b"old checksums\n"]
        after = [b"new module\n", b"new checksums\n"]
        for path, data in zip(paths, before):
            path.write_bytes(data)
        self.commit("original pin")
        write_bytes = Path.write_bytes
        replace = os.replace

        def partial_write(path, data):
            if data == after[1]:
                write_bytes(path, data[:10])
                raise OSError(errno.ENOSPC, "disk full")
            return write_bytes(path, data)

        def failed_replace(src, dst):
            if dst == self.root / "go.sum":
                raise PermissionError("locked")
            return replace(src, dst)

        for fault in (patch.object(Path, "write_bytes", partial_write), patch.object(os, "replace", failed_replace)):
            with fault, self.assertRaises(OSError):
                write_pin(paths, before, after, git)
            self.assertEqual(self.git("status", "--porcelain"), "")
        write_pin(paths, before, after, git)
        self.assertEqual([p.read_bytes() for p in paths], after)

    def test_pin_rejects_coupled_packages_before_go_download(self):
        from upstream_imports import MODULE
        self.write("go.mod", "module " + MODULE + "\n")
        self.write("external/cli/markup/tool.go", f'package markup\nimport /* keep */ "{MODULE}/internal/core"\n')
        self.commit("new upstream")
        failure = self.run_script("pin-imports", "--to", "HEAD", "--write", expected=2)
        self.assertIn("no longer independent", failure.stderr)
        self.assertEqual(self.git("status", "--porcelain"), "")

    def test_pin_rejects_nested_modules_before_go_download(self):
        from upstream_imports import MODULE, PACKAGES

        self.write("go.mod", "module " + MODULE + "\n")
        for package in PACKAGES:
            self.write(package + "/file.go", "package leaf\n")
        for directory in ("external/cli/tui", "external/cli", "external"):
            with self.subTest(directory=directory):
                manifest = directory + "/go.mod"
                self.write(manifest, f"module {MODULE}/{directory}\n")
                self.commit("split out nested module")
                failure = self.run_script("pin-imports", "--to", "HEAD", "--write", expected=2)
                self.assertIn("nested module at " + manifest, failure.stderr)
                self.assertEqual(self.git("status", "--porcelain"), "")
                (self.root / manifest).unlink()

    def test_imports_are_parsed_across_build_tags(self):
        from upstream_imports import MODULE
        from upstream_packages import classify

        source = f'''//go:build linux
package tui
import ( _ `{MODULE}/internal/core` )
'''
        files = {"keys_linux.go": source.encode()}
        self.assertEqual(classify("external/cli/tui", files, set()), ("coupled", "internal/core"))
        files = {"keys.go": b"package tui\n/*\n" + source.encode() + b"*/\n",
                 "keys_test.go": source.encode()}
        self.assertEqual(classify("external/cli/tui", files, set())[0], "import")
        with self.assertRaises(ValueError):
            classify("external/cli/tui", {"keys.go": b"package tui\nimport ("}, set())

    def test_patch_omits_direct_imports_but_preserves_subpackages(self):
        from upstream_actions import adapt_patch
        from upstream_branding import BRAND_REPLACEMENTS

        def patch(path):
            return (f"diff --git a/{path} b/{path}\n--- a/{path}\n+++ b/{path}\n"
                    "@@ -1 +1 @@\n-old\n+new\n").encode()
        nested = patch("external/cli/markup/xwindow/view.go")
        result, warnings = adapt_patch(patch("external/cli/markup/view.go") + nested, BRAND_REPLACEMENTS)
        self.assertEqual(result, nested)
        self.assertEqual(len(warnings), 1)

    def test_patch_omits_empty_and_binary_files_only_at_the_import_boundary(self):
        from upstream_actions import adapt_patch, raw_git
        from upstream_branding import BRAND_REPLACEMENTS

        for folder in ("external/cli/markup", "external/cli/markup/xwindow"):
            self.write(folder + "/empty file", "")
            self.write(folder + "/image.bin", "\0bytes")
        self.commit("add files without hunk headers")
        original = raw_git(self.root, "diff", "--src-prefix=a/", "--dst-prefix=b/",
                           "--binary", "--no-renames", self.base, "HEAD")
        adapted, warnings = adapt_patch(original, BRAND_REPLACEMENTS)
        self.assertEqual(sum("Direct module import omitted" in w for w in warnings), 2)
        self.assertNotIn(b"a/external/cli/markup/empty file", adapted)
        self.assertNotIn(b"a/external/cli/markup/image.bin", adapted)
        self.assertIn(b"a/external/cli/markup/xwindow/empty file", adapted)
        self.assertIn(b"a/external/cli/markup/xwindow/image.bin", adapted)

    def test_patch_omits_mode_changes_only_at_the_import_boundary(self):
        from upstream_actions import adapt_patch, raw_git
        from upstream_branding import BRAND_REPLACEMENTS

        direct = "external/cli/markup/mode.go"
        nested = "external/cli/markup/xwindow/mode.go"
        for path in (direct, nested):
            self.write(path, "package leaf\n")
        self.commit("before mode changes")
        self.git("update-index", "--chmod=+x", direct, nested)
        self.git("commit", "-qm", "change modes only")
        original = raw_git(self.root, "diff", "--src-prefix=a/", "--dst-prefix=b/",
                           "--binary", "--no-renames", "HEAD^", "HEAD")
        self.assertEqual(original.count(b"new mode 100755"), 2)
        adapted, warnings = adapt_patch(original, BRAND_REPLACEMENTS)
        self.assertNotIn(direct.encode(), adapted)
        self.assertIn(nested.encode(), adapted)
        self.assertEqual(len(warnings), 1)

    def test_repository_has_no_generated_spa_or_copied_packages(self):
        from pathlib import Path
        import subprocess
        from upstream_imports import PACKAGES

        root = Path(__file__).resolve().parents[1]
        generated = ["external/ui/" + path for path in
                     ("index.html", "app.js", "styles.css", "events-worker.js", "chunks/",
                      "manifest.webmanifest", "sw.js", "icon-*.png")]
        copies = [f":(glob){package}/*.go" for package in PACKAGES]
        # Settings and translation tests share the SPA's existing UI schema snapshot.
        copies.append("internal/config/testdata/ui_schema.json")
        result = subprocess.check_output(["git", "ls-files", "--", *generated, *copies], cwd=root)
        self.assertEqual(result, b"")

    def test_batch_keeps_registry_and_checks_every_revision(self):
        for number in range(10):
            self.write(f"core/f{number}.go", "package core\n")
        self.write("core/f9.go", "package core\n// fork(keep-budget)\n")
        self.write("data.json", "{}")
        self.commit("large change")
        result = self.run_script("sync-sources", "--from", self.base, "--to", "HEAD", "--format", "json")
        report = json.loads(result.stdout)
        self.assertIn("keep-budget", report["divergences"])
        self.assertEqual(report["outside_scope"], ["data.json"])

    def test_wave_guidance_preserves_package_and_ui_boundaries(self):
        from upstream_imports import IMPORTS

        self.write("external/cli/tui/keys.go", "package tui\n")
        self.write("external/ui/src/main.ts", "export {};\n")
        self.commit("mixed wave")
        args = ("scan", "--from", self.base, "--to", "HEAD")
        report = json.loads(self.run_script(*args, "--format", "json").stdout)
        self.assertEqual(report["branding"]["preserve_imports"], list(IMPORTS))
        markdown = self.run_script(*args).stdout
        for term in (*IMPORTS, "sync-sources", "pin-imports", "make test-imports", "chunks/", "local key order"):
            self.assertIn(term, markdown)
        assessment = self.run_script("equivalence", "--commit", "HEAD", "--fork-base", self.base).stdout
        self.assertIn("pin-imports", assessment)

    def test_repository_reserves_dependency_manifests_for_review(self):
        from pathlib import Path
        from upstream_policy import DEFAULT_POLICY, disposition, load_policy

        policy = load_policy(Path(__file__).resolve().parents[1] / DEFAULT_POLICY, required=True)
        for path in ("go.mod", "go.sum", "external/ui/package.json", "external/ui/package-lock.json"):
            self.assertEqual(disposition(policy, path)["action"], "manual", path)
