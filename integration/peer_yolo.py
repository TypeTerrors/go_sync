#!/usr/bin/env python3
"""Password-group setup on native PTYs and reciprocal controls on an isolated LAN."""

import argparse
from contextlib import ExitStack
import json
import os
from pathlib import Path
import secrets
import socket

from peer_automatic import connected, online
from peer_lab import Lab, MIB, until
from peer_navigation import F2, UP
from peer_roles import quit_terminal, status
from selected_receivers import DOWN, ESC, PEERS
from setup_wizard import exit_sender, fresh, press


def draft(ui, password, sender=False):
    ui.wait("Setup wizard")
    press(ui, "2" + DOWN * 3 + " ", "● YOLO")
    press(ui, "\r", "Set a shared password")
    press(ui, " ", "Shared password")
    ui.send(password, 0.12)
    assert password.encode() not in ui.raw
    press(ui, "\r", "› Password")
    if sender:
        press(ui, DOWN * 2 + " ", "● Send only")
    press(ui, "\r", "Apply YOLO")
    if sender:
        assert "Send only" in ui.text() and "cannot browse" in ui.text()
    else:
        assert "browse folder names" in ui.text()
        assert "Send and receive automatically" in ui.text()
    assert "Apply Open LAN" not in ui.text()


def saved_key(profile, password):
    file = profile / "group/lan.json"
    saved = json.loads(file.read_bytes())
    assert saved["mode"] == "yolo" and saved["key"] and file.stat().st_mode & 0o077 == 0
    for p in profile.rglob("*"):
        if p.is_file() and p.stat().st_size < 1 << 20:
            assert password.encode() not in p.read_bytes(), "password persisted in profile"
    return saved["key"]


def wizard(binary):
    """No discovery. Leave the saved profile closed."""
    with Lab(binary) as lab:
        # The first profile starts immediately on Apply. Seed offline identity
        # profiles so Apply saves a separate, stopped profile on both systems.
        lab.setup(["Laptop", "Desktop"])
        password = secrets.token_hex(24)
        keys = []
        for name, cols, rows in [("Laptop", 72, 20), ("Desktop", 98, 28)]:
            with lab.terminal(name, "--setup", cols=cols, rows=rows) as ui:
                draft(ui, password)
                assert not list(lab.profile(name).parent.glob("profile-*"))
                assert not status(lab, name)["running"]
                press(ui, "a", "previous profile")
                ui.send(ESC, 0)
                assert ui.process.wait(timeout=5) == 0
                assert password.encode() not in ui.raw
            assert not status(lab, name)["running"]
            (profile,) = lab.profile(name).parent.glob("profile-*")
            assert not (profile / "state").exists()
            keys.append(saved_key(profile, password))
        assert keys[0] == keys[1]
    print("PASS · YOLO wizard, hidden password, review, saved key and no startup on Esc")


def open_settings(ui, receiver):
    ui.wait("Search or paste")
    press(ui, PEERS, "s Settings")
    if receiver not in ui.text():
        press(ui, DOWN, receiver)
    press(ui, "s", "shares these controls")
    assert receiver in ui.text() and "Default inbox" in ui.text()


def start_group(lab, name, password, named=False, prefix=()):
    flag = ["--network", "-"] if named else ["--yolo"]
    result = lab.run(name, "--service", *flag, "--lan-interface", "mirror0",
                     "--no-dht", "--name", name, stdin=password + "\n", prefix=prefix)
    assert password not in result.stdout + result.stderr
    service = json.loads(result.stdout)
    assert service["lan"] == ("named" if named else "yolo")
    assert service["lan_interface"] == "mirror0"
    return service


