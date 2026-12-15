#!/usr/bin/env python3
"""A download outlives the terminal and (with --ubuntu) the real native tray.

Use the supplied binary for the CLI and primary host, building a test-only
second peer on loopback. Ubuntu tests need GNOME Terminal and an isolated
display/session bus. No login or service integration is installed.
"""
import argparse
from contextlib import contextmanager
import json
import os
from pathlib import Path
import signal
import subprocess

from peer_lab import Lab, MIB, until


@contextmanager
def tray(lab, name, native, default_launch=False):
    if not native:
        yield None
        return
    from linux_terminal import TrayMenu
    env = dict(os.environ, HOME=str(lab.home(name)), XDG_CONFIG_HOME=str(lab.home(name) / ".config"),
               XDG_CACHE_HOME=str(lab.home(name) / ".cache"))
    with (lab.root / "tray.log").open("ab") as log:
        flags = [] if default_launch else ["--profile", lab.profile(name)]
        child = subprocess.Popen([lab.binary.with_name("gosync-desktop"), *flags],
                                 stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT,
                                 start_new_session=True, env=env)
    try:
        menu = TrayMenu(child)
        until("tray attaches to the selected peer", lambda: any(
            name in label for label in menu.items(True)))
        yield menu
        menu.activate("Quit Tray · keep peer running")
        assert child.wait(timeout=6) == 0
    except Exception:
        print((lab.root / "tray.log").read_text()[-2000:])
        raise
    finally:
        if child.poll() is None:
            child.terminate()
            child.wait(timeout=5)


def check_terminal(lab, name, menu):
    from linux_terminal import command_line, connected_to_daemon, find_terminal_child, live_terminal
    args = [str(lab.binary), "downloads", "--profile", str(lab.profile(name))]
    assert not find_terminal_child(args)
    menu.activate("Search & Download…")
    pid = until("GNOME Terminal CLI", lambda: find_terminal_child(args))
    try:
        assert live_terminal(pid)
        until("native terminal connects to the same host",
              lambda: connected_to_daemon(pid, lab.profile(name) / "state"))
    finally:
        if command_line(pid) == args:
            os.kill(pid, signal.SIGTERM)
            until("test terminal exits", lambda: command_line(pid) != args)


def exercise(lab, name, other, label, native):
    names = [name, other] if other else [name]
    status = lambda: lab.command(name, "peer", "status", "--profile", lab.profile(name))
    before = status()
    assert before["running"] and not before["permanent"]["configured"]
    assert before["role"] == "service"
    assert before["local_only"] == (other is None)
    hits = sum(lab.feed.hits.values())
    lab.feed.limit = 3*MIB
    with tray(lab, name, native) as menu:
        if menu:
            check_terminal(lab, name, menu)
        with lab.terminal(name, "--mode=terminal", "--profile", lab.profile(name)) as ui:
            ui.wait("Search or paste")
            ui.wait("Connected to service" if other else "Service · Local only")
            ui.wait("Ctrl+C Detach")
            if not other:
                ui.wait("Closing this terminal leaves the service running.")
            ui.send(lab.feed.url(label) + "\r")
            ui.wait(label + ".bin")
            job_id = until("job ID", lambda: next((j["id"] for j in status()["downloads"].get("jobs", [])
                                                   if j["name"] == label + ".bin"), None))
            for target in names:
                until("pre-EOF " + target, lambda: lab.job(target, job_id, minimum=2*MIB))
            if other:
                until("origin reports a single remote copy", lambda:
                      any(j["id"] == job_id and j.get("copies") == 1
                          for j in status()["downloads"]["jobs"]))
            if menu:
                until("live tray count", lambda: any("1 downloading" in s for s in menu.items(True)))
                menu.activate("Activity…")
                until("real GTK activity window", lambda: "GoSync Activity" in subprocess.check_output(
                    ["xwininfo", "-root", "-tree"], text=True))
            stop = lab.run(name, "peer", "stop", "--profile", lab.profile(name), check=False)
            assert stop.returncode != 0 and "--force" in stop.stderr
    lab.feed.limit = 6*MIB
    for target in names:
        until("progress after detach " + target, lambda: lab.job(target, job_id, minimum=5*MIB))
    with tray(lab, name, native):
        with lab.terminal(name, "downloads", "--profile", lab.profile(name), "--job", job_id) as ui:
            ui.wait(label + ".bin")
            reopened = status()
            for key in ("pid", "socket", "group", "state_dir"):
                assert reopened[key] == before[key]
            assert reopened["downloads"]["device"]["id"] == before["downloads"]["device"]["id"]
            assert len([j for j in reopened["downloads"]["jobs"] if j["id"] == job_id]) == 1
            lab.feed.limit = lab.feed.size
            lab.verify(job_id, *names)
    assert sum(lab.feed.hits.values()) - hits == 1
    print(json.dumps(dict(source=name, receiver=other, native_tray=native, pid=before["pid"],
                          device=before["downloads"]["device"]["id"], job=job_id, upstream_gets=1,
                          before_close_limit=3*MIB, detached_verified_min=5*MIB,
                          final_sha256=lab.feed.digest())))


