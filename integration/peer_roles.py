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
from threading import Barrier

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
        assert not status(lab)["running"] and not status(lab).get("manually_stopped")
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


def simultaneous_exit(binary):
    with Lab(binary, size=8*MIB, delay=.001) as lab, ExitStack() as stack:
        lab.setup(["Atlas"])
        lab.feed.limit = 3*MIB
        terminals = [stack.enter_context(lab.terminal("Atlas")) for _ in range(3)]
        for ui in terminals:
            ui.wait("Send only")
        job = lab.downloads("Atlas", "add", lab.feed.url("Shared"))["id"]
        until("partial", lambda: lab.job("Atlas", job, minimum=2*MIB))
        for ui in terminals:
            ui.wait("Shared.bin")
        ready = Barrier(len(terminals))

        def leave(ui):
            ready.wait(timeout=5)
            ui.send("\x03", 0)

        with ThreadPoolExecutor(max_workers=len(terminals)) as pool:
            list(pool.map(leave, terminals))
        until("one last exit", lambda: all(ui.process.poll() is not None or "Still working" in ui.text()
                                          for ui in terminals))
        remaining = [ui for ui in terminals if ui.process.poll() is None]
        assert len(remaining) == 1, f"{len(remaining)} exit warnings"
        ui = remaining[0]
        ui.send("\x1b")
        ui.wait("Shared.bin")
        assert status(lab)["terminals"] == 1
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas")
        quit_terminal(ui)
        stopped(lab)
        print("PASS · simultaneous closes leave exactly one terminal responsible for unfinished work")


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
        assert not status(lab)["running"] and status(lab)["manually_stopped"]
        assert lab.command("Atlas", "--service")["role"] == "service"
        assert not status(lab).get("manually_stopped")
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


def outbound(binary):
    from peer_automatic import connected
    with Lab(binary, size=6*MIB, delay=.002) as lab:
        a, b, c = "Atlas", "Studio", "Mini"
        for n in (a, b, c):
            lab.setup([n])
        for name in (b, c):
            lab.command(name, "--service", "--name", name)
        with lab.terminal(a) as ui:
            ui.wait("Search or paste")
            ids = connected(lab, a, b, c)
            assert status(lab)["downloads"]["device"]["mode"] == status(lab)["transfer_mode"] == "off"
            assert lab.run(a, "destinations", "mode", "automatic", check=False).returncode
            assert lab.run(b, "destinations", "list", "--peer", ids[a], check=False).returncode
            incoming = lab.downloads(b, "add", lab.feed.url("Remote"))["id"]
            lab.verify(incoming, b, c)
            assert not lab.downloads(a, "list")["jobs"]
            assert not (lab.home(a)/"Downloads/GoSync/Remote.bin").exists()
            lab.feed.limit = 3*MIB
            outgoing = lab.downloads(a, "add", lab.feed.url("FromHere"), "--peer", ids[b])["id"]
            until("early progress at service", lambda: lab.job(b, outgoing, minimum=2*MIB))
            until("progress back on sender", lambda: any(p["id"] == ids[b] and p["verified_bytes"]
                                                        for p in lab.job(a, outgoing)["progress"]))
            lab.feed.limit = lab.feed.size
            lab.verify(outgoing, a, b)
            assert not lab.job(c, outgoing) and not lab.job(a, incoming)
            assert not (lab.profile(a)/"state/downloads/reservations.json").exists()
        stopped(lab)
        print("PASS · no foreign jobs, destinations or reservations, restricted outbound chunks and progress")


