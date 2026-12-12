"""Pull-request CI keeps an inner loop and a full ready-for-review gate."""

from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]


class WorkflowTests(unittest.TestCase):
    def workflow(self, name):
        return (ROOT / ".github" / "workflows" / name).read_text(encoding="utf-8")

    def test_tests_on_pr_cancels_stale_runs_and_rechecks_a_ready_draft(self):
        text = self.workflow("tests-on-pr.yaml")
        self.assertIn("ready_for_review", text)
        self.assertIn("cancel-in-progress: true", text)
        self.assertIn("github.event.pull_request.draft", text)
        self.assertIn("needs.plan.outputs.packages", text)

    def test_other_pr_workflows_cancel_stale_runs(self):
        for name in ("upstream-helper.yaml", "security.yaml", "intellij-plugin.yaml", "vscode-plugin.yaml"):
            with self.subTest(workflow=name):
                self.assertIn("cancel-in-progress: true", self.workflow(name))

    def test_expensive_plugin_builds_wait_for_a_ready_draft(self):
        for name in ("intellij-plugin.yaml", "vscode-plugin.yaml", "security.yaml"):
            with self.subTest(workflow=name):
                text = self.workflow(name)
                self.assertIn("ready_for_review", text)
                self.assertIn("github.event.pull_request.draft", text)


if __name__ == "__main__":
    unittest.main()
