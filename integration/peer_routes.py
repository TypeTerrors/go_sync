#!/usr/bin/env python3
"""Exercise the sender's Cascade chooser, batch and correction on real peers."""
import argparse
from pathlib import Path

from peer_lab import Lab, MIB, until

ESC, DOWN, RIGHT = "\x1b", "\x1b[B", "\x1b[C"


def destinations(lab, peers):
    aid = lab.start("Atlas")["device"]["id"]
    for name, label in peers.items():
        lab.start(name, "Atlas")
        lab.command(name, "destinations", "add", label, lab.home(name)/label, "--sender", aid)
    until("direct peers", lambda: len([p for p in lab.downloads("Atlas", "list")["peers"]
                                      if p.get("destinations") and p["online"]]) == len(peers))
    return aid


def exercise(binary):
    with Lab(binary) as lab:
        peers = {"Mini": "Projects", "Studio": "Media"}
        lab.setup(["Atlas", *peers])
        destinations(lab, peers)
        lab.feed.limit = 3*MIB
        with lab.terminal("Atlas", "--mode=terminal", cols=80, rows=24) as ui:
            def key(k, wait=None):
                ui.send(k, .15)
                if wait:
                    ui.wait(wait, 5)
            ui.wait("Search or paste")
            key("coast\r", "Coastline After Dark")
            key(" ")
            key(DOWN)
            key(" ")
            key("u", "All eligible devices")
            for name, label in peers.items():
                key(DOWN)
                key(RIGHT, label)
                assert "Approved destinations" in ui.text() and "/tmp" not in ui.text()
                key(DOWN)
                key("\r", "All eligible devices")
                assert "[✓]  All eligible devices" in ui.text()
            key("\r")
            key("d", "Review 2 downloads")
            assert all(label in ui.text() for label in peers.values())
            assert not lab.feed.hits
            key(ESC, "Coastline")
            key("d", "Review 2 downloads")
            key("\r", "Queued 2")
            jobs = lab.downloads("Atlas", "list")["jobs"]
            assert len(jobs) == 2
            for j in jobs:
                for n, label in peers.items():
                    partial = until("assigned copy", lambda: lab.job(n, j["id"], minimum=2*MIB))
                    assert Path(partial["folder"]).name == label
            key("3")
            key(DOWN, "Destination")
            ui.wait(lambda s: "Projects" in s or "Media" in s)
            lab.feed.limit = lab.feed.size
            for j in jobs:
                lab.verify(j["id"], "Atlas", *peers)
            assert sum(lab.feed.hits.values()) == 2
            print("PASS · batch review, escaped submission, per-peer choices and publication at 80 × 24")

    with Lab(binary) as lab:
        lab.setup()
        aid = destinations(lab, {"Studio": "Media"})
        dest = lab.command("Studio", "destinations", "list")["entries"][0]
        with lab.terminal("Atlas", "--mode=terminal") as ui:
            ui.wait("Search or paste")
            key("coast\r", "Coastline After Dark")
            key("u", "All eligible devices")
            key(DOWN)
            key(RIGHT, "Media")
            key(DOWN)
            key("\r")
            key("\r")
            key("d", "Review download")
            lab.command("Studio", "destinations", "revoke", dest["id"], "--sender", aid)
            key("\r", "Check destination")
            key("3", "Correct destinations")
            assert not lab.feed.hits
            key("u", "Correct destinations")
            key(DOWN)
            key(RIGHT, "Previous choice changed")
            key("\r", "All eligible devices")
            key("\r", "Replace the blocked submission")
            key("\r")
            new = until("newly confirmed job", lambda: next((j for j in lab.downloads("Atlas", "list")["jobs"]
                                                       if j["state"] == "complete"), None))
            lab.verify(new["id"], "Atlas", "Studio")
            assert Path(lab.job("Studio", new["id"])["path"]).parent.name == "GoSync"
            assert sum(lab.feed.hits.values()) == 1
            print("PASS · stale choice blocked before GET, deliberate correction, exactly one upstream GET")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    exercise(parser.parse_args().binary)
