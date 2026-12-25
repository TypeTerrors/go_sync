#!/usr/bin/env python3
"""End-to-end send-only downloads on the private LAN and private DHT fixture."""
import argparse
import json
import os
import secrets
import subprocess
import sys
from contextlib import contextmanager
from pathlib import Path
from urllib.parse import quote

from peer_automatic import connected
from peer_lab import MIB, Lab, named_terminal, until
from peer_roles import confirmed, quit_terminal, status, stopped


@contextmanager
def seeder(*args):
    seed = os.environ["GOSYNC_DEMO_SEED"]
    with subprocess.Popen([seed, *args], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True) as proc:
        try:
            data = json.loads(proc.stdout.readline())

            def command(value):
                proc.stdin.write(value + "\n")
                proc.stdin.flush()
                return int(proc.stdout.readline())

            yield data, command
        finally:
            proc.stdin.close()
            assert proc.wait(timeout=20) == 0


MAC, NAS = "Mac", "NAS"


class SourceLab(Lab):
    """Require one fresh Named LAN for each synthetic torrent trial."""

    def __init__(self, binary, **options):
        super().__init__(binary, **options)
        self.root = self.root.resolve(strict=True)
        self.phrase = secrets.token_hex(32)

    def env(self, name):
        return {k: v for k, v in super().env(name).items() if not k.startswith("GOSYNC_")}

    def run(self, name, *args, **options):
        if "--profile" not in args:
            args = (*args, "--profile", self.profile(name))
        if args[0] == "--service":
            args = (*args, "--network", "-")
            options["stdin"] = self.phrase + "\n"
        return super().run(name, *args, **options)

    def terminal(self, name):
        ui = super().terminal(name, "--mode=terminal", "--profile", self.profile(name), "--network", "-")
        return named_terminal(ui, self.phrase)


@contextmanager
def pair(binary):
    with SourceLab(binary, size=8*MIB, delay=.003) as lab:
        for n in (MAC, NAS):
            lab.setup([n])
        service = lab.command(NAS, "--service", "--name", NAS, "--no-dht")
        assert service["lan"] == "named"
        with lab.terminal(MAC) as ui:
            ui.wait("Send only")
            ids = connected(lab, MAC, NAS)
            assert status(lab, MAC)["role"] == "interactive"
            yield lab, ui, ids[NAS]
            ui.wait("Safe to disconnect", 15)
            quit_terminal(ui)
        stopped(lab, MAC)
        assert status(lab, NAS)["running"]


def current_job(lab):
    return until("source job", lambda: next((j["id"] for j in
                 status(lab, MAC)["downloads"].get("jobs", [])), None))


