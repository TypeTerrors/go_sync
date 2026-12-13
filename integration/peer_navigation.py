#!/usr/bin/env python3
"""Verify shared navigation on real PTYs without external search requests."""

import argparse
from pathlib import Path

from peer_lab import Lab, MIB, until

F2 = "\x1bOQ"
UP, DOWN, ESC = "\x1b[A", "\x1b[B", "\x1b"


def manual_pair(lab):
    # Only Studio has a configured address. Atlas learns the reverse
    # endpoint via the authenticated download connection.
    def only_peer(name):
        peers = lab.command(name, "session", "peers")
        return peers[0] if len(peers) == 1 else None

    for source, target in (("Atlas", "Studio"), ("Studio", "Atlas")):
        peer = until("folder peer " + target, lambda: only_peer(source))
        assert peer["name"] == target and peer["receive_mode"] == "automatic"
        assert peer["id"] == lab.command(target, "session", "list")["device"]["id"]
        assert peer["id"] != lab.downloads(target, "list")["device"]["id"]
        directory = lab.home(source) / "Snapshots"
        directory.mkdir()
        file = directory / "sample.txt"
        file.write_text(source + " to " + target)
        sid = lab.command(source, "session", "create", "--source", directory, "--peer", peer["id"])["id"]

        def arrived():
            for job in lab.command(target, "session", "list")["sessions"]:
                if job["id"] == sid and job.get("folder"):
                    received = Path(job["folder"]) / file.name
                    return received.is_file() and received.read_text() == file.read_text()
            return False

        until("file received", arrived)
        lab.command(source, "session", "finish", sid)
        until("verified", lambda: lab.command(target, "session", "inspect", sid)["state"] == "complete")
    print("PASS · one configured address populated both folder pickers and carried files in both directions")


def navigate(lab, cols, rows):
    label = "Arrival" + str(cols)
    with lab.terminal("Atlas", "--mode=terminal", cols=cols, rows=rows) as ui:
        ui.wait("Search or paste")
        ui.send("coast")
        ui.send(F2)
        ui.wait("Folder Transfers")
        ui.send("2")
        ui.wait("Transfer Manager")
        ui.send("n")
        ui.wait("Choose a source folder")
        ui.send(F2)
        ui.send("1")
        ui.wait("coast")
        lab.feed.limit = 3 * MIB
        job = lab.downloads("Studio", "add", lab.feed.url(label))["id"]
        ui.wait("Incoming")
        until("mirrored bytes while editing", lambda: lab.job("Atlas", job, minimum=MIB))
        ui.send("line\r")
        ui.wait("Coastline After Dark")
        ui.send(F2)
        ui.send("2")
        ui.wait("Choose a source folder")
        ui.send(F2)
        ui.send("3")
        ui.wait("Studio")
        ui.send(F2)
        ui.send("4")
        ui.wait("This device")
        ui.send(F2)
        ui.send("1")
        ui.wait("Coastline After Dark")
        ui.send("b")
        if cols >= 92:
            ui.wait("THIS DEVICE")
        else:
            ui.wait("Inspect copy")
            ui.send(ESC)
            ui.wait("Coastline After Dark")
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Studio", "Atlas")
        print(f"PASS · {cols} × {rows} · typed query, background arrival, folder wizard, settings and sidebar")


def menus(binary):
    with Lab(binary, size=6*MIB, delay=.002) as lab:
        lab.setup()
        lab.start("Atlas")
        with lab.terminal("Atlas", "--mode=terminal", cols=72, rows=20) as ui:
            def press(key, expected):
                ui.send(key, .14)
                ui.wait(expected, 6)
            ui.wait("F2 Menu")
            press("coast", "Enter Search")
            press(F2, "Keyboard shortcuts")
            press(DOWN*3+"\r", "› Receiving")
            ui.wait("Invitation group")
            assert "PID" not in ui.text() and "--network" not in ui.text()
            press("\r", "Review each offer")
            press(DOWN+"\r", "› Receiving")
            assert lab.command("Atlas", "destinations", "list")["device"]["mode"] == "manual"
            press(DOWN+"\r", "Default inbox")
            press(ESC, "› Destinations")
            press(DOWN+"\r", "Studio Archive")
            press(ESC, "› Search sources")
            press(DOWN+"\r", "Trust group")
            assert str(lab.command("Atlas", "peer", "status")["pid"]) in ui.text()
            press(ESC, "› Connection details")
            press(ESC, "coast")
            press("line\r", "Coastline After Dark")
            press(F2, "Download selection")
            lab.feed.limit = 3*MIB
            press(DOWN*4+"\r", "Coastline.bin")
            job = lab.downloads("Atlas", "list")["jobs"][0]["id"]
            until("blocked transfer", lambda: lab.job("Atlas", job, minimum=3*MIB))
            press("\t", "Tab Search")
            press(F2, "Pause download")
            press(DOWN*5+"\r", "Resume")
            assert lab.job("Atlas", job, "paused")
            press(F2, "Resume download")
            press(DOWN*5+"\r", "Pause")
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas")
        print("PASS · 72 × 20 · menu-only settings, draft, download, pause and resume")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    args = parser.parse_args()
    menus(args.binary)
    with Lab(args.binary) as lab:
        lab.setup()
        lab.start("Atlas")
        lab.start("Studio", "Atlas")
        for size in [(96, 28), (80, 24)]:
            navigate(lab, *size)
        manual_pair(lab)
