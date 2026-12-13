#!/usr/bin/env python3
"""Observe actual Plex indexing across a private torrent and isolated Docker LAN.

The unclaimed Plex container has loopback only. It shares read-only test library
binds with GoSync. No account, real media, host network or published port is used.
"""

import argparse
import ctypes
import hashlib
import json
import os
import re
import secrets
import select
import signal
import struct
import subprocess
import tempfile
import time
from contextlib import ExitStack, contextmanager
from pathlib import Path
from urllib.parse import urlencode

from peer_lab import MIB, named_terminal, until
from pty_screen import Screen

ROOT = Path(__file__).resolve().parents[1]
USER = f"{os.getuid()}:{os.getgid()}"
MOVIE = "Copper Hill (2026).mp4"
EPISODE = "Beacon - S02E03.mp4"
COLLISION = "Archive.bin"


def run(*args, check=True, **opts):
    result = subprocess.run(args, check=False, text=True, capture_output=True, timeout=90, **opts)
    if check and result.returncode:
        raise AssertionError((args[:3], result.stderr[-1000:]))
    return result.stdout.strip()


def bind(path, target, ro=False):
    return ["--mount", f"type=bind,src={path},dst={target}" + (",readonly" if ro else "")]


def upgrade_version(previous, current, network, interface):
    """An earlier receiver may predate the interface flag. Never use it on the host LAN."""
    if not previous or previous.startswith("-") or not network or interface != "eth0":
        raise ValueError("upgrades require a trusted image on the single private eth0 bridge")
    if run("docker", "network", "inspect", "-f", "{{.Internal}}", network) != "true":
        raise ValueError("refusing an upgrade on a non-internal network")
    version = run(
        "docker", "run", "--rm", "--network=none", "--pull=never", "--cap-drop=ALL",
        "--read-only", "--security-opt=no-new-privileges", previous, "--version",
    )
    release = re.compile(r"GoSync [^\n]+ \(commit ([a-f0-9]{40})\)")
    before, after = release.fullmatch(version), release.fullmatch(current)
    if not before or not after or before[1] == after[1]:
        raise ValueError("choose a previous GoSync image with a distinct, recorded revision")
    return version


@contextmanager
def final_only(folder, expected):
    """Observe the entire Linux bind, including the interval between Plex scans."""
    libc = ctypes.CDLL(None, use_errno=True)
    fd = libc.inotify_init1(os.O_CLOEXEC | os.O_NONBLOCK)
    if fd < 0:
        raise OSError(ctypes.get_errno(), "inotify_init1")
    try:
        # IN_MODIFY, MOVED_FROM, MOVED_TO, CREATE, DELETE, DELETE_SELF, MOVE_SELF.
        moved_to = 0x80
        events = 0x02 | 0x40 | moved_to | 0x100 | 0x200 | 0x400 | 0x800
        if libc.inotify_add_watch(fd, os.fsencode(folder), events) < 0:
            raise OSError(ctypes.get_errno(), "watch media directory")
        assert not any(folder.iterdir())
        yield
        visible = []
        header = struct.Struct("iIII")
        while True:
            try:
                data = os.read(fd, 65536)
            except BlockingIOError:
                break
            pos = 0
            while pos < len(data):
                watch, mask, _, length = header.unpack_from(data, pos)
                pos += header.size
                name = os.fsdecode(data[pos:pos + length].split(b"\0")[0])
                pos += length
                # Refuse queue overflow, watch removal or a directory swap.
                assert watch >= 0 and name, (watch, mask)
                if not name.startswith(".gosync-local-move-"):
                    visible.append((name, mask))
        assert visible == [(expected, moved_to)], visible
        assert list(folder.iterdir()) == [folder / expected]
    finally:
        os.close(fd)


def container(stack, network, *args):
    cid = run(
        "docker",
        "run",
        "-d",
        "--pull=never",
        "--network",
        network,
        "--user",
        USER,
        "--read-only",
        "--cap-drop=ALL",
        "--security-opt=no-new-privileges",
        "--tmpfs",
        "/tmp:rw,size=256m,mode=1777",
        *args,
    )
    stack.callback(run, "docker", "rm", "-fv", cid, check=False)
    return cid


