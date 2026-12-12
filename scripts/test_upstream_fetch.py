"""Explicit upstream fetches keep fork and upstream tags apart."""

import json

from test_upstream import GitRepoCase


class FetchTests(GitRepoCase):
    def test_fetch_uses_the_upstream_tag_namespace_without_clobbering_fork_tags(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "1.1.0", self.base)
        remote = self.root / "upstream.git"
        self.git("init", "--bare", "-q", str(remote))
        self.git("push", "-q", str(remote), "HEAD:refs/heads/main", f"{target}:refs/tags/1.1.0")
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
        self.assertEqual(self.git("rev-parse", "refs/tags/upstream/1.1.0^{commit}").strip(), target)
        self.assertEqual(self.git("rev-parse", "refs/tags/1.1.0^{commit}").strip(), self.base)
        state = json.loads(self.run_script("state", "--format", "json").stdout)
        self.assertEqual(state["target"], target)
        self.assertFalse(any("target.tag" in item and "not a tag in this checkout" in item
                             for item in state["warnings"]))
        wave = json.loads(self.run_script(
            "wave", "--from", self.base, "--to", "1.1.0", "--format", "json").stdout)
        self.assertEqual(wave["target"], target)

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


if __name__ == "__main__":
    import unittest

    unittest.main()
