#!/usr/bin/env python3
"""The Charm folder picker, naming and per-device permissions on a real PTY."""
import argparse
from pathlib import Path

from peer_lab import until
from storage_lab import StorageLab

F2, ESC, DOWN = "\x1bOQ", "\x1b", "\x1b[B"


def exercise(binary):
    with StorageLab(binary) as lab:
        lab.setup()
        aid = lab.start("Atlas")["device"]["id"]
        lab.start("Studio", "Atlas")
        until("direct link", lambda: lab.downloads("Studio", "list").get("peers"))
        folder = lab.home("Studio") / "Cinema"
        folder.mkdir()

        def entry():
            return lab.command("Studio", "destinations", "list")["entries"][0]

        with lab.terminal("Studio", "--mode=terminal", cols=80, rows=24) as ui:
            def press(k, wait=None):
                ui.send(k, .16)
                if wait:
                    ui.wait(wait, 5)
            ui.wait("Search or paste")
            press("draft")
            press(F2, "Folder Transfers")
            press("4", "Destinations")
            press("d", "Default inbox")
            press("a", "Cinema")
            press("\r", "Name this destination")
            press("Films")
            press("\r", "Destination added")
            assert entry()["path"] == str(folder)
            press("n", "Name this destination")
            press("\x15")
            press("Media\r", "Name saved")
            assert entry()["label"] == "Media"
            press("\r", "Trusted senders")
            press(" ", "Sender permissions saved")
            assert entry()["senders"] == [aid]
            press(ESC)
            press("p", "Folder hint shared")
            assert entry()["show_path"]
            press("m", "Review each offer")
            press(DOWN)
            press("\r", "updated policy")
            press(ESC)
            press(ESC, "draft")
            job = lab.downloads("Atlas", "add", lab.feed.url("Autumn"))["id"]
            ui.wait("Needs approval")
            press(ESC)
            press("3", "Choose folder")
            press("m", "Cinema")
            press("\r", "Accept this download here?")
            press("a")
            lab.verify(job, "Atlas", "Studio")
            assert Path(lab.job("Studio", job)["path"]).parent == folder
        print("PASS · Bubbles folder picker, rename, grant, hint, policy, focus and acceptance")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    exercise(parser.parse_args().binary)
