#!/usr/bin/env python3
"""Check one-host enforcement and profile switches in disposable Linux namespaces."""
import argparse
import json
import os
import secrets
import shutil
import signal
import socket
import subprocess
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from hashlib import sha256
from pathlib import Path
from threading import Barrier
from zipfile import ZipFile, ZipInfo

from peer_automatic import connected
from peer_lab import MIB, Lab, until
from peer_link import child
from peer_navigation import F2, UP
from peer_roles import confirmed, quit_terminal, status
from peer_yolo import draft, send_only, start_group
from selected_receivers import DOWN, ESC
from setup_wizard import exit_sender, fresh, press


def rejected(result):
    assert result.returncode != 0 and "already running on this computer" in result.stderr, (
        result.returncode, result.stderr)


def same_computer(binary, previous=None):
    with Lab(binary) as lab:
        name = "Server"
        fresh(lab, name)
        profile = lab.profile(name)
        other = profile.parent / "profile-4321"
        password = secrets.token_hex(24) + "\n"
        original = lab.run(name, "--service", "--yolo", "--no-dht", stdin=password)
        host = json.loads(original.stdout)
        assert host["lan"] == "yolo" and host["role"] == "service"
        identity = host["downloads"]["device"]["id"]
        for args in (("--service", "--yolo", "--no-dht"),
                     ("--service", "--foreground", "--local-only"),
                     ("downloads", "host", "--local-only")):
            refused = lab.run(name, *args, "--profile", other, stdin=password, check=False)
            rejected(refused)
            assert password.strip() not in refused.stderr
            assert not (other / "group").exists() and not (other / "state").exists()
            assert not (profile.parent / "selected-peer.json").exists()
            assert status(lab, name)["pid"] == host["pid"]
        rejected(lab.run(name, "--sessions-only", "--state-dir", lab.root / "state",
                         "--no-mdns", "--insecure", "--port", "54501", check=False))
        for args in (("--service",), ("peer", "attach")):
            assert lab.command(name, *args, "--json")["pid"] == host["pid"]
        with lab.terminal(name) as ui:
            ui.wait("Search or paste")
            assert status(lab, name)["pid"] == host["pid"]
            quit_terminal(ui)
        assert lab.command(name, "peer", "stop", "--json")["running"] is False
        print("PASS · one YOLO service, repeated launches and tray/terminal attachment share its PID")

        if previous:
            # Simulate an update while a pre-guard host still owns its state.
            old = subprocess.run([previous, "--service", "--profile", profile],
                                 env=lab.env(name), cwd=lab.home(name), timeout=12,
                                 text=True, check=True, capture_output=True)
            old_id = json.loads(old.stdout)["downloads"]["device"]["id"]
            assert old_id == identity
            rejected(lab.run(name, "--service", "--local-only", "--profile", other, check=False))
            assert status(lab, name)["downloads"]["device"]["id"] == identity
            lab.command(name, "peer", "stop", "--json")
            print("PASS · an older running wizard profile still blocks a second host on upgrade")


def simultaneous(binary):
    with Lab(binary) as lab:
        names = ("Shell", "Desktop")
        fresh(lab, *names)
        ready = Barrier(len(names))

        def launch(name):
            ready.wait(timeout=5)
            return lab.run(name, "--service", "--local-only", check=False)

        with ThreadPoolExecutor(max_workers=len(names)) as pool:
            results = dict(zip(names, pool.map(launch, names)))
        winner, = (n for n in names if results[n].returncode == 0)
        loser, = (n for n in names if n != winner)
        rejected(results[loser])
        assert not status(lab, loser)["running"]
        host = status(lab, winner)
        assert host["running"] and host["local_only"] and host["owner"] == "detached"
        assert not (lab.profile(loser) / "group").exists()

        # Kill only this synthetic host, in a fresh PID namespace. It has no
        # work and keeps no stale PID file that can block another login.
        pid = host["pid"]
        assert pid > 1 and Path(f"/proc/{pid}/exe").samefile(lab.binary)
        os.kill(pid, signal.SIGKILL)
        until("test host exits", lambda: not status(lab, winner)["running"])
        next_host = lab.command(loser, "--service", "--local-only")
        assert next_host["running"] and next_host["pid"] != pid
        rejected(lab.run(winner, "--service", check=False))
        lab.command(loser, "peer", "stop", "--json")
        again = lab.command(winner, "--service")
        assert again["downloads"]["device"]["id"] == host["downloads"]["device"]["id"]
        print("PASS · concurrent logins had one winner, crash released the lock, original identity recovered")


