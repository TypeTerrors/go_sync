#!/usr/bin/env python3
"""Test the packaged Named LAN client on two independent links inside private Linux namespaces."""

import argparse
import json
import os
import secrets
import socket
import struct
import subprocess
import sys
import time
from contextlib import ExitStack
from pathlib import Path

from peer_automatic import online
from peer_lab import MIB, Lab, named_terminal, until
from peer_roles import confirmed, quit_terminal, status, stopped
from peer_sources import SourceLab


def run(*args, **opts):
    p = subprocess.run(args, check=False, capture_output=True, text=True, timeout=15, **opts)
    if p.returncode:
        raise RuntimeError(p.stderr[-700:])
    return p.stdout.strip()


def connect(stack, name, number, ipv6=False):
    # A private network per remote. No mounts or namespaces named on the host.
    ns = stack.enter_context(
        subprocess.Popen(
            ["unshare", "--net", "bash", "-ec", "ip link set lo up; echo ready; exec cat"],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            text=True,
        )
    )
    if ns.stdout.readline() != "ready\n":
        raise RuntimeError("could not create an isolated receiver")
    inside = ("nsenter", "--target", str(ns.pid), "--net", "--")
    run("ip", "link", "add", name, "type", "veth", "peer", "name", "remote")
    run("ip", "link", "set", "remote", "netns", str(ns.pid))
    for prefix, iface, end in (((), name, 1), (inside, "remote", 2)):
        if ipv6:
            run(*prefix, "ip", "-6", "addr", "add", f"fd77:{number}::{end}/64", "dev", iface, "nodad")
        else:
            run(*prefix, "ip", "addr", "add", f"10.77.{number}.{end}/24", "dev", iface)
        run(*prefix, "ip", "link", "set", iface, "up", "multicast", "on")
    return inside


def ask(device_id, address):
    """Act like a DNS-SD browser on this synthetic link only."""
    packet = struct.pack("!6H", 0, 0, 1, 0, 0, 0) + b"\x0b_gosync-lan\x04_tcp\x05local\x00\x00\x0c\x00\x01"
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        sock.bind(("", 5353))
        group = "224.0.0.251"
        ip = socket.inet_aton(address)
        sock.setsockopt(socket.IPPROTO_IP, socket.IP_ADD_MEMBERSHIP, socket.inet_aton(group) + ip)
        sock.setsockopt(socket.IPPROTO_IP, socket.IP_MULTICAST_IF, ip)
        sock.settimeout(0.08)
        end, retry = time.monotonic() + 1.6, 0
        while time.monotonic() < end:
            if time.monotonic() >= retry:
                sock.sendto(packet, (group, 5353))
                retry = time.monotonic() + 0.35
            try:
                data, _ = sock.recvfrom(9000)
            except TimeoutError:
                continue
            if device_id.encode() in data:
                return True
    return False


def ipv4_only_origin(binary, receiver):
    """One working multicast family must suffice, without --lan-interface."""
    run("ip", "link", "set", "media0", "addrgenmode", "none")
    run("ip", "-6", "addr", "flush", "dev", "media0")
    run(*receiver, "ip", "-6", "addr", "add", "fd77:1::2/64", "dev", "remote", "nodad")
    # Linux can join IPv6 groups even without an IPv6 address. Reserve just
    # the origin namespace's IPv6 mDNS port so that bind fails deterministically.
    with socket.socket(socket.AF_INET6, socket.SOCK_DGRAM) as busy, SourceLab(binary) as lab:
        busy.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 1)
        busy.bind(("::", 5353))
        for name in ("Origin", "Vault"):
            lab.setup([name])
        with lab.terminal("Origin") as ui:
            ui.wait("Send only")
            ui.send("\x10")  # Ctrl+P from Search
            ui.wait("No peers yet")
            origin = status(lab, "Origin")
            reply = run(
                *receiver, binary, "--service", "--no-dht", "--network", "-", "--json",
                "--profile", lab.profile("Vault"), env=lab.env("Vault"), cwd=lab.home("Vault"),
                input=lab.phrase + "\n",
            )
            vault = json.loads(reply)
            assert origin["role"] == "interactive" and vault["role"] == "service"
            for peer in (origin, vault):
                assert peer["lan"] == "named" and peer["discovery"] and not peer.get("lan_interface")
            sender, target = (peer["downloads"]["device"]["id"] for peer in (origin, vault))
            assert sender != target
            until("authenticated receiver on IPv4", lambda: online(lab, "Origin") == {target})
            until("authenticated sender on IPv4", lambda: online(lab, "Vault") == {sender})
            ui.wait(lambda screen: target in screen and "Direct" in screen)
            ui.send("\x1b")
            quit_terminal(ui)
        stopped(lab, "Origin")
        print("PASS · IPv4-only sender and dual-stack receiver discovered each other on default Named LAN")


