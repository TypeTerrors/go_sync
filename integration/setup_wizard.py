#!/usr/bin/env python3
"""Exercise real setup screens with synthetic homes on loopback or an isolated LAN."""

import argparse
import json
import os
import secrets
import shlex
import signal
import socket
import subprocess
import sys
from contextlib import ExitStack
from hashlib import sha256
from pathlib import Path

from peer_lab import Lab, MIB, until
from peer_navigation import DOWN, ESC, F2, UP
from peer_roles import quit_terminal, status, stopped

RIGHT = "\x1b[C"
LEFT = "\x1b[D"


def fresh(lab, *names):
    for name in names:
        lab.home(name).mkdir()
        lab.ports[name] = 0


def press(ui, keys, expected):
    ui.send(keys, 0.08)
    ui.wait(expected, 6)


def no_peer(lab, name, ui):
    assert not lab.profile(name).parent.exists(), "preview changed settings"
    home = lab.home(name)
    assert not any(home.rglob("*.service")) and not any(home.rglob("*.plist"))
    process = Path("/proc") / str(ui.process.pid)
    if (process / "fd").exists():
        for file in (process / "fd").iterdir():
            try:
                assert not os.readlink(file).startswith("socket:"), (
                    "setup opened a socket"
                )
            except FileNotFoundError:
                pass
    elif sys.platform == "darwin":
        check = subprocess.run(
            ["/usr/sbin/lsof", "-nP", "-a", "-p", str(ui.process.pid), "-i"],
            capture_output=True, text=True, timeout=5,
        )
        assert ui.process.poll() is None
        assert check.returncode == 1 and not check.stdout and not check.stderr, (
            "setup opened a network socket or the socket check failed"
        )
    assert not status(lab, name)["running"]


def preview_and_solo(binary):
    with Lab(binary, size=8 * MIB + 317) as lab:
        name = "Studio"
        fresh(lab, name)
        with lab.terminal(name, "--setup", cols=72, rows=20) as ui:
            ui.wait("Use this computer only")
            no_peer(lab, name, ui)
            press(ui, RIGHT, "Desktop PC")
            assert "Laptop" in ui.text() and "● Everyone on my LAN" in ui.text()
            assert "Each computer keeps a copy." in ui.text()
            assert "● Send and receive automatically" in ui.text()
            before = ui.text()
            ui.wait(lambda screen: screen != before)
            press(ui, RIGHT, "Deletions sync too")
            press(ui, LEFT, "Each computer keeps a copy.")
            press(ui, "\r", "Apply Open LAN")
            assert "automatically accept files" in ui.text()
            no_peer(lab, name, ui)
            press(ui, ESC, "Who can participate?")
            press(ui, DOWN * 6 + " \r", "You approve each job")
            no_peer(lab, name, ui)
            press(ui, ESC, "Ask before receiving")
            press(ui, "2" + DOWN + " \r", "Set a shared password")
            no_peer(lab, name, ui)
            press(ui, "1\r", "Review setup")
            press(ui, "\r", "Apply")
            no_peer(lab, name, ui)
            press(ui, ESC, "Use this computer only")
            ui.send("q", 0)
            assert ui.process.wait(timeout=5) == 0
        assert not lab.profile(name).parent.exists()
        with lab.terminal(name, "--mode=terminal", "--setup") as ui:
            ui.wait("Use this computer only")
            press(ui, "m", "Static")
            press(ui, " ", "Keep edit")
            press(ui, "\x15~/Local\r", "~/Local")
            press(ui, "\r", "Review setup")
            no_peer(lab, name, ui)
            press(ui, "a", "Search or paste")
            ui.wait("Local downloads only")
            first = status(lab, name)
            assert first["local_only"] and not first["discovery"]
            # The inbox itself is created lazily. Its parent may be reached
            # through /tmp on macOS, while the daemon stores /private/tmp.
            expected = lab.home(name).resolve(strict=True) / "Local"
            assert Path(lab.downloads(name, "list")["folder"]) == expected
            press(ui, F2 + "4", "Setup wizard")
            press(ui, UP + "\r", "Use this computer only")
            press(ui, "2", "Desktop PC")
            press(ui, ESC, "Settings   /   This device")
            assert not list(lab.profile(name).parent.glob("profile-*"))
            press(ui, "\r", "Use this computer only")
            press(ui, "\r", "Save a separate profile")
            press(ui, "a", "previous profile")
            assert "--profile" not in ui.text()
            press(ui, "c", "Command for this profile")
            command = saved_command(ui.text(), lab.home(name))
            (extra,) = lab.profile(name).parent.glob("profile-*")
            assert command == ["gosync", "--mode=terminal", "--profile", str(extra)]
            assert "Use now & make default" in ui.text()
            press(ui, ESC, "Settings   /   This device")
            assert len(list(lab.profile(name).parent.glob("profile-*"))) == 1
            assert status(lab, name)["pid"] == first["pid"]
        stopped(lab, name)
        with lab.terminal(name, *command[1:]) as second:
            second.wait("Local downloads only")
            current = lab.command(name, "--status", "--profile", extra, "--json")
            assert (
                current["local_only"]
                and current["downloads"]["device"]["id"]
                != first["downloads"]["device"]["id"]
            )
            assert not status(lab, name)["running"]
        until(
            "second profile stopped",
            lambda: (
                not lab.command(name, "--status", "--profile", extra, "--json")[
                    "running"
                ]
            ),
        )
        resume_solo(lab, name, first["downloads"]["device"]["id"], expected)
        print(
            "PASS · no writes, sockets or autostart in preview, cancel, Solo, extra profile and bare restart"
        )


