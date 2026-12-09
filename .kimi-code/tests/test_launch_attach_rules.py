import importlib.util
import os
from pathlib import Path
import tempfile
import unittest


class LaunchAttachRulesTest(unittest.TestCase):
    def test_only_the_trusted_checkout_executes(self):
        with tempfile.TemporaryDirectory() as tmp, tempfile.TemporaryDirectory() as other:
            root = Path(tmp)
            adapter = root / ".kimi-code" / "hooks" / "attach_rules.py"
            adapter.parent.mkdir(parents=True)
            marker = root / "executed"
            adapter.write_text(f"from pathlib import Path\nPath(r'{marker}').touch()\n")
            spec = importlib.util.spec_from_file_location(
                "launch_attach_rules",
                Path(__file__).parents[1] / "hooks" / "launch_attach_rules.py",
            )
            module = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(module)
            module.TRUSTED_CHECKOUT = root
            previous = Path.cwd()
            try:
                os.chdir(other)
                module.main()
                self.assertFalse(marker.exists())
                os.chdir(root)
                module.main()
                self.assertTrue(marker.exists())
            finally:
                os.chdir(previous)


if __name__ == "__main__":
    unittest.main()
