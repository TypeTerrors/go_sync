#!/usr/bin/env python3
"""Exercise both production Compose deployments in an isolated Linux guest.

Run only on a disposable guest with no connection to a real multicast LAN.
Set GOSYNC_DISPOSABLE_GUEST=1 and GOSYNC_IMAGE to a local Dockerfile build.
No external HTTP sources, user profiles, privileged containers or ports published.
"""
from contextlib import ExitStack
from hashlib import sha256
import json
import os
import secrets
from pathlib import Path
import subprocess
import tempfile

from peer_lab import Feed, MIB, until

ROOT = Path(__file__).resolve().parents[1]
UID = f"{os.getuid()}:{os.getgid()}"


def run(*args, env=None, check=True, data=None):
    p = subprocess.run(args, text=True, capture_output=True, env=env, input=data, timeout=75)
    if check and p.returncode:
        raise AssertionError(f"{args[:3]} failed: {p.stderr[-1400:]}")
    return p


class Peer:
    def __init__(self, root, name, port, image, stack, permanent=False):
        self.directory = root / name
        self.directory.mkdir()
        self.media = self.directory / "downloads"
        self.profile = self.directory / "profile"
        for d in (self.media, self.profile):
            d.mkdir(mode=0o700)
        self.name = "gosync" if permanent else "downloads"
        filename = "compose.yaml" if permanent else "compose.downloads.yaml"
        self.env = dict(os.environ, GOSYNC_UID=str(os.getuid()), GOSYNC_GID=str(os.getgid()),
                        GOSYNC_IMAGE=image, GOSYNC_PORT=str(port), GOSYNC_NAME=name,
                        GOSYNC_PROFILE=str(self.profile), GOSYNC_DOWNLOADS=str(self.media),
                        GOSYNC_IDENTITY=str(self.directory / "identity"), GOSYNC_FILES=str(self.media),
                        GOSYNC_STATE=str(self.profile), GOSYNC_CONFIG=str(self.directory / "peer.json"))
        self.env.pop("GOSYNC_FANOUT", None)
        project = root.name.replace("_", "0") + "-" + name.lower()
        self.args = ["docker", "compose", "-p", project, "-f", str(ROOT / "deploy" / filename)]
        if permanent:
            override = self.directory / "image.json"
            override.write_text(json.dumps({"services": {"gosync": {"image": image}}}))
            self.args.extend(["-f", str(override)])
        stack.callback(self.call, "down", "--remove-orphans")
        config = json.loads(self.call("config", "--format", "json"))["services"][self.name]
        assert config["network_mode"] == "host" and config["user"] == UID
        if not permanent:
            assert config["read_only"] and config["command"][:2] == ["--service", "--foreground"]
            assert "--fanout=2" in config["command"]
            assert all(not v["bind"].get("create_host_path") for v in config["volumes"])

    def call(self, *args):
        return run(*self.args, *args, env=self.env).stdout

    def cli(self, *args):
        return json.loads(self.call("exec", "-T", self.name, "/gosync", *args))

    def start(self, *, lan="open"):
        self.call("up", "--no-build", "-d")
        if self.name == "gosync":
            return
        def ready():
            s = self.cli("--status", "--json")
            return s if s.get("running") else None

        s = until("service", ready)
        assert s["running"] and s["pid"] == 1 and s["owner"] == "foreground"
        assert s["role"] == "service" and s["discovery"] == bool(lan)
        assert s.get("lan", "") == lan
        assert s["downloads"]["folder"] == "/downloads"
        assert s["fanout"] == int(self.env.get("GOSYNC_FANOUT", "2"))
        return s["downloads"]["device"]["id"]

    def stop(self, kill=False):
        cid = self.call("ps", "-q", self.name).strip()
        assert cid
        self.call("kill" if kill else "stop", self.name)
        state = json.loads(run("docker", "inspect", "-f", "{{json .State}}", cid).stdout)
        assert not state["Running"] and state["ExitCode"] == (137 if kill else 0), state

    def listing(self):
        return self.cli("downloads", "list", "--json")

    def job(self, jid, state=None, minimum=0):
        data = self.listing()
        for j in data["jobs"]:
            if j["id"] != jid:
                continue
            here = next(p for p in j["progress"] if p["id"] == data["device"]["id"])
            if state is not None and j["state"] != state or here["verified_bytes"] < minimum:
                return None
            return j

    def verify(self, jid, feed):
        j = until("complete", lambda: self.job(jid, "complete"), 35)
        path = self.media / Path(j["path"]).name
        assert path.is_file() and sha256(path.read_bytes()).hexdigest() == feed.digest()
        return path


