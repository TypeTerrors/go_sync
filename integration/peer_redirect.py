#!/usr/bin/env python3
"""Move a running mirror and remember the receiver on the initiating PTY."""
import argparse
from pathlib import Path

from peer_lab import MIB, until
from peer_routes import DOWN, ESC, RIGHT, destinations
from storage_lab import StorageLab


def exercise(binary):
    with StorageLab(binary) as lab:
        lab.setup()
        destinations(lab, {"Studio": "Media"})
        lab.feed.limit = 3*MIB
        studio = lab.downloads("Studio", "list")["device"]["id"]
        job = lab.downloads("Atlas", "add", lab.feed.url("Coastline"))["id"]
        initial = until("inbox", lambda: lab.job("Studio", job, minimum=2*MIB))
        inbox = Path(initial["folder"])
        media = lab.home("Studio")/"Media"
        assert not list(media.iterdir())
        with lab.terminal("Atlas", "downloads", "--job", job, cols=80, rows=24) as ui:
            ui.wait("Studio")
            ui.send(DOWN)
            ui.wait("Request move")
            ui.send("m")
            ui.wait("Media")
            ui.send(DOWN)
            ui.send("s")
            ui.wait("Saved for future")
            ui.send("\r")
            ui.wait("Destination updated")
            redirected = lab.job("Studio", job)
            assert Path(redirected["staging_folder"]) == inbox and Path(redirected["folder"]) == media
            assert not list(media.iterdir()) and list(inbox.glob(".gosync-local-*"))
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas", "Studio")
            ui.wait("Published")
            ui.send("m")
            ui.wait("only be moved on their own")
        assert Path(lab.job("Studio", job)["path"]).parent == media
        assert not list(inbox.iterdir())
        print("PASS · source requests an approved move during receipt, receiver inbox first, no remote moves after completion")
        lab.stop("Atlas")
        lab.start("Atlas")
        until("receiver", lambda: any(p.get("destinations") for p in lab.downloads("Atlas", "list")["peers"]))
        saved = lab.command("Atlas", "destinations", "list")["preferences"][studio]
        assert saved["label"] == "Media"
        again = lab.downloads("Atlas", "add", lab.feed.url("Midnight"))["id"]
        lab.verify(again, "Atlas", "Studio")
        path = Path(lab.job("Studio", again)["path"])
        assert path.parent == media
        once = lab.downloads("Atlas", "add", lab.feed.url("City"), "--destination", studio+"=default")["id"]
        lab.verify(once, "Atlas", "Studio")
        assert Path(lab.job("Studio", once)["path"]).parent == inbox
        with lab.terminal("Atlas", "--mode=terminal") as ui:
            ui.wait("Search or paste")
            for key in (ESC, "u", DOWN, RIGHT):
                ui.send(key)
            ui.wait("Remembered")
            ui.send("\x1b[A")
            ui.send("s")
            ui.wait("Saved choice cleared")
            assert not lab.command("Atlas", "destinations", "list").get("preferences")
        lab.command("Atlas", "destinations", "remember", studio, saved["id"]+"@"+str(saved["revision"]))
        lab.command("Atlas", "destinations", "reset", studio)
        print("PASS · remembered across restart, one-off inbox, clear in Cascade and round trip via CLI")
        local = lab.home("Studio")/"Archive"
        local.mkdir()
        with lab.terminal("Studio", "downloads", "--job", again) as ui:
            ui.wait("Midnight")
            ui.send("m")
            ui.wait("Archive")
            ui.send("\r")
            ui.wait("Move the finished copy")
            ui.send(ESC)
            assert path.exists() and not list(local.iterdir())
            ui.send("m")
            ui.wait("Archive")
            ui.send("\r")
            ui.wait("Move the finished copy")
            ui.send("y")
            until("new location", lambda: (local/path.name).exists())
            assert not path.exists()
            lab.verify(again,"Studio")
        print("PASS · receiver-only confirmation, escape preserves file and y moves it")

        lab.feed.limit = 3*MIB
        running = lab.downloads("Atlas", "add", lab.feed.url("Waves"))["id"]
        until("active destination", lambda: lab.job("Studio", running, minimum=2*MIB))
        lab.downloads("Studio", "move", running, "--folder", local)
        result = lab.run("Atlas", "downloads", "move", running, "--destination", studio+"=default", check=False)
        assert result.returncode and "move not applied" in result.stderr and str(local) not in result.stderr
        assert str(local) not in str(lab.job("Atlas", running))
        lab.feed.limit = lab.feed.size
        lab.verify(running, "Studio", "Atlas")
        assert Path(lab.job("Studio", running)["path"]).parent == local
        print("PASS · receiver override rejected a later source change without revealing a local path")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    exercise(parser.parse_args().binary)
