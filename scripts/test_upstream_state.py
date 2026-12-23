"""Pinned state and committed-ref ledger selection."""

import json

from test_upstream import GitRepoCase


class StateTests(GitRepoCase):
    def write_state(self, target):
        self.write("upstream-state.yaml", f"""version: 1
upstream: example
checkpoint:
  upstream_sha: {self.base}
  tag: '1.0.0'
  fork_commit: {self.base}
target:
  upstream_sha: {target}
  tag: '1.1.0'
selective_ports: []
""")

    def test_state_pins_the_range_and_validates_fork_ancestry(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.write_state(target)
        report = json.loads(self.run_script("state", "--format", "json").stdout)
        self.assertEqual(report["base"], self.base)
        self.assertEqual(report["target"], target)
        self.assertEqual(report["remaining_commits"], 1)
        self.assertFalse(report["complete"])
        self.assertFalse(report["tests_executed"])

    def test_state_rejects_a_fork_checkpoint_outside_the_selected_ref(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.write_state(target)
        path = self.root / "upstream-state.yaml"
        path.write_text(path.read_text().replace(f"fork_commit: {self.base}", f"fork_commit: {target}"))
        self.git("checkout", "-q", "--detach", self.base)
        result = self.run_script("state", expected=2)
        self.assertIn("is not in the selected fork history", result.stderr)
        self.assertIn(target[:12], result.stderr)

    def test_state_rejects_a_target_before_the_checkpoint(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.write("more.txt", "more\n")
        self.commit("more")
        later = self.git("rev-parse", "HEAD").strip()
        self.write_state(target)
        path = self.root / "upstream-state.yaml"
        path.write_text(path.read_text().replace(
            f"checkpoint:\n  upstream_sha: {self.base}", f"checkpoint:\n  upstream_sha: {later}"))
        result = self.run_script("state", expected=2)
        self.assertIn("not an ancestor chain", result.stderr)

    def test_state_names_the_upstream_to_fetch_when_a_pinned_commit_is_missing(self):
        # A quote keeps YAML from reading an all-digits SHA as an integer.
        self.write_state("'" + "0" * 40 + "'")
        result = self.run_script("state", expected=2)
        self.assertIn("Cannot resolve state target", result.stderr)
        self.assertIn("python scripts/upstream.py fetch", result.stderr)
        self.assertIn("upstream namespace", result.stderr)

    def test_state_names_the_upstream_for_a_missing_selective_port_commit(self):
        self.write_state(self.base)
        path = self.root / "upstream-state.yaml"
        path.write_text(path.read_text().replace("selective_ports: []", f"""selective_ports:
  - upstream_sha: '{'1' * 40}'
    fork_commits: [{self.base}]
    reason: The upstream commit was never fetched into this checkout.
"""))
        result = self.run_script("state", expected=2)
        self.assertIn("Cannot resolve state selective port", result.stderr)
        self.assertIn("python scripts/upstream.py fetch", result.stderr)
        self.assertIn("git fetch --no-tags --no-prune --no-prune-tags --refmap= upstream " + "1" * 40, result.stderr)

    def test_scan_reads_default_ledger_and_registry_from_fork_base(self):
        self.write("next.txt", "next\n")
        self.write("internal/agent/old name.go", "// upstream change\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.write("ports.yaml", f"""version: 1
upstream: example
ports:
  - upstream_sha: {target}
    status: adapted
    fork_commits: [{target}]
    reason: Reviewed in the committed branch.
    remaining: []
""")
        self.commit("record port")
        self.git("rm", "-q", "ports.yaml")
        self.write("internal/agent/old name.go", "// local marker removed\n")
        report = json.loads(self.run_script(
            "scan", "--from", self.base, "--to", target, "--fork-base", "HEAD", "--format", "json").stdout)
        self.assertEqual(report["pending_commits"], [])
        self.assertEqual(report["commits"][0]["port"]["status"], "adapted")
        self.assertEqual(report["divergences"][0]["id"], "keep-budget")
        self.assertEqual(report["fork_head"], self.git("rev-parse", "HEAD").strip())

    def test_explicit_ledger_ref_wins_over_the_working_tree(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.write("ports.yaml", f"""version: 1
upstream: example
ports:
  - upstream_sha: {target}
    status: skipped
    fork_commits: []
    reason: Redundant test merge.
    remaining: []
""")
        self.commit("record decision")
        self.write("ports.yaml", "version: 1\nupstream: example\nports: []\n")
        report = json.loads(self.run_script(
            "scan", "--from", self.base, "--to", target, "--ledger-ref", "HEAD", "--format", "json").stdout)
        self.assertEqual(report["commits"][0]["port"]["status"], "skipped")
        self.run_script("scan", "--from", self.base, "--to", target,
                        "--ledger-ref", "HEAD", "--ledger", "missing.yaml", expected=2)

    def test_state_schema_rejects_unknown_fields_and_short_hashes(self):
        self.write_state(self.base)
        self.run_script("state")
        self.write("upstream-state.yaml", f"""version: 1
upstream: example
checkpoint: {{upstream_sha: {self.base[:8]}, tag: bad, fork_commit: {self.base}}}
target: {{upstream_sha: {self.base}, tag: good}}
unknown: true
""")
        result = self.run_script("state", expected=2)
        self.assertIn("Unknown state fields", result.stderr)

    def test_state_checks_selective_fork_evidence(self):
        self.write_state(self.base)
        path = self.root / "upstream-state.yaml"
        path.write_text(path.read_text().replace("selective_ports: []", f"""selective_ports:
  - upstream_sha: {self.base}
    fork_commits: ['{'0' * 40}']
    reason: Evidence must exist and belong to the selected fork.
"""))
        result = self.run_script("state", expected=2)
        self.assertIn("Cannot resolve", result.stderr)

    def test_state_rejects_a_tag_that_names_another_commit(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.write_state(target)
        # The pin says 1.1.0 names the target; the tag names the checkpoint.
        self.git("tag", "1.1.0", self.base)
        result = self.run_script("state", expected=2)
        self.assertIn("not the pinned commit", result.stderr)
        self.assertIn(target[:12], result.stderr)

    def test_state_prefers_a_namespaced_upstream_tag_over_a_fork_tag(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.write_state(target)
        self.git("tag", "1.1.0", self.base)
        self.git("update-ref", "refs/upstream/tags/1.1.0", target)
        report = json.loads(self.run_script("state", "--format", "json").stdout)
        self.assertEqual(report["target"], target)
        self.assertFalse(any("target.tag" in item and "not a tag in this checkout" in item
                             for item in report["warnings"]))

    def test_state_reports_a_tag_the_checkout_never_fetched(self):
        self.write("next.txt", "next\n")
        self.commit("next")
        target = self.git("rev-parse", "HEAD").strip()
        self.write_state(target)
        report = json.loads(self.run_script("state", "--format", "json").stdout)
        self.assertTrue(any("is not a tag in this checkout" in item for item in report["warnings"]),
                        report["warnings"])