def downloads(root, image, stack):
    a = Peer(root, "Plex", 50052, image, stack)
    b = Peer(root, "NAS", 50053, image, stack)
    invalid = run(*a.args, "run", "--rm", "-T", a.name,
                  env=dict(a.env, GOSYNC_FANOUT="33"), check=False)
    assert invalid.returncode and "fanout must be" in invalid.stderr
    assert not list(a.profile.iterdir()), "invalid settings initialized a device"
    b.env["GOSYNC_FANOUT"] = "1"
    a.media.rmdir()
    missing = run(*a.args, "run", "--rm", "-T", a.name, "--version", env=a.env, check=False)
    assert missing.returncode and not a.media.exists(), missing.stderr
    a.media.mkdir(mode=0o700)
    a.profile.chmod(0o500)
    try:
        failed = run(*a.args, "run", "--rm", "-T", a.name, env=a.env, check=False)
        assert failed.returncode and "permission denied" in failed.stderr.lower(), failed.stderr
    finally:
        a.profile.chmod(0o700)
    print("PASS · private state permission error, no silent fallback")

    offline = run("docker", "run", "-d", "--network", "none", "--read-only", "--user", UID,
                  "--tmpfs", "/tmp:mode=1777", "-e", "HOME=/config", "-e", "XDG_CONFIG_HOME=/config",
                  "-v", f"{a.profile}:/config", "-v", f"{a.media}:/downloads", image,
                  "--service", "--foreground", "--folder=/downloads").stdout.strip()
    try:
        s = json.loads(run("docker", "exec", offline, "/gosync", "--status", "--json").stdout)
        assert s["role"] == "service" and s["owner"] == "foreground"
        aid = s["downloads"]["device"]["id"]
        run("docker", "cp", offline + ":/etc/ssl/certs/ca-certificates.crt", root / "roots")
        assert "BEGIN CERTIFICATE" in (root / "roots").read_text()
        run("docker", "stop", offline)
    finally:
        run("docker", "rm", "-f", offline)
    assert a.start() == aid
    bid = b.start()
    assert aid != bid
    until("mDNS", lambda: any(x["id"] == bid and x["online"] for x in a.listing().get("peers") or []), 30)
    print("PASS · default fanout, single-child preference and invalid fanout rejection")
    print("PASS · offline start, TLS roots, PID 1, non-root host networking, restart and private multicast")

    feed = Feed(size=12*MIB, delay=.002)
    stack.callback(feed.close)
    feed.limit = 4*MIB
    jid = a.cli("downloads", "add", feed.url("Interrupted"))["id"]
    until("early chunk", lambda: b.job(jid, minimum=2*MIB))
    b.stop(kill=True)
    a.stop()
    assert b.start() == bid and a.start() == aid
    until("HTTP resume", lambda: len(feed.offsets["/Interrupted.bin"]) >= 2)
    assert feed.offsets["/Interrupted.bin"][-1] >= 2*MIB, feed.offsets
    feed.limit = feed.size
    first = a.verify(jid, feed)
    other = b.verify(jid, feed)
    until("delivery", lambda: bid in a.job(jid).get("delivery", {}).get("holders", []), 35)
    a.stop(kill=True)
    b.stop()
    assert a.start() == aid and b.start() == bid
    assert a.verify(jid, feed) == first and b.verify(jid, feed) == other
    print("PASS · SIGTERM, SIGKILL, partial range resume, stable device keys, relay and retained hashes")

    b.media.chmod(0o500)
    try:
        new = a.cli("downloads", "add", feed.url("Permissions"), "--peer", bid)["id"]
        a.verify(new, feed)
        until("blocked media", lambda: b.job(new, "needs folder"), 30)
        assert not (b.media / "Permissions.bin").exists()
        assert not a.job(new).get("delivery", {}).get("holders")
    finally:
        b.media.chmod(0o700)
    b.cli("downloads", "resume", new)
    b.verify(new, feed)
    until("restored delivery", lambda: bid in a.job(new).get("delivery", {}).get("holders", []), 30)
    print("PASS · unwritable media blocked delivery, permission repair and explicit retry")
    a.stop()
    b.stop()


