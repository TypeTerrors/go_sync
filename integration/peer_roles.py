#!/usr/bin/env python3
"""Lifetime, service promotion and two-day delivery scenarios on a private LAN."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
import json
import os
from pathlib import Path
import signal
import subprocess

from peer_lab import Lab, MIB, until


def status(lab, name="Atlas"):
    return lab.command(name, "--status", "--json")


def stopped(lab, name="Atlas"):
    until(f"{name} stops", lambda: not status(lab, name)["running"], 7)
    assert not (lab.profile(name) / "state/stopped.json").exists()


def launch(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        p = lab.profile("Atlas")
        assert not status(lab)["running"]
        assert not (p / "state").exists()
        assert lab.run("Atlas", "--service", "--tray", check=False).returncode
        assert lab.run("Atlas", "--service", "--foreground", "--state-dir", lab.root, check=False).returncode
        with ExitStack() as stack, ThreadPoolExecutor(max_workers=3) as pool:
            def start(args):
                term = lab.terminal("Atlas", *args)
                try:
                    term.wait("Search or paste")
                except Exception:
                    term.close()
                    raise
                return term

            first, second, third = [stack.enter_context(t) for t in pool.map(
                start, [(), ("--mode=terminal",), ("downloads",)])]
            host = status(lab)
            assert host["role"] == "interactive" and host["owner"] == "detached"
            assert host["terminals"] == 3
            assert (p / "host.log").read_text().count("GoSync listening") == 1
            for screen, sig, remaining in ((first, signal.SIGKILL, 2), (second, signal.SIGHUP, 1)):
                screen.process.send_signal(sig)
                screen.process.wait(timeout=5)
                until("terminal released", lambda: status(lab).get("terminals") == remaining)
                assert status(lab)["pid"] == host["pid"]
        stopped(lab)
        # Force a stale socket, then confirm a new terminal can reclaim the profile.
        with lab.terminal("Atlas") as term:
            term.wait("Search or paste")
            changed = status(lab)
            assert changed["pid"] != host["pid"]
            assert changed["downloads"]["device"]["id"] == host["downloads"]["device"]["id"]
            os.kill(changed["pid"], signal.SIGKILL)
            until("dead host detected", lambda: not status(lab)["running"])
        with lab.terminal("Atlas") as term:
            term.wait("Search or paste")
            term.process.kill()
            term.process.wait(timeout=3)
        stopped(lab)
        print("PASS · bare and explicit terminals share one host, last exit, crash, HUP and stale socket recovery")


def promotion(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        lab.feed.limit = 3*MIB
        with lab.terminal("Atlas") as ui:
            ui.wait("Search or paste")
            host = status(lab)
            job = lab.downloads("Atlas", "add", lab.feed.url("Transfer"))["id"]
            until("active transfer", lambda: lab.job("Atlas", job, minimum=2*MIB))
            assert lab.run("Atlas", "--service", "--name", "New", check=False).returncode
            assert status(lab)["role"] == "interactive"
            service = lab.command("Atlas", "--service")
            assert service["role"] == "service" and service["pid"] == host["pid"]
            assert service["downloads"]["device"]["id"] == host["downloads"]["device"]["id"]
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas")
        assert lab.feed.hits["/Transfer.bin"] == 1
        with lab.terminal("Atlas") as ui:
            ui.wait("Search or paste")
            assert status(lab)["pid"] == service["pid"]
        assert status(lab)["pid"] == service["pid"]
        assert not lab.command("Atlas", "peer", "stop")["running"]
        with lab.terminal("Atlas") as ui:
            assert ui.process.wait(timeout=6) != 0
        assert not status(lab)["running"]
        assert lab.command("Atlas", "--service")["role"] == "service"
        print("PASS · service started mid-download, one GET, service-first attachment and deliberate stop")


def foreground(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        p = lab.profile("Atlas")
        child = subprocess.Popen([lab.binary, "--service", "--foreground", "--name", "Storage"],
                                 cwd=lab.home("Atlas"), env=lab.env("Atlas"), stdout=subprocess.DEVNULL,
                                 stderr=subprocess.PIPE)
        try:
            until("foreground", lambda: status(lab)["running"])
            host = status(lab)
            assert host["owner"] == "foreground" and host["role"] == "service" and host["pid"] == child.pid
            assert lab.command("Atlas", "--service")["pid"] == child.pid
            assert lab.run("Atlas", "peer", "stop", check=False).returncode
            assert lab.run("Atlas", "--service", "--foreground", check=False).returncode
            assert "foreground" not in json.loads((p / "host-options.json").read_text())
            with lab.terminal("Atlas") as ui:
                ui.wait("Search or paste")
                assert status(lab)["pid"] == child.pid
        finally:
            child.terminate()
            assert child.wait(timeout=10) == 0, child.stderr.read()
        stopped(lab)
        print("PASS · supervisor retains process ownership, second writer and peer stop denied, clean TERM")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    if os.environ.get("GOSYNC_PRIVATE_LAN") != "1":
        raise RuntimeError("Use docs/demo/isolated.sh")
    for check in (launch, promotion, foreground):
        check(args.binary)
