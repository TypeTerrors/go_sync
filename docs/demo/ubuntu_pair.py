#!/usr/bin/env python3
"""First download on two independent Ubuntu test desktops. See UBUNTU.md."""

import argparse
import json
import re
from hashlib import sha256
from pathlib import Path

import ubuntu_clips as ui
from peer_lab import MIB, Feed, until


def handshake(message):
    print(message, flush=True)
    input()


def exercise(role, label):
    ui.must_be_guest()
    before = ui.idle()
    device = before["downloads"]["device"]
    assert device["mode"] == "automatic" and before["discovery"]
    assert not before["permanent"]["configured"] and not before["local_only"]
    peers = until(
        "automatic discovery",
        lambda: [
            p["id"] for p in ui.cli("downloads", "list")["peers"] or [] if p["online"]
        ],
    )
    assert len(peers) == 1
    source = role == "source"
    name = label + ".bin"
    if source:
        assert not any(j["name"] == name for j in before["downloads"].get("jobs") or []), (
            "use a new name"
        )

    def checked(expected):
        host = ui.status()
        for key in ("pid", "group", "socket", "profile"):
            assert host[key] == before[key], key
        assert device["id"] == host["downloads"]["device"]["id"]
        copies = [
            j for j in ui.cli("downloads", "list").get("jobs") or [] if j["name"] == name
        ]
        if not copies:
            return None
        assert len(copies) == 1
        job = copies[0]
        assert job["origin"] == (device["id"] if source else peers[0])
        assert job["state"] not in ("failed", "canceled", "needs folder"), job["state"]
        local = next(p for p in job["progress"] if p["id"] == device["id"])
        amount = local["verified_bytes"]
        if amount < expected * MIB or (expected == 24 and job["state"] != "complete"):
            return None
        assert job["total"] == 24 * MIB and amount == expected * MIB
        evidence = {
            "role": role,
            "pid": host["pid"],
            "device": device["id"],
            "job": job["id"],
            "verified": amount,
            "state": job["state"],
        }
        if expected == 24:
            digest = sha256(Path(job["path"]).read_bytes()).hexdigest()
            assert (
                digest
                == job["sha256"]
                == sha256(bytes(range(256)) * (24 * MIB // 256)).hexdigest()
            )
            evidence["sha256"] = digest
        print(json.dumps(evidence), flush=True)
        return job["id"]

    def follow():
        ui.show_menu("Activity…", "Activity")
        ui.job_row(name)
        ui.click(name, "table cell", count=2)
        ui.wait_window("Terminal")
        ui.tty(name)

    feed = Feed(size=24 * MIB, delay=0.009) if source else None
    try:
        if source:
            feed.limit = 8 * MIB
            ui.show_menu("Search & Download…", "Terminal")
            ui.tty("Search or paste")
            ui.write(feed.url(label))
            ui.key("Return")
            ui.tty(name)
        job_id = until("first verified bytes", lambda: checked(8), timeout=90)
        if not source:
            follow()
        ui.close_terminal()
        if not source:
            ui.dismiss("GoSync Activity")
        ui.leave_tray()
        until("GoSync window closed", lambda: not ui.tty_text())
        handshake(
            "Detached at 8 MiB. Once both are detached, press Enter here, source first."
        )
        if source:
            feed.limit = 16 * MIB
        assert until("detached progress", lambda: checked(16), timeout=90) == job_id
        assert not ui.exported_menu() and not ui.tty_text()
        handshake("Advanced to 16 MiB without interfaces. Once both are here, press Enter to reopen.")
        ui.open_indicator()
        ui.idle()
        follow()
        if source:
            ui.tty("Enter Inspect")
            ui.key("Down")
            ui.tty("m Request move")
            ui.tty("p Pause")
            if before["downloads"].get("jobs"):
                ui.tty("j Jobs")
            ui.key("Up")
        handshake(
            "Reopened at 16 MiB. When both show the same job, press Enter here, source first."
        )
        if source:
            feed.limit = feed.size
        assert until("final digest", lambda: checked(24), timeout=90) == job_id
        ui.tty("All copies ready")
        if source:
            assert sum(feed.hits.values()) == 1
            print("One upstream GET")
        ui.close_terminal()
        ui.dismiss("GoSync Activity")
        ui.leave_tray()
        assert ui.status()["pid"] == before["pid"]
        print("PASS", role, name)
    finally:
        if feed:
            feed.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("role", choices=("source", "receiver"))
    parser.add_argument(
        "label", help="The same fresh basename on both machines, without the extension"
    )
    args = parser.parse_args()
    if not re.fullmatch("[A-Za-z0-9_-]{1,24}", args.label):
        parser.error("choose a short alphanumeric label")
    exercise(args.role, args.label)