def resume_solo(lab, name, device, folder):
    """Quit in the middle of a local HTTP download and resume from the UI."""
    def check_host():
        host = status(lab, name)
        assert host["local_only"] and not host["discovery"] and not host.get("lan")
        assert host["downloads"]["device"]["id"] == device
        return host["pid"]

    checkpoint = 3 * MIB
    lab.feed.limit = checkpoint
    with lab.terminal(name) as ui:
        ui.wait("Local downloads only")
        pid = check_host()
        press(ui, lab.feed.url("Solo") + "\r", "Solo.bin")
        (job,) = until("one local job", lambda: lab.downloads(name, "list")["jobs"])
        jid = job["id"]
        until("verified prefix", lambda: lab.job(name, jid, minimum=checkpoint))
        assert not (folder / "Solo.bin").exists()
        # The in-app switch uses the same last-terminal guard as quitting.
        # Declining it must also clear the pending switch on a later quit.
        press(ui, F2 + "4", "Saved profiles")
        press(ui, "p", "Choose a saved profile")
        press(ui, DOWN + "\ra", "Pause here and switch to Solo")
        press(ui, "\r", "Settings   /   This device")
        assert check_host() == pid
        assert not (lab.profile(name).parent / "selected-peer.json").exists()
        quit_terminal(ui, warn=True)
    stopped(lab, name)
    lab.feed.limit = lab.feed.size
    with lab.terminal(name) as ui:
        ui.wait("Paused")
        assert check_host() != pid
        (saved,) = lab.downloads(name, "list")["jobs"]
        assert saved["id"] == jid and saved["state"] == "paused" and saved["history"]
        assert lab.feed.offsets["/Solo.bin"] == [0]
        ui.send(ESC)
        press(ui, "3", "Resume")
        ui.send("p")
        lab.verify(jid, name)
        (done,) = lab.downloads(name, "list")["jobs"]
        assert Path(done["path"]) == folder / "Solo.bin" and done["id"] == jid
        assert lab.feed.offsets["/Solo.bin"] == [0, checkpoint]
        quit_terminal(ui)
    stopped(lab, name)
    assert sha256((folder / "Solo.bin").read_bytes()).hexdigest() == lab.feed.digest()
    print("PASS · Solo resumed the same job at 3 MiB and retained the verified file after exit")


def saved_command(screen, home):
    """Read the one- or two-line shell command shown on the Saved page."""
    lines = iter(line.strip() for line in screen.splitlines())
    invoke = next((line for line in lines if line.startswith("gosync ")), "")
    assert invoke, "missing Saved command"
    if invoke.endswith(" \\"):
        continuation = next(lines, "")
        assert continuation, "missing Saved command continuation"
        invoke = invoke[:-1] + continuation
    return shlex.split(invoke.replace('"$HOME"', shlex.quote(str(home))))