class Scanner:
    def __init__(self, stack, root, image):
        self.cid = container(
            stack,
            "none",
            *bind(root / "plex", "/config"),
            *bind(root / "movies", "/films", True),
            *bind(root / "tv", "/series", True),
            "--tmpfs",
            "/transcode:rw,size=256m,mode=1777",
            "-e",
            "HOME=/config",
            "-e",
            "PLEX_MEDIA_SERVER_APPLICATION_SUPPORT_DIR=/config",
            "-e",
            "PLEX_MEDIA_SERVER_HOME=/usr/lib/plexmediaserver",
            "--entrypoint",
            "/usr/lib/plexmediaserver/Plex Media Server",
            image,
        )
        until("Plex startup", lambda: self.api("library/sections", pending=True), 90)
        identity = self.api("identity")
        assert not identity.get("claimed")
        print("Plex", identity["version"], "· unclaimed · loopback only")
        # Enable the Linux filesystem watcher in this disposable profile.
        # The completed item must appear without requesting a refresh.
        run(
            "docker",
            "exec",
            self.cid,
            "curl",
            "-fsS",
            "--max-time",
            "8",
            "-X",
            "PUT",
            "http://127.0.0.1:32400/:/prefs?FSEventLibraryUpdatesEnabled=1",
        )
        self.sections = {}
        for label, kind, agent, scanner, path in (
            ("Movies", "movie", "movie", "Plex Movie", "/films"),
            ("TV Shows", "show", "series", "Plex TV Series", "/series"),
        ):
            query = urlencode(
                {
                    "name": label,
                    "type": kind,
                    "agent": "tv.plex.agents." + agent,
                    "scanner": scanner,
                    "language": "en-US",
                    "location": path,
                }
            )
            result = self.api("library/sections?" + query, "POST")
            self.sections[label] = result["Directory"][0]["key"]

    def api(self, resource, method="GET", pending=False):
        data = run(
            "docker",
            "exec",
            self.cid,
            "curl",
            "-fsS",
            "--max-time",
            "8",
            "-H",
            "Accept: application/json",
            "-X",
            method,
            "http://127.0.0.1:32400/" + resource,
            check=not pending,
        )
        if pending and not data:
            return None
        return json.loads(data)["MediaContainer"] if data else {}

    def scan(self, label):
        key = self.sections[label]

        def section():
            return next(s for s in self.api("library/sections")["Directory"] if s["key"] == key)

        def idle():
            details = section()
            if not details.get("refreshing"):
                return details

        before = until("idle library", idle, 90).get("scannedAt", 0)
        # scannedAt has one-second resolution. Wait for a distinct completed
        # scan, even when the directory was empty or the scan was very fast.
        until("next Plex timestamp", lambda: int(time.time()) > before, 10)
        self.api(f"library/sections/{key}/refresh")

        def scanned():
            s = section()
            return not s.get("refreshing") and s.get("scannedAt", 0) > before

        until("completed Plex scan", scanned, 100)
        return self.files(label)

    def files(self, label):
        key = self.sections[label]
        suffix = "?type=4" if label == "TV Shows" else ""
        items = self.api(f"library/sections/{key}/all{suffix}")
        return sorted(
            part["file"]
            for title in items.get("Metadata", [])
            for media in title["Media"]
            for part in media["Part"]
        )


