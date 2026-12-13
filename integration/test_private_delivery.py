"""No host or container may start from a missing or changed test network."""
import argparse
import hashlib
import io
import sys
import tempfile
import unittest
from contextlib import redirect_stderr
from pathlib import Path
from unittest.mock import MagicMock, patch

from peer_lab import Lab
from peer_sources import SourceLab
from plex_delivery import MOVIE, Pair, final_only, trial_args, upgrade_version
from plex_lan import NativePair


class PrivateDelivery(unittest.TestCase):
    def test_native_trial_requires_both_interfaces_before_preflight(self):
        origin = ["--origin-interface", "en0"]
        receiver = ["--receiver-interface", "eth1"]
        for flags in ([], origin, receiver, [*origin, "--receiver-interface", ""],
                      [*receiver, "--origin-interface", "  "]):
            with self.subTest(flags=flags):
                stderr = io.StringIO()
                with redirect_stderr(stderr), self.assertRaises(SystemExit) as err:
                    trial_args(argparse.ArgumentParser(), NativePair, ["image", "plex", *flags])
                self.assertEqual(err.exception.code, 2)
                self.assertIn("interface", stderr.getvalue().split("error: ")[-1])
        native = trial_args(argparse.ArgumentParser(), NativePair, ["image", "plex", *origin, *receiver])
        self.assertEqual((native.origin_interface, native.receiver_interface), ("en0", "eth1"))
        bridge = trial_args(argparse.ArgumentParser(), Pair, ["image", "plex"])
        self.assertEqual((bridge.origin_interface, bridge.receiver_interface), ("eth0", "eth0"))

    def test_upgrade_is_confined_to_one_disposable_bridge(self):
        old = "GoSync dev-prev (commit " + "a" * 40 + ")"
        new = "GoSync dev-next (commit " + "b" * 40 + ")"
        for network, iface in ((None, "eth0"), ("host", "en0"), ("private", None)):
            with patch("plex_delivery.run") as run, self.assertRaises(ValueError):
                upgrade_version("old", new, network, iface)
            run.assert_not_called()
        with patch("plex_delivery.run", return_value="false") as run, self.assertRaises(ValueError):
            upgrade_version("old", new, "host", "eth0")
        self.assertEqual(run.call_count, 1)
        for bad in (new, "GoSync dev (commit unknown)", "other"):
            with patch("plex_delivery.run", side_effect=["true", bad]), self.assertRaises(ValueError):
                upgrade_version("old", new, "internal", "eth0")
        with patch("plex_delivery.run", side_effect=["true", old]), self.assertRaises(ValueError):
            upgrade_version("old", "GoSync dev (commit unknown)", "internal", "eth0")
        with patch("plex_delivery.run", side_effect=["true", old]) as run:
            self.assertEqual(upgrade_version("old", new, "internal", "eth0"), old)
        self.assertIn("--network=none", run.call_args.args)
        self.assertIn("--pull=never", run.call_args.args)

    @unittest.skipUnless(sys.platform == "linux", "Linux receiver filesystem events")
    def test_detects_visible_partial_between_scans(self):
        with tempfile.TemporaryDirectory() as tmp:
            library = Path(tmp) / "library"
            library.mkdir()
            target = library / MOVIE
            stage = Path(tmp) / "staging"
            stage.write_bytes(b"verified bytes")
            with self.assertRaises(AssertionError), final_only(library, MOVIE):
                target.write_bytes(b"partial")
                target.unlink()
                stage.rename(target)
            target.rename(stage)
            with final_only(library, MOVIE):
                stage.rename(target)

    def test_preserve_redirected_downloads_and_broken_links(self):
        pair = Pair.__new__(Pair)
        with tempfile.TemporaryDirectory() as tmp:
            pair.root = Path(tmp).resolve()
            origin = pair.root / "origin"
            origin.mkdir()
            elsewhere = pair.root / "elsewhere"
            (elsewhere / "GoSync").mkdir(parents=True)
            (origin / "Downloads").symlink_to(elsewhere)
            original = elsewhere / "GoSync" / MOVIE
            original.write_bytes(b"existing")
            with self.assertRaises(AssertionError):
                pair.verify_and_remove(MOVIE, "/origin/Downloads/GoSync/" + MOVIE, hashlib.sha256(b"existing").digest())
            self.assertEqual(original.read_bytes(), b"existing")
            dangling = origin / "unexpected"
            dangling.symlink_to(origin / "absent")
            self.assertFalse(pair.absent(dangling))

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
