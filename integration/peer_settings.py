#!/usr/bin/env python3
"""Exercise direct delegated settings on the native GoSync control socket and PTY."""

import argparse
import json
from pathlib import Path

from peer_lab import Lab, until
from selected_receivers import DOWN, ESC, PEERS, key
from storage_lab import StorageLab


def admin(lab, name, *args, reject=False):
    # Keep the private fixture's proof of identity and explicit --profile even
    # for a read while the host is stopped. Admin commands must never launch it.
    selector = lab._selector(name, args)
    result = Lab.run(lab, name, "peer", "admin", *args, *selector, check=not reject)
    if reject:
        assert result.returncode != 0
        return
    return json.loads(result.stdout)


def linked(lab, name, other, connected=True):
    def check():
        return connected == any(
            p["id"] == other and p["online"]
            for p in lab.downloads(name, "list")["peers"] or []
        )

    until("direct link on " + name, check, 20)


def peers(ui, rid):
    key(ui, PEERS, "s Settings")
    if rid not in ui.text():
        key(ui, DOWN, rid)
    key(ui, "s", rid)


def exercise(binary):
    with StorageLab(binary) as lab:
        lab.setup(["Atlas", "Mini", "Studio"])
        admin(lab, "Mini", "list", reject=True)
        assert not lab.status("Mini")["running"]
        aid = lab.start("Atlas")["device"]["id"]
        rid = lab.start("Mini", "Atlas")["device"]["id"]
        sid = lab.start("Studio", "Mini")["device"]["id"]
        linked(lab, "Atlas", rid)
        linked(lab, "Studio", rid)
        folder = lab.home("Mini") / "private-inbox"
        folder.mkdir()
        inbox = admin(lab, "Mini", "inbox-add", "Work", folder)["inboxes"][0]["id"]
        approved = lab.home("Mini") / "private-series"
        d = lab.command(
            "Mini", "destinations", "add", "Series", approved, "--sender", aid
        )["entries"][0]["id"]
        lab.command(
            "Mini", "destinations", "add", "Hidden", lab.home("Mini") / "owner-only"
        )
        admin(lab, "Mini", "inbox-add", "Not allowed", approved, reject=True)
        admin(lab, "Mini", "grant", aid, "--access", d + "=" + aid, reject=True)
        admin(lab, "Mini", "grant", aid, "--inbox", d, reject=True)
        assert not admin(lab, "Mini", "list")["grants"]

        def book():
            return lab.command("Mini", "destinations", "list")

        def mode():
            return book()["device"]["mode"]

        def grant():
            return admin(
                lab,
                "Mini",
                "grant",
                aid,
                "--mode",
                "--inbox",
                inbox,
                "--rename",
                d,
                "--access",
                d + "=" + sid,
            )

        with lab.terminal("Atlas", "--mode=terminal", cols=72, rows=20) as ui:
            ui.wait("Search or paste")
            peers(ui, rid)
            ui.wait("access refused")
            assert "peer admin list" in ui.text() and "Cascade → YOLO" in ui.text()
            admin(lab, "Mini", "grant", aid, "--read-only")
            key(ui, "r", "Read only")
            assert "Series" not in ui.text() and "Work" not in ui.text()
            key(ui, "\r", "Read only")
            assert mode() == "automatic"
            grant()
            key(ui, "r", "Destination label")
            assert "Hidden" not in ui.text() and "private-" not in ui.text()
            key(ui, "\r", "Accept new copies")
            key(ui, DOWN, "Ask on the receiver")
            key(ui, "\r", "Review change")
            key(ui, ESC, "Ask on the receiver")
            key(ui, ESC, "Receiving mode")
            assert mode() == "automatic"
            key(ui, "\r", "Accept new copies")
            key(ui, DOWN)
            key(ui, "\r", "Review change")
            lab.command("Mini", "destinations", "mode", "off")
            key(ui, "a", "settings changed")
            assert mode() == "off"
            key(ui, "r", "Receiving mode")
            key(ui, "\r", "Skip new offers")
            key(ui, DOWN, "Accept new copies")
            key(ui, "\r", "Review change")
            assert mode() == "off"
            key(ui, "a", "Applied on Mini")
            assert mode() == "automatic"
            print(
                "PASS · no autostart, explicit grant, read-only, cancel, stale rejection and remote recovery from receiving off"
            )

            key(ui, DOWN, "approved inbox")
            key(ui, "\r", "Work")
            assert "private-inbox" not in ui.text()
            key(ui, "\r", "Review change")
            assert str(folder) != book()["default"]["path"]
            key(ui, "a", "Applied on Mini")
            assert str(folder) == book()["default"]["path"]
            key(ui, DOWN, "Change the label")
            key(ui, "\r", "New destination label")
            key(ui, "\x15Archive\r", "Review change")
            key(ui, "a", "Applied on Mini")
            assert book()["entries"][0]["label"] == "Archive"
            key(ui, DOWN, sid)
            key(ui, "\r", "Review change")
            assert "Allowed" in ui.text() and sid in ui.text()
            key(ui, "a", "Applied on Mini")
            assert sid in book()["entries"][0]["senders"]
            public = lab.command("Studio", "destinations", "list", "--peer", rid)[
                "entries"
            ]
            assert [x["label"] for x in public] == ["Archive"]
            with lab.terminal("Studio", "--mode=terminal") as second:
                second.wait("Search or paste")
                peers(second, rid)
                second.wait("access refused")
            key(ui, "\r", "Review change")
            key(ui, "a", "Applied on Mini")
            assert sid not in book()["entries"][0]["senders"]
            assert not lab.command("Studio", "destinations", "list", "--peer", rid)[
                "entries"
            ]
            print(
                "PASS · opaque inbox and renamed label, one sender allowed then revoked, sender could not read settings"
            )

            key(ui, "r", "Receiving mode")
            key(ui, "\r", "Accept new copies")
            key(ui, DOWN)
            key(ui, "\r", "Review change")
            lab.stop("Mini")
            linked(lab, "Atlas", rid, False)
            key(ui, "a", "offline")
            assert "Applied on" not in ui.text()
            lab.start("Mini", "Atlas")
            linked(lab, "Atlas", rid)
            assert mode() == "automatic" and book()["default"]["path"] == str(folder)
            key(ui, "r", "Archive")
            assert "Work" in ui.text() and "private-" not in ui.text()
            assert admin(lab, "Mini", "list")["grants"][0]["device"] == aid
            key(ui, "\r", "Accept new copies")
            key(ui, DOWN)
            key(ui, "\r", "Review change")
            admin(lab, "Mini", "revoke", aid)
            key(ui, "a", "access refused")
            assert mode() == "automatic" and "Archive" not in ui.text()
            key(ui, "r", "access refused")
            key(ui, ESC, "s Settings")

        jid = lab.downloads("Atlas", "add", lab.feed.url("Approved"), "--peer", rid)[
            "id"
        ]
        lab.verify(jid, "Atlas", "Mini")
        final = Path(lab.job("Mini", jid)["path"])
        assert final.parent == folder
        lab.stop("Mini")
        lab.start("Mini", "Atlas")
        assert not admin(lab, "Mini", "list")["grants"]
        admin(lab, "Mini", "inbox-remove", inbox)
        local = lab.home("Mini") / "owner-recovered"
        lab.command("Mini", "destinations", "default", local)
        lab.command("Mini", "destinations", "mode", "manual")
        assert (
            book()["default"]["path"] == str(local)
            and mode() == "manual"
            and final.is_file()
        )
        print(
            "PASS · offline edit, restart persistence, revoked draft, verified real delivery and local owner recovery"
        )


