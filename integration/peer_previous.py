#!/usr/bin/env python3
"""Check that a pre-role Open LAN peer can receive but cannot confirm delivery."""
import argparse
import os
from pathlib import Path

from peer_automatic import connected, status
from peer_lab import Lab, MIB
from peer_roles import confirmed, quit_terminal, stopped


def mixed(current, previous):
    with Lab(previous, size=6 * MIB, delay=.003) as lab:
        a, b = "Mac", "Legacy"
        for name in (a, b):
            lab.setup([name])
        before = lab.command(b, "--mode=background", "--name", b)
        assert before["lan"] == "open" and not before.get("role")
        lab.binary = current
        # An already-running pre-role host still owns its state. A current
        # terminal may attach to it without claiming a temporary lease.
        with lab.terminal(b) as ui:
            ui.wait("Search or paste")
            assert "Send only" not in ui.text()
            quit_terminal(ui)
        assert status(lab, b)["pid"] == before["pid"]
        with lab.terminal(a) as ui:
            ui.wait("Send only")
            ids = connected(lab, a, b)
            jid = lab.downloads(a, "add", lab.feed.url("Older"))["id"]
            lab.verify(jid, a, b)
            ui.wait("Service copy unconfirmed")
            assert not lab.job(a, jid)["delivery"].get("holders")
            quit_terminal(ui, warn=True)
        stopped(lab, a)
        # Upgrade that receiver at the same path. Nothing is automatically
        # re-offered when the sender returns, even to this known identity.
        lab.downloads(b, "stop")
        current_host = lab.command(b, "--service")
        assert current_host["downloads"]["device"]["id"] == ids[b]
        with lab.terminal(a) as ui:
            ui.wait("Send only")
            connected(lab, a, b)
            job = lab.job(a, jid)
            assert job["history"] and not job.get("delivery", {}).get("holders")
            ui.send("\x1b")
            ui.send("3")
            ui.send("r")
            confirmed(lab, a, jid, ids[b])
            ui.wait("Safe to disconnect")
            quit_terminal(ui)
        stopped(lab, a)
        assert lab.feed.hits["/Older.bin"] == 1
        print("PASS · pre-role host attach, unconfirmed older receiver, same-key upgrade and explicit proof")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary", type=Path)
    p.add_argument("old", type=Path)
    args = p.parse_args()
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
        raise RuntimeError("Use docs/demo/isolated.sh")
    mixed(args.binary, args.old)
