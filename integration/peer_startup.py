#!/usr/bin/env python3
"""Competing launches, selected profiles and no implicit fallback."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import threading

from peer_lab import Lab


def competing(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        lab.start("Atlas")
        lab.downloads("Atlas", "stop")
        p = lab.profile("Atlas")
        (p / "host.log").write_bytes(b"")
        count = 12
        gate = threading.Barrier(count)

        def launch(_):
            gate.wait(timeout=5)
            return lab.downloads("Atlas", "start")["device"]["id"]

        with ThreadPoolExecutor(max_workers=count) as pool:
            identities = set(pool.map(launch, range(count)))
        log = (p / "host.log").read_text()
        assert len(identities) == 1 and log.count("GoSync listening") == 1, log
        assert "another GoSync daemon" not in log, f"contending children:\n{log}"
        print("PASS · twelve concurrent launches, one child host and identity")


def selected(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        profile = lab.profile("Atlas")
        cfg = profile.parent / "shared.json"
        cfg.write_text(json.dumps({"state-dir": "existing-state", "sync-folder": "projects", "insecure": True}))
        (profile.parent / "desktop.json").write_text(json.dumps({"config": str(cfg)}))
        result = lab.run("Atlas", "downloads", "list", check=False)
        assert result.returncode != 0, "started a separate peer for a stopped desktop configuration"
        assert not (profile / "group").exists()
        assert not (profile.parent / "existing-state").exists()
        print("PASS · a stopped managed selection does not create a new identity")


def launch_modes(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        profile = lab.profile("Atlas")
        peer = lambda *args: lab.command("Atlas", "peer", *args)
        assert not peer("status")["running"]
        assert not (profile / "state").exists() and not (profile / "group").exists()
        assert lab.run("Atlas", "--mode=terminal", "--mode=desktop", check=False).returncode
        with lab.terminal("Atlas", "--mode=terminal") as term:
            term.wait("Use this computer only")
            term.send("\r")
            term.wait("Search or paste")
            host = peer("status")
            assert host["local_only"] and not host["discovery"]
            assert host["owner"] == "detached" and not host["permanent"]["configured"]
            assert lab.command("Atlas", "--mode=background")["pid"] == host["pid"]
        assert peer("status")["pid"] == host["pid"]
        assert not peer("stop")["running"]
        assert not peer("status")["running"]
        assert lab.run("Atlas", "downloads", "list", check=False).returncode
        assert not peer("status")["running"]
        args = ("--mode=background", "--local-only=false", "--name", "Atlas",
                "--no-mdns", "--no-dht", "--receive-mode", "manual", "--fanout", "1")
        next_host = lab.command("Atlas", *args)
        assert not next_host["local_only"]
        assert lab.command("Atlas", *args)["pid"] == next_host["pid"]
        assert lab.run("Atlas", *args, "--name", "Different", check=False).returncode
        assert not peer("stop")["running"]
        saved = lab.command("Atlas", "--mode=background")
        assert saved["downloads"]["device"]["mode"] == "manual"
        assert saved["downloads"]["device"]["name"] == "Atlas"
        assert saved["downloads"]["device"]["id"] == host["downloads"]["device"]["id"]
        assert not saved["discovery"] and saved["fanout"] == 1
        assert peer("status", "--state-dir", saved["state_dir"])["pid"] == saved["pid"]
        assert not peer("stop")["running"]
        print("PASS · first use, local only, read-only status, detach, explicit stop, saved host preferences")


def ambiguous(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        p = lab.profile("Atlas")
        original = lab.start("Atlas")["device"]["id"]
        (p.parent / "default.json").write_text(json.dumps({"state-dir": "state", "insecure": True}))
        check = lab.run("Atlas", "peer", "status", check=False)
        assert check.returncode and "multiple GoSync profiles" in check.stderr
        assert lab.command("Atlas", "peer", "status", "--profile", p)["running"]
        lab.command("Atlas", "peer", "select", "--profile", p)
        assert lab.command("Atlas", "peer", "status")["downloads"]["device"]["id"] == original
        print("PASS · conflicting legacy selections, explicit override, remembered choice")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    binary = parser.parse_args().binary
    for check in (competing, selected, launch_modes, ambiguous):
        check(binary)
