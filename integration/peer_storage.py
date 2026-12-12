#!/usr/bin/env python3
"""Exercise real policy edits through the private socket and paired hosts."""
import argparse
from pathlib import Path

from peer_lab import Lab, MIB, until


def exercise(binary):
    with Lab(binary) as lab:
        lab.setup()
        aid = lab.start("Atlas")["device"]["id"]
        lab.start("Studio", "Atlas")

        def dest(*args):
            return lab.command("Studio", "destinations", *args, "--profile", lab.profile("Studio"))

        home = lab.home("Studio")
        inbox, media = home / "Inbox", home / "Media"
        assert dest("default", inbox)["default"]["path"] == str(inbox)
        entry = dest("add", "Media", media)["entries"][0]
        assert not entry.get("senders")
        d = entry["id"]
        assert dest("allow", d, "--sender", aid)["entries"][0]["senders"] == [aid]
        assert dest("rename", d, "Film")["entries"][0]["label"] == "Film"
        assert dest("display", d, "--show-path")["entries"][0]["show_path"]
        assert not dest("revoke", d, "--sender", aid)["entries"][0].get("senders")
        assert not dest("remove", d)["entries"] and media.is_dir()
        assert dest("mode", "manual")["device"]["mode"] == "manual"
        lab.downloads("Studio", "stop")
        until("peer shutdown", lambda: not lab.command("Studio", "peer", "status")["running"])
        transfers = home / "Folder transfers"
        lab.downloads("Studio", "start", "--incoming-folder", transfers)
        status = lab.command("Studio", "peer", "status")
        assert status["transfer_folder"] == str(transfers)
        assert status["transfer_mode"] == "automatic"
        assert status["downloads"]["folder"] == str(inbox)
        cfg = dest("list")
        assert cfg["device"]["mode"] == "manual" and cfg["default"]["path"] == str(inbox)
        lab.feed.limit = 3*MIB
        job = lab.downloads("Atlas", "add", lab.feed.url("Coastline"))["id"]
        until("manual offer", lambda: lab.job("Studio", job, "offered"))
        assert not list(inbox.iterdir()) and not list(media.iterdir())
        lab.downloads("Studio", "accept", job, "--folder", media)
        until("verified partial", lambda: lab.job("Studio", job, minimum=2*MIB))
        assert all(p.name.startswith(".gosync-local-") for p in media.iterdir())
        assert dest("mode", "off")["device"]["mode"] == "off"
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Studio")
        assert Path(lab.job("Studio", job)["path"]).parent == media
        job2 = lab.downloads("Atlas", "add", lab.feed.url("North"))["id"]
        lab.verify(job2, "Atlas")
        local = lab.downloads("Studio", "add", lab.feed.url("Lake"))["id"]
        lab.verify(local, "Studio", "Atlas")
        assert not lab.job("Studio", job2)
        assert dest("mode", "automatic")["device"]["mode"] == "automatic"
        lab.verify(job2, "Studio")
        assert Path(lab.job("Studio", job2)["path"]).parent == inbox
        print("PASS · policy persisted, no early writes, manual override, Off, local origin and catch-up")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary")
    exercise(p.parse_args().binary)