class Pair:
    origin_profile = "/origin/.config/gosync/cascade"
    receiver_profile = "/config/gosync/cascade"

    def __init__(self, root, stack, args):
        self.root = root
        self.name = root.name
        for d in ("plex", "origin", "movies", "tv", "profile", "inbox", "fixture"):
            (root / d).mkdir(mode=0o700)
        run("docker", "network", "create", "--internal", self.name)
        stack.callback(run, "docker", "network", "rm", self.name, check=False)
        assert run("docker", "network", "inspect", "-f", "{{.Internal}}", self.name) == "true"
        run(
            "go",
            "build",
            "-o",
            root / "seed",
            "./docs/demo/swarm.go",
            cwd=ROOT,
            env=dict(os.environ, CGO_ENABLED="0"),
        )
        # Share the same loopback-only bootstrap allowlist as swarm.sh.
        hosts = next(
            line
            for line in (ROOT / "docs/demo/swarm.sh").read_text().splitlines()
            if line.startswith("127.0.0.1 localhost Atlas ")
        ).split()[3:]
        self.origin = container(
            stack,
            self.name,
            "--hostname",
            "Laptop",
            "-e",
            "HOME=/origin",
            "-e",
            "GODEBUG=netdns=go",
            "-e",
            "GOSYNC_PRIVATE_LAN=1",
            *bind(args.binary, "/gosync", True),
            *bind(root / "seed", "/seed", True),
            *bind(root / "fixture", "/fixture", True),
            *bind(root / "origin", "/origin"),
            *["--add-host=" + h + ":127.0.0.1" for h in hosts],
            args.base,
            "sleep",
            "infinity",
        )
        self.configure_receiver(stack, args, network=self.name)

    def configure_receiver(self, stack, args, *, network):
        root = self.root
        self.origin_interface = args.origin_interface
        self.receiver_interface = args.receiver_interface
        previous = getattr(args, "upgrade_from", None)
        self.previous_version = None
        if previous is not None:
            self.previous_version = upgrade_version(previous, self.origin_version(), network, self.receiver_interface)
        self.origin_flags = ["--lan-interface=" + self.origin_interface] if self.origin_interface else []
        # Initialize the disposable bind on loopback before the service has
        # any LAN access. Keep the random phrase off argv and out of Compose.
        self.phrase = secrets.token_hex(32)
        self.lan = root / "profile/gosync/cascade/group/lan.json"
        if any((root / "profile").iterdir()):
            raise RuntimeError("expected an empty receiver profile")
        prepared = run(
            "docker", "run", "--rm", "-i", "--pull=never", "--network=none",
            "--user", USER, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
            "--tmpfs", "/tmp:rw,size=32m,mode=1777", "-e", "HOME=/config", "-e", "XDG_CONFIG_HOME=/config",
            *bind(root / "profile", "/config"), previous or args.image,
            "--service", "--profile", self.receiver_profile, "--network", "-", "--json",
            input=self.phrase + "\n",
        )
        if json.loads(prepared).get("lan") != "named" or json.loads(self.lan.read_text()).get("mode") != "named":
            raise RuntimeError("could not prepare a private receiver")
        self.lan_digest = hashlib.sha256(self.lan.read_bytes()).digest()
        self.plex = Scanner(stack, root, args.plex_image)
        env = dict(
            os.environ,
            GOSYNC_IMAGE=args.image,
            GOSYNC_NAME="Vault",
            GOSYNC_PORT="50052",
            GOSYNC_UID=str(os.getuid()),
            GOSYNC_GID=str(os.getgid()),
            GOSYNC_FANOUT="2",
            GOSYNC_PROFILE=str(root / "profile"),
            GOSYNC_DOWNLOADS=str(root / "inbox"),
            GOSYNC_TV=str(root / "tv"),
            GOSYNC_MOVIES=str(root / "movies"),
            GOSYNC_ORIGINS="*",
        )
        config = json.loads(
            run(
                "docker",
                "compose",
                "--env-file",
                "/dev/null",
                "-p",
                self.name,
                "-f",
                ROOT / "deploy/compose.plex.yaml",
                "config",
                "--format",
                "json",
                env=env,
            )
        )
        service = config["services"]["downloads"]
        # The one-machine trial needs a private bridge. On an isolated
        # two-machine LAN keep the shipped network and restart policy.
        if network is not None:
            service.update(network_mode=network, restart="no")
        else:
            assert service["network_mode"] == "host" and service["restart"] == "unless-stopped"
        service.pop("build")
        self.file = root / "lab.json"
        if previous:
            # Only the migration fixture can use an older, single-link receiver.
            service["image"] = previous
            self.file.write_text(json.dumps(config))
            service["image"] = args.image
        if self.receiver_interface:
            service["command"].append("--lan-interface=" + self.receiver_interface)
        self.candidate = json.dumps(config)
        if not previous:
            self.file.write_text(self.candidate)
        self.compose = ["docker", "compose", "--env-file", "/dev/null", "-p", self.name, "-f", self.file]
        stack.callback(run, *self.compose, "down", "-t", "3", check=False)

    def start(self):
        if self.lan.resolve(strict=True) != self.lan or hashlib.sha256(self.lan.read_bytes()).digest() != self.lan_digest:
            raise RuntimeError("refusing to start with a changed receiver network")
        run(*self.compose, "up", "-d", "--no-build", "--pull", "never", "downloads")
        self.receiver = run(*self.compose, "ps", "-q", "downloads")
        assert self.receiver
        state = until("service start", lambda: self.status(self.receiver).get("downloads"))
        check = self.status(self.receiver)
        assert check["lan"] == "named" and check["role"] == "service"
        if self.previous_version:
            links = run("docker", "inspect", "-f", "{{json .NetworkSettings.Networks}}", self.receiver)
            assert set(json.loads(links)) == {self.name}
        else:
            assert check.get("lan_interface") == self.receiver_interface
        if self.receiver_interface and not self.previous_version:
            assert check["lan_address"]
        assert state["folder"] == "/downloads"
        self.rid = state["device"]["id"]
        receiver = run("docker", "exec", self.receiver, "/gosync", "--version")
        assert receiver == (self.previous_version or self.origin_version())
        print("Receiver started", receiver)

    def origin_version(self):
        return run("docker", "exec", self.origin, "/gosync", "--version")

    def terminal(self):
        # Docker's default detach prefix buffers Ctrl+P instead of passing it to Peers.
        screen = Screen(
            [
                "docker",
                "exec",
                "-it",
                "--detach-keys=ctrl-z",
                "-e",
                "TERM=xterm-256color",
                self.origin,
                "/gosync",
                "--mode=terminal", "--profile", self.origin_profile, "--network", "-",
                *self.origin_flags,
            ],
            self.root,
        )
        return named_terminal(screen, self.phrase)

    def cli(self, cid, *args):
        profile = self.origin_profile if cid == self.origin else self.receiver_profile
        return json.loads(run("docker", "exec", cid, "/gosync", *args, "--profile", profile))

    def status(self, cid):
        return self.cli(cid, "--status", "--json")

    def progress(self, cid, jid, minimum=0, state=None):
        status = self.cli(cid, "downloads", "list")
        for job in status["jobs"] or []:
            if job["id"] != jid:
                continue
            if job["state"] == "failed":
                raise AssertionError(job.get("error"))
            row = next(p for p in job["progress"] if p["id"] == status["device"]["id"])
            if row["verified_bytes"] >= minimum and (state is None or state == job["state"]):
                return job, row["verified_bytes"]
        return None

    def discover(self, ui):
        def peers():
            state = self.status(self.origin)
            assert state["role"] == "interactive" and state["discovery"] and state["lan"] == "named"
            assert state.get("lan_interface") == self.origin_interface
            if self.origin_interface:
                assert state["lan_address"]
            return next(
                (
                    p
                    for p in state["downloads"].get("peers", []) or []
                    if p["id"] == self.rid and p["online"]
                ),
                None,
            )

        before = time.monotonic()
        until("automatic multicast discovery of receiver", peers, 45)
        print(f"PASS · receiver visible by mDNS within {time.monotonic() - before:.3f} s of status polling")
        previous = getattr(self, "oid", None)
        self.oid = self.status(self.origin)["downloads"]["device"]["id"]
        assert previous is None or self.oid == previous
        assert {p["id"] for p in self.status(self.origin)["downloads"]["peers"] if p["online"]} == {self.rid}
        ui.send("\x10")
        ui.wait("Future downloads")
        ui.wait("Vault")
        ui.send("\x1b[C")
        ui.wait("TV Shows")

    def seed_command(self, name):
        return ["docker", "exec", "-i", "-e", "GOSYNC_TEST_NAME=" + name, self.origin, "/seed", "--test-video"]

    @contextmanager
    def seed(self, name):
        proc = subprocess.Popen(
            self.seed_command(name),
            text=True,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
        )

        def read():
            if not select.select([proc.stdout], [], [], 15)[0]:
                raise AssertionError("fixture timeout")
            return json.loads(proc.stdout.readline())

        def command(action):
            proc.stdin.write(action + "\n")
            proc.stdin.flush()
            return read()

        try:
            yield read(), command
        finally:
            proc.stdin.close()
            assert proc.wait(timeout=15) == 0

    def deliver(self, ui, label, name, interrupt=False):
        movies = label == "Movies"
        repo = self.root / ("movies" if movies else "tv")
        source = self.root / "fixture" / name
        run(
            "ffmpeg",
            "-nostdin",
            "-loglevel",
            "error",
            "-f",
            "lavfi",
            "-i",
            "testsrc2=size=480x270:rate=24",
            "-f",
            "lavfi",
            "-i",
            "anullsrc",
            "-t",
            "96" if movies else "100",
            "-vcodec",
            "mpeg4",
            "-q:v",
            "7",
            "-acodec",
            "aac",
            "-pix_fmt",
            "yuv420p",
            "-movflags",
            "+faststart",
            "-threads",
            "2",
            source,
        )
        expected = hashlib.sha256(source.read_bytes()).digest()
        assert source.stat().st_size > 6 * MIB
        # The TV trial changes the remembered movie preference from the first run.
        ui.send("\x1b[B")
        ui.send("\r")
        ui.wait(lambda s: "Saved" in s and label in s)
        pref = self.cli(self.origin, "destinations", "list")["preferences"]
        assert pref[self.rid]["label"] == label
        ui.send("\x1b")
        ui.wait("Search or paste")
        with final_only(repo, name), self.seed(name) as (data, command):
            # The single loopback bootstrap can finish its first query
            # before a slow SSH status round trip. Make the seed available
            # up front and wait for the durable result of metadata lookup.
            command("serve")
            ui.send("magnet:?xt=urn:btih:" + data["hash"] + "\r")
            jid = until(
                "local job",
                lambda: next(
                    (
                        j["id"]
                        for j in self.cli(self.origin, "downloads", "list")["jobs"]
                        if j.get("info_hash") == data["hash"]
                    ),
                    None,
                ),
            )
            ui.wait(name, 70)
            assert command("queries") > 0
            ui.send("3")
            remote, rbytes = until(
                "early verified chunks at receiver", lambda: self.progress(self.receiver, jid, MIB), 55
            )
            origin, obytes = self.progress(self.origin, jid)
            assert remote["origin"] == self.oid and not remote.get("info_hash")
            assert rbytes < data["bytes"] and 0 < obytes < data["bytes"]
            assert origin["state"] != "complete"
            # Hold this real download at its checkpoint for a full, explicit
            # Plex scan. No content under an unfinished name should be visible.
            self.cli(self.origin, "downloads", "pause", jid)
            until("paused on laptop", lambda: self.progress(self.origin, jid, state="paused"))
            assert any((self.root / "inbox").iterdir()) and not list(repo.iterdir())
            assert self.plex.scan(label) == []
            print(
                f"PASS · {label} · verified bytes {obytes} on origin, {rbytes} on receiver, "
                f"{data['bytes']} total · Plex found zero partial items"
            )
            if interrupt:
                previous = self.rid
                container_id = self.receiver
                upgrading = self.previous_version is not None
                run("docker", "kill", self.receiver)
                if upgrading:
                    self.file.write_text(self.candidate)
                    self.previous_version = None
                self.start()
                assert self.rid == previous
                if upgrading:
                    assert self.receiver != container_id
                    print("PASS · new receiver image and container, existing private profile and identity")
                job, checkpoint = until("receiver checkpoint", lambda: self.progress(self.receiver, jid, rbytes), 30)
                assert checkpoint < data["bytes"] and job["state"] != "complete" and not any(repo.iterdir())
                print(f"PASS · receiver retained identity and at least {rbytes} bytes after interruption")
            command("finish")
            self.cli(self.origin, "downloads", "resume", jid)
            local, _ = until(
                "local completion", lambda: self.progress(self.origin, jid, state="complete"), 90
            )
            finished, _ = until(
                "receiver completion", lambda: self.progress(self.receiver, jid, state="complete"), 90
            )
            self.receipt(jid)
            ui.wait("Safe to disconnect", 30)
        received = repo / name
        assert finished["path"] == ("/movies/" if movies else "/tv/") + name
        assert not list((self.root / "inbox").iterdir())
        assert received.is_file() and not received.is_symlink()
        assert hashlib.sha256(received.read_bytes()).digest() == expected
        path = ("/films/" if movies else "/series/") + name
        until("Plex automatically indexed the completed file", lambda: self.plex.files(label) == [path], 90)
        assert self.plex.scan(label) == [path]
        print(f"PASS · {label} · one atomic publication, signed receipt, Plex indexed final file · SHA-256 {expected.hex()}")
        ui.send("\x03")
        assert ui.process.wait(timeout=9) == 0
        until("temporary process stopped", lambda: not self.status(self.origin)["running"])
        laptop = self.verify_and_remove(name, local["path"], expected)
        assert hashlib.sha256(received.read_bytes()).digest() == expected
        return laptop, received, expected

    def verify_and_remove(self, name, reported, expected):
        laptop = self.root / "origin/Downloads/GoSync" / name
        assert name in (MOVIE, EPISODE) and laptop.resolve(strict=True) == laptop
        assert reported == "/origin/Downloads/GoSync/" + name
        assert laptop.is_file() and not laptop.is_symlink() and laptop.stat().st_nlink == 1
        assert hashlib.sha256(laptop.read_bytes()).digest() == expected
        laptop.unlink()
        return laptop

    def absent(self, laptop):
        return not os.path.lexists(laptop)

    def receipt(self, jid):
        until(
            "verified receiver receipt at origin",
            lambda: self.rid in self.progress(self.origin, jid)[0].get("delivery", {}).get("holders", []),
            45,
        )

    def collision_path(self, source):
        return "/fixture/" + source.name

    def collision(self):
        # Use the saved TV destination after a reconnect. No additional
        # video should enter Plex and no existing file may change.
        repo = self.root / "tv"
        old, new = repo / COLLISION, repo / "Archive (1).bin"
        with old.open("xb") as f:
            f.write(b"pre-existing library file")
        inode = old.stat().st_ino
        source = self.root / "fixture" / COLLISION
        with source.open("xb") as f:
            f.write(bytes(range(256)) * 8193)
        expected = hashlib.sha256(source.read_bytes()).digest()
        job = self.cli(self.origin, "downloads", "add", self.collision_path(source))
        self.receipt(job["id"])
        final, _ = self.progress(self.receiver, job["id"], state="complete")
        assert final["path"] == "/tv/" + new.name
        assert old.stat().st_ino == inode and old.read_bytes() == b"pre-existing library file"
        assert new.is_file() and not new.is_symlink() and hashlib.sha256(new.read_bytes()).digest() == expected
        assert not any((self.root / "inbox").iterdir())
        assert self.plex.scan("TV Shows") == ["/series/" + EPISODE]
        print("PASS · saved library choice, original inode and bytes preserved, signed and verified numbered copy")

    def exercise(self, downtime):
        with self.terminal() as ui:
            ui.wait("No receivers yet")
            self.start()
            self.discover(ui)
            print("PASS · origin first · independent profiles, discovered by mDNS")
            first, remote, digest = self.deliver(ui, "Movies", MOVIE, True)
        if downtime:
            # Only the receiver and its media reader should still be live.
            print(time.strftime("%Y-%m-%d %H:%M:%S %Z"), "· origin closed, receiver stays up", flush=True)
            started = time.monotonic()
            time.sleep(downtime)
            assert not self.status(self.origin)["running"] and self.absent(first)
            assert self.status(self.receiver)["downloads"]["device"]["id"] == self.rid
            assert hashlib.sha256(remote.read_bytes()).digest() == digest
            assert self.plex.scan("Movies") == ["/films/" + MOVIE]
            print(
                time.strftime("%Y-%m-%d %H:%M:%S %Z"),
                "· reopening after",
                round(time.monotonic() - started),
                "seconds",
                flush=True,
            )
        self.returning(first, remote, digest)

    def returning(self, first, remote, digest):
        with self.terminal() as ui:
            ui.wait("Send only")
            self.discover(ui)
            assert self.absent(first)
            print("PASS · receiver first · returning laptop discovered the same receiver")
            second, episode, episode_digest = self.deliver(ui, "TV Shows", EPISODE)
            assert self.absent(first) and hashlib.sha256(remote.read_bytes()).digest() == digest
            print("PASS · removed laptop file stayed absent and server copy remained intact")
        with self.terminal() as ui:
            ui.wait("Send only")
            self.discover(ui)
            assert self.absent(first) and self.absent(second)
            assert hashlib.sha256(remote.read_bytes()).digest() == digest
            assert hashlib.sha256(episode.read_bytes()).digest() == episode_digest
            self.collision()
            assert self.absent(first) and self.absent(second)
            assert hashlib.sha256(remote.read_bytes()).digest() == digest
            assert hashlib.sha256(episode.read_bytes()).digest() == episode_digest
        until("temporary origin shutdown", lambda: not self.status(self.origin)["running"], 24)
        assert self.absent(first) and self.absent(second)
        print("PASS · two retained hashes and no restored local files after another private reconnect")


