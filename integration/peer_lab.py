#!/usr/bin/env python3
"""Disposable, loopback-only fixtures for peer tests and terminal recordings.

Run with the Python dependencies in docs/demo/session-requirements.txt.
The only binaries started are the supplied GoSync build and its child hosts.
"""
import argparse
from collections import Counter, defaultdict
from contextlib import contextmanager
from hashlib import sha256
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from html import escape
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading
import time
from urllib.parse import parse_qs, urlsplit

from pty_screen import Screen

BUILTINS = ["FitGirl", "YTS", "The Pirate Bay", "BitTorrented", "EZTV", "Nyaa", "SubsPlease"]
MIB = 1 << 20


@contextmanager
def named_terminal(screen, phrase):
    """The caller includes --network - so a missing secret cannot start Open LAN."""
    with screen as ui:
        ui.wait("Shared network phrase:")
        ui.send(phrase + "\r")
        yield ui


def until(label, probe, timeout=15):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        value = probe()
        if value:
            return value
        time.sleep(.08)
    raise AssertionError(f"Timed out waiting for {label}")


class Feed:
    """The writer stops at a caller-controlled byte boundary, even on fast hosts."""
    def __init__(self, size=8*MIB, delay=0, bind="127.0.0.1"):
        self.block = bytes(range(256)) * 256
        self.size = size
        self.delay = delay
        self.limit = size
        self.closed = threading.Event()
        self.hits = Counter()
        self.offsets = defaultdict(list)
        self.catalog_hits = Counter()
        self.sections = {}
        self.section_delays = {}
        self.unknown_size = False
        self.catalog = ["Coastline", "Coastline After Dark", "Northern Lights", "Spring Tide"]
        fixture = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def do_GET(self):
                url = urlsplit(self.path)
                if url.path == "/feed":
                    query = parse_qs(url.query)
                    q = query.get("q", [""])[0].casefold()
                    section = query.get("section", [""])[0]
                    fixture.catalog_hits[section, q] += 1
                    fixture.closed.wait(fixture.section_delays.get(section, 0))
                    rows = fixture.sections.get(section, [(n, fixture.size, None) for n in fixture.catalog])
                    items = ""
                    for name, size, seeds in rows:
                        if q in name.casefold():
                            count = "" if seeds is None else f"<seeders>{seeds}</seeders>"
                            items += (f'<item><title>{escape(name)}</title>{count}<enclosure url="{escape(fixture.url(name))}" '
                                      f'length="{size}" type="application/octet-stream"/></item>')
                    data = f"<rss><channel>{items}</channel></rss>".encode()
                    self.send_response(200)
                    self.send_header("Content-Type", "application/rss+xml")
                    self.send_header("Content-Length", str(len(data)))
                    self.end_headers()
                    self.wfile.write(data)
                    return
                if not url.path.endswith(".bin"):
                    self.send_error(404)
                    return
                fixture.hits[url.path] += 1
                offset = 0
                if "Range" in self.headers:
                    offset = int(self.headers["Range"].split("=")[1].split("-")[0])
                    self.send_response(206)
                    self.send_header("Content-Range", f"bytes {offset}-{fixture.size-1}/{fixture.size}")
                else:
                    self.send_response(200)
                fixture.offsets[url.path].append(offset)
                if not fixture.unknown_size:
                    self.send_header("Content-Length", str(fixture.size-offset))
                self.send_header("ETag", '"fixture-1"')
                self.end_headers()
                try:
                    while offset < fixture.size and not fixture.closed.is_set():
                        if offset >= fixture.limit:
                            fixture.closed.wait(.02)
                            continue
                        part = fixture.block[:min(fixture.limit-offset, fixture.size-offset)]
                        self.wfile.write(part)
                        offset += len(part)
                        if fixture.delay:
                            fixture.closed.wait(fixture.delay)
                except (BrokenPipeError, ConnectionResetError):
                    pass

        self.http = ThreadingHTTPServer((bind, 0), Handler)
        self.base = f"http://{bind}:{self.http.server_port}"
        threading.Thread(target=self.http.serve_forever, args=(.05,), daemon=True).start()

    def url(self, name):
        return self.base + "/" + name.replace(" ", "-") + ".bin"

    def digest(self):
        h = sha256()
        for offset in range(0, self.size, len(self.block)):
            h.update(self.block[:self.size-offset])
        return h.hexdigest()

    def close(self):
        self.closed.set()
        self.http.shutdown()
        self.http.server_close()


