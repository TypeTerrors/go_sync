#!/usr/bin/env python3
"""A real private torrent from wizard setup through two independently verified routes."""

import argparse
import os
import socket
from hashlib import sha256
from pathlib import Path

from peer_automatic import connected
from peer_lab import Lab, until
from peer_roles import quit_terminal, status, stopped
from peer_sources import MAC, SourceLab, check_album, current_job, seeder
from selected_receivers import DOWN, ESC, key, review_pair


def digests(folder):
    return {
        f.relative_to(folder): sha256(f.read_bytes()).digest()
        for f in folder.rglob("*")
        if f.is_file()
    }


def routed_magnet(binary):
    with seeder() as (data, command), SourceLab(binary) as lab:
        chosen = {"Mini": "Movies", "Studio": "Series"}
        for name in (MAC, *chosen):
            lab.setup([name])
        for name in chosen:
            host = lab.command(name, "--service", "--name", name, "--no-dht")
            assert host["lan"] == "named" and host["role"] == "service"
        with Lab.terminal(lab, MAC, "--setup") as ui:
            ui.wait("Setup wizard")
            key(ui, "2", "Send only")
            key(ui, DOWN * 2 + " ", "Private phrase")
            key(ui, lab.phrase + "\r\r", "Review setup")
            assert lab.phrase.encode() not in ui.raw
            key(ui, "a", "Search or paste")
            origin = status(lab, MAC)
            assert origin["role"] == "interactive" and origin["lan"] == "named"
            ids = connected(lab, MAC, *chosen)
            magnet = "magnet:?xt=urn:btih:" + data["hash"]
            targets, paths = review_pair(lab, ui, ids[MAC], chosen, magnet, origin=MAC)
            assert all(ids[n] == targets[n] for n in chosen)
            assert not lab.downloads(MAC, "list")["jobs"] and command("queries") == 0
            key(ui, "\r", "Finding metadata")
            jid = current_job(lab)
            command("serve")
            ui.wait("Field Recordings", 55)
            original = until("origin album", lambda: lab.job(MAC, jid, "complete"), 60)
            check_album(lab, original, data)
            assert set(original["targets"]) == set(targets.values())
            assert (
                command("queries") > 0
                and not lab.feed.hits
                and not lab.feed.catalog_hits
            )
            want = digests(Path(data["path"]))
            assert len(want) == 30
            albums = {}
            for name, label in chosen.items():
                row = until(
                    "verified album on " + name,
                    lambda name=name: lab.job(name, jid, "complete"),
                    30,
                )
                album = Path(row["path"]).resolve(strict=True)
                assert (
                    album.is_relative_to(lab.home(name))
                    and album.parent == paths[name][label]
                )
                assert not row.get("info_hash") and row["sha256"] == original["sha256"]
                assert row["total"] == data["bytes"] and digests(album) == want
                for other, directory in paths[name].items():
                    if other != label:
                        assert not list(directory.iterdir())
                albums[name] = album

            def proofs():
                delivery = lab.job(MAC, jid)["delivery"]
                return set(delivery.get("holders") or []) == set(
                    targets.values()
                ) and not delivery.get("missing")

            until("two signed album confirmations", proofs, 25)
            ui.wait("Safe to disconnect")
            print(
                "PASS · private wizard to magnet, two routes, 30 matching files each and independent receipts"
            )
            # A complete copy on Mini must not cover a missing track on Studio.
            track = albums["Studio"] / "Day 01/Track 01.raw"
            held = lab.home("Studio") / "held.raw"
            track.rename(held)
            try:
                key(ui, "\x03", "Waiting for a verified service copy")
                key(ui, ESC)
                until("lost track", lambda: lab.job("Studio", jid, "removed locally"))
                assert not proofs()
            finally:
                held.rename(track)
            until("restored album", lambda: lab.job("Studio", jid, "complete"))
            until("renewed confirmations", proofs, 25)
            quit_terminal(ui)
        stopped(lab, MAC)
        for name in chosen:
            assert digests(albums[name]) == want
        print(
            "PASS · a missing nested file blocked handoff despite another complete copy, restoration cleared it"
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    if (
        not __debug__
        or os.getenv("GOSYNC_PRIVATE_LAN") != "1"
        or not os.getenv("GOSYNC_DEMO_SEED")
        or os.uname().nodename != "Atlas"
        or {n for _, n in socket.if_nameindex()} != {"lo", "mirror0"}
    ):
        raise SystemExit("Run with docs/demo/swarm.sh and assertions enabled")
    routed_magnet(args.binary.resolve(strict=True))