def restore_policy(binary):
    from peer_automatic import connected
    with Lab(binary, size=6*MIB, delay=.001) as lab:
        a, b = "Atlas", "Studio"
        for n in (a, b):
            lab.setup([n])
            lab.command(n, "--service", "--name", n)
        connected(lab, a, b)
        lab.feed.limit = 3*MIB
        incoming = lab.downloads(b, "add", lab.feed.url("Sleep"))["id"]
        until("partially received", lambda: lab.job(a, incoming, minimum=2*MIB))
        lab.command(a, "destinations", "mode", "manual")
        os.kill(status(lab)["pid"], signal.SIGTERM)
        stopped(lab)
        state = lab.profile(a) / "state/downloads"
        before = {p: p.read_bytes() for p in state.glob(incoming+"*")}
        assert before
        with lab.terminal(a) as ui:
            ui.wait("Search or paste")
            connected(lab, a, b)
            lab.feed.limit = lab.feed.size
            lab.verify(incoming, b)
            new = lab.downloads(b, "add", lab.feed.url("Next"))["id"]
            lab.verify(new, b)
            assert not lab.downloads(a, "list")["jobs"]
            assert all(p.read_bytes() == contents for p, contents in before.items())
            assert not list(lab.home(a).rglob("Sleep.bin"))
            assert lab.command(a, "--service")["downloads"]["device"]["mode"] == "manual"
            lab.verify(incoming, a)
            until("manual offer", lambda: lab.job(a, new, "offered"))
            lab.command(a, "destinations", "mode", "off")
        os.kill(status(lab)["pid"], signal.SIGTERM)
        stopped(lab)
        with lab.terminal(a) as ui:
            ui.wait("Search or paste")
            assert not lab.downloads(a, "list")["jobs"]
            assert lab.command(a, "peer", "attach")["downloads"]["device"]["mode"] == "off"
        assert lab.job(a, new, "offered")
        print("PASS · dormant incoming job untouched, promotion restores accepted work and saved Manual or Off")


def resume_origin(binary):
    with Lab(binary, size=6*MIB, delay=.001) as lab:
        lab.setup(["Atlas"])
        lab.feed.limit = 3*MIB
        with lab.terminal("Atlas") as ui:
            ui.wait("Search or paste")
            job = lab.downloads("Atlas", "add", lab.feed.url("Solo"))["id"]
            until("progress", lambda: lab.job("Atlas", job, minimum=2*MIB))
            ui.process.kill()
            ui.process.wait(timeout=3)
        stopped(lab)
        lab.feed.limit = lab.feed.size
        with lab.terminal("Atlas") as ui:
            ui.wait("Search or paste")
            assert lab.job("Atlas", job, "paused")["history"]
            assert lab.feed.hits["/Solo.bin"] == 1
            lab.downloads("Atlas", "resume", job)
            lab.verify(job, "Atlas")
            assert lab.feed.offsets["/Solo.bin"][-1] >= 2*MIB
        stopped(lab)
        print("PASS · solo job checkpoint after terminal crash, explicit resume from verified offset")


def confirmed(lab, source, job, holder_id):
    return until("signed delivery proof", lambda: holder_id in
                 lab.job(source, job).get("delivery", {}).get("holders", []), 20)


def quit_terminal(ui, warn=False):
    ui.send("\x03")
    if warn:
        ui.wait("Quit and resume later", 8)
        ui.send("\x1b[B\r")
    assert ui.process.wait(timeout=6) == 0, ui.text()


def idle_discovery(binary):
    """See the first receiver arrive without refreshing or leaving Search."""
    with Lab(binary) as lab:
        for name in ("Mac", "Plex"):
            lab.setup([name])
        with lab.terminal("Mac", cols=72, rows=20) as ui:
            ui.wait("No receivers yet")
            ui.send("\x10")  # Ctrl+P in the focused, empty search box
            ui.wait("No peers yet")
            ui.wait("gosync --service")
            ui.send("\x1b")
            ui.wait("Search or paste")
            lab.command("Plex", "--service", "--name", "Plex")
            ui.wait(lambda screen: "Automatic copies" in screen and "Plex" in screen, 35)
            ui.send("coast")
            ui.wait("coast")
            quit_terminal(ui)
        stopped(lab, "Mac")
        assert not lab.downloads("Plex", "list")["jobs"] and not lab.feed.hits
        print("PASS · Ctrl+P from Search, Esc restores typing, idle origin shows incoming receiver")


