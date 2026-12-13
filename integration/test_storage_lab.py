"""Verify the storage harness refuses ambiguous launches before exec."""
import json
import os
import sys
import unittest
from unittest.mock import patch

from peer_lab import Lab
from storage_lab import StorageLab


class StorageProfiles(unittest.TestCase):
    def setUp(self):
        # No external process, network discovery or real peer is needed.
        self.lab = StorageLab(sys.executable)
        self.addCleanup(self.lab.temp.cleanup)
        self.addCleanup(self.lab.feed.close)
        self.name = "Atlas"
        self.lab.ports[self.name] = 12001
        self.profile = self.lab.profile(self.name)
        self.identity = self.profile / "group/identity"
        self.identity.mkdir(parents=True)
        for file in ("ca.pem", "peer.pem", "peer-key.pem"):
            (self.identity / file).write_text(file)
        self.lab.identities[self.name] = self.lab._identity(self.name)
        self.reply = {"profile": str(self.profile), "state_dir": str(self.profile / "state"),
                      "running": True, "discovery": False, "insecure": False, "group": "fixture"}
        run = patch.object(Lab, "run")
        self.run = run.start()
        self.addCleanup(run.stop)
        self.run.return_value.stdout = json.dumps(self.reply)

    def test_explicit_for_host_restart_status_edit_stop_and_terminal(self):
        self.lab.start(self.name, incoming=self.lab.home(self.name) / "Inbox")
        self.lab.command(self.name, "destinations", "list")
        self.lab.downloads(self.name, "stop")
        with patch.object(Lab, "terminal") as terminal:
            self.lab.terminal(self.name, "downloads", "--job", "id")
        for call in [*self.run.call_args_list, terminal.call_args]:
            args = call.args
            self.assertEqual(args.count("--profile"), 1)
            self.assertEqual(args[args.index("--profile")+1], self.profile)
        launch = self.run.call_args_list[0].args
        for flag in ("--no-mdns", "--no-dht", "--invite-only"):
            self.assertIn(flag, launch)
        with patch.dict(os.environ, GOSYNC_DESTINATIONS="personal", GOSYNC_HOST_OWNER="service",
                        GOSYNC_LAN_KEY_STDIN="1", GOSYNC_ORIGINS="*"):
            self.assertFalse(any(k.startswith("GOSYNC_") for k in self.lab.env(self.name)))

    def test_no_implicit_network_or_selector(self):
        for arg in ("--network=other", "--config", "-state-dir=/tmp", "--profile", "--peers", "--setup"):
            with self.subTest(arg=arg), self.assertRaises(ValueError):
                self.lab.downloads(self.name, "list", arg)
        with self.assertRaises(RuntimeError):
            self.lab.start("Unknown")
        with self.assertRaises(ValueError):
            self.lab.downloads(self.name, "start")
        with self.assertRaises(ValueError):
            self.lab.run(self.name, "downloads", "stop", "--profile", self.profile, "--profile=/tmp/other")
        with self.assertRaises(ValueError):
            self.lab.setup([self.name])
        self.run.assert_not_called()

    def test_fresh_terminal_is_invitation_only_and_uses_reserved_loopback_port(self):
        self.run.return_value.stdout = json.dumps(dict(self.reply, running=False))
        with patch.object(Lab, "terminal") as terminal:
            self.lab.terminal(self.name, "--mode=terminal", fresh=True)
        self.assertEqual(terminal.call_args.args,
                         (self.name, "--mode=terminal", "--profile", self.profile))
        options = json.loads((self.profile / "host-options.json").read_text())
        self.assertEqual(options, {"invite-only": "true", "no-dht": "true",
                                   "no-mdns": "true", "port": "12001", "name": self.name})

    def test_fresh_terminal_will_not_replace_existing_options_or_host(self):
        path = self.profile / "host-options.json"
        with patch.object(Lab, "terminal") as terminal:
            with self.assertRaises(RuntimeError):
                self.lab.terminal(self.name, "--mode=terminal", fresh=True)
            self.assertFalse(path.exists())
            self.run.return_value.stdout = json.dumps(dict(self.reply, running=False))
            path.write_text("{}")
            with self.assertRaises(FileExistsError):
                self.lab.terminal(self.name, "--mode=terminal", fresh=True)
            self.assertEqual(path.read_text(), "{}")
            terminal.assert_not_called()

    def test_receiver_uses_only_loopback_or_isolated_discovery(self):
        with patch.object(self.lab, "start") as start:
            self.lab.start_receiver("Studio", origin=self.name)
            start.assert_called_once_with("Studio", self.name)
            with patch.object(self.lab, "discovery", True):
                self.lab.start_receiver("Studio", origin=self.name)
            start.assert_called_with("Studio")

    def test_missing_changed_and_redirected_credentials(self):
        key = self.identity / "peer-key.pem"
        key.unlink()
        with self.assertRaises(RuntimeError):
            self.lab.start(self.name)
        key.write_text("different")
        with self.assertRaises(RuntimeError):
            self.lab.command(self.name, "destinations", "list")
        key.unlink()
        copy = self.profile / "copy"
        copy.write_text(key.name)
        key.symlink_to(copy)
        with self.assertRaises(RuntimeError):
            self.lab.foreground(self.name)
        self.run.assert_not_called()

    def test_lan_marker_blocks_even_if_dangling(self):
        marker = self.identity.parent / "lan.json"
        marker.write_text('{"mode":"open"}')
        with self.assertRaises(RuntimeError):
            self.lab.start(self.name)
        marker.unlink()
        marker.symlink_to(self.profile / "missing")
        with self.assertRaises(RuntimeError):
            self.lab.terminal(self.name, "--mode=terminal")
        self.run.assert_not_called()

    def test_inactive_or_wrong_service_never_attaches(self):
        for change in ({"running": False}, {"insecure": True}, {"group": ""}, {"lan": "open"},
                       {"discovery": True}, {"state_dir": "/tmp/other"}, {"profile": "/tmp/other"}):
            with self.subTest(change=change), patch.object(Lab, "terminal") as terminal:
                self.run.return_value.stdout = json.dumps(dict(self.reply, **change))
                with self.assertRaises(RuntimeError):
                    self.lab.terminal(self.name, "--mode=terminal")
                terminal.assert_not_called()
                with self.assertRaises(RuntimeError):
                    self.lab.downloads(self.name, "add", "never requested")
        for call in self.run.call_args_list:
            self.assertEqual(call.args[1:3], ("peer", "status"))