def named_draft(ui, phrase, *, sender):
    press(ui, "2", "Who can participate?")
    press(ui, DOWN + " ", "● Computers with a shared password")
    press(ui, DOWN * 3 + " ", "Shared password")
    ui.send(phrase, 0.1)
    assert phrase.encode() not in ui.raw
    press(ui, "\r", "› Password")
    if sender:
        press(ui, DOWN * 2 + " ", "● Send only")
    press(ui, "\r", "Review setup")
    assert "Named LAN" in ui.text() and "Apply Open LAN" not in ui.text()
    assert ("Send only" if sender else "Send and receive automatically") in ui.text()
    assert phrase.encode() not in ui.raw


def exit_sender(ui, peer):
    # The short-lived host can still be draining its control socket after
    # the terminal exits. Wait for that exact socket before probing status.
    control = Path(peer["socket"])
    assert control.is_socket()
    quit_terminal(ui)
    until("sender closed", lambda: not os.path.lexists(control), 7)


def cascade(binary):
    with Lab(binary) as lab:
        phrase = secrets.token_hex(28)
        fresh(lab, "Origin", "Vault")
        for name in ("Vault", "Origin"):
            with lab.terminal(name, "--setup") as ui:
                ui.wait("Setup wizard")
                named_draft(ui, phrase, sender=name == "Origin")
                no_peer(lab, name, ui)
                press(ui, "a", "Search or paste")
                current = status(lab, name)
                assert current["lan"] == "named" and current["discovery"]
                assert current["role"] == (
                    "service" if name == "Vault" else "interactive"
                )
                for path in lab.profile(name).rglob("*"):
                    if path.is_file() and path.suffix in {".json", ".log"}:
                        assert phrase.encode() not in path.read_bytes()
                if name == "Origin":
                    peer = status(lab, "Vault")
                    assert peer["role"] == "service"
                    ui.wait("Automatic copies", 14)
                    # A shared phrase authenticates discovery. Only an explicit
                    # local grant authorizes changes from a temporary sender.
                    press(ui, "\x10", "s Settings")
                    press(ui, "s", "access refused")
                    owner = current["downloads"]["device"]["id"]
                    lab.command("Vault", "peer", "admin", "grant", owner, "--mode")
                    press(ui, "r", "Receiving mode")
                    press(ui, "\r", "Accept new copies")
                    press(ui, DOWN, "Ask on the receiver")
                    press(ui, "\r", "Review change")
                    press(ui, "a", "Applied on")
                    assert (
                        lab.command("Vault", "destinations", "list")["device"]["mode"]
                        == "manual"
                    )
                    lab.command("Vault", "peer", "admin", "revoke", owner)
                    lab.command("Vault", "destinations", "mode", "automatic")
                    press(ui, ESC, "s Settings")
                    press(ui, ESC, "Search or paste")
                    press(ui, lab.feed.url("Sketch") + "\r", "Sketch.bin")
                    job = lab.downloads(name, "list")["jobs"][0]["id"]
                    lab.verify(job, "Origin", "Vault")
                    ui.wait("Safe to disconnect", 18)
                    exit_sender(ui, current)
                assert phrase.encode() not in ui.raw
        stopped(lab, "Origin")
        assert status(lab, "Vault")["running"]
        print(
            "PASS · hidden Named LAN phrase, persistent receiving service, discovery, transfer and signed handoff"
        )
        profile = lab.profile("Origin")
        saved = lab.home("Origin") / "saved-group"
        policy = (profile / "host-options.json").read_bytes()
        (profile / "group").rename(saved)
        for args in (("--service",), ("--service", "--foreground")):
            # Keep even a broken candidate isolated from public discovery.
            failed = lab.run("Origin", *args, "--local-only", check=False)
            assert failed.returncode and "missing its group" in failed.stderr
            assert not (profile / "group").exists()
            assert (profile / "host-options.json").read_bytes() == policy
            assert not status(lab, "Origin")["running"]
        saved.rename(profile / "group")
        with lab.terminal("Origin") as ui:
            ui.wait("Search or paste")
            restored = status(lab, "Origin")
            assert restored["lan"] == "named"
            assert restored["downloads"]["device"]["id"] == owner
            exit_sender(ui, restored)
        stopped(lab, "Origin")
        print(
            "PASS · incomplete profile refused by launcher and host, restored private ID retained"
        )


