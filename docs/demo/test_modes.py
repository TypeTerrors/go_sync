"""Check the illustrated README independently of the recorded terminal guides."""

import re
import unittest

from PIL import Image, ImageChops, ImageSequence

from links import ROOT
from modes.scenes import BRANCHES, DURATION, HEIGHT, WIDTH, WORKSPACE

MEDIA = ROOT / "docs/media/modes"


class TestModeIllustrations(unittest.TestCase):
    def test_readme_shows_all_three_before_the_terminal(self):
        readme = (ROOT / "readme.md").read_text()
        images = re.findall(r"^!\[[^\]]+\]\(([^)]+)\)$", readme, re.MULTILINE)
        self.assertEqual(images[:3], [
            "docs/media/modes/solo.gif",
            "docs/media/modes/cascade.gif",
            "docs/media/modes/folder-sync.gif",
        ])
        self.assertIn("docs/media/walkthroughs/a36.gif", images[3:])
        for mode in DURATION:
            self.assertIn(f"](docs/media/modes/{mode}.png)", readme)

    def test_loops_open_with_the_matching_still(self):
        for mode, seconds in DURATION.items():
            with self.subTest(mode=mode), Image.open(MEDIA / f"{mode}.gif") as gif:
                self.assertEqual(gif.size, (WIDTH, HEIGHT))
                self.assertEqual(gif.info["loop"], 0)
                self.assertEqual(gif.info["duration"], 1000)
                with Image.open(MEDIA / f"{mode}.png") as still:
                    self.assertIsNone(ImageChops.difference(gif.convert("RGB"), still).getbbox())
                durations = [frame.info["duration"] for frame in ImageSequence.Iterator(gif)]
                self.assertGreater(len(durations), 1)
                self.assertEqual(sum(durations), 1000 * (seconds + 1))

    def test_pieces_are_received_before_forwarding(self):
        # The Mac feeds two relays. Each relay feeds two more computers.
        mac, top, bottom, *leaves = BRANCHES
        self.assertEqual(len(leaves), 4)
        for parent, child in zip((mac, mac, top, top, bottom, bottom), BRANCHES[1:]):
            self.assertLess(child.arrivals()[0], mac.arrivals()[-1])
            for arrival, delivery in zip(parent.arrivals(), child.arrivals()):
                self.assertLess(arrival, delivery - child.travel)

    def test_desktop_edit_reaches_both_laptops(self):
        # Compare the same line on all three screens before and after saving.
        samples = []
        with Image.open(MEDIA / "folder-sync.gif") as gif:
            elapsed = 0
            for frame in ImageSequence.Iterator(gif):
                elapsed += frame.info["duration"]
                if elapsed > (12600, 14300, 17600)[len(samples)]:
                    samples.append([frame.getpixel((pc.x, pc.y + round(38 * pc.scale)))
                                    for pc in WORKSPACE])
                    if len(samples) == 3:
                        break
        before, saved, synced = samples
        self.assertEqual(before, [before[1]] * 3)
        self.assertNotEqual(before[1], saved[1])
        self.assertEqual(saved, [before[0], synced[1], before[2]])
        self.assertEqual(synced, [saved[1]] * 3)
