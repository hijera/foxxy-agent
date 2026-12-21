"""End-to-end state, resume and evidence-gated wave closure."""

import json
from pathlib import Path
import subprocess
import sys
from types import SimpleNamespace
from unittest.mock import patch

from test_upstream import GitRepoCase, SCRIPT
import upstream


class CampaignTests(GitRepoCase):
    def at(self, root, *args, expected=0):
        result = subprocess.run([sys.executable, str(SCRIPT), "--repo", str(root), *args],
                                capture_output=True, text=True, encoding="utf-8")
        self.assertEqual(result.returncode, expected, result.stderr)
        return result

    def state_and_ledger(self, target, fork_commit=None):
        self.write("ports.yaml", "version: 1\nupstream: example\nports: []\n")
        self.write("upstream-state.yaml", f"""version: 1
upstream: example
checkpoint:
  upstream_sha: {self.base}
  tag: v-base
  fork_commit: {fork_commit or target}
target:
  upstream_sha: {target}
  tag: v-target
selective_ports: []
""")

    def prepare_wave(self, target, name="test"):
        fork_base = self.git("rev-parse", "HEAD").strip()
        result = json.loads(self.run_script(
            "prepare", "--wave", name, "--from", self.base, "--to", target,
            "--fork-base", fork_base, "--worktree", "wave", "--format", "json").stdout)
        return self.root / "wave", result, fork_base

    def verification(self, root, base, target, head):
        (root / "verification.json").write_text(json.dumps({
            "command": "verify-wave", "level": "full", "tests_executed": True,
            "tracked_tree_verified": True,
            "result": "passed", "base": base, "target": target, "fork_head": head,
            "commands": [{"command": ["make", "test"], "status": "passed"}],
        }), encoding="utf-8")

    def fill_draft(self, root, fork_commit):
        path = root / "reviewed.json"
        entries = json.loads(path.read_text())
        for entry in entries:
            if not entry["status"]:
                entry.update({"status": "adapted", "fork_commits": [fork_commit],
                              "reason": "Upstream implementation and adapted tests reviewed.", "remaining": []})
        path.write_text(json.dumps(entries), encoding="utf-8")

    def test_status_resume_draft_and_close_wave(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "v-target")
        self.state_and_ledger(target)
        self.commit("fork base")
        wave, prepared, _ = self.prepare_wave(target)
        status = json.loads(self.run_script("status", "--worktree", "wave", "--format", "json").stdout)
        self.assertEqual(status["unreviewed_or_open"], 1)
        self.assertEqual(status["wave"]["remaining_commits"], 1)
        before = self.git("status", "--porcelain")
        resumed = json.loads(self.run_script("resume", "--worktree", "wave", "--format", "json").stdout)
        self.assertEqual(resumed["base"], self.base)
        self.assertEqual(resumed["target"], target)
        steps = [" ".join(command) for command in resumed["next_commands"]]
        self.assertTrue(any("--draft reviewed.json" in step for step in steps), steps)
        verify = next(step for step in steps if "verify-wave" in step)
        self.assertIn("--format json", verify)
        self.assertIn("--output verification.json", verify)
        closing = [step for step in steps if "close-wave" in step and "--decisions" in step]
        self.assertEqual(len(closing), 2, steps)  # the dry run and the real close
        for step in closing:
            self.assertIn("--decisions reviewed.json", step)
            self.assertIn("--verification verification.json", step)
        self.assertEqual(self.git("status", "--porcelain"), before)
        draft = json.loads(self.at(wave, "close-wave", "--draft", "reviewed.json", "--format", "json").stdout)
        self.assertTrue(Path(draft["draft"]).is_file())
        (wave / "ported.txt").write_text("ported\n", encoding="utf-8")
        subprocess.run(["git", "-C", str(wave), "add", "ported.txt"], check=True)
        subprocess.run(["git", "-C", str(wave), "commit", "-qm", "ported wave"], check=True)
        head = subprocess.check_output(["git", "-C", str(wave), "rev-parse", "HEAD"], text=True).strip()
        self.verification(wave, self.base, target, head)
        self.fill_draft(wave, head)
        dry = json.loads(self.at(
            wave, "close-wave", "--decisions", "reviewed.json", "--verification", "verification.json",
            "--dry-run", "--format", "json").stdout)
        self.assertEqual(dry["changed"], 1)
        self.assertIn("upstream_sha: " + self.base, (wave / "upstream-state.yaml").read_text())
        closed = json.loads(self.at(
            wave, "close-wave", "--decisions", "reviewed.json", "--verification", "verification.json",
            "--format", "json").stdout)
        self.assertEqual(closed["verification_result"], "passed")
        self.assertFalse(closed["tests_executed"])
        state = (wave / "upstream-state.yaml").read_text()
        self.assertIn("upstream_sha: " + target, state)
        self.assertIn("fork_commit: " + head, state)
        complete = json.loads(self.at(wave, "status", "--format", "json").stdout)
        self.assertTrue(complete["complete"])
        self.assertEqual(complete["unreviewed_or_open"], 0)

    def test_campaign_executes_guards_and_closes_with_generated_evidence(self):
        guarded_path = "internal/agent/old name.go"
        fork_behavior = (self.root / guarded_path).read_text(encoding="utf-8")
        self.git("tag", "v-base")
        self.write("source.txt", "upstream feature\n")
        self.commit("upstream feature (#123)")
        feature = self.git("rev-parse", "HEAD").strip()
        self.write(guarded_path, "// upstream behavior\n")
        self.commit("upstream changes guarded behavior")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "v-target")
        self.git("checkout", "-qb", "fork", self.base)
        self.state_and_ledger(target, fork_commit=self.base)
        guard = ("from pathlib import Path; "
                 f"assert Path('old name.go').read_text(encoding='utf-8') == {fork_behavior!r}; "
                 "print('fork behavior verified')")
        self.write("upstream-guards.yaml", json.dumps({"version": 1, "guards": [{
            "id": "keep-budget", "commands": [{"command": [sys.executable, "-c", guard],
                                              "cwd": "internal/agent", "reason": "Check fork behavior"}],
        }]}))
        self.commit("configure the fork campaign")

        state = json.loads(self.run_script("state", "--format", "json").stdout)
        self.assertEqual((state["base"], state["target"]), (self.base, target))
        plan = json.loads(self.run_script("wave", "--from", state["base"], "--to", state["target"],
                                          "--max-files", "2", "--format", "json").stdout)
        self.assertEqual(len(plan["waves"]), 1)
        self.assertEqual(plan["waves"][0]["shas"], [feature, target])
        self.assertEqual(plan["waves"][0]["pull_requests"][0]["number"], 123)
        wave, _, _ = self.prepare_wave(plan["waves"][0]["to"], name="full-campaign")
        resumed = json.loads(self.at(wave, "resume", "--format", "json").stdout)
        self.assertEqual(resumed["pending_commits"], [feature, target])

        applied = json.loads(self.at(wave, "apply", "--from", resumed["base"], "--to", resumed["target"],
                                     "--format", "json").stdout)
        self.assertEqual([item["path"] for item in applied["applied"]], ["source.txt"])
        self.assertEqual([(item["path"], item["reason"]) for item in applied["skipped"]],
                         [(guarded_path, "divergence")])
        self.assertEqual((wave / guarded_path).read_text(encoding="utf-8"), fork_behavior)
        upstream.git(wave, "add", "source.txt")
        upstream.git(wave, "commit", "-qm", "port the feature and preserve fork behavior")
        head = upstream.git(wave, "rev-parse", "HEAD").strip()
        equivalent = json.loads(self.at(wave, "equivalence", "--commit", feature, "--format", "json").stdout)
        self.assertEqual(equivalent["recommendation"], "identical_upstream")
        self.at(wave, "close-wave", "--draft", "reviewed.json")
        self.fill_draft(wave, head)

        def verify(output, fail_lint=False):
            def run(command, **kwargs):
                # The fixture has no Go build. Run its configured guard unchanged.
                if command[0] in {"go", "make"}:
                    status = int(fail_lint and command == ["make", "lint"])
                    command = [sys.executable, "-c", f"raise SystemExit({status})"]
                return subprocess.run(command, **kwargs)

            argv = [str(SCRIPT), "--repo", str(wave), "verify-wave", "--level", "full", "--run",
                    "--format", "json", "--output", output]
            with patch.object(sys, "argv", argv), patch("upstream_verify.subprocess", SimpleNamespace(run=run)):
                self.assertEqual(upstream.main(), int(fail_lint))
            return json.loads((wave / output).read_text(encoding="utf-8"))

        failed = verify("failed.json", fail_lint=True)
        self.assertEqual(failed["result"], "failed")
        self.assertEqual([item["command"] for item in failed["commands"] if item["status"] == "failed"],
                         [["make", "lint"]])
        rejected = self.at(wave, "close-wave", "--decisions", "reviewed.json", "--verification", "failed.json",
                           expected=2)
        self.assertIn("requires a passed full verify-wave report", rejected.stderr)
        still_open = json.loads(self.at(wave, "status", "--format", "json").stdout)
        self.assertEqual(still_open["unreviewed_or_open"], 2)

        verified = verify("verification.json")
        self.assertEqual(verified["result"], "passed")
        self.assertEqual(verified["fork_head"], head)
        self.assertTrue(verified["tracked_tree_verified"])
        self.assertIn("fork behavior verified", [item["output"].strip() for item in verified["commands"]])
        closed = json.loads(self.at(wave, "close-wave", "--decisions", "reviewed.json",
                                    "--verification", "verification.json", "--format", "json").stdout)
        self.assertEqual(closed["changed"], 2)
        self.assertEqual(closed["checkpoint"]["upstream_sha"], target)
        self.assertTrue(json.loads(self.at(wave, "status", "--format", "json").stdout)["complete"])

    def test_status_markdown_reports_the_prepared_wave(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        self.state_and_ledger(target)
        self.commit("fork base")
        wave, _, _ = self.prepare_wave(target)
        result = self.run_script("status", "--worktree", "wave")
        self.assertIn(str(wave.resolve()), result.stdout)
        self.assertIn("manifest.json", result.stdout)
        self.assertIn("Dirty: `false`", result.stdout)
        self.assertIn("Pending commits: `1`", result.stdout)
        self.assertIn("## Next commands", result.stdout)
        self.assertIn("close-wave", result.stdout)

    def test_status_degrades_a_missing_worktree_into_a_wave_error(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        self.state_and_ledger(target)
        report = json.loads(self.run_script(
            "status", "--worktree", "does-not-exist", "--format", "json").stdout)
        self.assertIn("does not exist", report["wave_error"])
        self.assertEqual(report["unreviewed_or_open"], 1)
        self.assertFalse(report["complete"])
        markdown = self.run_script("status", "--worktree", "does-not-exist")
        self.assertIn("does not exist", markdown.stdout)

    def test_resume_names_a_wave_base_that_left_the_worktree_history(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        self.state_and_ledger(target)
        self.commit("fork base")
        wave, _, _ = self.prepare_wave(target)
        subprocess.run(["git", "-C", str(wave), "checkout", "-q", "--orphan", "moved"], check=True)
        subprocess.run(["git", "-C", str(wave), "commit", "-qm", "moved"], check=True)
        result = self.run_script("resume", "--worktree", "wave", expected=2)
        self.assertIn("not an ancestor of the worktree HEAD", result.stderr)

    def test_status_wave_counts_follow_the_ledger_flag(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "v-target")
        self.state_and_ledger(target)
        self.commit("fork base")
        fork_base = self.git("rev-parse", "HEAD").strip()
        wave, _, _ = self.prepare_wave(target)
        recorded = (f"version: 1\nupstream: example\nports:\n"
                    f"  - upstream_sha: {target}\n"
                    "    status: adapted\n"
                    f"    fork_commits: [{fork_base}]\n"
                    "    reason: Upstream implementation and adapted tests reviewed.\n"
                    "    remaining: []\n")
        # The campaign-level ledger and the prepared wave's must be the same file
        # when --ledger names a non-default path.
        self.write("custom-ports.yaml", recorded)
        (wave / "custom-ports.yaml").write_text(recorded, encoding="utf-8", newline="\n")
        default = json.loads(self.run_script("status", "--worktree", "wave", "--format", "json").stdout)
        self.assertEqual(default["wave"]["remaining_commits"], 1)
        custom = json.loads(self.run_script(
            "status", "--worktree", "wave", "--ledger", "custom-ports.yaml", "--format", "json").stdout)
        self.assertEqual(custom["unreviewed_or_open"], 0)
        self.assertEqual(custom["wave"]["remaining_commits"], 0)

    def test_close_wave_refuses_an_unfinished_draft_without_writes(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "v-target")
        self.state_and_ledger(target)
        self.commit("fork base")
        wave, _, _ = self.prepare_wave(target)
        self.at(wave, "close-wave", "--draft", "reviewed.json")
        head = subprocess.check_output(["git", "-C", str(wave), "rev-parse", "HEAD"], text=True).strip()
        self.verification(wave, self.base, target, head)
        ledger_before = (wave / "ports.yaml").read_bytes()
        state_before = (wave / "upstream-state.yaml").read_bytes()
        result = self.at(wave, "close-wave", "--decisions", "reviewed.json",
                         "--verification", "verification.json", expected=2)
        self.assertIn("Fill every draft status", result.stderr)
        self.assertEqual((wave / "ports.yaml").read_bytes(), ledger_before)
        self.assertEqual((wave / "upstream-state.yaml").read_bytes(), state_before)

    def test_close_wave_rejects_verification_from_another_head(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "v-target")
        self.state_and_ledger(target)
        self.commit("fork base")
        wave, _, _ = self.prepare_wave(target)
        self.at(wave, "close-wave", "--draft", "reviewed.json")
        head = subprocess.check_output(["git", "-C", str(wave), "rev-parse", "HEAD"], text=True).strip()
        self.fill_draft(wave, head)
        self.verification(wave, self.base, target, self.base)
        result = self.at(wave, "close-wave", "--decisions", "reviewed.json",
                         "--verification", "verification.json", expected=2)
        self.assertIn("current HEAD", result.stderr)

    def test_close_wave_refuses_an_untagged_wave_target_before_any_write(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        mid = self.git("rev-parse", "HEAD").strip()
        self.write("more.txt", "more\n")
        self.commit("more")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "v-target")
        self.state_and_ledger(target)
        self.commit("fork base")
        prepared = json.loads(self.run_script(
            "prepare", "--wave", "mid", "--from", self.base, "--to", mid,
            "--fork-base", self.git("rev-parse", "HEAD").strip(),
            "--worktree", "wave", "--format", "json").stdout)
        wave = self.root / "wave"
        self.at(wave, "close-wave", "--draft", "reviewed.json")
        head = subprocess.check_output(["git", "-C", str(wave), "rev-parse", "HEAD"], text=True).strip()
        self.fill_draft(wave, head)
        self.verification(wave, self.base, mid, head)
        ledger_before = (wave / "ports.yaml").read_bytes()
        state_before = (wave / "upstream-state.yaml").read_bytes()
        # The dry run must refuse what the real close refuses, or it reports a
        # success the operator cannot act on.
        dry = self.at(wave, "close-wave", "--decisions", "reviewed.json",
                      "--verification", "verification.json", "--dry-run", expected=2)
        self.assertIn("not exactly tagged", dry.stderr)
        result = self.at(wave, "close-wave", "--decisions", "reviewed.json",
                         "--verification", "verification.json", expected=2)
        self.assertIn("not exactly tagged", result.stderr)
        self.assertEqual((wave / "ports.yaml").read_bytes(), ledger_before)
        self.assertEqual((wave / "upstream-state.yaml").read_bytes(), state_before)

    def test_close_wave_advances_an_intermediate_tagged_checkpoint(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        mid = self.git("rev-parse", "HEAD").strip()
        self.git("update-ref", "refs/upstream/tags/v-mid", "HEAD")
        self.git("tag", "aaa-fork", mid)
        self.write("more.txt", "more\n")
        self.commit("more")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("update-ref", "refs/upstream/tags/v-target", "HEAD")
        self.state_and_ledger(target)
        self.commit("fork base")
        self.run_script("prepare", "--wave", "mid", "--from", self.base, "--to", mid,
                        "--fork-base", self.git("rev-parse", "HEAD").strip(),
                        "--worktree", "wave", "--format", "json")
        wave = self.root / "wave"
        self.at(wave, "close-wave", "--draft", "reviewed.json")
        head = subprocess.check_output(["git", "-C", str(wave), "rev-parse", "HEAD"], text=True).strip()
        self.fill_draft(wave, head)
        self.verification(wave, self.base, mid, head)
        self.at(wave, "close-wave", "--decisions", "reviewed.json",
                "--verification", "verification.json", "--format", "json")
        state = (wave / "upstream-state.yaml").read_text()
        self.assertIn("upstream_sha: " + mid, state)
        self.assertIn("tag: v-mid", state)

    def test_close_wave_automatically_records_a_redundant_merge(self):
        trunk = self.git("rev-parse", "--abbrev-ref", "HEAD").strip()
        self.write("trunk.txt", "trunk\n")
        self.commit("trunk change")
        self.git("checkout", "-qb", "feature")
        self.write("feature.txt", "feature\n")
        self.commit("feature change")
        self.git("checkout", "-q", trunk)
        self.git("merge", "--no-ff", "-m", "Merge pull request #4 from test/feature", "feature")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "v-target")
        self.state_and_ledger(target)
        self.commit("fork base")
        wave, _, _ = self.prepare_wave(target)
        self.at(wave, "close-wave", "--draft", "reviewed.json")
        (wave / "ported.txt").write_text("ported\n", encoding="utf-8")
        subprocess.run(["git", "-C", str(wave), "add", "ported.txt"], check=True)
        subprocess.run(["git", "-C", str(wave), "commit", "-qm", "ported wave"], check=True)
        head = subprocess.check_output(["git", "-C", str(wave), "rev-parse", "HEAD"], text=True).strip()
        self.fill_draft(wave, head)
        decision_path = wave / "reviewed.json"
        decisions = json.loads(decision_path.read_text())
        decision_path.write_text(json.dumps([entry for entry in decisions if entry["upstream_sha"] != target]))
        self.verification(wave, self.base, target, head)
        closed = json.loads(self.at(
            wave, "close-wave", "--decisions", "reviewed.json", "--verification", "verification.json",
            "--dry-run", "--format", "json").stdout)
        self.assertEqual(closed["changed"], 3)
        automatic = next(entry for entry in closed["entries"] if entry["upstream_sha"] == target)
        self.assertEqual(automatic["status"], "skipped")
        self.assertIn("Redundant merge", automatic["reason"])

    def test_close_wave_requires_review_of_merge_only_changes(self):
        trunk = self.git("rev-parse", "--abbrev-ref", "HEAD").strip()
        self.write("trunk.txt", "trunk\n")
        self.commit("trunk change")
        self.git("checkout", "-qb", "feature")
        self.write("feature.txt", "feature\n")
        self.commit("feature change")
        self.git("checkout", "-q", trunk)
        self.git("merge", "--no-ff", "--no-commit", "feature")
        self.write("merge-only.txt", "only in merge\n")
        self.commit("merge feature with an independent change")
        target = self.git("rev-parse", "HEAD").strip()
        self.git("tag", "v-target")
        self.state_and_ledger(target)
        self.commit("fork base")
        wave, _, head = self.prepare_wave(target)
        self.at(wave, "close-wave", "--draft", "reviewed.json")
        reviewed = wave / "reviewed.json"
        entries = json.loads(reviewed.read_text(encoding="utf-8"))
        merge = next(entry for entry in entries if entry["upstream_sha"] == target)
        self.assertEqual(merge["status"], "")
        self.fill_draft(wave, head)
        entries = json.loads(reviewed.read_text(encoding="utf-8"))
        reviewed.write_text(json.dumps([entry for entry in entries if entry["upstream_sha"] != target]),
                            encoding="utf-8")
        self.verification(wave, self.base, target, head)
        result = self.at(wave, "close-wave", "--decisions", "reviewed.json",
                         "--verification", "verification.json", expected=2)
        self.assertIn("Wave has unreviewed commits", result.stderr)
        self.assertIn(target, result.stderr)

    def test_close_wave_refuses_a_pinned_tag_that_names_another_commit(self):
        self.write("source.txt", "upstream\n")
        self.commit("upstream change")
        target = self.git("rev-parse", "HEAD").strip()
        self.state_and_ledger(target)
        self.commit("fork base")
        wave, _, _ = self.prepare_wave(target)
        self.at(wave, "close-wave", "--draft", "reviewed.json")
        head = subprocess.check_output(["git", "-C", str(wave), "rev-parse", "HEAD"], text=True).strip()
        self.fill_draft(wave, head)
        self.verification(wave, self.base, target, head)
        # The pin claims v-target names the target; the tag names the checkpoint.
        subprocess.run(["git", "-C", str(wave), "tag", "v-target", self.base], check=True)
        ledger_before = (wave / "ports.yaml").read_bytes()
        state_before = (wave / "upstream-state.yaml").read_bytes()
        result = self.at(wave, "close-wave", "--decisions", "reviewed.json",
                         "--verification", "verification.json", expected=2)
        self.assertIn("not the wave target", result.stderr)
        self.assertEqual((wave / "ports.yaml").read_bytes(), ledger_before)
        self.assertEqual((wave / "upstream-state.yaml").read_bytes(), state_before)
