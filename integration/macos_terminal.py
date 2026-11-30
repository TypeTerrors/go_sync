#!/usr/bin/env python3
"""Opt-in real macOS Terminal launcher smoke test with disposable mTLS peers.

Run in a logged-in Mac desktop session. macOS may request normal Automation
permission for Terminal; accept it yourself if desired. This script never edits
TCC permissions, installed applications, services, login settings, or profiles.
It opens and closes only its own new Terminal windows and test processes.
"""
import argparse
import os
from pathlib import Path
import platform
import subprocess

from sessions import Qualification, REPO, digest


def exercise(q):
    error = None
    q.scope = (
        "Real macOS Terminal windows opened by the production platform adapter, "
        "using two disposable mutual-TLS loopback daemons. Verifies connected "
        "Transfer Manager and New Transfer screens and independent daemon lifetime. "
        "Does not click the native tray or verify bundle-attributed TCC prompts.")
    try:
        q.configure(receive_mode="automatic")
        for name in "ab":
            q.start(name, sessions_only=True)
        pids = {name: process.pid for name, process in q.processes.items()}
        q.peer_ids["b"] = q.snapshot("b")["device"]["id"]
        q.command("a", "add-peer", f"127.0.0.1:{q.ports['b']}", "--json")
        source = q.root / "source"
        source.mkdir()
        session = q.create(source, "b")
        q.check("receiver starts automatically before any Terminal opens",
                lambda: bool((q.session("b", session) or {}).get("folder")))
        destination = Path(q.session("b", session)["folder"])
        if not destination.is_relative_to(q.receive_folders["b"]):
            raise AssertionError("automatic destination escaped the private incoming folder")
        payload = os.urandom(128 * 1024 + 7)
        (source / "before-terminal.bin").write_bytes(payload)
        q.check("test session transfers before Terminal opens",
                lambda: q.exact(destination / "before-terminal.bin", payload))
        env = dict(os.environ, GOSYNC_TEST_MAC_TERMINAL="1",
                   GOSYNC_MAC_TERMINAL_BINARY=str(q.binary),
                   GOSYNC_MAC_TERMINAL_STATE=str(q.root / "a/state"))
        with (q.root / "terminal-launcher.log").open("wb") as log:
            launched = subprocess.run(
                ["go", "test", "./internal/desktop/platform", "-run",
                 "^TestLiveMacTransferTerminal$", "-count=1", "-v", "-timeout=150s"],
                cwd=REPO, env=env, stdout=log, stderr=subprocess.STDOUT,
                timeout=180)
        q.check("real Terminal launcher opens connected Manager and New Transfer screens",
                lambda: launched.returncode == 0, timeout=1)
        q.check("closing test Terminal windows preserves both daemon PIDs",
                lambda: q.pids_unchanged(pids))
        (source / "after-terminal.bin").write_bytes(os.urandom(128 * 1024 + 11))
        q.check("another file transfers after both Terminal windows close",
                lambda: (destination / "after-terminal.bin").exists()
                and digest(source / "after-terminal.bin") == digest(destination / "after-terminal.bin"))
        q.command("a", "finish", session)
        q.check("test session finishes with verified receipts after terminal detachment",
                lambda: all(q.session(name, session)["state"] == "complete" for name in "ab"))
    except BaseException as caught:
        error = caught
        raise
    finally:
        q.finish(error)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", help="Use an already-built native gosync CLI, including the bundled .app executable")
    args = parser.parse_args()
    if platform.system() != "Darwin":
        parser.error("this live Terminal test requires macOS and a logged-in desktop session")
    exercise(Qualification(args.binary))


if __name__ == "__main__":
    main()