def standalone_switch(binary):
    """A stop survives plain startup and requires an explicit restart."""
    with Lab(binary) as lab, ExitStack() as cleanup:
        name = "Studio"
        fresh(lab, name)
        parent = lab.profile(name).parent
        with lab.terminal(name, "--setup") as ui:
            ui.wait("Use this computer only")
            press(ui, "\ra", "Local downloads only")
            initial = status(lab, name)
            exit_sender(ui, initial)
        with lab.terminal(name, "--setup") as ui:
            ui.wait("Saved profiles")
            press(ui, "\ra", "Use now & make default")
            press(ui, "o", "Local downloads only")
            (extra,) = parent.glob("profile-*")
            cleanup.callback(lab.run, name, "downloads", "stop",
                             "--profile", extra, check=False)
            once = lab.command(name, "--status", "--profile", extra, "--json")
            assert once["running"] and not status(lab, name)["running"]
            assert not (parent / "selected-peer.json").exists()
            exit_sender(ui, once)
        with lab.terminal(name, "--setup") as ui:
            ui.wait("Saved profiles")
            press(ui, "p", "Choose a saved profile")
            press(ui, DOWN + "\ra", "Local downloads only")
            pinned = status(lab, name)
            assert pinned["downloads"]["device"]["id"] == once["downloads"]["device"]["id"]
            exit_sender(ui, pinned)
        # An old workspace must not override an explicit terminal choice.
        (parent / "default.json").write_text("{}")
        with lab.terminal(name) as ui:
            ui.wait("Local downloads only")
            assert Path(status(lab, name)["profile"]) == extra
            exit_sender(ui, status(lab, name))
        lab.command(name, "--service", "--json")
        lab.command(name, "peer", "stop", "--json")
        assert status(lab, name)["manually_stopped"]
        with lab.terminal(name) as ui:
            assert ui.process.wait(timeout=5) != 0
        with lab.terminal(name, "--setup") as ui:
            ui.wait("Saved profiles")
            press(ui, "p", "Stopped")
            press(ui, DOWN + "\r", "Restart & make default")
            press(ui, ESC, "Choose a saved profile")
            assert status(lab, name)["manually_stopped"]
            press(ui, "\ra", "Local downloads only")
            resumed = status(lab, name)
            assert resumed["running"] and resumed["local_only"]
            assert resumed["downloads"]["device"]["id"] == once["downloads"]["device"]["id"]
            exit_sender(ui, resumed)
        print("PASS · open once, pin from standalone setup, legacy workspace precedence and explicit restart")


