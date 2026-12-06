"""Run with python -m unittest discover -s sandbox -p test_helper.py.

Descriptor-relative filesystem tests require Linux; path validation runs anywhere.
The production helper is only executed inside a Linux container.
"""
import importlib.util
import os
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("sandbox_helper", Path(__file__).with_name("helper.py"))
helper = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helper)


class PathPolicy(unittest.TestCase):
    def test_rejects_host_and_traversal_paths(self):
        for path in ("/etc/passwd", "C:\\Users\\x", "../x", "/workspace/../x", "/inputs/../x", "x:y", "a//b"):
            with self.subTest(path=path), self.assertRaises(ValueError):
                helper.components(path)

    def test_input_read_only(self):
        self.assertEqual(helper.components("report.md"), ("workspace", ["report.md"]))
        self.assertEqual(helper.components("/inputs/data/prices.csv"), ("inputs", ["data", "prices.csv"]))
        with self.assertRaises(ValueError):
            helper.components("/inputs/data/prices.csv", write=True)


@unittest.skipUnless(os.name == "posix", "requires Linux descriptor-relative I/O")
class FilePolicy(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.old_roots = helper.ROOTS
        helper.ROOTS = {k: str(self.root / k) for k in ("workspace", "inputs")}
        self.addCleanup(setattr, helper, "ROOTS", self.old_roots)
        for path in helper.ROOTS.values():
            Path(path).mkdir()

    def test_roundtrip_edit_glob_grep_export(self):
        helper.dispatch("write", {"FilePath": "report.md", "Content": "alpha\nbeta"})
        helper.dispatch("edit", {"FilePath": "report.md", "OldString": "beta", "NewString": "gamma"})
        self.assertEqual(helper.dispatch("read", {"FilePath": "report.md"})["Content"], "alpha\ngamma")
        self.assertEqual(len(helper.dispatch("glob", {"Pattern": "*.md"})), 1)
        self.assertEqual(helper.dispatch("grep", {"Pattern": "gamma"})[0]["Line"], 2)
        self.assertEqual(helper.dispatch("export", None)[0]["path"], "report.md")

    def test_refuses_symlink_hardlink_and_fifo(self):
        outside = self.root / "outside"
        outside.write_text("private")
        workspace = self.root / "workspace"
        (workspace / "symlink").symlink_to(outside)
        os.link(outside, workspace / "hardlink")
        os.mkfifo(workspace / "pipe")
        for name in ("symlink", "hardlink", "pipe"):
            with self.subTest(name=name), self.assertRaises((ValueError, OSError)):
                helper.dispatch("read", {"FilePath": name})
            with self.subTest(name=name), self.assertRaises((ValueError, OSError)):
                helper.dispatch("write", {"FilePath": name, "Content": "bad"})
        self.assertEqual(outside.read_text(), "private")
        with self.assertRaises(ValueError):
            helper.dispatch("export", None)

    def test_rejects_symlink_parent_for_new_file(self):
        (self.root / "workspace" / "escape").symlink_to(self.root / "inputs", target_is_directory=True)
        with self.assertRaises(OSError):
            helper.dispatch("write", {"FilePath": "escape/new.txt", "Content": "bad"})
        self.assertFalse((self.root / "inputs" / "new.txt").exists())


if __name__ == "__main__":
    unittest.main()
