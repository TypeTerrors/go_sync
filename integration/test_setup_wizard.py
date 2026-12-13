"""The Saved screen shows a shell command that may wrap on macOS."""

import unittest
from pathlib import Path

from setup_wizard import saved_command


class SavedCommandTests(unittest.TestCase):
    def test_home_with_shell_metacharacters_and_space_in_profile(self):
        home = Path("/tmp/Ada's Lab")
        profile = "Library/Application Support/gosync/profile-2"
        for joiner in (" ", " \\\n    "):
            with self.subTest(wrapped=joiner != " "):
                screen = f'  Saved\n  gosync --mode=terminal{joiner}--profile "$HOME"/\'{profile}\'\n'
                self.assertEqual(
                    saved_command(screen, home),
                    ["gosync", "--mode=terminal", "--profile", str(home / profile)],
                )

    def test_rejects_missing_or_truncated_command(self):
        for screen in ("Saved", "Saved\ngosync --service \\\n"):
            with self.subTest(screen=screen), self.assertRaises(AssertionError):
                saved_command(screen, Path("/tmp/Lab"))
