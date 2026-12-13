"""Regression tests for the guide audit. Run via make check-guides."""
import argparse
import tempfile
import unittest
from hashlib import sha256
from pathlib import Path

from clips import BASE, verify
from controls import differences
from links import ROOT, broken
from mac_capture import area, capture_options, load_frames
from PIL import Image


class TestCoverage(unittest.TestCase):
    def test_native_window_capture_excludes_the_display(self):
        self.assertEqual(capture_options(area("window:1234")), ["-o", "-l1234"])
        self.assertEqual(capture_options(area("5,6,700,600")), ["-C", "-R5,6,700,600"])
        for invalid in ("window:", "window:0", "window:-1", "window:1 -C", "window:4294967296"):
            with self.assertRaises(argparse.ArgumentTypeError):
                area(invalid)

    def test_native_import_preserves_pixels_and_rejects_replacements(self):
        self.assertEqual(area("10,20,820,740"), "10,20,820,740")
        for invalid in ("-i", "0,0,10,10", "0,0,8192,6000"):
            with self.assertRaises(argparse.ArgumentTypeError):
                area(invalid)
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            images = [Image.new("RGB", (750, 620), "red"), Image.new("RGB", (920, 700), "blue")]
            steps = []
            for index, im in enumerate(images):
                path = root / f"frame-{index:02d}.png"
                im.save(path)
                steps.append({"sha256": sha256(path.read_bytes()).hexdigest()})
            frames = load_frames(root, {"steps": steps})
            self.assertEqual([f.size for f in frames], [(920, 700)]*2)
            self.assertEqual(frames[0].crop((85, 40, 835, 660)).tobytes(), images[0].tobytes())
            path.write_bytes(b"changed")
            with self.assertRaisesRegex(ValueError, "changed screenshot"):
                load_frames(root, {"steps": steps})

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
