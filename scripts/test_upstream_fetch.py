"""Explicit upstream fetches keep fork and upstream tags apart."""

import json
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

from test_upstream import GitRepoCase
import upstream


class FetchTests(GitRepoCase):
    def write_state(self, url, target=None):
        self.write("upstream-state.yaml", f"""version: 1
upstream: {url}
checkpoint: {{upstream_sha: {self.base}, tag: trunk, fork_commit: {self.base}}}
target: {{upstream_sha: {target or self.base}, tag: trunk}}
""")

    def test_github_remote_identity(self):
        from upstream import canonical_repository
        url = canonical_repository("https://github.com/Owner/Project.git")
        for remote in ("git@github.com:owner/project.git", "ssh://git@github.com/owner/project",
                       "ssh://git@github.com:22/owner/project.git", "https://user@github.com/owner/project"):
            self.assertEqual(canonical_repository(remote), url)
        for remote in ("git@github.com:other/project", "ssh://git@github.com.evil/owner/project",
                       "ssh://git@github.com:2222/owner/project", "https://github.com@other.org/owner/project"):
            self.assertNotEqual(canonical_repository(remote), url)
        for remote in ("source.git", "source/", "file:///repo.git", "https://example.org/repo.git"):
            self.assertEqual(canonical_repository(remote), remote)

    def test_check_remote_compares_effective_url_without_printing_it(self):
        agreed = "https://github.com/owner/project.git"
        missing = self.run_script("check-remote", agreed, expected=2)
        self.assertIn("Cannot read upstream", missing.stderr)
        self.assertEqual(self.git("remote"), "")
        self.git("remote", "add", "upstream", agreed)
        rewritten = "https://reader:dummy-pass@github.com/owner/project.git"
        self.git("config", f"url.{rewritten}.insteadOf", agreed)
        self.assertEqual(self.git("remote", "get-url", "upstream").strip(), rewritten)
        match = self.run_script("check-remote", "git@github.com:Owner/Project")
        self.assertIn("matches", match.stdout)
        self.assertNotIn("dummy-", match.stdout + match.stderr)
        self.git("config", f"url.{rewritten}.insteadOf", "unused")
        self.git("config", "url.https://reader:dummy-other@example.invalid/wrong.insteadOf", agreed)
        mismatch = self.run_script("check-remote", agreed, expected=2)
        self.assertIn("does not match", mismatch.stderr)
        self.assertNotIn("dummy-", mismatch.stdout + mismatch.stderr)
        self.assertEqual(self.git("for-each-ref", "refs/remotes/upstream", "refs/upstream"), "")

    def test_fetch_distinguishes_independent_local_repositories(self):
        source = self.root / "source"
        other = self.root / "source.git"
        for path in (source, other):
            self.git("init", "--bare", "-q", str(path))
        self.git("push", "-q", str(other), "HEAD:refs/heads/main")
        self.git("remote", "add", "upstream", str(other))
        self.write_state(source)
        result = self.run_script("fetch", expected=2)
        self.assertIn("does not match", result.stderr)
        self.assertEqual(self.git("for-each-ref", "refs/remotes/upstream"), "")

    def test_first_fetch_checks_rewritten_remote_before_importing_refs(self):
        source = self.root / "source.git"
        other = self.root / "other.git"
        for path in (source, other):
            self.git("init", "--bare", "-q", str(path))
        self.git("push", "-q", str(other), "HEAD:refs/heads/main", "HEAD:refs/tags/trunk")
        self.git("config", f"url.{other.as_posix()}.insteadOf", source.as_posix())
        self.write_state(source.as_posix())
        result = self.run_script("fetch", expected=2)
        self.assertIn("does not match", result.stderr)
        self.assertEqual(self.git("remote", "get-url", "upstream").strip(), other.as_posix())
        self.assertEqual(self.git("for-each-ref", "refs/remotes/upstream", "refs/upstream"), "")

    def test_state_and_scan_reject_a_mirrored_tree_even_with_a_local_commit_tag(self):
        self.write_state("example")
        self.git("tag", "trunk", self.base)
        self.git("update-ref", "refs/upstream/tags/trunk", "HEAD^{tree}")
        result = self.run_script("state", expected=2)
        self.assertIn("refs/upstream/tags/trunk", result.stderr)
        self.run_script("scan", "--from", self.base, "--to", "trunk", expected=2)

    def test_remote_credentials_stay_out_of_errors_and_reports(self):
        url = "https://reader:dummy-pass@example.invalid/project.git?token=dummy-query#dummy-fragment"
        self.write_state(url)
        self.write("ports.yaml", f"version: 1\nupstream: {url}\nports: []\n")
        self.git("remote", "add", "upstream", "https://dummy-other@example.invalid/wrong")
        mismatch = self.run_script("fetch", expected=2)
        self.assertIn("does not match", mismatch.stderr)
        self.assertNotIn("dummy-", mismatch.stderr)
        for command, key in (("state", "state"), ("status", "state"), ("ledger-check", "ledger")):
            result = self.run_script(command, "--format", "json")
            self.assertEqual(json.loads(result.stdout)[key]["upstream"], "https://example.invalid/project.git")
        self.write_state(url, "a" * 40)
        self.assertNotIn("dummy-", self.run_script("state", expected=2).stderr)
        self.assertIn(url, (self.root / "upstream-state.yaml").read_text())

    def test_state_hides_remote_helper_payloads_and_invalid_network_urls(self):
        secret = "reader:dummy-pass@example.invalid/project"
        for url in (f"https::https://{secret}", f"https:///{secret}", f"https://:443/{secret}",
                    f"custom::{secret}", f"https://example.invalid:bad/{secret}"):
            with self.subTest(url=url):
                self.write_state(url)
                result = self.run_script("state", "--format", "json")
                self.assertNotIn("dummy-pass", result.stdout + result.stderr)
                self.assertIn(url, (self.root / "upstream-state.yaml").read_text())
        for url in ("file:///tmp/project", "local/project", "https://[::1]:8443/project"):
            self.assertEqual(upstream.display_repository(url), url)

    def test_reports_hide_malformed_network_urls_and_scp_secrets(self):
        for prefix in ("https:/", "HTTP:", "https//", "ssh:/", "git+ssh:/", "git:/", "ftp:/"):
            with self.subTest(prefix=prefix):
                url = prefix + "reader:dummy-pass@example.invalid/project?token=dummy-query"
                self.write_state(url)
                result = self.run_script("state", "--format", "json")
                self.assertNotIn("dummy-", result.stdout + result.stderr)
                self.assertEqual(json.loads(result.stdout)["state"]["upstream"], "[invalid remote URL]")
        for prefix in ("git@example.invalid", "example.invalid"):
            with self.subTest(prefix=prefix):
                self.assertEqual(upstream.display_repository(f"{prefix}:path?token=dummy-query#part"),
                                 "example.invalid:path")
        self.assertEqual(upstream.display_repository("git@[::1]:repo#secret"), "[::1]:repo")
        for path in ("local/project#ref", "./dir:repo?name", "C:/src/repo#v1", r"C:\src\repo#v1"):
            self.assertEqual(upstream.display_repository(path), path)

    def test_ambiguous_remote_secrets_stay_out_of_reports_and_errors(self):
        for prefix in ("git+https//", "https/"):
            url = prefix + "reader:dummy-pass@example.invalid/project?token=dummy-query"
            self.write_state(url)
            self.write("ports.yaml", f"version: 1\nupstream: {url}\nports: []\n")
            for command, key in (("state", "state"), ("status", "state"), ("ledger-check", "ledger")):
                with self.subTest(prefix=prefix, command=command):
                    result = self.run_script(command, "--format", "json")
                    self.assertNotIn("dummy-", result.stdout + result.stderr)
                    self.assertEqual(json.loads(result.stdout)[key]["upstream"], "[invalid remote URL]")
            with self.subTest(prefix=prefix, command="missing target"):
                self.write_state(url, "a" * 40)
                self.assertNotIn("dummy-", self.run_script("state", expected=2).stderr)
                self.assertIn(url, (self.root / "upstream-state.yaml").read_text())

        for value in ("custom/reader:dummy-pass@host/repo", "custom/host/repo?sig=dummy-query",
                      "custom//dummy-token@host/repo", "custom/host/repo#token=dummy-fragment",
                      "x://reader:dummy-pass@host/repo", "https:/reader:dummy-pass?key@host/repo"):
            with self.subTest(value=value):
                self.assertNotIn("dummy-", upstream.display_repository(value))
        for path in ("local/project#ref", "local/file?name", "../local/file?key=value",
                     "/tmp/dir:repo@host", r"C:\src\project#v1", r"\\server\share\repo#v1", "file:///tmp/project"):
            with self.subTest(path=path):
                self.assertEqual(upstream.display_repository(path), path)

    def test_unknown_yaml_fields_do_not_print_credentials(self):
        for command, path in (("fetch", "upstream-state.yaml"), ("ledger-check", "ports.yaml")):
            with self.subTest(command=command):
                self.write(path, "version: 1\nhttps://reader:dummy-pass@example.invalid/project: upstream\n")
                result = self.run_script(command, expected=2)
                self.assertNotIn("dummy-pass", result.stderr + result.stdout)
                self.assertIn(f"{path}:2:1", result.stderr)

    def test_fetch_yaml_errors_report_location_without_echoing_credentials(self):
        url = "https://reader:dummy-pass@example.invalid/project?token=dummy-query"
        for value in (f'"{url}" trailing', f'!!int "{url}"', f'!!timestamp "{url}"', f'{{"{url}": 1, "{url}": 2}}',
                      "!!int ''", "!!float ''"):
            with self.subTest(value=value):
                self.write_state(value)
                result = self.run_script("fetch", expected=2)
                self.assertNotIn("dummy-", result.stderr + result.stdout)
                self.assertNotIn("Traceback", result.stderr)
                self.assertRegex(result.stderr, r"upstream-state\.yaml:2:[1-9]\d*")
                self.assertEqual(self.git("remote"), "")

    def test_fetch_redacts_git_diagnostics_and_successful_output(self):
        url = "https://reader:dummy-pass@example.invalid/project?token=dummy-query"
        self.write_state(url)
        args = SimpleNamespace(state=None)
        with patch("upstream.git", side_effect=[url, "", self.base, ""]) as git:
            result = upstream.fetch_upstream(self.root, args)
            self.assertEqual(git.call_args_list[1].args[1], "fetch")
            self.assertEqual(result["upstream"], "https://example.invalid/project")
            self.assertNotIn("dummy-", upstream.markdown(result))
        with patch("upstream.git", side_effect=[url, upstream.PortError("fatal: " + url)]):
            with self.assertRaises(upstream.PortError) as error:
                upstream.fetch_upstream(self.root, args)
            self.assertNotIn("dummy-", str(error.exception))

    def test_revision_expressions_keep_git_semantics(self):
        for number in range(2):
            self.write("file", str(number))
            self.commit("revision")
        self.git("update-ref", "refs/upstream/tags/HEAD", "HEAD~1")
        for revision in ("HEAD~1", "HEAD^0", "HEAD^{commit}"):
            self.assertEqual(upstream.resolve(self.root, revision, upstream=True),
                             self.git("rev-parse", revision).strip())

    def test_scan_keeps_fork_base_and_head_distinct_from_upstream_tags(self):
        self.write("change", "upstream")
        self.commit("upstream release")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "1.1.0", self.base)
        self.git("update-ref", "refs/upstream/tags/1.1.0", target)
        self.git("update-ref", "refs/upstream/tags/HEAD", self.base)
        for fork, expected in (("1.1.0", self.base), ("HEAD", target)):
            report = json.loads(self.run_script("scan", "--from", self.base, "--to", "1.1.0",
                                                "--fork-base", fork, "--format", "json").stdout)
            self.assertEqual(report["fork_head"], expected)
            self.assertEqual(report["target"], target)

    def test_fetch_uses_the_upstream_tag_namespace_without_clobbering_fork_tags(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "1.1.0", self.base)
        remote = self.root / "upstream.git"
        self.git("init", "--bare", "-q", str(remote))
        self.git("tag", "upstream/local", self.base)
        self.git("tag", "upstream/1.1.0", self.base)
        self.git("config", "fetch.pruneTags", "true")
        self.git("push", "-q", str(remote), "HEAD:refs/heads/main", f"{target}:refs/tags/1.1.0",
                 f"{self.base}:refs/tags/main")
        self.write("upstream-state.yaml", f"""version: 1
upstream: {remote}
checkpoint:
  upstream_sha: {self.base}
  tag: '1.0.0'
  fork_commit: {self.base}
target:
  upstream_sha: {target}
  tag: '1.1.0'
selective_ports: []
""")

        report = json.loads(self.run_script("fetch", "--format", "json").stdout)

        self.assertEqual(report["upstream_main"], target)
        self.assertEqual(self.git("remote", "get-url", "upstream").strip(), str(remote))
        self.assertEqual(self.git("rev-parse", "refs/upstream/tags/1.1.0^{commit}").strip(), target)
        self.assertEqual(self.git("rev-parse", "refs/tags/upstream/1.1.0").strip(), self.base)
        self.assertEqual(self.git("rev-parse", "refs/tags/upstream/local").strip(), self.base)
        self.assertEqual(self.git("rev-parse", "refs/tags/1.1.0^{commit}").strip(), self.base)
        state = json.loads(self.run_script("state", "--format", "json").stdout)
        self.assertEqual(state["target"], target)
        self.assertFalse(any("target.tag" in item and "not a tag in this checkout" in item
                             for item in state["warnings"]))
        wave = json.loads(self.run_script(
            "wave", "--from", self.base, "--to", "1.1.0", "--format", "json").stdout)
        self.assertEqual(wave["target"], target)
        scan = json.loads(self.run_script("scan", "--from", self.base, "--format", "json").stdout)
        self.assertEqual(scan["target"], target)
        self.git("-C", str(remote), "update-ref", "-d", "refs/tags/1.1.0")
        self.run_script("fetch")
        self.assertEqual(self.git("for-each-ref", "refs/upstream/tags/1.1.0"), "")
        self.assertEqual(self.git("rev-parse", "refs/tags/1.1.0").strip(), self.base)

    def test_manual_fetch_ignores_configured_tag_mappings(self):
        remote = self.root / "upstream.git"
        self.git("init", "--bare", "-q", str(remote))
        self.git("tag", "local", self.base)
        self.git("tag", "fork-only", self.base)
        self.git("commit", "-qm", "later", "--allow-empty")
        self.git("push", "-q", str(remote), "HEAD:refs/tags/local")
        self.git("remote", "add", "upstream", str(remote))
        self.git("config", "remote.upstream.fetch", "+refs/tags/*:refs/tags/*")
        self.git("config", "fetch.prune", "true")
        self.git("config", "fetch.pruneTags", "true")
        self.assertEqual(self.git("rev-parse", "refs/tags/local").strip(), self.base)
        options = ["--no-tags", "--no-prune", "--no-prune-tags", "--refmap="]
        self.git("fetch", *options, "upstream", "refs/tags/local")
        self.assertEqual(self.git("rev-parse", "FETCH_HEAD"), self.git("rev-parse", "HEAD"))
        for tag in ("local", "fork-only"):
            self.assertEqual(self.git("rev-parse", "refs/tags/" + tag).strip(), self.base)
        root = Path(__file__).resolve().parents[1]
        for path in ("docs/contributing/build.md", "docs/ru/contributing/build.md",
                     ".claude/skills/upstream-port/SKILL.md"):
            with self.subTest(path=path):
                instructions = (root / path).read_text(encoding="utf-8")
                self.assertIn("git fetch " + " ".join(options) + " upstream <ref>", instructions)
                self.assertIn("python scripts/upstream.py check-remote <agreed-url>", instructions)
                self.assertNotIn("git remote get-url upstream", instructions)

    def test_unicode_line_separator_in_mirrored_tag_is_not_a_record_boundary(self):
        tag = "release\u2028one"
        remote = self.root / "upstream.git"
        self.git("init", "--bare", "-q", str(remote))
        self.git("commit", "-qm", "next", "--allow-empty")
        self.git("push", "-q", str(remote), "HEAD:refs/heads/main", f"HEAD:refs/tags/{tag}")
        self.write_state(remote)
        report = json.loads(self.run_script("fetch", "--format", "json").stdout)
        with self.subTest(command="fetch"):
            self.assertEqual(report["tags"], 1)
        wave = json.loads(self.run_script("wave", "--from", self.base, "--to", "HEAD", "--format", "json").stdout)
        self.assertEqual(wave["waves"][0]["tags"], [tag])

    def test_fetch_refuses_to_replace_a_different_upstream_remote(self):
        self.write("upstream-state.yaml", f"""version: 1
upstream: https://example.invalid/coddy-agent
checkpoint:
  upstream_sha: {self.base}
  tag: '1.0.0'
  fork_commit: {self.base}
target:
  upstream_sha: {self.base}
  tag: '1.0.0'
selective_ports: []
""")
        self.git("remote", "add", "upstream", "https://example.invalid/another-repository")
        result = self.run_script("fetch", expected=2)
        self.assertIn("does not match", result.stderr)
        self.assertEqual(self.git("remote", "get-url", "upstream").strip(),
                         "https://example.invalid/another-repository")

    def test_fetch_recovers_selective_port_from_a_side_branch(self):
        remote = self.root / "source"
        self.git("init", "-q", "-b", "main", str(remote))
        self.git("-C", str(remote), "config", "user.name", "Test")
        self.git("-C", str(remote), "config", "user.email", "test@example.invalid")
        self.git("-C", str(remote), "commit", "-qm", "trunk", "--allow-empty")
        main = self.git("-C", str(remote), "rev-parse", "HEAD").strip()
        self.git("-C", str(remote), "checkout", "-qb", "side")
        self.git("-C", str(remote), "commit", "-qm", "side", "--allow-empty")
        side = self.git("-C", str(remote), "rev-parse", "HEAD").strip()
        self.write("upstream-state.yaml", f"""version: 1
upstream: {remote}
checkpoint: {{upstream_sha: {main}, tag: trunk, fork_commit: {self.base}}}
target: {{upstream_sha: {main}, tag: trunk}}
selective_ports:
  - upstream_sha: {side}
    fork_commits: [{self.base}]
    reason: Picked from the side branch.
""")
        self.run_script("fetch")
        self.assertEqual(self.git("rev-parse", f"refs/upstream/pins/{side}").strip(), side)
        self.run_script("state")


if __name__ == "__main__":
    import unittest

    unittest.main()
