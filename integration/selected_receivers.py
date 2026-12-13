#!/usr/bin/env python3
"""One reviewed download, two independent recipients and a late excluded peer."""

import argparse
import os
from hashlib import sha256
from pathlib import Path

from peer_lab import MIB, until
from storage_lab import StorageLab

DOWN, RIGHT, ESC, PEERS = "\x1b[B", "\x1b[C", "\x1b", "\x10"


def online(lab, wanted):
    def check():
        peers = lab.downloads("Atlas", "list")["peers"] or []
        return {
            p["name"] for p in peers if p["online"] and p.get("destinations")
        } == set(wanted)

    until("authenticated receiver set", check, 25)


def key(ui, k, wait=None):
    ui.send(k, 0.13)
    if wait:
        ui.wait(wait, 8)


def target(entry):
    return entry["id"] + "@" + str(entry["revision"])


def make_book(lab, receiver, sender, labels, *, origin="Atlas"):
    paths = {}
    for i, label in enumerate(labels):
        path = lab.home(receiver) / f"private-folder-{i}"
        path.mkdir()
        paths[label] = path
        lab.command(receiver, "destinations", "add", label, path, "--sender", sender)
    # A non-granted entry and the physical paths must not cross the connection.
    lab.command(
        receiver, "destinations", "add", "Unshared", lab.home(receiver) / "hidden"
    )
    rid = lab.downloads(receiver, "list")["device"]["id"]
    menu = lab.command(origin, "destinations", "list", "--peer", rid)
    entries = menu["entries"]
    assert sorted(x["label"] for x in entries) == sorted(labels)
    assert "private-folder" not in str(menu) and "Unshared" not in str(menu)
    return rid, paths, {e["label"]: e for e in entries}


def review_pair(lab, ui, aid, chosen, source, *, origin="Atlas"):
    """Drive identical private routing paths for a link and a multi-file magnet."""
    ids, folders, books = {}, {}, {}
    for name in chosen:
        ids[name], folders[name], books[name] = make_book(
            lab, name, aid, ["Movies", "Series"], origin=origin
        )
    assert books["Mini"]["Movies"]["id"] != books["Studio"]["Movies"]["id"]
    key(ui, PEERS, "Studio")
    key(ui, "u", "All eligible devices")
    for name, label in chosen.items():
        key(ui, DOWN, ids[name])
        key(ui, " ")
        if name == "Mini":
            # A repeated Space must not re-enable every current and future peer.
            key(ui, " ", "select All eligible devices above")
            assert "[ ]  Studio" in ui.text()
        key(ui, RIGHT, "Series")
        assert "Unshared" not in ui.text() and "private-folder" not in ui.text()
        for _ in range(list(books[name]).index(label) + 1):
            key(ui, DOWN)
        key(ui, "\r", "All eligible devices")
    key(ui, "\r", "Search or paste")
    key(ui, source + "\r", "Review download")
    for name, label in chosen.items():
        assert any(
            name in row and ids[name][:6] in row and "→ " + label in row
            for row in ui.text().splitlines()
        ), ui.text()
    assert "Selected devices only" in ui.text()
    return ids, folders