def file_or_catalog(binary, catalog):
    with pair(binary) as (lab, ui, receiver):
        if catalog:
            ui.send("coast\r")
            ui.wait("Coastline After Dark")
            ui.send("d")
        else:
            folder = lab.home(MAC) / "Archive"
            folder.mkdir()
            original = folder / "Take.raw"
            bad = lab.run(MAC, "downloads", "add", original, check=False)
            assert bad.returncode and not lab.downloads(MAC, "list")["jobs"]
            original.write_bytes(lab.feed.block * (lab.feed.size // len(lab.feed.block)))
            ui.send("\x0f")
            ui.wait("Archive")
            ui.send("\x1b[C")
            ui.wait("Take.raw")
            ui.send("\r")
        jid = current_job(lab)
        lab.verify(jid, MAC, NAS)
        confirmed(lab, MAC, jid, receiver)
        if catalog:
            assert lab.feed.catalog_hits and sum(lab.feed.hits.values()) == 1
        else:
            assert not lab.feed.hits and not lab.feed.catalog_hits
            assert original.is_file() and Path(lab.job(MAC, jid)["path"]) != original
    print("PASS ·", "catalog result and one GET" if catalog else "missing path rejected and local file picker",
          "· service proof and clean exit")


def search_zip(binary):
    """Two search titles point to one synthetic ZIP. Each needs separate approval."""
    with seeder("--test-zip") as (data, command), pair(binary) as (lab, ui, receiver):
        lab.feed.catalog = ["Orbit Studio", "Lighthouse Works", "Samples.zip"]
        lab.feed.url = lambda name: "magnet:?xt=urn:btih:" + data["hash"] + "&dn=" + quote(name)
        seen = set()
        for name in lab.feed.catalog:
            before = command("sent")
            if seen:
                ui.send("/\x15", .1)
            ui.send(name.split()[0] + "\r")
            ui.wait(name)
            ui.send("d", .1)
            jid = until("new selection", lambda: next((j["id"] for j in
                        lab.downloads(MAC, "list")["jobs"] if j["id"] not in seen), None))
            if not seen:
                ui.wait("Finding metadata")
                command("serve")
            seen.add(jid)
            if name != "Samples.zip":
                row = until("ZIP review", lambda: lab.job(MAC, jid, "paused"), 45)
                assert row["review_zip"] and row["name"] == "Samples.zip"
                ui.send("3")
                ui.wait("Unexpected ZIP from search")
                ui.send("p")
                ui.wait("Download this unexpected ZIP?")
                ui.send("\x1b")
                ui.wait("Review ZIP")
                assert not lab.job(NAS, jid) and command("sent") == before
                retry = lab.run(MAC, "downloads", "retry", jid, check=False)
                assert retry.returncode and "unexpected ZIP" in retry.stderr
                assert lab.job(MAC, jid, "paused")
                ui.send("r")
                ui.wait("Download this unexpected ZIP?")
                ui.send("y")
            for host in (MAC, NAS):
                copy = until("verified ZIP", lambda: lab.job(host, jid, "complete"), 50)
                assert Path(copy["path"]).read_bytes() == Path(data["path"]).read_bytes()
            assert command("sent") > before
            confirmed(lab, MAC, jid, receiver)
    print("PASS · independent ZIP reviews before payload or delivery, explicit ZIP allowed")


def swarm(binary, magnet):
    with seeder() as (data, command), pair(binary) as (lab, ui, receiver):
        value = data["hash"]
        if magnet:
            value = "magnet:?xt=urn:btih:" + value
        ui.send(value + "\r")
        ui.wait("Finding metadata")
        jid = current_job(lab)
        assert "Safe to disconnect" not in ui.text()
        command("serve")
        ui.wait("Field Recordings", 70)
        assert command("queries") > 0
        source = Path(data["path"])
        for n in (MAC, NAS):
            row = until("verified album", lambda n=n: lab.job(n, jid, "complete"), 60)
            assert row["total"] == data["bytes"] and len(row["files"]) == 30
            if n == MAC:
                assert row["info_hash"] == data["hash"]
            else:
                assert not row.get("info_hash")
            for f in source.rglob("*.raw"):
                saved = Path(row["path"]) / f.relative_to(source)
                assert saved.read_bytes() == f.read_bytes()
        confirmed(lab, MAC, jid, receiver)
        assert not lab.feed.hits and not lab.feed.catalog_hits
        if magnet:
            # Removing a single nested file must invalidate the whole album
            # even when its published directory and 29 tracks remain intact.
            ui.wait("Safe to disconnect")
            assert saved.resolve().is_relative_to(lab.home(NAS))
            held = lab.home(NAS) / "missing.raw"
            saved.rename(held)
            ui.send("\x03")
            ui.wait("Waiting for a verified service copy", 15)
            ui.send("\x1b")
            until("missing track visible", lambda: lab.job(NAS, jid, "removed locally"))
            held.rename(saved)
            until("track restored", lambda: lab.job(NAS, jid, "complete"))
            confirmed(lab, MAC, jid, receiver)
    print("PASS ·", "magnet and missing track" if magnet else "bare hash",
          "· private metadata, 30 verified files, no receiver DHT, confirmed service")


def solo_recovery(binary):
    """Start from an empty home. Only the generated fixture may be changed."""
    with seeder() as (data, command), SourceLab(binary) as lab:
        lab.home(MAC).mkdir()
        lab.ports[MAC] = 0  # Register for cleanup without creating a profile or test catalog.
        profile = lab.profile(MAC)
        assert not profile.exists()
        with Lab.terminal(lab, MAC, "--mode=terminal", "--setup") as ui:
            ui.wait("Use this computer only")
            ui.send("q")
            assert ui.process.wait(timeout=6) == 0
        assert not (profile / "group").exists() and not (profile.parent / "selected-peer.json").exists()
        stopped(lab, MAC)
        with Lab.terminal(lab, MAC, "--mode=terminal", "--setup") as ui:
            ui.wait("Use this computer only")
            ui.send("\r")
            ui.wait("Review setup")
            ui.send("a")
            ui.wait("Search or paste")
            ui.wait("Local downloads only")
            initial = status(lab, MAC)
            assert initial["local_only"] and not initial["discovery"] and initial["role"] == "interactive"
            ui.send("magnet:?xt=urn:btih:bad&dn=Invalid\r")
            ui.wait("invalid magnet")
            assert not lab.downloads(MAC, "list")["jobs"]
            ui.send("/")
            ui.send("magnet:?xt=urn:btih:" + data["hash"] + "\r", .1)
            ui.wait("Finding metadata")
            command("serve")
            jid = current_job(lab)
            partial = until("partial solo job", lambda: lab.job(MAC, jid, minimum=MIB), 60)
            assert partial["state"] != "complete"
            ui.process.kill()
            ui.process.wait(timeout=6)
        stopped(lab, MAC)
        print("PASS · clean setup canceled, local-only setup persisted, malformed magnet rejected, valid one interrupted")

        # Corrupt one real staged piece and the cached info dictionary. The
        # interrupted job must recover by asking the loopback fixture again.
        inbox = lab.home(MAC) / "Downloads/GoSync"
        stage, = inbox.glob(".gosync-local-*")
        cache, = profile.rglob(jid + ".info")
        track = stage / "Day 01/Track 01.raw"
        assert stage.is_dir() and not (inbox / "Field Recordings").exists()
        for file, root in ((track, inbox), (cache, profile)):
            assert file.resolve(strict=True) == file and root in file.parents and file.stat().st_nlink == 1
        cache.write_bytes(b"damaged cache")
        with track.open("r+b") as f:
            assert f.read(1) == b"\x01"
            f.seek(0)
            f.write(b"\x00")
        assert json.loads((profile / "host-options.json").read_text())["local-only"] == "true"
        # Use the default entry point only after verifying the saved local policy.
        with Lab.terminal(lab, MAC) as ui:
            ui.wait("Paused")
            state = status(lab, MAC)
            assert state["local_only"] and not state["discovery"]
            assert state["downloads"]["device"]["id"] == initial["downloads"]["device"]["id"]
            assert lab.job(MAC, jid, "paused", minimum=MIB)
            ui.send(data["hash"] + "\r")
            ui.wait("Already in Transfers")
            assert "p Resume" in ui.text() and "Queued 1" not in ui.text()
            assert len(lab.downloads(MAC, "list")["jobs"]) == 1 and lab.job(MAC, jid, "paused")
            before = command("queries")
            ui.send("p")
            row = until("reverified solo album", lambda: lab.job(MAC, jid, "complete"), 90)
            assert command("queries") > before and not row.get("delivery", {}).get("shared")
            assert not stage.exists() and not cache.exists()
            quit_terminal(ui)
        stopped(lab, MAC)
        check_album(lab, row, data)
        print("PASS · bare launch, same paused job on repeat paste, damaged piece and metadata repaired, 30 exact files")


def interrupted_solo(binary):
    """Exercise startup, a partial magnet, a lost terminal and explicit resume."""
    with seeder() as (data, command), SourceLab(binary) as lab:
        lab.setup([MAC])
        with lab.terminal(MAC) as ui:
            ui.wait("No receivers yet")
            assert "~/Downloads/GoSync" in ui.text()
            ui.send("field")
            ui.wait("field")
            ui.send("\x1bOP")  # F1 from the focused search field
            ui.wait("One computer is enough")
            ui.send("\x1b")
            ui.wait("field")
            ui.send("\x15")  # clear the draft
            ui.send("magnet:?xt=urn:btih:" + data["hash"] + "\r", .1)
            ui.wait("Finding metadata")
            jid = current_job(lab)
            command("serve")
            partial = until("verified torrent prefix", lambda: lab.job(MAC, jid, minimum=MIB), 60)
            assert partial["state"] != "complete"
            ui.process.kill()
            ui.process.wait(timeout=5)
        stopped(lab, MAC)
        with lab.terminal(MAC) as ui:
            ui.wait("Paused")
            saved = lab.job(MAC, jid, "paused", minimum=MIB)
            assert saved and saved["history"] and saved["info_hash"] == data["hash"]
            assert len(lab.downloads(MAC, "list")["jobs"]) == 1
            ui.send("\x1b")
            ui.send("3")
            ui.wait("Field Recordings")
            ui.send("p")
            row = until("resumed torrent", lambda: lab.job(MAC, jid, "complete"), 80)
            assert row["total"] == data["bytes"] and len(row["files"]) == 30
            assert not row.get("delivery", {}).get("shared")
            assert command("queries") and not lab.feed.hits and not lab.feed.catalog_hits
            quit_terminal(ui)
        stopped(lab, MAC)
        check_album(lab, row, data)
        print("PASS · search focus and F1, interrupted solo magnet, one paused job, resume, 30 exact files after exit")


def check_album(lab, row, data):
    src, dst = Path(data["path"]), Path(row["path"])
    assert dst.parent.samefile(lab.home(MAC) / "Downloads/GoSync")
    assert row["info_hash"] == data["hash"] and row["total"] == data["bytes"]
    paths = {p.relative_to(src) for p in src.rglob("*.raw")}
    assert len(paths) == 30 and paths == {p.relative_to(dst) for p in dst.rglob("*.raw")}
    for path in paths:
        assert (dst / path).read_bytes() == (src / path).read_bytes()


def solo_retry(binary):
    # Use the real timeout. A shortened clock or an explicit peer would hide
    # failures in the default DHT lookup and retry path.
    with seeder() as (data, command), SourceLab(binary) as lab:
        lab.setup([MAC])
        with lab.terminal(MAC) as ui:
            ui.wait("No receivers yet")
            ui.send(data["hash"] + "\r")
            ui.wait("Finding metadata")
            jid = current_job(lab)
            ui.wait("metadata unavailable", 210)
            assert lab.job(MAC, jid, "failed") and command("queries") > 0
            command("serve")
            ui.send("3")
            ui.wait("Retry")
            ui.send("r")
            row = until("retried album", lambda: lab.job(MAC, jid, "complete"), 90)
            assert len(lab.downloads(MAC, "list")["jobs"]) == 1
            assert not row.get("delivery", {}).get("shared")
            quit_terminal(ui)
        stopped(lab, MAC)
        check_album(lab, row, data)
        print("PASS · solo bare hash, metadata timeout, retry on the same job and 30 exact files")


def solo_catalog(binary):
    with SourceLab(binary) as lab:
        lab.setup([MAC])
        with lab.terminal(MAC) as ui:
            ui.wait("No receivers yet")
            ui.send("coast\r")
            ui.wait("Coastline After Dark")
            ui.send("d")
            jid = current_job(lab)
            lab.verify(jid, MAC)
            row = lab.job(MAC, jid, "complete")
            assert not row.get("delivery", {}).get("shared")
            assert lab.feed.catalog_hits and sum(lab.feed.hits.values()) == 1
            quit_terminal(ui)
        stopped(lab, MAC)
        assert Path(row["path"]).is_file()
        print("PASS · solo title search, one local catalog download, file retained after exit")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--solo", action="store_true", help="one native origin only, including a three-minute metadata timeout")
    modes.add_argument("--solo-recovery", action="store_true", help="fresh local-only setup and interrupted download repair")
    args = parser.parse_args()
    if not __debug__ or os.getenv("GOSYNC_PRIVATE_LAN") != "1" or not os.getenv("GOSYNC_DEMO_SEED"):
        raise SystemExit("Use the isolated swarm fixture with assertions enabled")
    binary = args.binary.resolve(strict=True)
    if args.solo or args.solo_recovery:
        print(sys.platform, subprocess.check_output([binary, "--version"], text=True).strip(), flush=True)
        solo_recovery(binary)
        if args.solo_recovery:
            sys.exit(0)
        interrupted_solo(binary)
        solo_catalog(binary)
        solo_retry(binary)
        sys.exit(0)
    for use_search in (True, False):
        file_or_catalog(binary, use_search)
    search_zip(binary)
    for use_magnet in (True, False):
        swarm(binary, use_magnet)
    interrupted_solo(binary)
