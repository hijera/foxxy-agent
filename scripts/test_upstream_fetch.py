"""Explicit upstream fetches keep fork and upstream tags apart."""

import json

from test_upstream import GitRepoCase


class FetchTests(GitRepoCase):
    def test_github_remote_identity(self):
        from upstream import canonical_repository
        url = canonical_repository("https://github.com/Owner/Project.git")
        for remote in ("git@github.com:owner/project.git", "ssh://git@github.com/owner/project"):
            self.assertEqual(canonical_repository(remote), url)
        for remote in ("git@github.com:other/project", "ssh://git@github.com.evil/owner/project"):
            self.assertNotEqual(canonical_repository(remote), url)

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