def switch_from_solo(binary):
    """An existing user can join, detach and return without rewriting Solo."""
    with Lab(binary) as lab, ExitStack() as cleanup:
        name, other = "Laptop", "Desktop"
        fresh(lab, name, other)
        password = secrets.token_hex(24)
        receiver = start_group(lab, other, password)["downloads"]["device"]["id"]
        parent = lab.profile(name).parent
        with lab.terminal(name, "--setup", cols=80, rows=24) as ui:
            ui.wait("Use this computer only")
            press(ui, "\ra", "Local downloads only")
            solo = status(lab, name)
            original = {f: f.read_bytes() for f in (lab.profile(name) / "group").rglob("*") if f.is_file()}
            assert solo["local_only"] and original
            press(ui, F2 + "4", "Saved profiles")
            press(ui, UP + "\r", "Use this computer only")
            draft(ui, password)
            press(ui, "a", "Use now & make default")
            (profile,) = parent.glob("profile-*")
            cleanup.callback(lab.run, name, "peer", "stop", "--profile", profile, check=False)
            press(ui, ESC, "Settings   /   This device")
            press(ui, "p", "Choose a saved profile")
            assert "YOLO" in ui.text() and "Solo" in ui.text()
            press(ui, DOWN + "\r", "Open Cascade now")
            assert "browse folder names" in ui.text()
            assert status(lab, name)["pid"] == solo["pid"] and not (profile / "state").exists()
            press(ui, "a", "Automatic copies")
            peer = status(lab, name)
            assert peer["role"] == "service" and peer["lan"] == "yolo" and Path(peer["profile"]) == profile
            assert saved_key(profile, password) == saved_key(lab.profile(other), password)
            assert password.encode() not in ui.raw
            quit_terminal(ui)
        with lab.terminal(name) as ui:
            ui.wait("Automatic copies")
            assert status(lab, name)["pid"] == peer["pid"]
            open_settings(ui, receiver)
            quit_terminal(ui)
        assert all(f.read_bytes() == data for f, data in original.items())
        lab.run(name, "peer", "stop", "--profile", profile)
        stale = lab.run(name, "downloads", "--profile", profile, "--peer-settings", receiver, check=False)
        assert stale.returncode and not status(lab, name)["running"]
        print("PASS · Solo to YOLO, saved default, bare reattach, original identity unchanged, stale action stayed stopped")


def send_only(binary, prefix=(), bind="127.0.0.1", mounted=None):
    """A laptop can direct copies to the server but never imports its jobs."""
    with Lab(binary, size=6 * MIB + 37, delay=.001, bind=bind) as lab:
        fresh(lab, "Laptop", "Server")
        password = secrets.token_hex(20)
        server = start_group(lab, "Server", password, prefix=prefix)
        movies = mounted or lab.home("Server") / "Movies"
        (movies / "Archive").mkdir(parents=True)
        keep = movies / "Archive" / "unchanged.txt"
        keep.write_text("existing synthetic file")
        prior = lab.downloads("Server", "list")["folder"]
        with lab.terminal("Laptop", "--setup", cols=72, rows=20) as ui:
            draft(ui, password, sender=True)
            press(ui, "a", "Search or paste")
            ui.wait("Send only")
            ids = connected(lab, "Laptop", "Server")
            sender = status(lab, "Laptop")
            assert sender["role"] == "interactive" and sender["lan"] == "yolo"
            assert sender["downloads"]["device"]["mode"] == "off"
            assert server["downloads"]["device"]["mode"] == "automatic"
            assert lab.run("Server", "downloads", "--peer-settings", ids["Laptop"],
                           check=False).returncode
            for flags in (["--service"], ["peer", "attach"]):
                assert lab.run("Laptop", *flags, check=False).returncode
                assert status(lab, "Laptop")["role"] == "interactive"
            open_settings(ui, ids["Server"])
            press(ui, DOWN + "\r", "Starting places")
            if mounted:
                for _ in range(6):
                    if "› /mnt/" in ui.text():
                        break
                    ui.send(DOWN, .1)
                ui.wait("› /mnt/")
                press(ui, "\r", "Media-2/")
                press(ui, " ", "Movies/")
                assert "Browse only" in ui.text() and "Review default inbox" not in ui.text()
                assert "Use this folder" not in ui.text()
            else:
                press(ui, "\r", "Movies/")
            press(ui, " ", "Review default inbox")
            assert str(movies) in ui.text()
            press(ui, ESC, "Use this folder")
            assert "Archive/" in ui.text() and "unchanged.txt" not in ui.text()
            assert lab.downloads("Server", "list")["folder"] == prior
            press(ui, "\r", "Review default inbox")
            assert str(movies) in ui.text() and "Archive" not in ui.text()
            press(ui, "a", "Applied on Server")
            assert Path(lab.downloads("Server", "list")["folder"]) == movies
            press(ui, ESC, "s Settings")
            press(ui, ESC, "Search or paste")
            upstream = lab.downloads("Server", "add", lab.feed.url("ServerJob"))["id"]
            lab.verify(upstream, "Server")
            lab.feed.limit = 3 * MIB
            job = lab.downloads("Laptop", "add", lab.feed.url("LaptopJob"))["id"]
            partial = until("partial on receiver", lambda: lab.job("Server", job, minimum=MIB))
            assert partial["state"] != "complete" and not (movies / "LaptopJob.bin").exists()
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Laptop", "Server")
            assert Path(lab.job("Server", job)["path"]).parent == movies
            assert keep.read_text() == "existing synthetic file"
            if mounted:
                print("PASS · browse-only drive, nonempty Movies, cancel, parent selection and verified delivery")
            until("signed receipt", lambda: lab.job("Laptop", job).get("delivery", {}).get("holders") == [ids["Server"]])
            assert not lab.job("Laptop", upstream)
            assert password.encode() not in ui.raw
            exit_sender(ui, sender)
        assert not status(lab, "Laptop")["running"]
        assert lab.run("Laptop", "--service", check=False).returncode
        assert not status(lab, "Laptop")["running"]
        with lab.terminal("Laptop") as ui:
            ui.wait("Send only")
            assert connected(lab, "Laptop", "Server") == ids
            assert not lab.job("Laptop", upstream)
            assert status(lab, "Server")["pid"] == server["pid"]
            if mounted:
                live_inbox_folders(lab, ui, ids["Server"], mounted)
            exit_sender(ui, status(lab, "Laptop"))
        print("PASS · YOLO send-only setup, remote parent selection, one-way copy, signed receipt, exit and reopen")