def switch_profiles(binary):
    """Start on Solo, switch both roles in place, then reopen with no flags."""
    with Lab(binary) as lab, ExitStack() as cleanup:
        phrase = secrets.token_hex(28)
        fresh(lab, "Origin", "Vault")
        devices = {}
        for name in ("Vault", "Origin"):
            parent = lab.profile(name).parent
            pin = parent / "selected-peer.json"
            with lab.terminal(name, "--setup", cols=80, rows=24) as ui:
                ui.wait("Use this computer only")
                press(ui, "\ra", "Local downloads only")
                solo = status(lab, name)
                assert solo["local_only"] and not solo["discovery"]
                press(ui, F2 + "4", "Saved profiles")
                press(ui, UP + "\r", "Use this computer only")
                named_draft(ui, phrase, sender=name == "Origin")
                press(ui, "a", "Use now & make default")
                (profile,) = parent.glob("profile-*")
                cleanup.callback(lab.run, name, "downloads", "stop",
                                 "--profile", profile, check=False)
                assert not pin.exists() and not (profile / "state").exists()
                assert status(lab, name)["pid"] == solo["pid"]
                if name == "Origin":
                    # Reuse a profile saved by the old workflow without
                    # creating a third identity or pasting a profile path.
                    press(ui, ESC, "Settings   /   This device")
                    press(ui, "p", "Choose a saved profile")
                    assert "Solo" in ui.text() and "Named LAN" in ui.text()
                    press(ui, ESC, "Settings   /   This device")
                    press(ui, UP + "\r", "Press p to switch to a saved Cascade profile")
                    assert "Local downloads only" in ui.text() and "Off" in ui.text()
                    press(ui, "p", "Choose a saved profile")
                    press(ui, ESC, "Settings   /   Connection details")
                    press(ui, "p", "Choose a saved profile")
                    press(ui, DOWN + "\r", "Open Cascade now")
                    press(ui, ESC, "Choose a saved profile")
                    assert status(lab, name)["pid"] == solo["pid"]
                    assert not pin.exists() and not (profile / "state").exists()
                    press(ui, "\ra", "Search or paste")
                else:
                    press(ui, "\r", "Ready to receive")
                assert phrase.encode() not in ui.raw
                peer = status(lab, name)
                assert peer["lan"] == "named" and peer["discovery"] and not peer["local_only"]
                assert peer["role"] == ("interactive" if name == "Origin" else "service")
                assert Path(peer["profile"]) == profile and list(parent.glob("profile-*")) == [profile]
                devices[name] = peer["downloads"]["device"]["id"]
                assert devices[name] != solo["downloads"]["device"]["id"]
                press(ui, F2 + "4" + UP * 2 + "\r", "Automatic · mDNS")
                assert "Named LAN" in ui.text() and devices[name] in ui.text()
                until("Solo closed", lambda: not os.path.lexists(solo["socket"]), 7)
                if name == "Origin":
                    exit_sender(ui, peer)
                else:
                    quit_terminal(ui)
            if name == "Vault":
                # A receiver must remain a receiver after a clean host exit.
                assert status(lab, name)["pid"] == peer["pid"]
                os.kill(peer["pid"], signal.SIGTERM)
                until("receiver stopped", lambda: not os.path.lexists(peer["socket"]), 7)
                with lab.terminal(name) as ui:
                    ui.wait("Ready to receive")
                    restarted = status(lab, name)
                    assert restarted["downloads"]["device"]["id"] == devices[name]
                    assert restarted["role"] == "service" and restarted["pid"] != peer["pid"]
                    quit_terminal(ui)
        with lab.terminal("Origin", cols=72, rows=20) as ui:
            ui.wait("Automatic copies", 16)
            current = status(lab, "Origin")
            assert current["downloads"]["device"]["id"] == devices["Origin"]
            assert current["role"] == "interactive"
            press(ui, lab.feed.url("Switch") + "\r", "Switch.bin")
            ui.wait("Safe to disconnect", 18)
            for name in ("Origin", "Vault"):
                (job,) = lab.command(name, "downloads", "list", "--json")["jobs"]
                assert job["state"] == "complete"
                assert sha256(Path(job["path"]).read_bytes()).hexdigest() == lab.feed.digest()
            press(ui, F2 + "4", "Saved profiles")
            press(ui, "p", "Choose a saved profile")
            press(ui, "\r", "Open Solo now")
            press(ui, "a", "Local downloads only")
            restored = status(lab, "Origin")
            assert restored["local_only"] and not restored["discovery"]
            assert restored["downloads"]["device"]["id"] == solo["downloads"]["device"]["id"]
            exit_sender(ui, restored)
        print("PASS · Solo to Cascade in Settings, saved profile reuse, bare restarts, discovery, verified delivery and return to Solo")


