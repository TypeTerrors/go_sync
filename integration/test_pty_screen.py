"""A real terminal returns to the previous shell after Bubble Tea exits."""
import unittest

import pyte

from pty_screen import TerminalScreen


class AlternateScreenTest(unittest.TestCase):
    def test_restore_after_repeated_entries(self):
        screen = TerminalScreen(96, 28)
        stream = pyte.Stream(screen)
        stream.feed("Atlas $ gosync tui\r\n")
        for _ in range(2):
            stream.feed("\x1b[?1049h")
            self.assertFalse("".join(screen.display).strip())
            stream.feed("\x1b[2J\x1b[HTransfer Manager\r\nFile list")
            self.assertNotIn("Atlas", "".join(screen.display))
            stream.feed("\x1b[?1049l")
            self.assertEqual("".join(screen.display).strip(), "Atlas $ gosync tui")
        stream.feed("Atlas $ ")
        self.assertEqual(screen.display[1].rstrip(), "Atlas $")

    def test_resize_while_attached(self):
        screen = TerminalScreen(80, 24)
        stream = pyte.Stream(screen)
        stream.feed("shell\x1b[?1049happ")
        screen.resize(lines=28, columns=96)
        stream.feed("\x1b[?1049l again")
        self.assertEqual(len(screen.display), 28)
        self.assertEqual(len(screen.display[0]), 96)
        self.assertEqual(screen.display[0].strip(), "shell again")


if __name__ == "__main__":
    unittest.main()
