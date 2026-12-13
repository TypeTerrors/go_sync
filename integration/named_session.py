#!/usr/bin/env python3
"""Attach a terminal to a temporary private background peer on a single test interface."""

import argparse
import json
import os
import secrets
import signal
from pathlib import Path

from peer_lab import Lab, until
from peer_navigation import DOWN, F2, UP
from peer_roles import quit_terminal


def exercise(binary, interface):
    name = "Atlas"
    with Lab(binary) as lab:
        lab.root = lab.root.resolve(strict=True)  # /tmp is an alias on macOS.
        lab.setup([name])
        profile = lab.profile(name)
        flags = (
            "--service",
            "--profile",
            profile,
            "--name",
            name,
            "--lan-interface",
            interface,
            "--no-dht",
            "--json",
        )
        phrase = secrets.token_hex(32)
        launched = lab.run(name, *flags, "--network", "-", stdin=phrase + "\n")
        service = json.loads(launched.stdout)
        assert service["running"] and service["lan"] == "named" and service["role"] == "service"
        assert service["lan_interface"] == interface
        pid = service["pid"]
        device = service["downloads"]["device"]["id"]

        def check_service():
            # Verify what a bare launch would select before opening its PTY.
            state = lab.command(name, "--status", "--json")
            assert state["running"] and Path(state["profile"]).samefile(profile)
            assert state["lan"] == "named" and state["lan_interface"] == interface
            assert state["pid"] == pid and state["downloads"]["device"]["id"] == device
            assert state["role"] == "service" and state["discovery"]

        wrong = lab.run(name, *flags, "--network", "-", stdin=secrets.token_hex(32) + "\n", check=False)
        assert wrong.returncode == 1 and "network differs" in wrong.stderr
        for abrupt in (False, True):
            check_service()
            with lab.terminal(name) as ui:
                ui.wait("Search or paste")
                # Persistent services do not need the temporary host's exit
                # lease. Check the real service identity in the live UI.
                ui.send(F2)
                ui.wait("Keyboard shortcuts")
                ui.send(DOWN * 3 + "\r")
                ui.wait("› Receiving")
                ui.send(UP * 2 + "\r")
                for expected in (
                    "Interface",
                    interface,
                    service["lan_address"],
                    "Named LAN",
                    f"PID {pid}",
                    device,
                ):
                    ui.wait(expected, timeout=6)
                assert phrase.encode() not in ui.raw
                check_service()
                if abrupt:
                    ui.process.send_signal(signal.SIGHUP)
                    assert ui.process.wait(timeout=6) in (0, -signal.SIGHUP)
                else:
                    quit_terminal(ui)
            check_service()
        print(
            "PASS · bare launch attached twice, correct interface, wrong phrase refused, exit and hangup detached"
        )

        def stop():
            lab.downloads(name, "stop")
            until("stopped", lambda: not lab.command(name, "--status", "--json")["running"])

        stop()
        relaunched = lab.command(name, *flags)
        pid = relaunched["pid"]
        check_service()
        stop()
        print("PASS · a deliberate restart retained the same private device and interface")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--interface", required=True)
    parser.add_argument("--isolated-lan", action="store_true")
    args = parser.parse_args()
    if not args.isolated_lan or not __debug__:
        parser.error("confirm a disposable test LAN with --isolated-lan and enable Python assertions")
    for key in list(os.environ):
        if key.startswith("GOSYNC_"):
            del os.environ[key]
    os.umask(0o077)
    exercise(args.binary, args.interface)