def loopback_cascade(binary):
    """Save private profiles without discovery, then exercise invited peers."""
    with Lab(binary) as lab:
        lab.setup(["Origin", "Vault"])
        phrase = secrets.token_hex(28)
        keys = []
        for name in ("Origin", "Vault"):
            with lab.terminal(name, "--setup") as ui:
                ui.wait("Setup wizard")
                named_draft(ui, phrase, sender=name == "Origin")
                press(ui, "a", "previous profile")
                ui.send(ESC, 0)
                assert ui.process.wait(timeout=5) == 0
                assert phrase.encode() not in ui.raw
            (profile,) = lab.profile(name).parent.glob("profile-*")
            lan = json.loads((profile / "group/lan.json").read_text())
            opts = json.loads((profile / "host-options.json").read_text())
            assert lan["mode"] == "named" and lan["key"]
            keys.append(lan["key"])
            assert opts.get("receive-mode") == ("automatic" if name == "Vault" else None)
            assert not (profile / "state").exists()
            assert not status(lab, name)["running"]
        assert keys[0] == keys[1]
        print("PASS · matching masked passwords, separate saved roles, no service started")

    with Lab(binary) as lab, ExitStack() as cleanup:
        lab.setup(["Origin", "Vault"])
        profiles = {}
        for name in ("Origin", "Vault"):
            # Existing profiles keep Apply on the Saved page. Leave without
            # launching, then supply explicit invitation and network flags.
            with lab.terminal(name, "--setup") as ui:
                ui.wait("Setup wizard")
                press(ui, "2", "Desktop PC")
                press(ui, DOWN * 2 + " ", "Create a group")
                if name == "Vault":
                    press(ui, DOWN * 2 + " ", "Join a group")
                    press(ui, DOWN + " ~/Invitation\r", "~/Invitation")
                    press(ui, DOWN * 3 + " ", "● Ask before receiving")
                else:
                    press(ui, DOWN * 4 + " ", "● Send only")
                press(ui, "\r", "Create a separate profile")
                assert "Only devices with an identity" in ui.text()
                press(ui, "a", "previous profile")
                press(ui, "c", "Command for this profile")
                (profile,) = lab.profile(name).parent.glob("profile-*")
                mode = "--service" if name == "Vault" else "--mode=terminal"
                assert saved_command(ui.text(), lab.home(name)) == [
                    "gosync", mode, "--profile", str(profile)
                ]
                ui.send(ESC, 0)
                assert ui.process.wait(timeout=5) == 0
            profiles[name] = profile
            assert not status(lab, name)["running"]
            assert not (profile / "state").exists()
            if name == "Origin":
                lab.run(name, "downloads", "invite", "--profile", profile,
                        "--name", "Vault", "--out", lab.home("Vault") / "Invitation")

        services = {}
        for name, profile in profiles.items():
            flags = ["--profile", profile, "--invite-only", "--no-mdns", "--no-dht",
                     "--name", name, "--port", str(lab.ports[name])]
            if name == "Vault":
                flags += ["--peers", f"127.0.0.1:{lab.ports['Origin']}"]
            lab.reservations.pop(name).close()
            cleanup.callback(
                lab.run, name, "downloads", "stop", "--profile", profile, check=False
            )
            peer = lab.command(name, "--service", *flags, "--json")
            assert peer["running"] and not peer["discovery"] and not peer.get("lan")
            assert peer["group"] and not peer["insecure"]
            assert peer["role"] == "service" and peer["downloads"]["device"]["name"] == name
            if name == "Vault":
                assert peer["downloads"]["device"]["mode"] == "manual"
            services[name] = peer
        assert services["Origin"]["group"] == services["Vault"]["group"]
        receiver = services["Vault"]["downloads"]["device"]["id"]
        assert receiver and receiver != services["Origin"]["downloads"]["device"]["id"]
        with lab.terminal("Origin", "--mode=terminal", "--profile", profiles["Origin"]) as ui:
            ui.wait("1 peer online")
            press(ui, lab.feed.url("Study") + "\r", "Study.bin")

            def job_in(name, state):
                view = lab.command(name, "downloads", "list", "--profile", profiles[name])
                return next((job for job in view["jobs"] or [] if job["state"] == state), None)

            offer = until("manual offer", lambda: job_in("Vault", "offered"))
            assert not any(p["verified_bytes"] for p in offer["progress"] if p["id"] != offer["origin"])
            lab.command("Vault", "downloads", "accept", offer["id"], "--profile", profiles["Vault"])
            origin = until("origin complete", lambda: job_in("Origin", "complete"))
            vault = until("receiver complete", lambda: job_in("Vault", "complete"))
            assert origin["id"] == vault["id"]
            assert origin["sha256"] == vault["sha256"] == lab.feed.digest()
            for name, job in (("Origin", origin), ("Vault", vault)):
                path = Path(job["path"]).resolve(strict=True)
                assert path.is_relative_to(lab.home(name).resolve(strict=True))
                assert sha256(path.read_bytes()).hexdigest() == lab.feed.digest()
            until("signed receipt", lambda: job_in("Origin", "complete")["delivery"].get("holders") == [receiver])
            assert sum(lab.feed.hits.values()) == 1
        print("PASS · Cascade create and join, manual approval, two verified copies, signed receipt and one GET")


