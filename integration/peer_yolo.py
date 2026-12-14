#!/usr/bin/env python3
"""Password-group setup on native PTYs and reciprocal controls on an isolated LAN."""

import argparse
import json
import os
from pathlib import Path
import secrets
import socket

from peer_automatic import connected, online
from peer_lab import Lab, MIB, until
from peer_roles import status
from selected_receivers import DOWN, ESC, PEERS
from setup_wizard import fresh, press


def draft(ui, password):
    ui.wait("Setup wizard")
    press(ui, "2" + DOWN * 3 + " ", "● YOLO")
    press(ui, "\r", "Set a shared password")
    press(ui, " ", "Shared password")
    ui.send(password, 0.12)
    assert password.encode() not in ui.raw
    press(ui, "\r\r", "Apply YOLO")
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


def start_group(lab, name, password, named=False):
    flag = ["--network", "-"] if named else ["--yolo"]
    result = lab.run(name, "--service", *flag, "--lan-interface", "mirror0",
                     "--no-dht", "--name", name, stdin=password + "\n")
    assert password not in result.stdout + result.stderr
    service = json.loads(result.stdout)
    assert service["lan"] == ("named" if named else "yolo")
    assert service["lan_interface"] == "mirror0"
    return service


def isolated(binary):
    if os.environ.get("GOSYNC_PRIVATE_LAN") != "1" or {n for _, n in socket.if_nameindex()} != {"lo", "mirror0"}:
        raise RuntimeError("Use docs/demo/isolated.sh with an isolated Linux network namespace")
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

        second = lab.home("Laptop") / "Incoming"
        second.mkdir()
        with lab.terminal("Desktop", "--mode=terminal", cols=72, rows=20) as ui:
            open_settings(ui, ids["Laptop"])
            press(ui, DOWN + "\r", "Starting places")
            press(ui, "\r", "Incoming/")
            press(ui, "\r", "No visible subfolders")
            press(ui, "u", "Review default inbox")
            press(ui, "a", "Applied on Laptop")
        assert Path(lab.downloads("Laptop", "list")["folder"]) == second
        print("PASS · reciprocal inbox edits, one new directory and one existing directory, no grants")

        with lab.terminal("Studio", "downloads", "--profile", lab.profile("Studio"),
                          "--peer-settings", ids["Desktop"]) as ui:
            ui.wait("shares these controls")
            assert ids["Desktop"] in ui.text()
            press(ui, "\r" + DOWN + "\r", "Review change")
            press(ui, "a", "Applied on Desktop")
            assert lab.downloads("Desktop", "list")["device"]["mode"] == "manual"
            press(ui, "\r\x1b[A\r", "Review change")
            press(ui, "a", "Applied on Desktop")
        assert lab.downloads("Desktop", "list")["device"]["mode"] == "automatic"
        lab.run("Desktop", "peer", "stop")
        lab.run("Desktop", "--service")
        assert connected(lab, *group) == ids
        assert Path(lab.downloads("Desktop", "list")["folder"]) == new
        assert status(lab, "Desktop")["lan_interface"] == "mirror0"
        for name in group:
            book = lab.command(name, "peer", "admin", "list")
            assert book["yolo"] and not book["grants"]
        print("PASS · third member manages receiving, saved password group, interface and inbox survive restart")

        for source, target in [("Studio", "Desktop"), ("Desktop", "Laptop")]:
            lab.feed.limit = 3 * MIB
            job = lab.downloads(source, "add", lab.feed.url("sample-" + source))["id"]
            part = until("in-progress copy", lambda: lab.job(target, job, minimum=MIB))
            assert part["state"] != "complete"
            lab.feed.limit = lab.feed.size
            lab.verify(job, *group)
            for name, directory in [("Desktop", new), ("Laptop", second)]:
                assert Path(lab.job(name, job)["path"]).parent == directory
        for name in outsiders:
            assert not online(lab, name) and not lab.downloads(name, "list")["jobs"]
        print("PASS · two origins, in-progress copying, SHA-256 on every peer, outsiders received nothing")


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