def exercise(binary, previous, ipv6, ipv4_only=False):
    if {n for _, n in socket.if_nameindex()} != {"lo"} or os.getpid() != 1:
        raise RuntimeError("the interface trial requires a new network and PID namespace")
    run("ip", "link", "set", "lo", "up")
    with ExitStack() as stack:
        media = connect(stack, "media0", 1, ipv6)
        if ipv4_only:
            return ipv4_only_origin(binary, media)
        selected_ip = "fd77:1::1" if ipv6 else "10.77.1.1"
        extra = connect(stack, "other0", 2)
        for i in range(12):
            dev = f"spare{i}"
            run("ip", "link", "add", dev, "type", "dummy")
            run("ip", "link", "set", dev, "up", "multicast", "on")
            run("ip", "addr", "add", f"10.78.{i}.1/24", "dev", dev)
        # A second multicast listener on the excluded interface matters on
        # Linux. Without it a wildcard responder can appear to be isolated.
        sock = stack.enter_context(socket.socket(socket.AF_INET, socket.SOCK_DGRAM))
        sock.setsockopt(
            socket.IPPROTO_IP,
            socket.IP_ADD_MEMBERSHIP,
            socket.inet_aton("224.0.0.251") + socket.inet_aton("10.77.2.1"),
        )
        lab = stack.enter_context(SourceLab(binary, size=8 * MIB + 317))
        for name in ("Origin", "Vault", "Excluded", "Unrelated"):
            lab.setup([name])

        def service(inside, name, *flags, phrase=lab.phrase, exe=binary):
            if phrase is None:
                saved = json.loads((lab.profile(name) / "group/lan.json").read_text())
                assert saved["mode"] == "named" and saved["key"]
            reply = run(
                *inside,
                exe,
                "--service",
                "--no-dht",
                *(("--network", "-") if phrase else ()),
                "--name",
                name,
                "--profile",
                lab.profile(name),
                "--json",
                *flags,
                env=lab.env(name),
                cwd=lab.home(name),
                input=phrase + "\n" if phrase else "",
            )
            data = json.loads(reply)
            assert data["lan"] == "named" and data["running"]
            return data["downloads"]["device"]["id"]

        choices = run(binary, "peer", "interfaces", env=lab.env("Origin")).splitlines()
        assert len(choices) == 14 and f"media0\t{selected_ip}" in choices
        for bad in ("lo", "gone", "", " media0", "media0,other0"):
            p = lab.run("Origin", "--service", "--lan-interface=" + bad, check=False)
            assert p.returncode and "interface" in p.stderr and not (lab.profile("Origin") / "group").exists()
        bad = Lab.run(
            lab,
            "Origin",
            "--service",
            "--profile",
            lab.profile("Origin"),
            "--lan-interface=media0",
            check=False,
        )
        assert bad.returncode and "Named LAN" in bad.stderr and not (lab.profile("Origin") / "group").exists()
        print("PASS · 14 eligible interfaces, unusable names rejected before profile creation")
        vault_flags = [] if previous else ["--lan-interface=remote"]
        receiver = service(media, "Vault", *vault_flags, exe=previous or binary)
        service(media, "Unrelated", "--lan-interface=remote", phrase=secrets.token_hex(32))
        rejected = service(extra, "Excluded", "--lan-interface=remote")
        profile = lab.profile("Origin")
        terminal = Lab.terminal(
            lab, "Origin", "--mode=terminal", "--profile", profile, "--network", "-", "--lan-interface=media0"
        )
        with named_terminal(terminal, lab.phrase) as ui:
            ui.wait("Send only")
            state = status(lab, "Origin")
            assert state["lan"] == "named" and state["lan_interface"] == "media0"
            assert state["lan_address"] == selected_ip
            sender = state["downloads"]["device"]["id"]
            until("selected peer", lambda: online(lab, "Origin") == {receiver})
            until("receiving peer", lambda: online(lab, "Vault") == {sender})
            assert not online(lab, "Excluded")
            probe = (sys.executable, Path(__file__).resolve())
            if not ipv6:
                assert run(*media, *probe, "--probe", sender, "10.77.1.2") == "yes"
                # Probe the selected IP through the wrong link as well as the
                # spare IP. An IP-only TCP bind would accept the former.
                run(*extra, "ip", "route", "add", selected_ip + "/32", "via", "10.77.2.1", "dev", "remote")
                assert run(*extra, *probe, "--tcp", selected_ip, str(state["port"])) == "no"
            assert run(*media, *probe, "--tcp", selected_ip, str(state["port"])) == "yes"
            assert run(*extra, *probe, "--tcp", "10.77.2.1", str(state["port"])) == "no"
            assert run(*extra, *probe, "--probe", sender, "10.77.2.2") == "no"
            assert not online(lab, "Unrelated")
            assert lab.run("Origin", "--service", "--lan-interface=other0", check=False).returncode
            assert status(lab, "Origin")["role"] == "interactive"
            print(
                "PASS · private mDNS and TCP scoped, wrong phrase and same-phrase excluded peer denied, attach mismatch refused"
            )
            lab.downloads("Vault", "stop")
            until("receiver stopped", lambda: not status(lab, "Vault")["running"])
            before = time.monotonic()
            assert service(media, "Vault", exe=previous or binary) == receiver
            if not previous:
                assert status(lab, "Vault")["lan_interface"] == "remote"
            until("receiver rediscovered", lambda: online(lab, "Vault") == {sender})
            print(f"PASS · receiver restart and automatic rediscovery in {time.monotonic() - before:.3f} s")
            jid = lab.downloads("Origin", "add", lab.feed.url("Beacon"))["id"]
            lab.verify(jid, "Origin", "Vault")
            confirmed(lab, "Origin", jid, receiver)
            assert not online(lab, "Excluded") and not lab.downloads("Excluded", "list")["jobs"]
            assert not online(lab, "Unrelated") and not lab.downloads("Unrelated", "list")["jobs"]
            lab.downloads("Unrelated", "stop")
            assert rejected not in online(lab, "Origin")
            ui.wait("Safe to disconnect")
            quit_terminal(ui)
            print("PASS · signed receipt, two exact copies of 8,388,925 bytes, excluded link stayed empty")
        stopped(lab, "Origin")
        if previous:
            lab.downloads("Vault", "stop")
            until("older receiver stopped", lambda: not status(lab, "Vault")["running"])
            assert service(media, "Vault", "--lan-interface=remote", phrase=None) == receiver
            assert status(lab, "Vault")["lan_interface"] == "remote"
            lab.verify(jid, "Vault")
            print("PASS · upgrade retained the receiver, phrase and verified copy on the selected interface")
        assert service((), "Origin", phrase=None) == sender
        assert status(lab, "Origin")["lan_interface"] == "media0"
        run("ip", "link", "set", "media0", "down")
        until("peer stops when its interface is lost", lambda: not status(lab, "Origin")["running"], 8)
        # Bringing a veth down also removes carrier at the opposite end.
        until("remote link loss", lambda: not status(lab, "Vault")["running"], 8)
        failure = Lab.run(lab, "Origin", "--service", "--profile", profile, check=False)
        assert failure.returncode and "media0" in failure.stderr
        assert json.loads((profile / "host-options.json").read_text())["lan-interface"] == "media0"
        assert not status(lab, "Origin")["running"]
        run("ip", "link", "set", "media0", "up")
        if ipv6:
            run("ip", "-6", "addr", "replace", selected_ip + "/64", "dev", "media0", "nodad")
        assert service(media, "Vault", phrase=None) == receiver
        assert service((), "Origin", phrase=None) == sender
        until("resumed on the selected link", lambda: online(lab, "Origin") == {receiver})
        assert not online(lab, "Excluded")
        print(
            "PASS · saved scope survives restart, link loss stops service, refused fallback and recovered on return"
        )
        # A lease can disappear while the carrier stays up. Leave all 13
        # other interfaces eligible while checking that selection fails closed.
        subnet = "/64" if ipv6 else "/24"
        next_ip = "fd77:1::3" if ipv6 else "10.77.1.3"
        run("ip", "addr", "del", selected_ip + subnet, "dev", "media0")
        until("address loss", lambda: not status(lab, "Origin")["running"], 8)
        failure = Lab.run(lab, "Origin", "--service", "--profile", profile, check=False)
        assert failure.returncode and "media0" in failure.stderr and "private subnet" in failure.stderr
        assert not status(lab, "Origin")["running"]
        run("ip", "addr", "add", next_ip + subnet, "dev", "media0", *(["nodad"] if ipv6 else []))
        assert service((), "Origin", phrase=None) == sender
        assert status(lab, "Origin")["lan_address"] == next_ip
        until("new address discovered", lambda: online(lab, "Origin") == {receiver})
        next_job = lab.downloads("Origin", "add", lab.feed.url("Orchid"))["id"]
        assert next_job != jid
        lab.verify(next_job, "Origin", "Vault")
        confirmed(lab, "Origin", next_job, receiver)
        assert not online(lab, "Excluded") and not lab.downloads("Excluded", "list")["jobs"]
        print("PASS · address loss stopped the peer, restart used the new address and received a fresh receipt")


