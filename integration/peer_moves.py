#!/usr/bin/env python3
"""Interrupt an actual move. The only process killed is our own foreground child."""
import argparse
from hashlib import sha256
from pathlib import Path
import subprocess
import tempfile
import time

from peer_lab import Lab, MIB, until


def digest(path):
    h = sha256()
    with path.open("rb") as fh:
        for block in iter(lambda: fh.read(MIB), b""):
            h.update(block)
    return h.hexdigest()


def interrupted(binary, volume):
    with Lab(binary, size=128*MIB) as lab, tempfile.TemporaryDirectory(dir=volume) as tmp:
        target = Path(tmp).resolve()
        assert target.stat().st_dev != lab.root.stat().st_dev, "provide a second filesystem"
        lab.setup()
        lab.reservations.pop("Atlas").close()
        peer = subprocess.Popen(
            [lab.binary, "downloads", "host", "--no-mdns", "--no-dht", "--port", str(lab.ports["Atlas"]),
             "--name", "Atlas", "--profile", lab.profile("Atlas")],
            env=lab.env("Atlas"), cwd=lab.home("Atlas"), stdout=subprocess.DEVNULL)
        try:
            until("foreground host", lambda: lab.run("Atlas", "downloads", "list",
                  "--profile", lab.profile("Atlas"), check=False).returncode == 0)
            job = lab.downloads("Atlas", "add", lab.feed.url("Coastline"))["id"]
            origin = until("verified original", lambda: lab.job("Atlas", job, "complete"), 45)
            path = Path(origin["path"])
            assert digest(path) == lab.feed.digest()
            assert lab.run("Atlas", "downloads", "move", job, "--folder", target, check=False).returncode
            lab.downloads("Atlas", "move", job, "--folder", target, "--confirm")
            limit = time.monotonic() + 10
            while time.monotonic() < limit:
                if any(p.stat().st_blocks*512 >= 4*MIB for p in target.glob(".gosync-local-move-*")):
                    peer.kill()
                    peer.wait(timeout=5)
                    break
                time.sleep(.001)
            else:
                raise AssertionError("did not interrupt the cross-volume copy")
        finally:
            if peer.poll() is None:
                peer.terminate()
                peer.wait(timeout=10)
        partial, = target.glob(".gosync-local-move-*")
        assert 0 < partial.stat().st_blocks*512 < lab.feed.size
        assert digest(path) == lab.feed.digest() and not (target/path.name).exists()
        lab.start("Atlas")
        after = until("resumed move", lambda: lab.job("Atlas", job, "complete"), 45)
        assert Path(after["path"]) == target/path.name and digest(target/path.name) == lab.feed.digest()
        until("source cleanup", lambda: not path.exists())
        assert not partial.exists()
        lab.start("Studio", "Atlas")
        leaf = until("late receiver", lambda: lab.job("Studio", job, "complete"), 60)
        assert digest(Path(leaf["path"])) == lab.feed.digest() and sum(lab.feed.hits.values()) == 1
        print("PASS · killed cross-volume writer, restarted, verified both copies and served a late join")


def small_volume(binary, root):
    """Use storage_faults.sh to provide a fresh, private 12 MiB tmpfs."""
    assert root.is_mount() and root.name.startswith("gosync-disk-")
    with Lab(binary) as lab, tempfile.TemporaryDirectory(dir=root) as tmp:
        target = Path(tmp)
        lab.setup()
        sender = lab.start("Atlas")["device"]["id"]
        receiver = lab.start("Studio", "Atlas")["device"]["id"]
        d = lab.command("Studio", "destinations", "add", "Archive", target, "--sender", sender)["entries"][0]
        until("direct route", lambda: any(p.get("destinations") for p in lab.downloads("Atlas", "list")["peers"]))
        lab.feed.limit = 3*MIB
        job = lab.downloads("Atlas", "add", lab.feed.url("Coastline"))["id"]
        partial = until("receiver", lambda: lab.job("Studio", job, minimum=MIB))
        inbox = Path(partial["folder"])
        route = f'{receiver}={d["id"]}@{d["revision"]}'
        lab.downloads("Atlas", "move", job, "--destination", route)
        filler = root/"space"
        filler.write_bytes(b"X" * (9*MIB))
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas")
        failed = until("full drive", lambda: lab.job("Studio", job, "needs folder"))
        assert "space" in failed["error"] and not list(target.iterdir())
        until("failed move visible to sender", lambda: any(p["id"] == receiver and p["state"] == "needs folder"
              for p in lab.job("Atlas", job)["progress"]))
        assert not lab.job("Atlas", job).get("delivery", {}).get("holders")
        source, = inbox.glob(".gosync-local-*")
        assert digest(source) == lab.feed.digest()
        filler.unlink()
        lab.downloads("Studio", "retry", job)
        lab.verify(job, "Studio")
        until("cleanup", lambda: not source.exists())
        until("recipient confirms final publication", lambda: receiver in
              lab.job("Atlas", job).get("delivery", {}).get("holders", []))
        assert digest(target/"Coastline.bin") == lab.feed.digest()
        assert not lab.run("Atlas", "downloads", "move", job, "--destination", route, check=False).returncode == 0
        assert sum(lab.feed.hits.values()) == 1
        print("PASS · 12 MiB filesystem, 9 MiB occupied, 8 MiB file safe in inbox, local retry and hash")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary")
    parser.add_argument("--volume", default="/dev/shm")
    parser.add_argument("--tiny-volume", type=Path)
    args = parser.parse_args()
    if args.tiny_volume:
        small_volume(args.binary, args.tiny_volume)
    else:
        interrupted(args.binary, args.volume)
