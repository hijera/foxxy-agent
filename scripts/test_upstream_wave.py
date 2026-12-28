"""Waves cut an interleaved range into reviewable release-sized pieces."""

import json
import shutil
import subprocess
import unittest

from test_upstream import GitRepoCase
from upstream_wave import numstat_rows, plan_cost_cuts


class WaveTests(GitRepoCase):
    def tagged(self, count, tag=True):
        shas = []
        for number in range(1, count + 1):
            self.write(f"file{number}.txt", f"content {number}\n")
            self.commit(f"change {number}")
            shas.append(self.git("rev-parse", "HEAD").strip())
            if tag:
                self.git("tag", f"v{number}")
        return shas

    def wave(self, *args, expected=0):
        return self.run_script("wave", "--from", self.base, "--to", "HEAD",
                               "--format", "json", *args, expected=expected)

    @unittest.skipUnless(shutil.which("ssh-keygen"), "SSH signing requires ssh-keygen")
    def test_signed_commit_with_signature_display_enabled(self):
        # Keep the temporary signing key out of the worktree and the user's keyring.
        key = self.root / ".git" / "test-key"
        subprocess.run(["ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", str(key)], check=True)
        signers = key.parent / "allowed_signers"
        signers.write_text("test@example.invalid " + key.with_suffix(".pub").read_text(encoding="utf-8"),
                           encoding="utf-8", newline="\n")
        self.git("config", "gpg.format", "ssh")
        self.git("config", "user.signingkey", key.as_posix())
        self.git("config", "gpg.ssh.allowedSignersFile", signers.as_posix())
        self.git("commit", "-q", "--allow-empty", "-S", "-m", "signed release")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("config", "log.showSignature", "true")
        self.assertNotEqual(self.git("log", "-1", "--format=%H").strip(), target)
        scan = json.loads(self.run_script("scan", "--from", self.base, "--to", "HEAD",
                                          "--format", "json").stdout)
        self.assertEqual([item["sha"] for item in scan["commits"]], [target])
        wave = json.loads(self.wave().stdout)
        self.assertEqual(wave["waves"][0]["shas"], [target])

    def test_wave_cuts_at_release_tag_boundaries(self):
        shas = self.tagged(3)
        report = json.loads(self.wave("--max-commits", "2", "--max-tags", "2").stdout)
        self.assertEqual([item["to"] for item in report["waves"]], [shas[1], shas[2]])
        self.assertEqual(report["waves"][0]["tags"], ["v1", "v2"])
        self.assertEqual(report["waves"][0]["commits"], 2)
        self.assertEqual(report["waves"][1]["tags"], ["v3"])
        self.assertEqual(report["waves"][0]["from"], self.base)
        self.assertEqual(report["waves"][1]["from"], shas[1])
        self.assertEqual(report["totals"], {"waves": 2, "commits": 3, "files": 3})
        self.assertFalse(report["tests_executed"])

    def test_wave_respects_a_small_commit_budget_per_tag(self):
        shas = self.tagged(3)
        report = json.loads(self.wave("--max-commits", "1", "--max-tags", "100").stdout)
        self.assertEqual([item["to"] for item in report["waves"]], shas)
        self.assertTrue(all(item["commits"] == 1 for item in report["waves"]))

    def test_wave_cuts_untagged_stretches_and_says_so(self):
        self.tagged(5, tag=False)
        report = json.loads(self.wave("--max-commits", "1", "--max-tags", "100").stdout)
        self.assertEqual([item["commits"] for item in report["waves"]], [3, 2])
        self.assertTrue(any("without a release tag" in item for item in report["warnings"]))

    def test_wave_groups_pull_request_merges_with_their_commits(self):
        self.write("base.txt", "base\n")
        self.commit("trunk")
        trunk = self.git("rev-parse", "--abbrev-ref", "HEAD").strip()
        self.git("checkout", "-qb", "feature")
        self.write("feature.txt", "feature\n")
        self.commit("feature work")
        feature = self.git("rev-parse", "HEAD").strip()
        self.git("checkout", "-q", trunk)
        self.git("merge", "--no-ff", "-m", "Merge pull request #7 from test/feature", "feature")
        merge = self.git("rev-parse", "HEAD").strip()
        report = json.loads(self.wave("--max-commits", "50").stdout)
        pull_requests = report["waves"][0]["pull_requests"]
        self.assertEqual(pull_requests, [{"number": 7, "merge": merge, "commits": [feature]}])
        self.assertEqual(report["waves"][0]["merges"], 1)

    def test_wave_counts_divergence_contacts_and_unreviewed_commits(self):
        shas = self.tagged(1, tag=False)
        self.write("internal/agent/old name.go", "// fork(keep-budget): keep behavior\n// changed\n")
        self.commit("touches a divergence site")
        hot = self.git("rev-parse", "HEAD").strip()
        self.write("ports.yaml", "version: 1\nupstream: example\nports:\n"
                   f"- upstream_sha: {shas[0]}\n  status: skipped\n  fork_commits: []\n"
                   "  reason: Redundant.\n  remaining: []\n")
        report = json.loads(self.wave("--max-commits", "50").stdout)
        wave = report["waves"][0]
        self.assertEqual(wave["divergences"], ["keep-budget"])
        self.assertEqual(wave["commits"], 2)
        self.assertEqual(wave["unreviewed"], 1)
        self.assertEqual(wave["files"], 2)
        self.assertEqual(wave["last_subject"], "touches a divergence site")
        self.assertEqual(wave["shas"][-1], hot)

    def test_wave_rejects_a_nonancestor_range_and_a_small_budget(self):
        self.tagged(1)
        self.wave("--max-commits", "0", expected=2)
        self.run_script("wave", "--from", "HEAD", "--to", self.base, "--format", "json", expected=2)

    def test_wave_ranges_tile_merged_histories_at_usable_checkpoints(self):
        trunk = self.git("rev-parse", "--abbrev-ref", "HEAD").strip()
        self.write("trunk.txt", "trunk\n")
        self.commit("trunk change")
        self.git("tag", "v-trunk")
        self.git("checkout", "-qb", "feature", self.base)
        self.write("feature.txt", "feature\n")
        self.commit("feature change")
        self.git("tag", "v-feature")
        self.git("checkout", "-q", trunk)
        self.git("merge", "--no-ff", "-m", "Merge pull request #8 from test/feature", "feature")
        report = json.loads(self.wave("--max-commits", "1", "--max-tags", "1").stdout)
        covered = set()
        for wave in report["waves"]:
            self.git("merge-base", "--is-ancestor", wave["from"], wave["to"])
            actual = set(self.git("rev-list", wave["from"] + ".." + wave["to"]).splitlines())
            self.assertEqual(set(wave["shas"]), actual)
            self.assertFalse(covered & actual)
            covered.update(actual)
        self.assertEqual(covered, set(self.git("rev-list", self.base + "..HEAD").splitlines()))

    def test_wave_recognizes_a_squash_pull_request(self):
        self.write("feature.txt", "feature\n")
        self.commit("feat: one squash commit (#77)")
        self.git("tag", "v-squash")
        report = json.loads(self.wave("--max-commits", "50").stdout)
        squash = self.git("rev-parse", "HEAD").strip()
        self.assertEqual(report["waves"][0]["pull_requests"], [
            {"number": 77, "merge": squash, "commits": [squash], "squash": True}])

    def test_wave_does_not_double_list_a_squash_commit_inside_a_merge_pr(self):
        trunk = self.git("rev-parse", "--abbrev-ref", "HEAD").strip()
        self.write("trunk.txt", "trunk\n")
        self.commit("trunk change")
        self.git("checkout", "-qb", "feature")
        self.write("feature.txt", "feature\n")
        self.commit("feat: one squash commit (#77)")
        feature = self.git("rev-parse", "HEAD").strip()
        self.git("checkout", "-q", trunk)
        self.git("merge", "--no-ff", "-m", "Merge pull request #42 from test/feature", "feature")
        merge = self.git("rev-parse", "HEAD").strip()
        report = json.loads(self.wave("--max-commits", "50").stdout)
        self.assertEqual(report["waves"][0]["pull_requests"],
                         [{"number": 42, "merge": merge, "commits": [feature]}])

    def test_wave_holds_a_cost_cut_for_the_next_release_tag(self):
        for number in range(1, 4):
            self.write(f"file{number}.txt", f"content {number}\n")
            self.commit(f"change {number}")
        self.git("tag", "v-third")
        report = json.loads(self.wave("--max-files", "1").stdout)
        self.assertEqual(len(report["waves"]), 1)
        wave = report["waves"][0]
        self.assertEqual(wave["tags"], ["v-third"])
        self.assertEqual(wave["commits"], 3)
        self.assertTrue(wave["over_budget"])
        self.assertFalse(any("without a release tag" in item for item in report["warnings"]))

    def test_wave_warns_when_a_cost_cut_has_no_tag_in_reach(self):
        self.tagged(5, tag=False)
        report = json.loads(self.wave("--max-commits", "1", "--max-files", "1").stdout)
        self.assertEqual([item["commits"] for item in report["waves"]], [3, 2])
        self.assertTrue(any("without a release tag" in item for item in report["warnings"]))

    def test_wave_cost_excludes_generated_media_and_flags_an_oversized_pr(self):
        self.write("upstream-policy.yaml", """version: 1
rules:
  - action: manual
    paths: ['docs/assets/**']
    reason: Recapture real fork media.
    cost: false
""")
        self.commit("policy")
        self.base = self.git("rev-parse", "HEAD").strip()
        self.write("one.txt", "one\n")
        self.write("two.txt", "two\n")
        self.write("docs/assets/upstream.png", "not really an image\n")
        self.commit("feat: oversized squash (#78)")
        self.git("tag", "v-large")
        report = json.loads(self.wave("--max-commits", "50", "--max-files", "1").stdout)
        wave = report["waves"][0]
        self.assertEqual(wave["cost"]["files"], 3)
        self.assertEqual(wave["cost"]["review_files"], 2)
        self.assertEqual(wave["cost"]["changed_lines"], 2)
        self.assertTrue(wave["over_budget"])
        self.assertTrue(any("cannot be split" in warning for warning in report["warnings"]))

    def test_wave_budgets_changed_lines_instead_of_guard_contact_count(self):
        for number in range(1, 4):
            self.write(f"file{number}.txt", "first\nsecond\nthird\n")
            self.commit(f"change {number}")
            self.git("tag", f"v{number}")
        report = json.loads(self.wave("--max-tags", "100", "--max-changed-lines", "3").stdout)
        self.assertEqual([item["commits"] for item in report["waves"]], [1, 1, 1])
        self.assertEqual([item["cost"]["changed_lines"] for item in report["waves"]], [3, 3, 3])
        self.assertEqual(report["budgets"]["changed_lines"], 3)

    def test_wave_cost_is_measured_only_at_release_candidates(self):
        ordered = [{"sha": "one", "parents": []}, {"sha": "two", "parents": []},
                   {"sha": "three", "parents": []}]
        calls = []

        def cost(base, target):
            calls.append((base, target))
            return {"review_files": 1, "changed_lines": 1, "conflict_blocks": None, "divergences": []}

        plan_cost_cuts(ordered, {"three": ["v3"]}, {"one", "two", "three"}, "base",
                       60, 5, None, None, None, 1, cost)
        self.assertEqual(calls, [("base", "three")])

    def test_wave_splits_before_crossing_budget_including_untagged_tail(self):
        for number in range(3):
            self.write(f"part{number}", "line\n" * 6)
            self.commit(f"change {number}")
            if number < 2:
                self.git("tag", f"v{number}")
        report = json.loads(self.wave("--max-changed-lines", "10").stdout)
        self.assertEqual([w["cost"]["changed_lines"] for w in report["waves"]], [6, 6, 6])
        self.assertFalse(any(w["over_budget"] for w in report["waves"]))

    def test_wave_respects_cost_exclusions_for_quoted_paths(self):
        self.write("upstream-policy.yaml", """version: 1
rules:
  - action: manual
    paths: ['docs/ru/**']
    reason: Translations.
    cost: false
""")
        self.commit("policy")
        self.base = self.git("rev-parse", "HEAD").strip()
        self.git("config", "core.quotePath", "true")
        self.write("docs/ru/тест.md", "one\ntwo\n")
        self.commit("translation")
        wave = json.loads(self.wave("--max-changed-lines", "1").stdout)["waves"][0]
        self.assertEqual(wave["cost"]["review_files"], 0)
        self.assertEqual(wave["cost"]["changed_lines"], 0)
        self.assertFalse(wave["over_budget"])

    def test_wave_reads_namespaced_upstream_tags_before_fork_tags(self):
        shas = self.tagged(2, tag=False)
        self.git("tag", "v1", self.base)
        self.git("update-ref", "refs/upstream/tags/v1", shas[0])
        self.git("update-ref", "refs/upstream/tags/v2", shas[1])
        report = json.loads(self.wave("--max-tags", "1").stdout)
        self.assertEqual([item["to"] for item in report["waves"]], shas)
        self.assertEqual([item["tags"] for item in report["waves"]], [["v1"], ["v2"]])

    def test_wave_measures_conflicts_against_the_selected_fork_ref(self):
        self.write("internal/agent/old name.go", "upstream\n")
        self.commit("upstream change")
        self.git("tag", "v-conflict")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("checkout", "-q", "--detach", self.base)
        self.write("internal/agent/old name.go", "fork\n")
        self.commit("fork change")
        fork = self.git("rev-parse", "HEAD").strip()
        report = json.loads(self.run_script(
            "wave", "--from", self.base, "--to", target, "--fork-base", fork,
            "--max-conflict-blocks", "1", "--format", "json").stdout)
        self.assertEqual(report["waves"][0]["cost"]["conflict_blocks"], 1)
        self.assertIn("keep-budget", report["waves"][0]["cost"]["divergences"])

    def test_wave_rejects_nonpositive_cost_budgets(self):
        self.tagged(1)
        self.wave("--max-files", "0", expected=2)
        self.wave("--max-conflict-blocks", "0", expected=2)
        self.wave("--max-divergences", "0", expected=2)

    def test_numstat_rows_handle_renames_binary_files_and_literal_arrows(self):
        stats = ("-\t-\t\0old.bin\0new.bin\0"
                 "2\t3\t\0old/name\0new/name\0"
                 "1\t0\tnotes/a => b.txt\0"
                 "3\t1\tline\nbreak\tname\0")
        self.assertEqual(list(numstat_rows(stats)), [
            (5, ("old/name", "new/name")), (1, ("notes/a => b.txt",)),
            (4, ("line\nbreak\tname",))])

    def test_wave_cost_excludes_a_renamed_generated_path(self):
        self.write("upstream-policy.yaml", """version: 1
rules:
  - action: manual
    paths: ['external/ui/chunks/**']
    reason: Generated assets are rebuilt, not merged.
    cost: false
""")
        self.write("external/ui/chunks/app.js", "".join(f"line {number}\n" for number in range(1, 13)))
        self.write("keep.txt", "keep\n")
        self.commit("policy and generated asset")
        self.base = self.git("rev-parse", "HEAD").strip()
        # A rename that also edits content: the row names both sides in one
        # numstat field, and its generated source must keep the edit out of cost.
        self.git("mv", "external/ui/chunks/app.js", "chunks-app.js")
        self.write("chunks-app.js", "line changed\n" + "".join(
            f"line {number}\n" for number in range(2, 13)))
        self.write("keep.txt", "keep changed\n")
        self.commit("move the generated asset out and edit it")
        self.git("tag", "v-renamed")
        report = json.loads(self.wave("--max-commits", "50", "--max-files", "10").stdout)
        cost = report["waves"][0]["cost"]
        # Only `keep.txt` costs its one deletion and one addition. The moved file
        # still counts as a review file (its destination is not gated), while the
        # generated source vetoes the edit it carries: counting it would report 4.
        self.assertEqual(cost["review_files"], 2)
        self.assertEqual(cost["changed_lines"], 2)
