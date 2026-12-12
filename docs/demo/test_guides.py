"""Regression tests for the guide audit. Run via make check-guides."""
import tempfile
import unittest
from pathlib import Path

from clips import BASE, verify
from controls import differences
from links import ROOT, broken
from PIL import Image


class TestCoverage(unittest.TestCase):
    def test_new_renamed_missing_and_unlinked(self):
        current = {"cli": ["peer", "request", "downloads"]}
        mapping = {"cli": {"peer": "F60", "retired": "F60", "downloads": "Z99"}}
        self.assertEqual(differences(current, mapping, {"F60": {"shared"}}), [
            "cli 'request' has no guide",
            "cli 'retired' no longer appears in source",
            "cli 'downloads' refers to unknown or empty topics 'Z99'",
        ])

    def test_wrong_platform(self):
        errors = differences({"appkit/tabs": ["Activity"]}, {"appkit/tabs": {"Activity": "E03"}},
                             {"E03": {"ubuntu"}})
        self.assertEqual(errors, ["appkit/tabs 'Activity' needs a macos topic"])

    def test_missing_link_and_anchor(self):
        readme = ROOT / "readme.md"
        self.assertTrue(broken(readme, "docs/no-file-xyz.md"))
        self.assertTrue(broken(readme, "docs/walkthroughs/startup.md#missing"))
        self.assertFalse(broken(readme, "docs/walkthroughs/startup.md#a01"))

    def test_mismatched_poster(self):
        with tempfile.TemporaryDirectory() as tmp:
            blank = Path(tmp) / "blank.png"
            Image.new("RGB", (904, 664)).save(blank)
            with self.assertRaisesRegex(AssertionError, "doesn't match"):
                verify(BASE / "a01.gif", blank, 7)

    def test_missing_step(self):
        with self.assertRaises(AssertionError):
            verify(BASE / "a01.gif", BASE / "a01.png", 8)
