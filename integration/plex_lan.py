#!/usr/bin/env python3
"""Run from a disposable Linux receiver against a native Mac or Linux origin.

Both computers must be alone on an isolated test LAN. The receiver uses
host networking and a fresh Named LAN. No production library or existing profile.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shlex
import subprocess

from peer_lab import named_terminal
from plex_delivery import EPISODE, MOVIE, Pair, ROOT, Screen, run, trial
from project_lan import executable


HELPER = (ROOT / "integration/plex_origin.py").read_text()


class NativePair(Pair):
    origin = "native"

    def __init__(self, root, stack, args):
        if platform.system() != "Linux" or not args.isolated_lan:
            raise SystemExit("Run on a disposable Linux receiver with --isolated-lan")
        endpoint = os.environ.get("DOCKER_HOST") or run(
            "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}"
        )
        if not endpoint.startswith("unix://"):
            raise SystemExit("Use a local Docker engine on the test receiver")
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._@-]*", args.origin):
            raise SystemExit("Supply a preconfigured SSH alias for the test origin")
        self.root, self.name = root, root.name
        for d in ("plex", "movies", "tv", "profile", "inbox", "fixture"):
            (root / d).mkdir(mode=0o700)
        self.ssh = [
            "ssh",
            "-o",
            "BatchMode=yes",
            "-o",
            "StrictHostKeyChecking=yes",
            "-o",
            "ClearAllForwardings=yes",
            "-o",
            "ForwardAgent=no",
            "-o",
            "ConnectTimeout=8",
            args.origin,
        ]
        system, machine = self.remote("uname", "-sm").split()
        if self.remote("id", "-u") == "0":
            raise SystemExit("Use a disposable, unprivileged origin account")
        print("Origin", self.remote("uname", "-srm"), "· receiver", platform.system(), platform.release())
        if system == "Darwin":
            print("macOS", self.remote("sw_vers", "-productVersion"))
        binary = executable(root, args.packages, system, machine)
        seed = args.seed or root / "seed"
        if not args.seed:
            arch = {"aarch64": "arm64", "arm64": "arm64", "x86_64": "amd64"}[machine]
            run(
                "go",
                "build",
                "-o",
                seed,
                "./docs/demo/swarm.go",
                cwd=ROOT,
                env=dict(os.environ, GOOS=system.lower(), GOARCH=arch, CGO_ENABLED="0"),
            )
        directory, self.token = json.loads(self.remote("python3", "-c", HELPER, "prepare"))
        self.home = Path(directory)
        config = "Library/Application Support" if system == "Darwin" else ".config"
        self.origin_profile = self.home / config / "gosync/cascade"
        stack.callback(self.control, "cleanup")
        self.env = [
            "env",
            "-i",
            "HOME=" + str(self.home),
            "TERM=xterm-256color",
            "PATH=/usr/bin:/bin:/usr/sbin:/sbin:/usr/local/bin:/opt/homebrew/bin",
            "GODEBUG=netdns=go",
            "GOSYNC_PRIVATE_LAN=1",
        ]
        self.binary = self.home / "gosync"
        self.send(binary, "gosync")
        self.send(seed, "seed")
        # The test seeder refuses any non-loopback bootstrap address. Do this
        # before starting discovery or accepting any download on either host.
        self.remote(*self.env, self.home / "seed", input="")
        state = self.status(self.origin)
        assert not state["running"]
        self.control("profile", state["profile"])
        self.configure_receiver(stack, args, network=None)

    def control(self, action, *args, data=b""):
        cmd = self.ssh_command("python3", "-c", HELPER, action, self.home, self.token, *args)
        proc = subprocess.run(cmd, input=data, stdout=subprocess.PIPE, timeout=120)
        if proc.returncode:
            raise RuntimeError(f"origin {action} failed")
        return json.loads(proc.stdout)

    def ssh_command(self, *args, terminal=False):
        return [*self.ssh[:-1], "-tt" if terminal else "-T", self.ssh[-1], shlex.join(map(str, args))]

    def remote(self, *args, **kwargs):
        return run(*self.ssh_command(*args), **kwargs)

    def send(self, path, name):
        assert name in ("gosync", "seed", MOVIE, EPISODE)
        data = path.read_bytes()
        assert self.control("put", name, data=data) == hashlib.sha256(data).hexdigest()

    def origin_version(self):
        return self.remote(*self.env, self.binary, "--version")

    def terminal(self):
        cmd = self.ssh_command(*self.env, self.binary, "--mode=terminal", "--profile",
                               self.origin_profile, "--network", "-", terminal=True)
        return named_terminal(Screen(cmd, self.root), self.phrase)

    def cli(self, cid, *args):
        if cid == self.origin:
            return json.loads(self.remote(*self.env, self.binary, *args, "--profile", self.origin_profile))
        return super().cli(cid, *args)

    def discover(self, ui):
        old = getattr(self, "oid", None)
        super().discover(ui)
        assert old is None or self.oid == old
        assert self.status(self.receiver)["role"] == "service"
        assert {p["id"] for p in self.status(self.origin)["downloads"]["peers"] if p["online"]} == {self.rid}

    def seed_command(self, name):
        self.send(self.root / "fixture" / name, name)
        return self.ssh_command(
            *self.env, "GOSYNC_TEST_NAME=" + name, self.home / "seed", "--test-video", self.home
        )

    def verify_and_remove(self, name, reported, expected):
        assert name in (MOVIE, EPISODE)
        self.control("remove", name, reported, expected.hex())
        return name

    def absent(self, name):
        return self.control("absent", name)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("origin", help="known SSH alias for the disposable native test origin")
    parser.add_argument("--packages", type=Path, help="GoSync ZIP packages with their .sha256 files")
    parser.add_argument("--seed", type=Path, help="prebuilt private fixture for the origin OS and CPU")
    parser.add_argument(
        "--isolated-lan",
        action="store_true",
        help="both hosts are isolated from real peers and public networks",
    )
    trial(parser, NativePair)