def live_discovery(binary):
    """Start the first service while a previously solo terminal is downloading."""
    import time

    from peer_automatic import connected

    with Lab(binary, size=6*MIB, delay=.001) as lab:
        origin, receiver = "Mac", "NAS"
        for name in (origin, receiver):
            lab.setup([name])  # Independent homes with no invitations.
        with lab.terminal(origin) as ui:
            ui.wait("Search or paste")
            old = lab.downloads(origin, "add", lab.feed.url("Earlier"))["id"]
            lab.verify(old, origin)
            lab.feed.limit = 3*MIB
            ui.send(lab.feed.url("Now") + "\r")
            job = until("TUI job", lambda: next((j["id"] for j in lab.downloads(origin, "list")["jobs"]
                                                if j["id"] != old), None))
            until("verified on origin", lambda: lab.job(origin, job, minimum=3*MIB))
            # Both jobs predate the Open LAN grace window. Only one is still running.
            time.sleep(16)
            service = lab.command(receiver, "--service")
            ids = connected(lab, origin, receiver)
            early = until("joined before EOF", lambda: lab.job(receiver, job, minimum=3*MIB))
            assert early["state"] != "complete" and early["origin"] == ids[origin]
            with lab.terminal(receiver) as attached:
                attached.wait("Connected to service")
                attached.wait("Now.bin")
                assert status(lab, receiver)["pid"] == service["pid"]
                quit_terminal(attached)
            assert status(lab, receiver)["pid"] == service["pid"]
            lab.feed.limit = lab.feed.size
            lab.verify(job, origin, receiver)
            confirmed(lab, origin, job, ids[receiver])
            ui.wait("Safe to disconnect")
            quit_terminal(ui)
        stopped(lab, origin)
        assert {j["id"] for j in lab.downloads(receiver, "list")["jobs"]} == {job}
        assert lab.feed.hits == {"/Earlier.bin": 1, "/Now.bin": 1}
        print("PASS · new service discovered mid-download, no old files, bare terminal attached and detached")


def exit_prompt(binary):
    from peer_automatic import connected
    with Lab(binary, size=6*MIB, delay=.001) as lab:
        a, b = "Mac", "NAS"
        for name in (a, b):
            lab.setup([name])
        lab.command(b, "--service", "--name", b)
        with lab.terminal(a, cols=96, rows=28) as ui:
            ui.wait("Send only")
            ui.send("\x1bOQ")
            ui.wait("Search sources and connection")
            ui.send("4")
            ui.wait("› Search sources")
            assert "Receiving" not in ui.text() and "Destinations" not in ui.text()
            ui.send("\x1b")
            ui.wait("Search or paste")
            ids = connected(lab, a, b)
            job = lab.downloads(a, "add", lab.feed.url("Proof"))["id"]
            lab.verify(job, a, b)
            ui.wait("Safe to disconnect")
            ui.wait("Verified on NAS")
            file = Path(lab.job(b, job)["path"])
            assert file.resolve().is_relative_to(lab.home(b))
            moved = file.with_name("Other")
            file.rename(moved)
            ui.send("\x03")
            ui.wait("Waiting for a verified service copy")
            ui.send("\r")
            ui.wait("Service copy unconfirmed")
            until("reported removal", lambda: lab.job(b, job, "removed locally"))
            moved.rename(file)
            ui.wait("Safe to disconnect")
            lab.feed.limit = 2*MIB
            ui.send(lab.feed.url("Later")+"\r")
            other = until("second ID", lambda: next((j["id"] for j in status(lab, a)["downloads"]["jobs"]
                                                   if j["id"] != job), None))
            until("second file", lambda: lab.job(a, other, minimum=MIB))
            ui.resize(72, 20)
            ui.wait("Later.bin")
            assert "Safe to disconnect" not in ui.text()
            ui.send("q")
            ui.wait("Still working on 1 download")
            ui.send("\x1b")
            ui.wait("Later.bin")
            quit_terminal(ui, warn=True)
        stopped(lab, a)
        lab.feed.limit = lab.feed.size
        with lab.terminal(a) as ui:
            ui.wait("Send only")
            connected(lab, a, b)
            ui.wait("Paused")
            ui.send("\x1b", .15)
            ui.send("3")
            ui.send("p")
            lab.verify(other, a, b)
            ui.wait("Safe to disconnect")
            local = Path(lab.job(a, other)["path"])
            assert local.resolve().is_relative_to(lab.home(a))
            local.rename(lab.home(a)/"Removed")
            ui.wait("Removed locally")
            assert not local.exists()
            lab.verify(other, b)
            quit_terminal(ui)
        stopped(lab, a)
        print("PASS · temporary settings, missing NAS copy, keep, mixed batch, compact exit, resume, local removal")