class Lab:
    def __init__(self, binary, **feed_options):
        self.binary = Path(binary).resolve(strict=True)
        self.temp = tempfile.TemporaryDirectory(prefix="gs-", dir="/tmp")
        self.root = Path(self.temp.name)
        self.feed = Feed(**feed_options)
        self.ports = {}
        self.reservations = {}

    def setup(self, names=("Atlas", "Studio")):
        for name in names:
            s = socket.socket()
            s.bind(("127.0.0.1", 0))
            self.ports[name] = s.getsockname()[1]
            self.reservations[name] = s
            p = self.profile(name)
            p.mkdir(parents=True)
            (p / "sources.json").write_text(json.dumps(dict.fromkeys(BUILTINS, True)))
            (p / "indexers.json").write_text(json.dumps({"indexers": [
                {"name": "Studio Archive", "categories": ["Movies"], "url": self.feed.base + "/feed?q={query}"}
            ]}))
            if name != names[0]:
                invite = self.root / ("invite-" + name)
                self.run(names[0], "downloads", "invite", "--profile", self.profile(names[0]),
                         "--name", name, "--out", invite)
                self.run(name, "downloads", "join", "--profile", p, "--identity", invite)

    def home(self, name):
        return self.root / name

    def env(self, name):
        home = self.home(name)
        env = dict(os.environ, HOME=str(home), XDG_CONFIG_HOME=str(home / ".config"),
                   XDG_STATE_HOME=str(home / ".state"), XDG_CACHE_HOME=str(home / ".cache"))
        for key in ("GOSYNC_BITTORRENTED_COOKIE", "DBUS_SESSION_BUS_ADDRESS", "DISPLAY",
                    "XDG_RUNTIME_DIR", "WAYLAND_DISPLAY"):
            env.pop(key, None)
        return env

    def profile(self, name):
        base = "Library/Application Support" if sys.platform == "darwin" else ".config"
        return self.home(name) / base / "gosync/cascade"

    def run(self, name, *args, check=True, stdin=None, prefix=(), binary=None):
        result = subprocess.run([*prefix, binary or self.binary, *args], env=self.env(name), cwd=self.home(name),
                                capture_output=True, text=True, input=stdin, timeout=35)
        if check and result.returncode:
            raise AssertionError(f"{args[0]} failed on {name}: {result.stderr}")
        return result

    def command(self, name, *args):
        return json.loads(self.run(name, *args).stdout)

    def downloads(self, name, *args):
        return self.command(name, "downloads", *args, "--profile", self.profile(name))

    def terminal(self, name, *args, **options):
        return Screen([self.binary, *args], self.home(name), env=self.env(name), **options)

    @contextmanager
    def companion(self):
        """Use a separate host lock for a simulated computer on loopback."""
        original = self.binary
        binary = self.root / "gosync-lab"
        subprocess.run(["go", "build", "-tags=gosynclab", "-o", binary, "./cmd/server"],
                       cwd=Path(__file__).resolve().parents[1], check=True)
        self.binary = binary
        try:
            yield
        finally:
            self.binary = original

    def start(self, name, *others, mode="automatic"):
        reservation = self.reservations.pop(name, None)
        if reservation:
            reservation.close()
        return self.downloads(name, "start", "--no-mdns", "--no-dht", "--port", str(self.ports[name]),
                              "--name", name, "--receive-mode", mode,
                              "--peers", ",".join(f"127.0.0.1:{self.ports[n]}" for n in others))

    def job(self, name, job_id, state=None, minimum=0):
        data = self.downloads(name, "list")
        for job in data["jobs"]:
            if job["id"] == job_id:
                if job["state"] == "failed" and state != "failed":
                    raise AssertionError(job["error"])
                local = next(p for p in job["progress"] if p["id"] == data["device"]["id"])
                if (state is None or job["state"] == state) and local["verified_bytes"] >= minimum:
                    return job
        return None

    def verify(self, job_id, *names):
        for name in names:
            job = until(f"{name} complete", lambda name=name: self.job(name, job_id, "complete"))
            assert sha256(Path(job["path"]).read_bytes()).hexdigest() == job["sha256"] == self.feed.digest()

    def __enter__(self):
        return self

    def __exit__(self, *_):
        self.feed.close()
        for sock in self.reservations.values():
            sock.close()
        for name in self.ports:
            self.run(name, "downloads", "stop", "--profile", self.profile(name), check=False)
        self.temp.cleanup()


def baseline(binary):
    with Lab(binary) as lab:
        lab.setup()
        lab.start("Atlas")
        with lab.companion():
            lab.start("Studio", "Atlas")
        lab.feed.limit = 3*MIB
        with lab.terminal("Atlas", "downloads", "--profile", lab.profile("Atlas")) as term:
            term.wait("Search or paste")
            term.send("coast\r")
            term.wait("Coastline After Dark")
        added = lab.downloads("Atlas", "add", lab.feed.url("Coastline"))
        job_id = added["id"]
        until("Studio receives before EOF", lambda: lab.job("Studio", job_id, minimum=2*MIB))
        lab.feed.limit = lab.feed.size
        lab.verify(job_id, "Atlas", "Studio")
        assert sum(lab.feed.hits.values()) == 1
        print("PASS · local search, detached host, verified pre-EOF receipt, one GET, matching SHA-256")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary")
    baseline(parser.parse_args().binary)