def switch_roles(binary):
    """An explicit local switch never leaves the old service advertising."""
    with Lab(binary) as lab:
        name = "Laptop"
        fresh(lab, name)
        profile = lab.profile(name)
        password = secrets.token_hex(20)
        host = start_group(lab, name, password)
        device = host["downloads"]["device"]["id"]
        pin = profile.parent / "selected-peer.json"

        def original():
            assert status(lab, name)["pid"] == host["pid"] and not pin.exists()

        with lab.terminal(name, "--setup", cols=72, rows=20) as ui:
            draft(ui, password, sender=True)
            press(ui, "a", "Stop & switch")
            assert device[:8] in ui.text()
            press(ui, "\ro", "Stop & switch")
            original()
            ui.send(ESC, 0)
            assert ui.process.wait(timeout=4) == 0
        (extra,) = profile.parent.glob("profile-*")
        assert not (extra / "state").exists()

        with lab.terminal(name) as ui:
            ui.wait("Search or paste")
            with lab.terminal(name, "--setup") as other:
                other.wait("Saved profiles")
                press(other, "p" + DOWN + "\r", "Close the other GoSync terminal")
                press(other, "as", "Close the other GoSync terminal")
                original()
            quit_terminal(ui)
        until("detached", lambda: not status(lab, name).get("terminals"))

        # Work can start after review, before the user presses s.
        with lab.terminal(name, "--setup") as ui:
            ui.wait("Saved profiles")
            press(ui, "p" + DOWN + "\r", "Stop & switch")
            lab.feed.limit = 2 * MIB
            job = lab.downloads(name, "add", lab.feed.url("Unfinished"))["id"]
            until("active job", lambda: lab.job(name, job, minimum=MIB))
            ui.send("s", 0)
            assert ui.process.wait(timeout=5) != 0
            original()
        with lab.terminal(name, "--setup") as ui:
            ui.wait("Saved profiles")
            press(ui, "p" + DOWN + "\r", "Finish active transfers")
            press(ui, "s", "Finish active transfers")
            original()
        lab.feed.limit = lab.feed.size
        lab.verify(job, name)

        # Replacing a process with the same profile invalidates the review.
        with lab.terminal(name, "--setup") as ui:
            ui.wait("Saved profiles")
            press(ui, "p" + DOWN + "\r", "Stop & switch")
            lab.command(name, "peer", "stop", "--json")
            replacement = lab.command(name, "--service")
            assert replacement["pid"] != host["pid"]
            host = replacement
            ui.send("s", 0)
            assert ui.process.wait(timeout=5) != 0
            original()
        print("PASS · wrong key, cancel, other terminal, new transfer and stale PID kept the original service")

        with lab.terminal(name, cols=72, rows=20) as ui:
            ui.wait("Search or paste")
            press(ui, F2 + "4", "Saved profiles")
            press(ui, "p" + DOWN + "\r", "Stop & switch")
            assert device[:8] in ui.text() and "Send only" in ui.text()
            press(ui, "a", "Stop & switch")
            original()
            press(ui, "s", "Send only")
            until("new default", pin.exists)
            ui.wait("Search or paste")
            selected = status(lab, name)
            assert Path(selected["profile"]) == extra and selected["role"] == "interactive"
            assert selected["downloads"]["device"]["mode"] == "off"
            prior = lab.command(name, "--status", "--profile", profile)
            assert prior["manually_stopped"] and not prior["running"]
            exit_sender(ui, selected)
        with lab.terminal(name, "--setup") as ui:
            ui.wait("Saved profiles")
            press(ui, "p\r", "Restart & make default")
            press(ui, "a", "Search or paste")
            resumed = status(lab, name)
            assert resumed["downloads"]["device"]["id"] == device and resumed["role"] == "service"
            lab.verify(job, name)
            quit_terminal(ui)
        print("PASS · explicit in-app switch to send only, return to original service, original file and ID intact")