def check_order(binary):
    # All launches use an isolated profile with discovery disabled. Each
    # ordering must observe one and only one successful host start.
    from contextlib import ExitStack
    from concurrent.futures import ThreadPoolExecutor
    for order in ("tray", "terminal", "simultaneous", "background"):
        with Lab(binary) as lab, ExitStack() as stack:
            # Create a complete private identity without starting a host. A
            # policy file by itself represents an incomplete restore and
            # must fail closed, even when the tray is the first launcher.
            lab.setup(["Atlas", "Unused"])
            profile = lab.profile("Atlas")
            (profile / "host-options.json").write_text(json.dumps({
                "name": "Atlas", "local-only": "true", "no-mdns": "true", "no-dht": "true"}))
            status = lambda: lab.command("Atlas", "peer", "status", "--profile", profile)

            def launch_terminal():
                window = lab.terminal("Atlas", "--mode=terminal", "--profile", profile)
                try:
                    window.wait("Search or paste")
                    return window
                except Exception:
                    window.close()
                    raise

            if order == "background":
                lab.command("Atlas", "--mode=background", "--profile", profile)
            if order == "terminal":
                first_window = stack.enter_context(launch_terminal())
                first_window.wait("Local downloads only")
                original = status()
                assert original["role"] == "interactive" and original["local_only"]
            with ThreadPoolExecutor(max_workers=1) as pool:
                concurrent = pool.submit(launch_terminal) if order == "simultaneous" else None
                stack.enter_context(tray(lab, "Atlas", True))
                first = status()
                if order != "terminal":
                    stack.enter_context(concurrent.result() if concurrent else launch_terminal())
            last = status()
            assert last["role"] == "service" and first["role"] == "service"
            if order == "terminal":
                first_window.wait("Service · Local only")
                assert last["local_only"]
                assert original["pid"] == last["pid"]
                assert original["downloads"]["device"]["id"] == last["downloads"]["device"]["id"]
            assert all(first[k] == last[k] for k in ("pid", "socket", "group"))
            log = (profile / "host.log").read_text()
            assert "another GoSync daemon" not in log and log.count("GoSync listening") == 1
            print("PASS ·", order, "startup · one host")


def fresh_tray(binary):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1" or os.uname().nodename != "Atlas":
        raise RuntimeError("Run this check through docs/demo/isolated.sh")
    from peer_automatic import connected, status

    with Lab(binary, size=8*MIB, delay=.002) as lab:
        for name in ["Atlas", "Studio"]:
            lab.setup([name])
        with lab.companion():
            lab.command("Studio", "--mode=background", "--name", "Studio")
        with tray(lab, "Atlas", True, default_launch=True) as menu:
            host = status(lab, "Atlas")
            assert host["lan"] == "open" and host["role"] == "service"
            connected(lab, "Atlas", "Studio")
            lab.feed.limit = 4*MIB
            job = lab.downloads("Studio", "add", lab.feed.url("Horizon"))["id"]
            until("first mirrored chunks", lambda: lab.job("Atlas", job, minimum=3*MIB))
            assert "Activity…" in menu.items()
            menu.activate("Activity…")
            until("Activity opened", lambda: "GoSync Activity" in subprocess.check_output(
                ["xwininfo", "-root", "-tree"], text=True))
            with lab.terminal("Atlas", "--mode=terminal") as shell:
                shell.wait("Open LAN")
                shell.wait("Horizon.bin")
                assert status(lab, "Atlas")["pid"] == host["pid"]
        assert status(lab, "Atlas")["pid"] == host["pid"]
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Studio", "Atlas")
        assert sum(lab.feed.hits.values()) == 1
        print("PASS · first desktop launch, mDNS, Activity, same terminal host and detached completion")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary", type=Path)
    p.add_argument("--ubuntu", action="store_true", help="Exercise native D-Bus, GTK and GNOME Terminal")
    p.add_argument("--fresh-tray", action="store_true", help="Run only the isolated Ubuntu first-launch check")
    args = p.parse_args()
    if args.fresh_tray:
        fresh_tray(args.binary)
        return
    if args.ubuntu:
        check_order(args.binary)
    with Lab(args.binary) as lab:
        lab.setup(["Atlas", "Studio"])
        lab.start("Atlas")
        with lab.companion():
            lab.start("Studio", "Atlas")
        exercise(lab, "Atlas", "Studio", "Coastline", args.ubuntu)
        exercise(lab, "Studio", "Atlas", "Evening", args.ubuntu)
    with Lab(args.binary) as lab:
        lab.setup(["Atlas"])
        lab.start("Atlas")
        exercise(lab, "Atlas", None, "Solo", args.ubuntu)


if __name__ == "__main__":
    main()