def trial_args(parser, pair, argv=None):
    parser.add_argument("image", help="Matching local GoSync service image")
    parser.add_argument("plex_image", help="Local official Plex image. Prefer a pinned image digest")
    # Only the containers on the throwaway bridge have a known default.
    # Missing native selectors would allow discovery on unrelated links.
    default = "eth0" if pair is Pair else None
    if pair is Pair:
        parser.add_argument("--upgrade-from", help="Trusted previous local receiver image for the first checkpoint")
    parser.add_argument("--receiver-interface", default=default, required=default is None,
                        help="Receiver's exact Named LAN interface")
    parser.add_argument("--origin-interface", default=default, required=default is None,
                        help="Origin's exact Named LAN interface")
    parser.add_argument(
        "--off-seconds",
        type=int,
        default=0,
        help="leave the origin closed for this long before the return test (up to 48 hours)",
    )
    args = parser.parse_args(argv)
    for name in (args.origin_interface, args.receiver_interface):
        if not name or name != name.strip():
            parser.error("choose an exact interface name")
    return args


def trial(parser, pair):
    args = trial_args(parser, pair)
    if not os.getuid() or not __debug__:
        raise SystemExit("Run unprivileged with assertions enabled")
    if os.uname().sysname != "Linux":
        parser.error("run on the disposable Linux receiver")
    endpoint = os.environ.get("DOCKER_HOST") or run(
        "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}"
    )
    if not endpoint.startswith("unix://"):
        parser.error("use a local Docker engine on the test receiver")
    if not 0 <= args.off_seconds <= 172800:
        parser.error("expected 0 to 172800 seconds")
    # Ensure a terminal disconnect during a long trial runs ExitStack
    # cleanup rather than leaving disposable containers running.
    def interrupted(signum, _frame):
        raise SystemExit(128 + signum)

    for sig in (signal.SIGHUP, signal.SIGTERM):
        signal.signal(sig, interrupted)
    with tempfile.TemporaryDirectory(prefix="gs-media-", dir="/tmp") as tmp, ExitStack() as stack:
        pair(Path(tmp), stack, args).exercise(args.off_seconds)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=lambda p: Path(p).resolve(strict=True))
    parser.add_argument("--base", default="ubuntu:24.04")
    trial(parser, Pair)