def completed_before_setup(binary, remote):
    """Reconfigure a receiver while the origin is still offering its finished job."""
    with Lab(binary, bind="10.73.0.1", size=6 * MIB + 301) as lab, ExitStack() as cleanup:
        origin, receiver = "Laptop", "Server"
        fresh(lab, origin, receiver)
        password = secrets.token_hex(20)
        start_group(lab, origin, password, prefix=remote)
        with lab.terminal(receiver, "--setup", cols=86, rows=24) as ui:
            draft(ui, password)
            press(ui, "a", "Search or paste")
            first = status(lab, receiver)["downloads"]["device"]["id"]
            lab.feed.limit = 3 * MIB
            job = lab.downloads(origin, "add", lab.feed.url("Once"))["id"]
            partial = until("live cascade", lambda: lab.job(receiver, job, minimum=MIB), 30)
            assert partial["state"] != "complete"
            lab.feed.limit = lab.feed.size
            lab.verify(job, origin, receiver)
            confirmed(lab, origin, job, first)
            original = Path(lab.job(receiver, job)["path"])
            stamp = original.stat()

            press(ui, F2 + "4", "Saved profiles")
            press(ui, UP + "\r", "Use this computer only")
            draft(ui, password)
            press(ui, "a", "Stop & switch")
            press(ui, "s", "Search or paste")
            selected = status(lab, receiver)
            cleanup.callback(lab.run, receiver, "peer", "stop", "--profile", selected["profile"], check=False)
            second = selected["downloads"]["device"]["id"]
            assert second != first

            # A different job with the same bytes must still transfer. Its
            # receipt proves we polled the origin again after switching.
            follow = lab.downloads(origin, "add", lab.feed.url("Next"))["id"]
            confirmed(lab, origin, follow, second)
            current = lab.command(receiver, "downloads", "list")
            assert {j["id"] for j in current["jobs"]} == {follow}, "completed job admitted a second time"
            copied = Path(current["jobs"][0]["path"])
            assert copied.parent == original.parent and sha256(copied.read_bytes()).hexdigest() == lab.feed.digest()
            assert set(original.parent.iterdir()) == {original, copied}
            assert not list((Path(selected["profile"]) / "state/downloads").glob(job + "*"))
            assert second not in (lab.job(origin, job)["delivery"].get("holders") or [])

            # Return to the first saved profile. It owns the original and
            # can confirm it again, but must not import the second job.
            press(ui, F2 + "4", "Saved profiles")
            press(ui, "p\r", "Stop & switch")
            press(ui, "s", "Search or paste")
            assert status(lab, receiver)["downloads"]["device"]["id"] == first
            last = lab.downloads(origin, "add", lab.feed.url("Later"))["id"]
            lab.verify(last, origin, receiver)
            confirmed(lab, origin, last, first)
            confirmed(lab, origin, job, first)
            assert not lab.job(receiver, follow)
            assert original.stat().st_ino == stamp.st_ino
            assert original.stat().st_mtime_ns == stamp.st_mtime_ns
            lab.verify(job, receiver)
            assert {p.name for p in original.parent.iterdir()} == {"Once.bin", "Next.bin", "Later.bin"}
            quit_terminal(ui)
        print("PASS · completed copies survive setup and switching back without replay, new jobs still arrive")


def forgotten_before_setup(binary, remote):
    """Forget a sent and a received ZIP while the other service keeps both."""
    with Lab(binary, bind="10.73.0.1", size=2 * MIB + 17) as lab, ExitStack() as cleanup:
        laptop, server = "Laptop", "Server"
        fresh(lab, laptop, server)
        password = secrets.token_hex(20)
        start_group(lab, server, password, prefix=remote)
        outgoing, incoming = lab.root / "Sent.zip", lab.root / "Received.zip"
        for path in (outgoing, incoming):
            with ZipFile(path, "w") as archive:
                archive.writestr(ZipInfo("sample.txt"), path.name.encode() * 8192)
        state = lab.profile(laptop) / "state/downloads"
        originals = {}
        with lab.terminal(laptop, "--setup") as ui:
            draft(ui, password)
            press(ui, "a", "Search or paste")
            ids = connected(lab, laptop, server)
            press(ui, str(outgoing) + "\r", "Queued 1")
            sent = lab.downloads(laptop, "list")["jobs"][0]["id"]
            confirmed(lab, laptop, sent, ids[server])
            received = lab.downloads(server, "add", incoming)["id"]
            confirmed(lab, server, received, ids[laptop])
            for job, path in ((sent, outgoing), (received, incoming)):
                for name in (laptop, server):
                    copy = Path(lab.job(name, job, "complete")["path"])
                    assert copy.read_bytes() == path.read_bytes()
                    originals[copy] = (copy.stat(), path)
            press(ui, "j", "x Forget")
            ui.wait("2 jobs")
            for job, path in ((received, incoming), (sent, outgoing)):
                press(ui, "\x1b[H", "› " + path.name)
                press(ui, "x", "Forget this job")
                assert path.name in ui.text()
                press(ui, "y", "No downloads yet" if job == sent else "1 job")
                assert json.loads((state / "forgotten.json").read_text())[job]
                assert not list(state.glob(job + "*")) and lab.job(server, job, "complete")
            quit_terminal(ui)

        # Replace only the disposable executable, keeping both identities.
        # A successful new transfer proves the original holder reconnected.
        for name in (laptop, server):
            lab.command(name, "peer", "stop")
        lab.binary = Path(shutil.copy2(lab.binary, lab.root / "reinstalled"))
        lab.command(laptop, "--service")
        start_group(lab, server, password, prefix=remote)
        assert connected(lab, laptop, server) == ids
        follow = lab.downloads(server, "add", lab.feed.url("Next"))["id"]
        confirmed(lab, server, follow, ids[laptop])
        assert [j["id"] for j in lab.downloads(laptop, "list")["jobs"]] == [follow]
        lab.command(server, "peer", "stop")
        with lab.terminal(laptop) as ui:
            ui.wait("Search or paste")
            press(ui, F2 + "4", "Saved profiles")
            press(ui, UP + "\r", "Use this computer only")
            draft(ui, password)
            press(ui, "a", "Stop & switch")
            press(ui, "s", "Search or paste")
            selected = status(lab, laptop)
            cleanup.callback(lab.run, laptop, "peer", "stop", "--profile", selected["profile"], check=False)
            second = selected["downloads"]["device"]["id"]
            assert second != ids[laptop]
            press(ui, lab.feed.url("Today") + "\r", "Queued 1")
            today = lab.command(laptop, "downloads", "list")["jobs"][0]["id"]
            start_group(lab, server, password, prefix=remote)
            lab.verify(today, server)
            # Same source, filename and bytes, but an intentional new job.
            again = lab.downloads(server, "add", incoming)["id"]
            assert again != received
            confirmed(lab, server, again, second)
            jobs = {j["id"]: j for j in lab.command(laptop, "downloads", "list")["jobs"]}
            assert set(jobs) == {today, again}, "forgotten job returned after peer rejoined"
            copied = Path(jobs[again]["path"])
            assert copied.name == "Received (1).zip" and copied.read_bytes() == incoming.read_bytes()
            new_state = Path(selected["profile"]) / "state/downloads"
            for old in (sent, received, follow):
                assert not list(new_state.glob(old + "*")) and lab.job(server, old, "complete")
            assert not (new_state / "forgotten.json").exists()
            for path, (stamp, source) in originals.items():
                assert (path.stat().st_ino, path.stat().st_mtime_ns) == (stamp.st_ino, stamp.st_mtime_ns)
                assert path.read_bytes() == source.read_bytes()
            quit_terminal(ui)
        print("PASS · Forget survives reinstall, profile switch and rejoin from origin and relay, fresh ZIP received")