def live_inbox_folders(lab, ui, receiver, mounted):
    """The mounted tree is a private tmpfs in the single-host test."""
    shows = mounted / "Shows"
    shows.mkdir()
    # The lower-case child is the fourth item on the second 40-entry page.
    for prefix, count in (("Project", 43), ("zulu", 12)):
        for i in range(count):
            (shows / f"{prefix}{i:02d}").mkdir()
    (shows / ".hidden").mkdir()
    (shows / "Alias").symlink_to(mounted)
    (shows / "File").write_text("synthetic")
    target = shows / "harbor"
    open_settings(ui, receiver)

    def open_shows():
        press(ui, "\r", "Starting places")
        for _ in range(6):
            if "› /mnt/" in ui.text():
                break
            ui.send(DOWN, .1)
        ui.wait("› /mnt/")
        press(ui, "\r", "Media-2/")
        press(ui, "\r", "Movies/")
        press(ui, "\r", "Archive/")
        if "› Use this folder" in ui.text():
            press(ui, DOWN, "› Archive/")
        press(ui, DOWN + "\r", "Project00/")
        assert "Alias/" not in ui.text() and ".hidden/" not in ui.text() and "File/" not in ui.text()

    press(ui, DOWN, "Default inbox")
    open_shows()
    press(ui, "n", "New inbox folder")
    press(ui, target.name + "\r", "Create and use")
    assert str(target) in ui.text() and not target.exists()
    press(ui, "a", "Applied on Server")
    assert target.is_dir() and Path(lab.downloads("Server", "list")["folder"]) == target
    ui.wait("› harbor/")
    assert str(shows) in ui.text() and "Page 2" in ui.text()
    assert "Project42/" in ui.text() and "PgUp Prev" in ui.text()
    assert "PgDn Next" not in ui.text()

    # Names can change without a settings revision. Neither a refresh nor
    # returning to the parent should redisplay an old listing.
    (shows / "fresh").mkdir()
    press(ui, "r", "fresh/")
    press(ui, "\x1b[5~", "Project00/")
    ui.send(DOWN * 40, .25)
    ui.wait("› Project39/")
    press(ui, DOWN, "› Project40/")
    assert "harbor/" in ui.text()
    press(ui, UP + UP, "› Project39/")
    press(ui, "\x1b[6~", "harbor/")
    press(ui, "\x1b[D", "› Shows/")
    (shows / "Added").mkdir()
    press(ui, "\r", "Added/")
    press(ui, ESC, "Default inbox")
    (shows / "Another").mkdir()
    open_shows()
    assert "Another/" in ui.text() and "Page 1" in ui.text()
    assert "PgDn Next" in ui.text()
    assert Path(lab.downloads("Server", "list")["folder"]) == target
    lab.command("Server", "peer", "stop")
    press(ui, "r", "Settings unavailable")
    assert "offline" in ui.text().lower() and "Another/" not in ui.text()
    print("PASS · refreshed mounted inbox, highlighted a new page-two folder, live changes and offline response")