def retry_delivery(binary):
    from peer_automatic import connected
    with Lab(binary, size=6*MIB, delay=.001) as lab:
        a, b = "Mac", "NAS"
        for name in (a, b):
            lab.setup([name])
        lab.command(b, "--service", "--name", b, "--receive-mode", "manual")
        with lab.terminal(a) as ui:
            ui.wait("Send only")
            ids = connected(lab, a, b)
            job = lab.downloads(a, "add", lab.feed.url("Offered"), "--peer", ids[b])["id"]
            lab.verify(job, a)
            until("manual", lambda: lab.job(b, job, "offered"))
            # Explicitly selected receivers show the exact missing count.
            # The generic warning is exercised by the untargeted exit test.
            ui.wait("1 awaiting confirmation")
            ui.wait("1 pending")
            pending = lab.job(a, job)["delivery"]
            assert pending.get("missing") == pending.get("pending") == 1
            assert not pending.get("holders") and "Safe to disconnect" not in ui.text()
            quit_terminal(ui, warn=True)
        stopped(lab, a)
        lab.downloads(b, "accept", job)
        with lab.terminal(a) as ui:
            ui.wait("Send only")
            ui.wait("Offered.bin")
            connected(lab, a, b)
            assert lab.job(a, job)["history"]
            assert not lab.job(b, job, minimum=MIB)
            ui.send("\x1b", .15)
            ui.send("3")
            ui.send("\x1bOQ")
            ui.wait("Retry delivery")
            ui.send("r")
            lab.verify(job, a, b)
            ui.wait("Safe to disconnect")
            assert lab.job(a, job)["targets"] == [ids[b]]
            assert lab.feed.hits["/Offered.bin"] == 1
            quit_terminal(ui)
        stopped(lab, a)
        print("PASS · unconfirmed close, deliberate retry from disk, original target preserved, one source request")


