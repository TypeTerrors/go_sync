#!/usr/bin/env python3
"""Exercise a private Plex deployment with two GoSync processes and no network interface beyond loopback."""

import argparse
import hashlib
import json
import os
import subprocess
import tempfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def wait(check):
    until = time.monotonic() + 35
    while time.monotonic() < until:
        if result := check():
            return result
        time.sleep(0.2)
    raise AssertionError("timed out waiting for the receiver")


def exercise(root, image, reader):
    for d in ["inbox", "tv", "movies", "profile", "origin"]:
        (root / d).mkdir(mode=0o700)
    env = dict(
        os.environ,
        GOSYNC_IMAGE=image,
        GOSYNC_UID=str(os.getuid()),
        GOSYNC_GID=str(os.getgid()),
        GOSYNC_PROFILE=str(root / "profile"),
        GOSYNC_DOWNLOADS=str(root / "inbox"),
        GOSYNC_MOVIES=str(root / "movies"),
        GOSYNC_TV=str(root / "tv"),
        GOSYNC_ORIGINS="*",
        GOSYNC_NAME="Plex",
        GOSYNC_PORT="50052",
    )
    env.pop("GOSYNC_FANOUT", None)
    args = ["docker", "compose", "--env-file", "/dev/null", "-p", root.name,
            "-f", str(ROOT / "deploy/compose.plex.yaml")]

    def compose(*cmd, check=True):
        p = subprocess.run(
            [*args, *cmd], check=False, env=env, text=True, capture_output=True, timeout=60
        )
        if check and p.returncode:
            raise AssertionError(p.stderr[-1200:])
        return p

    def config():
        return json.loads(compose("config", "--format", "json").stdout)["services"]["downloads"]

    prod = config()
    assert prod["network_mode"] == "host"
    assert {v["target"] for v in prod["volumes"]} == {"/movies", "/tv", "/config", "/downloads"}
    assert all(v["type"] == "bind" for v in prod["volumes"])
    assert all(not v["bind"].get("create_host_path") for v in prod["volumes"])
    env["GOSYNC_ORIGINS"] = ""
    assert compose("config", check=False).returncode
    env["GOSYNC_ORIGINS"] = "*"
    # Exercise the real mounts and command. Keep both processes on container
    # loopback with private invitation keys. No routes to a real LAN.
    override = root / "isolate.json"
    override.write_text(
        json.dumps(
            {
                "services": {
                    "downloads": {
                        "network_mode": "none",
                        "restart": "no",
                        "volumes": [str(root / "origin") + ":/origin"],
                        "command": prod["command"] + ["--no-mdns", "--peers=127.0.0.1:50053"],
                    }
                }
            }
        )
    )
    args.extend(["-f", str(override)])
    assert config()["network_mode"] == "none"
    exec_cmd = ["exec", "-T", "downloads", "/gosync"]
    origin = ["exec", "-T", "-e", "GOSYNC_DESTINATIONS=", "-e", "GOSYNC_ORIGINS=", "downloads", "/gosync"]
    profile = "--profile=/origin/profile"

    def source(*cmd):
        return json.loads(compose(*origin, *cmd, profile).stdout)

    def receiver(*cmd):
        return json.loads(compose(*exec_cmd, *cmd, "--json").stdout)

    def start():
        compose("up", "--no-build", "--pull", "never", "--force-recreate", "-d")
        state = wait(lambda: receiver("--status").get("downloads"))
        assert state["folder"] == "/downloads"
        compose(
            *origin,
            "--service",
            profile,
            "--folder=/origin/saved",
            "--port=50053",
            "--no-mdns",
            "--peers=127.0.0.1:50052",
        )
        rid = state["device"]["id"]
        wait(
            lambda: any(
                p["id"] == rid and p["online"] for p in source("downloads", "list")["peers"] or []
            )
        )
        return rid

    run = ["run", "--rm", "--no-deps", "--pull", "never", "-T", "downloads"]
    try:
        (root / "tv").rmdir()
        assert compose(*run, "--version", check=False).returncode
        assert not (root / "tv").exists()
        (root / "tv").mkdir(mode=0o700)
        compose(*run, "downloads", "invite", "--name", "Origin", "--out", "/origin/invite")
        compose(*run, "downloads", "join", profile, "--identity", "/origin/invite")
        # Misconfigured host paths can point two distinct container mounts
        # at a single physical directory.
        env["GOSYNC_TV"] = env["GOSYNC_DOWNLOADS"]
        alias = compose(*run, check=False)
        assert alias.returncode and "overlaps the default inbox" in alias.stderr
        # The container has no common path prefix for these host directories.
        for base, message in (
            ("inbox", "overlaps the default inbox"),
            ("movies", "separate directories"),
            ("profile/gosync/cascade", "separate from sync and private state"),
        ):
            nested = root / base / "nested library"
            nested.mkdir(mode=0o700)
            env["GOSYNC_TV"] = str(nested)
            alias = compose(*run, check=False)
            assert alias.returncode and message in alias.stderr, alias.stderr
            nested.rmdir()
        env["GOSYNC_TV"] = str(root / "tv")
        rid = start()

        def labels():
            return source("destinations", "list", "--peer", rid).get("entries") or []

        choices = labels()
        assert [c["label"] for c in choices] == ["Movies", "TV Shows"]
        assert all(c["available"] and "path" not in c and "senders" not in c for c in choices)
        print(
            "PASS · two approved labels, required origin policy, no missing bind creation or remote paths"
        )
        tv = choices[1]
        source("destinations", "remember", rid, tv["id"] + "@" + str(tv["revision"]))

        def send(name, folder, *route, saved_as=None):
            data = os.urandom(2 * 1024 * 1024 + 123)
            (root / "origin" / name).write_bytes(data)
            job = source("downloads", "add", "/origin/" + name, *route)["id"]
            wait(
                lambda: any(
                    j["id"] == job and rid in j.get("delivery", {}).get("holders", [])
                    for j in source("downloads", "list")["jobs"]
                )
            )
            copied = root / folder / (saved_as or name)
            expected = hashlib.sha256(data).hexdigest()
            assert hashlib.sha256(copied.read_bytes()).hexdigest() == expected
            if reader and folder != "inbox":
                # A separate media reader has the same UID, read-only library
                # binds, no profile/inbox access and no network.
                target = "/films" if folder == "movies" else "/series"
                result = subprocess.run(
                    [
                        "docker",
                        "run",
                        "--rm",
                        "--network=none",
                        "--read-only",
                        "--pull=never",
                        "--user",
                        prod["user"],
                        "-v",
                        f"{root}/movies:/films:ro",
                        "-v",
                        f"{root}/tv:/series:ro",
                        reader,
                        "sh",
                        "-ec",
                        'test ! -e /downloads; test ! -e /config; if touch "$1/probe"; then exit 1; fi; sha256sum "$1/$2"',
                        "reader",
                        target,
                        copied.name,
                    ],
                    capture_output=True,
                    text=True,
                    check=True,
                    timeout=30,
                )
                assert result.stdout.split()[0] == expected and not (root / folder / "probe").exists()

        send("Episode.bin", "tv")
        wait(lambda: not list((root / "inbox").iterdir()))
        compose("stop")
        assert start() == rid and labels() == choices
        movie = choices[0]
        send("Movie.bin", "movies", "--destination", f"{rid}={movie['id']}@{movie['revision']}")
        send("Sequel.bin", "tv")
        source("destinations", "reset", rid)
        send("Other.bin", "inbox")
        if reader:
            print("PASS · separate read-only media reader verified both host paths with the service UID")
        print("PASS · confirmed automatic placement, saved choice after restart, reset to the inbox")

        # A missing drive must neither be created by Docker nor silently
        # replaced by a different directory mounted at the same location.
        compose("stop")
        drive = root / "tv"
        detached = root / "detached"
        drive.rename(detached)
        assert compose(*run, "--version", check=False).returncode and not drive.exists()
        drive.mkdir(mode=0o700)
        assert start() == rid
        current = labels()
        assert current[0] == choices[0]
        assert current[1]["id"] == tv["id"] and not current[1].get("available")
        tv_route = f"{rid}={tv['id']}@{tv['revision']}"

        def refused(name, reason):
            (root / "origin" / name).write_bytes(os.urandom(1234))
            job = source("downloads", "add", "/origin/" + name, "--destination", tv_route)["id"]
            blocked = wait(lambda: next((j for j in source("downloads", "list")["jobs"]
                                         if j["id"] == job and j["state"] == "needs destination"), None))
            assert reason in blocked["error"], blocked["error"]
            assert all(j["id"] != job for j in receiver("--status")["downloads"]["jobs"] or [])
            for d in ("tv", "movies", "inbox"):
                assert not (root / d / name).exists()
            return job

        pending = refused("Wrong-drive.bin", "location unavailable")
        assert not list(drive.iterdir())
        compose("stop")
        drive.rmdir()
        detached.rename(drive)
        assert start() == rid and labels() == choices
        source("downloads", "resume", pending)
        wait(lambda: (drive / "Wrong-drive.bin").is_file())
        assert (drive / "Wrong-drive.bin").read_bytes() == (root / "origin/Wrong-drive.bin").read_bytes()
        existing = drive / "Collision.bin"
        existing.write_bytes(b"keep this original")
        send("Collision.bin", "tv", "--destination", tv_route, saved_as="Collision (1).bin")
        assert existing.read_bytes() == b"keep this original"
        print("PASS · missing and replaced drive refused, original reconnected, name collision preserved both files")

        compose("stop")
        env["GOSYNC_ORIGINS"] = os.urandom(16).hex()
        assert start() == rid and not labels()
        refused("Denied.bin", "permission changed")
        send("Inbox-only.bin", "inbox")
        assert existing.read_bytes() == b"keep this original"
        print("PASS · restricted origin saw no library, stale choice rejected, explicit inbox still worked")
    finally:
        compose("down", "--remove-orphans")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("image", help="locally built GoSync Docker image")
    parser.add_argument(
        "--reader", help="optional local image containing sh, touch and sha256sum, e.g. ubuntu:24.04"
    )
    ns = parser.parse_args()
    if not __debug__ or not os.getuid():
        raise SystemExit("Use an unprivileged Docker user with assertions enabled.")
    with tempfile.TemporaryDirectory(prefix="gs-plex-") as tmp:
        exercise(Path(tmp), ns.image, ns.reader)