def sync(binary, *, loopback=False):
    with Lab(binary) as lab:
        fresh(lab, "Seed", "Join")
        root = lab.home("Seed") / "Work"
        other = lab.home("Join") / "Work"
        root.mkdir()
        other.mkdir()
        (root / "note.txt").write_text("first")
        with lab.terminal("Seed", "--setup") as ui, ExitStack() as processes:
            ui.wait("Setup wizard")
            press(ui, "3" + DOWN + " ", "Keep edit")
            press(ui, "~/Work\r\r", "Review setup")
            ui.wait("delete shared files")
            no_peer(lab, "Seed", ui)
            press(ui, "a", "Private authority")
            profile = lab.profile("Seed").parent / "default.json"
            config = json.loads(profile.read_text())
            assert config["receive-mode"] == "off" and not config.get("insecure")
            issuer = Path(config["tls-ca"]).parent.parent / "authority"
            lab.run(
                "Seed",
                "trust",
                "issue",
                "--authority",
                issuer,
                "--name",
                "Join",
                "--out",
                lab.home("Join") / "Invitation",
            )
            join_flags = ["--port", "50052"]
            if loopback:
                ui.send(ESC, 0)
                assert ui.process.wait(timeout=5) == 0
                with socket.socket() as seed_socket, socket.socket() as join_socket:
                    seed_socket.bind(("127.0.0.1", 0))
                    join_socket.bind(("127.0.0.1", 0))
                    port = seed_socket.getsockname()[1]
                    other_port = join_socket.getsockname()[1]
                ui = processes.enter_context(lab.terminal(
                    "Seed", "--config", profile, "--no-mdns", "--no-dht",
                    "--port", str(port), "--peers", f"127.0.0.1:{other_port}"
                ))
                ui.wait("GoSync listening")
                join_flags = [
                    "--no-mdns", "--no-dht", "--port", str(other_port),
                    "--peers", f"127.0.0.1:{port}",
                ]
            else:
                press(ui, "\r", "GoSync listening")
            with lab.terminal("Join", "--setup") as join:
                join.wait("Setup wizard")
                press(join, "3 ", "Join a group")
                press(join, DOWN + " ~/Work\r", "~/Work")
                press(join, DOWN * 2 + " ~/Invitation\r\r", "Review setup")
                protect = other / "unrelated"
                protect.write_text("original")
                press(join, "a", "empty folder")
                assert protect.read_text() == "original"
                assert not (lab.profile("Join").parent / "default.json").exists()
                protect.unlink()
                press(join, "\r", "Review setup")
                press(join, "a", "Saved")
                join.send(ESC, 0)
                assert join.process.wait(timeout=5) == 0
            # Both copies run on one machine, so use a second port.
            target = lab.profile("Join").parent / "default.json"
            saved = json.loads(target.read_text())
            assert saved["folder-id"] == config["folder-id"]
            assert (
                Path(config["tls-key"]).read_bytes()
                != Path(saved["tls-key"]).read_bytes()
            )
            assert (
                Path(config["tls-ca"]).read_bytes()
                == Path(saved["tls-ca"]).read_bytes()
            )
            with lab.terminal("Join", "--config", target, *join_flags) as second:
                second.wait("GoSync listening")
                note = other / "note.txt"
                until(
                    "seed appears",
                    lambda: note.exists() and note.read_text() == "first",
                    20,
                )
                note.write_text("second")
                until(
                    "reverse edit", lambda: (root / "note.txt").read_text() == "second"
                )
                note.rename(other / "renamed.txt")
                until(
                    "rename",
                    lambda: (
                        (root / "renamed.txt").exists()
                        and not (root / "note.txt").exists()
                    ),
                )
                (root / "renamed.txt").unlink()
                until("deletion", lambda: not (other / "renamed.txt").exists())
                second.process.send_signal(signal.SIGTERM)
                second.process.wait(timeout=6)
            ui.process.send_signal(signal.SIGTERM)
            ui.process.wait(timeout=6)
        print(
            "PASS · private Folder Sync seed, rejected populated join, empty join, changes both ways and deletion"
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--loopback", action="store_true",
                        help="test invitation profiles with explicit local peers and multicast disabled")
    args = parser.parse_args()
    if not __debug__:
        parser.error("enable Python assertions")
    if not args.loopback and (
        os.getenv("GOSYNC_PRIVATE_LAN") != "1"
        or os.uname().nodename != "Atlas"
    ):
        raise SystemExit(
            "Run with docs/demo/isolated.sh and the terminal test dependencies"
        )
    for key in list(os.environ):
        if key.startswith("GOSYNC_"):
            del os.environ[key]
    os.umask(0o077)
    binary = args.binary.resolve(strict=True)
    preview_and_solo(binary)
    standalone_switch(binary)
    if not args.loopback:
        switch_profiles(binary)
    (loopback_cascade if args.loopback else cascade)(binary)
    sync(binary, loopback=args.loopback)
