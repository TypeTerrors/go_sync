#!/usr/bin/env python3
"""Upgrade and roll back copies of two stopped pairs using two actual GoSync binaries."""
import argparse
import json
from hashlib import sha256
from pathlib import Path
from shutil import copytree

from peer_lab import MIB, Lab, until
from permanent_lab import PermanentLab

NAMES = ("Atlas", "Studio")


def hashes(folder):
    return {p.relative_to(folder): sha256(p.read_bytes()).hexdigest()
            for p in folder.rglob("*") if p.is_file()}


class Backup:
    """Preserve absolute paths and never open a newer database with the older CLI."""
    def __init__(self, lab):
        self.lab = lab
        self.before = lab.root / "Before"
        self.upgraded = lab.root / "Upgraded"
        for name in NAMES:
            source = lab.home(name)
            assert not any(p.is_socket() or p.is_symlink() for p in source.rglob("*"))
            saved = copytree(source, self.before / name)
            assert hashes(source) == hashes(saved)
        self.original = hashes(self.before)

    def restore(self):
        self.upgraded.mkdir()
        assert self.original == hashes(self.before)
        for name in NAMES:
            active = self.lab.home(name)
            # Restore the stopped snapshot in place. Recreating the inbox
            # directory looks like a drive swap to builds with volume binding.
            # Preserve every newer byte separately before restoring anything.
            saved = self.before / name
            newer = copytree(active, self.upgraded / name)
            assert hashes(active) == hashes(newer)
            assert active.parent == self.lab.root and not active.is_symlink()
            for path in sorted(active.rglob("*"), reverse=True):
                assert not path.is_symlink()
                if not (saved / path.relative_to(active)).exists():
                    if path.is_dir():
                        path.rmdir()
                    else:
                        path.unlink()
            copytree(saved, active, dirs_exist_ok=True)
            assert hashes(active) == hashes(saved)
        self.saved = hashes(self.upgraded)

    def confirm(self):
        assert self.original == hashes(self.before)
        assert self.saved == hashes(self.upgraded)


def standalone(binary, old):
    with Lab(old) as lab:
        lab.setup()
        source_settings = lab.profile("Atlas") / "sources.json"
        settings = json.loads(source_settings.read_text())
        settings["YTS"] = False
        source_settings.write_text(json.dumps(settings))
        profiles = {n: lab.profile(n) for n in NAMES}

        def start():
            identities = {
                "Atlas": lab.start("Atlas")["device"]["id"],
                "Studio": lab.start("Studio", "Atlas")["device"]["id"],
            }
            until("paired", lambda: all(any(p["online"] for p in lab.downloads(n, "list")["peers"] or [])
                                        for n in NAMES))
            return identities

        def stop():
            for name in NAMES:
                lab.downloads(name, "stop")
                assert not (profiles[name] / "state/control/daemon.sock").exists()

        def add(label):
            job = lab.downloads("Atlas", "add", lab.feed.url(label))["id"]
            lab.verify(job, *NAMES)
            return job

        def paths(job):
            return {n: Path(lab.job(n, job)["path"]) for n in NAMES}

        def verify(job, original):
            lab.verify(job, *NAMES)
            assert paths(job) == original
            assert json.loads(source_settings.read_text()) == settings
            for n in NAMES:
                assert hashes(profiles[n] / "group") == trust[n]

        ids = start()
        trust = {n: hashes(profiles[n] / "group") for n in NAMES}
        before = add("Before")
        original = paths(before)
        half = 4 * MIB
        lab.feed.limit = half
        paused = lab.downloads("Atlas", "add", lab.feed.url("Paused"))["id"]
        until("half received", lambda: lab.job("Studio", paused, minimum=half))
        for n in ("Studio", "Atlas"):
            lab.downloads(n, "pause", paused)
            until("both copies paused", lambda n=n: lab.job(n, paused, "paused", minimum=half))

        def resume():
            for n in NAMES:
                assert lab.job(n, paused, "paused", minimum=half)
            lab.feed.limit = lab.feed.size
            for n in NAMES:
                lab.downloads(n, "resume", paused)
            lab.verify(paused, *NAMES)

        stop()
        backup = Backup(lab)
        lab.binary = binary
        for n in NAMES:
            # The earliest fixture predates host-options.json. Later builds
            # already store it. Status must leave either profile untouched.
            saved = hashes(profiles[n])
            status = lab.command(n, "peer", "status")
            assert not status["running"] and Path(status["profile"]) == profiles[n]
            assert hashes(profiles[n]) == saved
        assert start() == ids
        verify(before, original)
        resume()
        inbox = lab.home("Studio") / "Film"
        lab.command("Studio", "destinations", "default", inbox)
        after = add("After")
        new_paths = paths(after)
        assert new_paths["Studio"].parent == inbox
        stop()
        for n in NAMES:
            host = lab.command(n, "--mode=background")
            assert host["downloads"]["device"]["id"] == ids[n]
        assert lab.command("Studio", "destinations", "list")["default"]["path"] == str(inbox)
        verify(before, original)
        verify(after, new_paths)
        stop()
        backup.restore()
        lab.binary = old
        assert start() == ids
        verify(before, original)
        resume()
        for name in NAMES:
            assert not lab.job(name, after)
            saved = backup.upgraded / name / new_paths[name].relative_to(lab.home(name))
            assert sha256(saved.read_bytes()).hexdigest() == lab.feed.digest()
        add("RolledBack")
        stop()
        backup.confirm()
        assert lab.feed.offsets["/Paused.bin"] == [0, half, half], lab.feed.offsets
        assert sum(lab.feed.hits.values()) == 6
        print("PASS · downloads kept both identities, trust, preferences, paths and verified history")
        print("PASS · both the upgrade and restored baseline resumed at exactly 4 MiB of 8 MiB")
        print("PASS · receiver inbox survived an upgraded restart, rollback preserved newer copies separately")