def private_drive():
    # Never place a fixture in a real mount. This process must own the
    # private PID and mount namespaces created by check-setup.sh.
    outer = os.environ.get("GOSYNC_PARENT_MOUNT_NS")
    root = Path("/mnt")
    if (not outer or os.readlink("/proc/self/ns/mnt") == outer or
            os.getpid() != 1 or root.resolve(strict=True) != root or
            " shared:" in Path("/proc/self/mountinfo").read_text()):
        raise RuntimeError("a private, unshared mount namespace is required")
    previous = root.stat().st_dev
    subprocess.run(["mount", "-t", "tmpfs", "-o", "size=64M,nodev,nosuid,noexec,mode=0755",
                    "gosync-test", root], check=True, timeout=5)
    if root.stat().st_dev == previous or not root.is_mount():
        raise RuntimeError("the test filesystem did not mount")
    # The private tmpfs disappears when this fixture's namespace exits.
    disk = root / "Media-2"
    movies = disk / "Movies"
    movies.mkdir(parents=True)
    disk.chmod(0o555)
    return movies


def two_hosts(binary):
    """Two stock hosts, each in its own private Linux network stack."""
    with child(["unshare", "--net", "--uts", "sleep", "140"]) as server:
        for ns in ("net", "uts"):
            until("private server " + ns, lambda ns=ns: os.readlink(f"/proc/{server.pid}/ns/{ns}") !=
                  os.readlink(f"/proc/self/ns/{ns}"))
        remote = ["nsenter", "-n", "-u", "-t", str(server.pid)]

        def ip(*args, prefix=()):
            subprocess.run([*prefix, "ip", *args], check=True, timeout=5)

        ip("link", "add", "laptop0", "type", "veth", "peer", "name", "server0")
        ip("link", "set", "server0", "netns", str(server.pid))
        ip("link", "set", "server0", "name", "mirror0", prefix=remote)
        ip("link", "set", "lo", "up", prefix=remote)
        for prefix, device, addr in (((), "laptop0", "10.73.0.1"), (remote, "mirror0", "10.73.0.2")):
            ip("addr", "add", addr + "/24", "dev", device, prefix=prefix)
            ip("link", "set", device, "multicast", "on", "up", prefix=prefix)
        send_only(binary, prefix=remote, bind="10.73.0.1", mounted=private_drive())
        completed_before_setup(binary, remote)
        forgotten_before_setup(binary, remote)
        print("PASS · independent network stacks, stock binaries, no shared host-lock override")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--previous", type=Path)
    args = parser.parse_args()
    if (os.environ.get("GOSYNC_PRIVATE_LAN") != "1" or os.getpid() != 1 or
            {n for _, n in socket.if_nameindex()} != {"lo", "mirror0"}):
        parser.error("run through integration/check-setup.sh with private LAN and PID namespaces")
    same_computer(args.binary, args.previous)
    simultaneous(args.binary)
    switch_roles(args.binary)
    two_hosts(args.binary)