def previous_receiver(binary, previous):
    with StorageLab(binary) as lab:
        lab.setup(["Atlas", "Mini"])
        aid = lab.start("Atlas")["device"]["id"]
        current = lab.binary
        lab.binary = Path(previous).resolve(strict=True)
        rid = lab.start("Mini", "Atlas")["device"]["id"]
        folder = lab.home("Mini") / "original-library"
        dest = lab.command(
            "Mini", "destinations", "add", "Original", folder, "--sender", aid
        )["entries"][0]
        lab.binary = current
        linked(lab, "Atlas", rid)
        with lab.terminal("Atlas", "--mode=terminal") as ui:
            ui.wait("Search or paste")
            peers(ui, rid)
            ui.wait("unsupported")
            assert "Applied on" not in ui.text()
        route = f"{rid}={dest['id']}@{dest['revision']}"
        jid = lab.downloads(
            "Atlas",
            "add",
            lab.feed.url("Previous"),
            "--peer",
            rid,
            "--destination",
            route,
        )["id"]
        lab.verify(jid, "Atlas", "Mini")
        until(
            "legacy receipt",
            lambda: lab.job("Atlas", jid)["delivery"].get("holders") == [rid],
            20,
        )
        final = Path(lab.job("Mini", jid)["path"])
        assert final.parent == folder
        lab.stop("Mini")
        # Atlas keeps the last successful poll online briefly. Observe the
        # disconnect so the next link must belong to the upgraded process.
        linked(lab, "Atlas", rid, connected=False)
        assert lab.start("Mini", "Atlas")["device"]["id"] == rid
        linked(lab, "Atlas", rid)
        lab.verify(jid, "Mini")
        assert not admin(lab, "Mini", "list")["grants"]
        with lab.terminal("Atlas", "--mode=terminal") as ui:
            ui.wait("Search or paste")
            peers(ui, rid)
            ui.wait("access refused")
        print(
            "PASS · previous private receiver reported unsupported, delivery and receipt worked, upgrade retained identity and files without grants"
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    parser.add_argument("--previous")
    args = parser.parse_args()
    exercise(args.binary)
    if args.previous:
        previous_receiver(args.binary, args.previous)