class Pair(PermanentLab):
    def report(self, name):
        return self.command(name, "status", "--state-dir", self.home(name) / "State")

    def ready(self, name, pid):
        # bed6d1c predates the peer command. Compare the service's own report.
        if not (self.home(name) / "State/status.json").is_file():
            return False
        report = self.report(name)
        return report["running"] and report["pid"] == pid and not report["stale"]


def permanent(binary, old):
    with Pair(old) as lab:
        lab.prepare()
        for name in NAMES:
            path = lab.config(name)
            cfg = json.loads(path.read_text())
            cfg["sync-interval"] = "500ms"
            path.write_text(json.dumps(cfg))
        a, b = (lab.folder(n) / "Notes.txt" for n in NAMES)
        trusted = {n: hashes(lab.home(n) / "Identity") for n in NAMES}
        configs = {n: lab.config(n).read_bytes() for n in NAMES}
        workspace = ("--sync-folder", lab.folder("Atlas"), "--state-dir", lab.home("Atlas") / "State")

        def start():
            for n in NAMES:
                assert lab.config(n).read_bytes() == configs[n]
                assert hashes(lab.home(n) / "Identity") == trusted[n]
                lab.start(n)
            return {n: lab.report(n)["node_id"] for n in NAMES}

        def stop():
            for n in NAMES:
                lab.stop(n)
                assert not lab.report(n)["running"]
            lab.run("Atlas", "verify", *workspace)
            return lab.command("Atlas", "history", *workspace, "--path", a.name)

        def sync(writer, reader, text):
            writer.write_text(text)
            until(text, lambda: reader.exists() and reader.read_text() == text, timeout=30)

        ids = start()
        sync(a, b, "Original document")
        sync(b, a, "Original edit")
        versions = stop()
        assert len(versions) == 1 and versions[0]["hash"] == sha256(b"Original document").hexdigest()
        backup = Backup(lab)
        lab.binary = binary
        assert start() == ids
        for n in NAMES:
            assert lab.status(n)["permanent"]["running"]
        sync(b, a, "Edited after upgrade")
        updated = stop()
        assert len(updated) == 2 and versions[0]["id"] in {v["id"] for v in updated}
        backup.restore()
        lab.binary = old
        assert a.read_text() == b.read_text() == "Original edit"
        assert start() == ids
        sync(a, b, "Edited after rollback")
        assert stop() == versions
        for n in NAMES:
            assert (backup.upgraded / n / "Shared/Notes.txt").read_text() == "Edited after upgrade"
        backup.confirm()
        print("PASS · two authenticated workspaces preserved configuration, identity and retained versions")
        print("PASS · restored previous databases verified and synchronized the next edit")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("old", type=Path, help="Baseline CLI, e.g. bed6d1c or 6b206f4")
    opts = parser.parse_args()
    current, baseline = (p.resolve(strict=True) for p in (opts.binary, opts.old))
    if current.samefile(baseline):
        parser.error("supply separate old and new builds")
    standalone(current, baseline)
    permanent(current, baseline)