def selected(binary, *, loopback=False):
    with StorageLab(binary, discovery=not loopback, size=8 * MIB + 319) as lab:
        chosen = {"Mini": "Movies", "Studio": "Series"}
        lab.setup(["Atlas", *chosen, "Spare"])
        with lab.terminal(
            "Atlas", "--mode=terminal", fresh=True, cols=96, rows=28
        ) as ui:
            ui.wait("Send only")
            sender = lab.status("Atlas")
            aid = sender["downloads"]["device"]["id"]
            control = Path(sender["socket"])
            assert control.is_socket()
            for name in chosen:
                lab.start_receiver(name, origin="Atlas")
            online(lab, chosen)
            lab.feed.limit = 3 * MIB
            ids, folders = review_pair(lab, ui, aid, chosen, lab.feed.url("Route"))
            ui.resize(68, 18)
            ui.wait("enlarge terminal")
            key(ui, "\r")
            ui.resize(96, 28)
            ui.wait("Selected devices only")
            assert not lab.feed.hits and not lab.downloads("Atlas", "list")["jobs"]
            key(ui, ESC, "Route.bin")
            assert not lab.feed.hits
            key(ui, "\r", "Review download")
            key(ui, "\r")
            job = until(
                "submitted",
                lambda: next(iter(lab.downloads("Atlas", "list")["jobs"]), None),
            )
            jid = job["id"]
            assert set(job["targets"]) == set(ids.values())
            for name, label in chosen.items():
                copy = until(
                    "mirrored prefix",
                    lambda name=name: lab.job(name, jid, minimum=2 * MIB),
                )
                assert Path(copy["folder"]) == folders[name][label]
                assert all(not list(f.iterdir()) for f in folders[name].values())
            print(
                "PASS · review, cancel, distinct peer-specific folders, two mirrored prefixes before completion, no early files"
            )
            lab.stop("Studio")
            lab.start_receiver("Spare", origin="Atlas")
            online(lab, ["Mini", "Spare"])
            lab.feed.limit = lab.feed.size
            lab.verify(jid, "Atlas", "Mini")

            def receipts():
                return lab.job("Atlas", jid)["delivery"]

            until("one receipt", lambda: receipts().get("holders") == [ids["Mini"]], 20)
            assert receipts()["missing"] == 1
            assert "Safe to disconnect" not in ui.text()
            key(ui, "\x03", "Close this temporary peer?")
            key(ui, ESC)
            lab.start_receiver("Studio", origin="Atlas")
            online(lab, [*chosen, "Spare"])
            lab.verify(jid, *chosen)
            until(
                "two receipts",
                lambda: set(receipts().get("holders", [])) == set(ids.values()),
                25,
            )
            assert not receipts().get("missing")
            ui.wait("Safe to disconnect")
            assert not lab.job("Spare", jid) and sum(lab.feed.hits.values()) == 1
            origin = Path(lab.job("Atlas", jid)["path"])
            assert origin.is_relative_to(lab.home("Atlas"))
            key(ui, "\x03")
            assert ui.process.wait(timeout=8) == 0
        # The terminal exits before the temporary host has drained its socket.
        # Match "downloads stop" before issuing the final status request.
        until("sender closed", lambda: not os.path.lexists(control))
        assert not lab.status("Atlas")["running"]
        origin.unlink()
        for name, label in chosen.items():
            lab.stop(name)
            lab.start(name)
            copy = lab.job(name, jid, "complete")
            final = Path(copy["path"])
            assert (
                final.parent == folders[name][label]
                and sha256(final.read_bytes()).hexdigest()
                == lab.feed.digest()
                == copy["sha256"]
            )
            assert all(
                not list(f.iterdir()) for l, f in folders[name].items() if l != label
            )
        assert not origin.exists() and not lab.job("Spare", jid)
        print(
            "PASS · one receipt blocked exit, restart earned both, late peer excluded, both SHA-256 copies survived origin deletion"
        )


def invalid(binary):
    with StorageLab(binary) as lab:
        lab.setup(["Atlas", "Mini", "Studio"])
        aid = lab.start("Atlas")["device"]["id"]
        for name in ["Mini", "Studio"]:
            lab.start(name, "Atlas")
        online(lab, ["Mini", "Studio"])
        mini, _, books = make_book(lab, "Mini", aid, ["Movies"])
        studio, _, other = make_book(lab, "Studio", aid, ["Movies"])
        wrong = studio + "=" + target(books["Movies"])
        correct = studio + "=" + target(other["Movies"])
        assert lab.run(
            "Atlas",
            "downloads",
            "add",
            lab.feed.url("Duplicate"),
            "--peer",
            studio,
            "--destination",
            wrong,
            "--destination",
            correct,
            check=False,
        ).returncode
        assert lab.run(
            "Atlas",
            "downloads",
            "add",
            lab.feed.url("WrongPeer"),
            "--peer",
            mini,
            "--destination",
            correct,
            check=False,
        ).returncode

        def blocked(source, *args):
            jid = lab.downloads(
                "Atlas", "add", lab.feed.url(source), "--peer", studio, *args
            )["id"]
            return until(
                "blocked " + source, lambda: lab.job("Atlas", jid, "needs destination")
            )

        blocked("WrongFolder", "--destination", wrong)
        lab.command(
            "Atlas", "destinations", "remember", studio, target(other["Movies"])
        )
        lab.stop("Studio")
        online(lab, ["Mini"])
        j = blocked("Offline")
        assert j["destinations"][studio]["id"] == other["Movies"]["id"]
        assert not lab.feed.hits
        lab.start("Studio", "Atlas")
        online(lab, ["Mini", "Studio"])
        lab.command(
            "Studio", "destinations", "revoke", other["Movies"]["id"], "--sender", aid
        )
        blocked("Revoked")
        assert not lab.feed.hits and not lab.downloads("Studio", "list")["jobs"]
        print(
            "PASS · duplicate, excluded, wrong same-label ID, remembered offline and revoked destinations fail closed before fetching"
        )


