#!/usr/bin/env python3
"""Fresh hosts with independent keys and homes. Never run on a shared LAN."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import secrets
import stat
import time

from peer_lab import Lab, MIB, until


def status(lab, name):
    return lab.command(name, "peer", "status", "--json")


def online(lab, name):
    return {p["id"] for p in lab.downloads(name, "list")["peers"] or [] if p["online"]}


def connected(lab, *names):
    ids = {name: status(lab, name)["downloads"]["device"]["id"] for name in names}
    assert len(set(ids.values())) == len(names)
    for name in names:
        until(f"discovery on {name}", lambda: online(lab, name) == set(ids.values()) - {ids[name]}, 35)
    return ids


def mirror(lab, title, source, receiver, outsiders):
    lab.feed.limit = 3*MIB
    job = lab.downloads(source, "add", lab.feed.url(title))["id"]
    for n in (source, receiver):
        row = until("early verified bytes on " + n, lambda: lab.job(n, job, minimum=3*MIB))
        assert row["state"] != "complete" and row["origin"] == status(lab, source)["downloads"]["device"]["id"]
    for n in outsiders:
        assert not any(item["id"] == job for item in lab.downloads(n, "list")["jobs"] or [])
    lab.feed.limit = lab.feed.size
    lab.verify(job, source, receiver)
    assert lab.feed.hits["/"+title+".bin"] == 1
    return job


def launch_conflict(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        for args in [("--network", " "), ("--network", "only", "--no-mdns"),
                     ("--network", "only", "--local-only"), ("--network", "only", "--invite-only")]:
            assert lab.run("Atlas", "--mode=background", *args, check=False).returncode
        assert not status(lab, "Atlas")["running"]
        assert not (lab.profile("Atlas")/"group").exists()
        phrases = [secrets.token_hex(16), secrets.token_hex(16)]

        def start(phrase):
            return lab.run("Atlas", "--mode=background", "--network", phrase, check=False)

        with ThreadPoolExecutor(max_workers=2) as pool:
            results = list(pool.map(start, phrases))
        assert sum(result.returncode == 0 for result in results) == 1
        chosen = next(json.loads(result.stdout) for result in results if result.returncode == 0)
        assert chosen["pid"] == status(lab, "Atlas")["pid"]
        assert chosen["lan"] == "named"
        assert lab.run("Atlas", "downloads", "invite", "--name", "Studio", "--out", lab.root/"invite", check=False).returncode != 0
        assert not (lab.root/"invite").exists()
        print("PASS · invalid combinations rejected, concurrent network choices cannot replace each other")


def policies(binary):
    with Lab(binary, size=6*MIB, delay=.002) as lab:
        for name, mode in [("Atlas", "automatic"), ("Studio", "manual"), ("Mini", "off")]:
            lab.setup([name])
            lab.command(name, "--mode=background", "--receive-mode", mode)
        connected(lab, "Atlas", "Studio", "Mini")
        lab.feed.limit = 3*MIB
        job = lab.downloads("Atlas", "add", lab.feed.url("Orchard"))["id"]
        pending = until("manual offer", lambda: lab.job("Studio", job, "offered"))
        assert not any(p["verified_bytes"] for p in pending["progress"] if p["id"] != pending["origin"])
        lab.downloads("Studio", "accept", job)
        until("accepted while downloading", lambda: lab.job("Studio", job, minimum=3*MIB))
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Studio")
        assert not lab.downloads("Mini", "list")["jobs"]
        assert sum(lab.feed.hits.values()) == 1
        print("PASS · auto discovery respects Manual before approval and Off throughout")


def late_peers(binary):
    """A newly discovered stranger and a returning private network have different access."""
    with Lab(binary, size=6*MIB, delay=.002) as lab:
        private = ["--network", secrets.token_hex(20)]
        for name in ("Atlas", "Studio", "Left", "Right"):
            lab.setup([name])
        jobs = {}
        for source, args in (("Atlas", []), ("Left", private)):
            lab.command(source, "--mode=background", *args)
            assert not online(lab, source)
            job = lab.downloads(source, "add", lab.feed.url(source))["id"]
            lab.verify(job, source)
            jobs[source] = job

        # Let the 15-second discovery window for small completed jobs expire.
        time.sleep(16)
        lab.command("Studio", "--mode=background")
        lab.command("Right", "--mode=background", *private)
        connected(lab, "Atlas", "Studio")
        connected(lab, "Left", "Right")
        lab.verify(jobs["Left"], "Right")
        fresh = mirror(lab, "New", "Atlas", "Studio", ["Left", "Right"])
        assert {r["id"] for r in lab.downloads("Studio", "list")["jobs"]} == {fresh}
        assert {r["id"] for r in lab.downloads("Right", "list")["jobs"]} == {jobs["Left"]}
        assert sum(lab.feed.hits.values()) == 3
        print("PASS · solo downloads, named late catch-up and open history hidden from a new peer")


def automatic(binary):
    with Lab(binary, size=6*MIB, delay=.002) as lab:
        # setup one machine at a time so even the fixture cannot issue invitations.
        for n in ("Atlas", "Studio", "Left", "Right", "Other", "Local", "Invited", "Silent"):
            lab.setup([n])
        with lab.terminal("Atlas", "--mode=terminal", cols=80, rows=24) as term:
            term.wait("Search or paste")
            term.wait("Open LAN")
            assert "Create a group" not in term.text()
            assert status(lab, "Atlas")["role"] == "interactive"
            first = lab.command("Atlas", "--service")
            assert first["lan"] == "open" and first["downloads"]["device"]["mode"] == "automatic"
        assert first["pid"] == status(lab, "Atlas")["pid"]
        lab.command("Studio", "--mode=background")
        public = connected(lab, "Atlas", "Studio")
        assert status(lab, "Atlas")["downloads"]["device"]["name"] == status(lab, "Studio")["downloads"]["device"]["name"]
        assert status(lab, "Local")["running"] is False
        assert lab.command("Local", "--mode=background", "--local-only")["local_only"]
        assert lab.command("Silent", "--mode=background", "--no-mdns")["local_only"]
        private = lab.command("Invited", "--mode=background", "--invite-only")
        assert not private.get("lan")
        assert lab.run("Invited", "--mode=background", "--network", "unused", check=False).returncode
        print("PASS · zero-prompt launch, identical hostnames with distinct keys, explicit opt-outs")

        phrase = secrets.token_hex(16) + " private lab"
        with lab.terminal("Left", "--mode=terminal", "--network", "-") as ui:
            ui.wait("Shared network phrase")
            ui.send(phrase + "\r", .05)
            ui.wait("Named LAN")
            assert phrase.encode() not in ui.raw
            assert lab.command("Left", "--service")["role"] == "service"
        lab.command("Right", "--mode=background", "--network", phrase)
        lab.command("Other", "--mode=background", "--network", phrase + " different")
        paired = connected(lab, "Left", "Right")
        assert set(public.values()).isdisjoint(paired.values())
        blocked = ["Other", "Local", "Invited", "Silent"]
        old = mirror(lab, "Beacon", "Atlas", "Studio", blocked + list(paired))
        mirror(lab, "Slate", "Right", "Left", blocked + list(public))
        mirror(lab, "Maple", "Studio", "Atlas", blocked + list(paired))
        for n in blocked:
            assert not online(lab, n)
            assert not lab.downloads(n, "list")["jobs"]
        assert connected(lab, *public) == public
        assert connected(lab, *paired) == paired
        print("PASS · shared phrase, independent networks, wrong phrase and disabled peers isolated, both origins")

        n = "Right"
        info = status(lab, n)
        keyfile = lab.profile(n)/"group"/"lan.json"
        assert stat.S_IMODE(keyfile.stat().st_mode) == 0o600
        saved = keyfile.read_bytes()
        for path in [keyfile, lab.profile(n)/"host.log", lab.profile(n)/"host-options.json",
                     Path("/proc")/str(info["pid"])/"cmdline", Path("/proc")/str(info["pid"])/"environ"]:
            assert phrase.encode() not in path.read_bytes()
        assert phrase not in json.dumps(info) and '"network":' not in (lab.profile(n)/"host-options.json").read_text()
        assert lab.command(n, "--mode=background", "--network", phrase)["pid"] == info["pid"]
        mismatch = lab.run(n, "--mode=background", "--network", phrase+"x", check=False)
        assert mismatch.returncode and phrase not in mismatch.stderr
        assert status(lab, n)["pid"] == info["pid"]
        assert not lab.command(n, "peer", "stop")["running"]
        assert lab.run(n, "--mode=background", "--network", phrase+"x", check=False).returncode
        assert keyfile.read_bytes() == saved and not status(lab, n)["running"]
        keyfile.write_text('{"mode":"named"}')
        assert lab.run(n, "--mode=background", check=False).returncode
        assert not status(lab, n)["running"]
        keyfile.write_bytes(saved)
        restarted = lab.command(n, "--mode=background")
        assert restarted["pid"] != info["pid"] and restarted["lan"] == "named"
        assert connected(lab, *paired) == paired
        mirror(lab, "Cedar", "Left", n, blocked + list(public))
        print("PASS · hidden input, no phrase in saved options, logs or daemon arguments, bad state fails closed, restart keeps identity")

        # Moving from open to named must not publish a different network's archive.
        assert not lab.command("Atlas", "peer", "stop")["running"]
        protected = lab.command("Atlas", "--mode=background", "--network", phrase)
        assert protected["lan"] == "named"
        joined = connected(lab, "Atlas", *paired)
        assert joined["Atlas"] == public["Atlas"]
        mirror(lab, "Comet", "Atlas", "Right", blocked + ["Studio"])
        for n in paired:
            assert not any(r["id"] == old for r in lab.downloads(n, "list")["jobs"])
        assert lab.job("Atlas", old, "complete")
        print("PASS · adding a phrase retained the local copy without sharing open history")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
        parser.error("use docs/demo/isolated.sh")
    automatic(args.binary)
    launch_conflict(args.binary)
    policies(args.binary)
    late_peers(args.binary)