def isolated(binary):
    if os.environ.get("GOSYNC_PRIVATE_LAN") != "1" or {n for _, n in socket.if_nameindex()} != {"lo", "mirror0"}:
        raise RuntimeError("Use docs/demo/isolated.sh with an isolated Linux network namespace")
    switch_from_solo(binary)
    send_only(binary)
    with Lab(binary, size=8 * MIB + 379) as lab:
        group = ("Laptop", "Desktop", "Studio")
        outsiders = ("Wrong", "Named")
        fresh(lab, *group, *outsiders)
        password, different = secrets.token_hex(24), secrets.token_hex(24)
        for name in group[:2]:
            start_group(lab, name, password)
        early = connected(lab, *group[:2])
        start_group(lab, "Wrong", different)
        start_group(lab, "Named", password, named=True)
        with lab.terminal("Studio", "--yolo", "--lan-interface", "mirror0") as ui:
            ui.wait("YOLO group password:")
            ui.send(password + "\r", 0.15)
            ui.wait("Search or paste")
            ids = connected(lab, *group)
            assert early.items() <= ids.items()
            assert password.encode() not in ui.raw
        assert status(lab, "Studio")["role"] == "service"
        print("PASS · fresh gosync --yolo joins a running group and survives terminal exit")
        assert len({saved_key(lab.profile(n), password) for n in group}) == 1
        assert not any(online(lab, n) for n in outsiders)
        for name, flag, value in [("Studio", ["--yolo"], different), ("Named", ["--yolo"], password),
                                  ("Desktop", ["--network", "-"], password)]:
            before = status(lab, name)
            result = lab.run(name, "--service", *flag, stdin=value + "\n", check=False)
            assert result.returncode and value not in result.stderr + result.stdout
            assert before["pid"] == status(lab, name)["pid"]
        print("PASS · three YOLO services discover each other, wrong password and ordinary group excluded")

        first = lab.home("Desktop") / "Projects"
        first.mkdir()
        (first / "private.txt").write_text("fixture")
        (first / ".hidden").mkdir()
        (first / "Alias").symlink_to(lab.home("Laptop"))
        new = first / "Team copies"
        with lab.terminal("Laptop", "--yolo", cols=96, rows=26) as ui:
            ui.wait("YOLO group password:")
            ui.send(password + "\r", 0.15)
            open_settings(ui, ids["Desktop"])
            press(ui, DOWN + "\r", "Starting places")
            press(ui, "\r", "Projects/")
            press(ui, "\r", "No visible subfolders")
            assert all(item not in ui.text() for item in ("private.txt", ".hidden", "Alias"))
            press(ui, "n", "New inbox folder")
            press(ui, "Team copies\r", "Create and use")
            assert not new.exists()
            press(ui, "a", "Applied on Desktop")
            assert new.is_dir() and password.encode() not in ui.raw
        assert status(lab, "Laptop")["running"]
        assert Path(lab.downloads("Desktop", "list")["folder"]) == new

        second = lab.home("Laptop") / "Movies"
        (second / "Archive").mkdir(parents=True)
        (second / "Shows").mkdir()
        existing = second / "Archive" / "existing.txt"
        existing.write_text("preserve")
        with lab.terminal("Desktop", "--mode=terminal", cols=72, rows=20) as ui:
            open_settings(ui, ids["Laptop"])
            press(ui, DOWN + "\r", "Starting places")
            press(ui, "\r", "Movies/")
            press(ui, " ", "Review default inbox")
            assert str(second) in ui.text()
            press(ui, ESC, "Use this folder")
            assert "Archive/" in ui.text() and "Shows/" in ui.text()
            assert Path(lab.downloads("Laptop", "list")["folder"]) != second
            press(ui, "\r", "Review default inbox")
            press(ui, "a", "Applied on Laptop")
        assert Path(lab.downloads("Laptop", "list")["folder"]) == second
        assert existing.read_text() == "preserve"
        print("PASS · reciprocal inbox edits, new folder and nonempty parent selected without changing its children")

        directory = lab.home("Desktop") / "Shared"
        entry = lab.command("Desktop", "destinations", "add", "Photos", directory, "--sender", ids["Laptop"])["entries"][0]
        with lab.terminal("Studio", "downloads", "--profile", lab.profile("Studio"),
                          "--peer-settings", ids["Desktop"]) as ui:
            ui.wait("shares these controls")
            assert ids["Desktop"] in ui.text()
            press(ui, "\r" + DOWN + "\r", "Review change")
            press(ui, "a", "Applied on Desktop")
            assert lab.downloads("Desktop", "list")["device"]["mode"] == "manual"
            press(ui, "\r" + DOWN + "\r", "Review change")
            press(ui, "a", "Applied on Desktop")
            press(ui, DOWN * 2 + "\r", "New destination label")
            press(ui, "\x15Archive\r", "Review change")
            press(ui, "a", "Applied on Desktop")
            ui.wait("Archive")
        renamed = lab.command("Desktop", "destinations", "list")["entries"][0]
        assert renamed["label"] == "Archive" and renamed["id"] == entry["id"]
        assert renamed["senders"] == entry["senders"] == [ids["Laptop"]] and renamed["path"] == entry["path"]
        print("PASS · a group member renamed a destination without gaining sender access or moving the folder")
        assert lab.downloads("Desktop", "list")["device"]["mode"] == "off"
        lab.run("Desktop", "peer", "stop")
        lab.run("Desktop", "--service")
        assert connected(lab, *group) == ids
        saved = lab.downloads("Desktop", "list")
        assert saved["device"]["mode"] == "off" and Path(saved["folder"]) == new
        assert status(lab, "Desktop")["lan_interface"] == "mirror0"
        with lab.terminal("Laptop", "downloads", "--peer-settings", ids["Desktop"]) as ui:
            ui.wait("shares these controls")
            press(ui, "\r", "Skip new offers")
            press(ui, DOWN + "\r", "Review change")
            press(ui, "a", "Applied on Desktop")
        assert lab.downloads("Desktop", "list")["device"]["mode"] == "automatic"
        for name in group:
            book = lab.command(name, "peer", "admin", "list")
            assert book["yolo"] and not book["grants"]
        print("PASS · third member manages receiving, mode, interface and inbox survive restart, group restores automatic")

        for source, target in [("Studio", "Desktop"), ("Desktop", "Laptop")]:
            lab.feed.limit = 3 * MIB
            job = lab.downloads(source, "add", lab.feed.url("sample-" + source))["id"]
            part = until("in-progress copy", lambda: lab.job(target, job, minimum=MIB))
            assert part["state"] != "complete"
            lab.feed.limit = lab.feed.size
            lab.verify(job, *group)
            expected = sorted(ids[name] for name in group if name != source)
            until("both signed receipts", lambda: lab.job(source, job).get("delivery", {}).get("holders") == expected, 20)
            for name, directory in [("Desktop", new), ("Laptop", second)]:
                assert Path(lab.job(name, job)["path"]).parent == directory
        for name in outsiders:
            assert not online(lab, name) and not lab.downloads(name, "list")["jobs"]
        print("PASS · two origins, in-progress copying, signed receipts from both receivers, matching SHA-256, no outsiders")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary")
    parser.add_argument("--isolated", action="store_true")
    args = parser.parse_args()
    if not __debug__:
        parser.error("enable Python assertions")
    os.umask(0o077)
    wizard(args.binary)
    if args.isolated:
        isolated(args.binary)
