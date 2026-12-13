"""Regression checks for cleanup and removal in the native Plex qualification."""
import hashlib
import os
from pathlib import Path
import unittest

from plex_origin import command


@unittest.skipUnless(hasattr(os, "getuid") and os.getuid() != 0, "requires an unprivileged Unix account")
class DisposableOriginTest(unittest.TestCase):
    def setUp(self):
        self.home, self.token = command("prepare")
        self.addCleanup(command, "cleanup", self.home, self.token)
        self.copy = Path(self.home) / "Downloads/GoSync/movie.mp4"
        self.copy.parent.mkdir(parents=True)
        self.copy.write_bytes(b"sample")
        self.digest = hashlib.sha256(b"sample").hexdigest()

    def call(self, action, *args):
        return command(action, self.home, self.token, *map(str, args))

    def test_remove_only_exact_verified_origin_copy(self):
        copy = self.copy
        self.call("profile", Path(self.home) / "Library/Application Support/gosync/cascade")
        with self.assertRaises(SystemExit):
            self.call("profile", "/tmp")
        with self.assertRaises(SystemExit):
            self.call("remove", copy.name, copy, "0" * 64)
        with self.assertRaises(SystemExit):
            self.call("remove", copy.name, copy.parent, self.digest)
        self.assertFalse(self.call("absent", copy.name))
        self.call("remove", copy.name, copy, self.digest)
        self.assertTrue(self.call("absent", copy.name))

    def test_preserve_other_files(self):
        copy = self.copy
        other = Path(self.home) / copy.name
        os.link(copy, other)
        with self.assertRaises(SystemExit):
            self.call("remove", copy.name, copy, self.digest)
        copy.unlink()
        copy.symlink_to(other)
        with self.assertRaises(SystemExit):
            self.call("remove", copy.name, copy, self.digest)
        with self.assertRaises(SystemExit):
            self.call("remove", "../../" + copy.name, other, self.digest)
        with self.assertRaises(SystemExit):
            self.call("put", ".trial")
        with self.assertRaises(SystemExit):
            command("cleanup", self.home, "unrelated")
        self.assertEqual(other.read_bytes(), b"sample")
        self.assertTrue(copy.is_symlink())