def phrase(root, image, stack):
    a = Peer(root, "Named", 50058, image, stack)
    secret = secrets.token_hex(24)
    cid = root.name.replace("_", "0") + "-setup"
    cmd = [*a.args, "run", "--rm", "--name", cid, "-T", a.name, "--service", "--foreground",
           "--network", "-", "--name=Named", "--port=50058", "--folder=/downloads"]
    with subprocess.Popen(cmd, env=a.env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.STDOUT, text=True) as child:
        try:
            child.stdin.write(secret + "\n")
            child.stdin.flush()
            until("network selection", lambda: (a.profile / "gosync/cascade/host-options.json").exists())
            before = json.loads(run("docker", "exec", cid, "/gosync", "--status", "--json").stdout)
            assert before["lan"] == "named"
        finally:
            run("docker", "stop", cid, check=False)
            out, _ = child.communicate(timeout=10)
            assert child.returncode == 0 and secret not in out
    assert a.start(lan="named") == before["downloads"]["device"]["id"]
    a.stop()
    print("PASS · one-off phrase from stdin, same named network and identity after supervised startup")


def addresses(root, image, stack):
    a = Peer(root, "Private", 50056, image, stack)
    b = Peer(root, "Backup", 50057, image, stack)
    bundle = root / "enrollment"
    bundle.mkdir(mode=0o700)
    for p, remote in ((a, 50057), (b, 50056)):
        p.env["GOSYNC_PEERS"] = f"127.0.0.1:{remote}"
        p.env["GOSYNC_FANOUT"] = "0"
        p.args.extend(["-f", str(ROOT / "deploy/compose.addresses.yaml")])
    mount = str(bundle) + ":/enroll"
    a.call("run", "--rm", "-T", "-v", mount, a.name, "downloads", "invite",
           "--name", "Backup", "--out", "/enroll/new")
    b.call("run", "--rm", "-T", "-v", mount + ":ro", b.name, "downloads", "join",
           "--identity", "/enroll/new")
    aid, bid = a.start(lan=""), b.start(lan="")
    assert aid != bid
    until("direct addresses", lambda: any(x["id"] == bid and x["online"] for x in a.listing().get("peers") or []))
    feed = Feed(size=2*MIB)
    stack.callback(feed.close)
    jid = a.cli("downloads", "add", feed.url("Direct"))["id"]
    b.verify(jid, feed)
    a.stop()
    b.stop()
    print("PASS · invitation on fresh profiles, no multicast, explicit peer addresses and matching hash")


def permanent(root, image, stack):
    def setup(*args):
        run("docker", "run", "--rm", "--network", "none", "--user", UID, "-e", "HOME=/lab",
            "-v", f"{root}:/lab", image, *args)

    setup("trust", "init", "--out", "/lab/issuer")
    peers = []
    for name, port, remote in (("Alpha", 50054, 50055), ("Beta", 50055, 50054)):
        peer = Peer(root, name, port, image, stack, permanent=True)
        peers.append(peer)
        setup("trust", "issue", "--authority", "/lab/issuer", "--name", name,
              "--out", f"/lab/{name}/identity")
        cfg = {"folder-id": "Private", "no-mdns": True, "no-dht": True,
               "device-name": name, "port": str(port), "peers": f"127.0.0.1:{remote}", "sync-interval": "1s"}
        (peer.directory / "peer.json").write_text(json.dumps(cfg))
        peer.start()
    a, b = peers
    first, second = a.media / "Shared.txt", b.media / "Shared.txt"
    first.write_text("first")
    until("TLS sync", lambda: second.exists() and second.read_text() == "first", 30)
    b.stop()
    b.start()
    second.write_text("return")
    until("reverse sync", lambda: first.read_text() == "return", 30)
    for p in peers:
        p.stop()
    print("PASS · existing permanent Compose example, mutual TLS and reverse edit after restart")


if __name__ == "__main__":
    if not __debug__ or not os.getuid() or os.environ.get("GOSYNC_DISPOSABLE_GUEST") != "1":
        raise SystemExit("Use an isolated Linux VM as an unprivileged Docker user with GOSYNC_DISPOSABLE_GUEST=1.")
    with tempfile.TemporaryDirectory(prefix="gs-compose-") as tmp, ExitStack() as owned:
        for scenario in (downloads, phrase, addresses, permanent):
            scenario(Path(tmp), os.environ["GOSYNC_IMAGE"], owned)