if __name__ == "__main__":
    if not __debug__ or sys.platform != "linux":
        raise SystemExit("Run on Linux with Python assertions enabled")
    if sys.argv[1:2] in (["--probe"], ["--tcp"]):
        if {n for _, n in socket.if_nameindex()} != {"lo", "remote"}:
            raise SystemExit("probe requires a disposable veth namespace")
        if sys.argv[1] == "--tcp":
            try:
                with socket.create_connection((sys.argv[2], int(sys.argv[3])), timeout=0.6):
                    print("yes")
            except (ConnectionRefusedError, TimeoutError):
                print("no")
        else:
            print("yes" if ask(*sys.argv[2:]) else "no")
    else:
        parser = argparse.ArgumentParser(description=__doc__)
        parser.add_argument("binary", type=Path)
        parser.add_argument("--previous", type=Path, help="Earlier trusted Named LAN CLI, for compatibility")
        parser.add_argument("--ipv6", action="store_true", help="Use an IPv6 ULA on the selected link")
        parser.add_argument(
            "--ipv4-only", action="store_true", help="Test default discovery with IPv6 mDNS unavailable on the sender"
        )
        args = parser.parse_args()
        if args.ipv4_only and (args.ipv6 or args.previous):
            parser.error("--ipv4-only tests default discovery with one binary")
        if args.ipv6 and args.previous:
            parser.error("test compatibility over IPv4")
        if not os.getuid() and os.getpid() == 1:
            exercise(
                args.binary.resolve(strict=True),
                args.previous and args.previous.resolve(strict=True),
                args.ipv6,
                args.ipv4_only,
            )
        else:
            if not os.getuid():
                raise SystemExit("Start from an unprivileged account")
            subprocess.run(
                [
                    "unshare",
                    "--user",
                    "--map-root-user",
                    "--mount",
                    "--net",
                    "--uts",
                    "--pid",
                    "--fork",
                    "--mount-proc",
                    sys.executable,
                    *sys.argv,
                ],
                check=True,
                timeout=100,
            )