def revoked_before_publish(binary):
    with StorageLab(binary) as lab:
        lab.setup(["Atlas", "Mini"])
        aid = lab.start("Atlas")["device"]["id"]
        lab.start("Mini", "Atlas")
        online(lab, ["Mini"])
        mini, paths, entries = make_book(lab, "Mini", aid, ["Movies"])
        item = entries["Movies"]
        lab.feed.limit = 3 * MIB
        jid = lab.downloads(
            "Atlas",
            "add",
            lab.feed.url("Revoke"),
            "--peer",
            mini,
            "--destination",
            mini + "=" + target(item),
        )["id"]
        until("accepted prefix", lambda: lab.job("Mini", jid, minimum=2 * MIB))
        lab.command("Mini", "destinations", "revoke", item["id"], "--sender", aid)
        lab.feed.limit = lab.feed.size
        lab.verify(jid, "Atlas")

        def settled():
            copy = lab.job("Mini", jid)
            if copy["state"] == "complete":
                raise AssertionError(
                    "receiver published after sender access was revoked"
                )
            return copy if copy["state"] == "needs folder" else None

        blocked = until("permission rechecked at publication", settled)
        assert not blocked.get("path") and not list(paths["Movies"].iterdir())
        assert not lab.job("Atlas", jid)["delivery"].get("holders")
        lab.stop("Mini")
        lab.start("Mini", "Atlas")
        assert lab.job("Mini", jid, "needs folder")
        safe = lab.home("Mini") / "owner-choice"
        safe.mkdir()
        lab.downloads("Mini", "move", jid, "--folder", safe)
        lab.verify(jid, "Mini")
        assert Path(lab.job("Mini", jid)["path"]).parent == safe
        assert not list(paths["Movies"].iterdir()) and sum(lab.feed.hits.values()) == 1
        print(
            "PASS · mid-transfer revocation prevented publication, owner recovered after restart"
        )


def late_default(binary):
    with StorageLab(binary) as lab:
        lab.setup(["Atlas", "Mini", "Studio"])
        lab.start("Atlas")
        mini = lab.start("Mini", "Atlas")
        rid = mini["device"]["id"]
        online(lab, ["Mini"])
        lab.stop("Mini")
        online(lab, [])
        jid = lab.downloads(
            "Atlas",
            "add",
            lab.feed.url("Late"),
            "--peer",
            rid,
            "--destination",
            rid + "=default",
        )["id"]
        lab.verify(jid, "Atlas")
        assert lab.job("Atlas", jid)["delivery"]["missing"] == 1
        folder = Path(mini["folder"])
        assert folder.is_relative_to(lab.home("Mini"))
        folder.mkdir(parents=True, exist_ok=True)
        older = folder / "Late.bin"
        older.write_bytes(b"keep this earlier file")
        lab.start("Studio", "Atlas")
        lab.start("Mini", "Atlas")
        online(lab, ["Mini", "Studio"])
        lab.verify(jid, "Mini")
        until(
            "late receipt",
            lambda: lab.job("Atlas", jid)["delivery"].get("holders") == [rid],
            20,
        )
        result = Path(lab.job("Mini", jid)["path"])
        assert (
            result.parent == folder
            and result != older
            and older.read_bytes() == b"keep this earlier file"
        )
        assert not lab.job("Studio", jid)
        print(
            "PASS · late selected inbox received one verified copy, collision preserved and non-target excluded"
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    parser.add_argument("--loopback", action="store_true",
                        help="connect invitation peers locally with multicast disabled")
    args = parser.parse_args()
    if not __debug__:
        parser.error("enable Python assertions")
    binary = args.binary
    selected(binary, loopback=args.loopback)
    invalid(binary)
    revoked_before_publish(binary)
    late_default(binary)
