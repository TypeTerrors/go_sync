"""No host or container may start from a missing or changed test network."""
import hashlib
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import MagicMock, patch

from peer_lab import Lab
from peer_sources import SourceLab
from plex_delivery import Pair


class PrivateDelivery(unittest.TestCase):
    def test_receiver_identity_required_before_compose(self):
        pair = Pair.__new__(Pair)
        pair.compose = ["docker", "compose"]
        with tempfile.TemporaryDirectory() as root, patch("plex_delivery.run") as run:
            pair.lan = Path(root).resolve() / "lan.json"
            initial = b'{"mode":"named"}'
            pair.lan_digest = hashlib.sha256(initial).digest()
            with self.assertRaises(FileNotFoundError):
                pair.start()
            pair.lan.write_bytes(b'{"mode":"open"}')
            with self.assertRaises(RuntimeError):
                pair.start()
            pair.lan.unlink()
            other = pair.lan.with_name("another")
            other.write_bytes(initial)
            pair.lan.symlink_to(other)
            with self.assertRaises(RuntimeError):
                pair.start()
            run.assert_not_called()

    def test_private_source_requires_stdin_and_explicit_profiles(self):
        with patch.object(Lab, "run") as run, patch.object(Lab, "terminal") as screen, SourceLab(sys.executable) as lab:
            lab.setup(["Mac"])
            lab.run("Mac", "--service")
            args, options = run.call_args
            self.assertNotIn(lab.phrase, args)
            self.assertEqual(options["stdin"], lab.phrase + "\n")
            ui = MagicMock()
            screen.return_value.__enter__.return_value = ui
            with lab.terminal("Mac"):
                ui.wait.assert_called_once_with("Shared network phrase:")
                ui.send.assert_called_once_with(lab.phrase + "\r")
            for command in (args, screen.call_args.args):
                self.assertEqual(command[command.index("--profile")+1], lab.profile("Mac"))
                self.assertEqual(command[command.index("--network")+1], "-")
                self.assertNotIn(lab.phrase, command)