def two_days(binary, named=False):
    """Run in real time past the Open LAN discovery window, with actual host restarts."""
    from peer_automatic import connected
    import secrets
    import time
    extra = ["--network", secrets.token_hex(20)] if named else []
    with Lab(binary, size=8*MIB, delay=.002) as lab:
        mac, desk, new = "MacBook", "Desktop", "Newcomer"
        active = ["Storage", "Media"]
        for n in [mac, desk, new, *active]:
            lab.setup([n])
        for n in [desk, *active]:
            lab.command(n, "--service", "--name", n, "--fanout", "1", *extra)
        ids = connected(lab, desk, *active)
        # Fanout one orders children by fingerprint. Assign storage labels
        # after discovery so no particular random certificate is required.
        nas, plex = sorted(active, key=ids.get)
        lab.command(desk, "peer", "stop")
        connected(lab, nas, plex)
        def terminal():
            return lab.terminal(mac, *(["--mode=terminal", *extra] if extra else []))

        def send(label):
            ui.send(lab.feed.url(label) + "\r")
            return until("job on MacBook", lambda: next((j["id"] for j in status(lab, mac)["downloads"].get("jobs", [])
                                                         if j["name"] == label+".bin"), None))

        with terminal() as ui:
            ui.wait("Search or paste")
            members = connected(lab, mac, nas, plex)
            assert status(lab, mac)["role"] == "interactive"
            lab.feed.limit = 4*MIB
            a = send("Coast")
            until("holder verified early bytes", lambda: lab.job(nas, a, minimum=3*MIB))
            early = until("downstream verified early bytes", lambda: lab.job(plex, a, minimum=3*MIB))
            assert early["state"] != "complete"
            assert any(p["id"] == ids[plex] and p.get("parent") == ids[nas] for p in early["progress"]), early["progress"]
            lab.downloads(plex, "pause", a)
            lab.feed.limit = lab.feed.size
            lab.verify(a, mac, nas)
            confirmed(lab, mac, a, ids[nas])
            assert lab.job(mac, a)["delivery"].get("pending") == 1
            local = Path(lab.job(mac, a)["path"])
            assert local.resolve().is_relative_to(lab.home(mac))
            assert lab.job(plex, a, "paused")
            ui.wait("Safe to disconnect")
            quit_terminal(ui)
        stopped(lab, mac)
        # A script looking up the copy to move must leave the laptop offline.
        for command in ("downloads", "destinations"):
            result = lab.run(mac, command, "list", "--json", check=False)
            assert result.returncode and "running" in result.stderr, (command, result.returncode, result.stderr)
            stopped(lab, mac)
        local.rename(lab.home(mac)/"Trash")
        lab.command(nas, "peer", "stop", "--force")
        assert lab.command(nas, "--service")["downloads"]["device"]["id"] == ids[nas]
        connected(lab, nas, plex)
        lab.downloads(plex, "resume", a)
        lab.verify(a, nas, plex)
        assert not local.exists()
        b = lab.downloads(nas, "add", lab.feed.url("Sunset"))["id"]
        lab.verify(b, nas, plex)
        time.sleep(16)
        lab.command(desk, "--service")
        if not named:
            lab.command(new, "--service", "--name", new)
        present = [desk, nas, plex] + ([] if named else [new])
        connected(lab, *present)
        for job in (a, b):
            lab.verify(job, desk)
        with terminal() as ui:
            ui.wait("Search or paste")
            assert connected(lab, mac, *present)[mac] == members[mac]
            d = lab.downloads(desk, "add", lab.feed.url("Online"))["id"]
            lab.verify(d, *present)
            if not named:
                assert {r["id"] for r in lab.downloads(new, "list")["jobs"]} == {d}
            previous = lab.downloads(mac, "list")
            assert previous["down_bytes_per_second"] == 0
            assert {r["id"] for r in previous["jobs"]} == {a} and not local.exists()
            assert not list(local.parent.iterdir()), "foreign or restored data"
            assert not (lab.profile(mac)/"state/downloads/reservations.json").exists()
            c = send("Tomorrow")
            lab.verify(c, mac, *present)
            confirmed(lab, mac, c, ids[nas])
            assert {r["id"] for r in lab.downloads(mac, "list")["jobs"]} == {a, c}
            assert not local.exists()
            quit_terminal(ui)
        stopped(lab, mac)
        assert sum(lab.feed.hits.values()) == 4
        print("PASS ·", "named" if named else "open",
              "· live relay, origin exit, holder restart, offline service catch-up, clean next day and second cascade")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    if os.environ.get("GOSYNC_PRIVATE_LAN") != "1":
        raise RuntimeError("Use docs/demo/isolated.sh")
    for check in (launch, simultaneous_exit, promotion, foreground, outbound, restore_policy,
                  resume_origin, idle_discovery, live_discovery, exit_prompt, retry_delivery):
        check(args.binary)
    two_days(args.binary)
    two_days(args.binary, named=True)
