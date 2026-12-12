#!/usr/bin/env python3
"""Three independent Linux network stacks. Only Studio can reach both ends."""
import argparse
from contextlib import ExitStack, contextmanager
from hashlib import sha256
import os
from pathlib import Path
import secrets
import subprocess
import sys
import time

from peer_automatic import online, status
from peer_lab import Lab, MIB, until


@contextmanager
def child(cmd, **kwargs):
    process = subprocess.Popen(cmd, **kwargs)
    try:
        yield process
    finally:
        if process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=8)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
        for pipe in (process.stdin, process.stdout):
            if pipe:
                pipe.close()


def main(binary):
    names = ("Atlas", "Studio", "Mini")
    with Lab(binary) as lab, ExitStack() as stack:
        net = {}
        phrase = secrets.token_hex(20)
        for n in names:
            lab.setup([n])
            p = stack.enter_context(child(["unshare", "--net", "--uts", "sleep", "300"]))
            for namespace in ("net", "uts"):
                until("new " + namespace, lambda: os.readlink(f"/proc/{p.pid}/ns/{namespace}") !=
                      os.readlink(f"/proc/self/ns/{namespace}"))
            net[n] = ["nsenter", "-n", "-u", "-t", str(p.pid)]

        def run(name, *args):
            subprocess.run(net[name] + list(args), check=True)

        for name in names:
            run(name, "hostname", name)
            run(name, "ip", "link", "set", "lo", "up")
        for i, (a, b) in enumerate(zip(names, names[1:]), 1):
            left, right = f"out{i}", f"in{i}"
            subprocess.run(["ip", "link", "add", left, "type", "veth", "peer", "name", right], check=True)
            for suffix, (machine, dev) in enumerate(((a, left), (b, right)), 1):
                subprocess.run(["ip", "link", "set", dev, "netns", net[machine][-1]], check=True)
                run(machine, "ip", "addr", "add", f"10.163.{i}.{suffix}/24", "dev", dev)
                run(machine, "ip", "link", "set", dev, "up")

        # Start the last peer offline and require discovery to recover unaided.
        run("Mini", "ip", "link", "set", "in2", "down")
        ids = {}
        for n in names:
            log = stack.enter_context((lab.root/(n+".log")).open("wb"))
            proc = stack.enter_context(child(
                [*net[n], lab.binary, "downloads", "host", "--network", "-", "--no-dht"],
                stdin=subprocess.PIPE, stdout=log, stderr=subprocess.STDOUT, cwd=lab.home(n), env=lab.env(n)))
            proc.stdin.write((phrase+"\n").encode())
            proc.stdin.close()
            until(n+" running", lambda: status(lab, n)["running"])
            current = status(lab, n)
            assert current["lan"] == "named" and current["downloads"]["device"]["name"] == n
            ids[n] = current["downloads"]["device"]["id"]
        assert not online(lab, "Mini")
        run("Mini", "ip", "link", "set", "in2", "up")
        middle = {ids["Atlas"], ids["Mini"]}
        until("two interfaces discovered", lambda: online(lab, "Studio") == middle, 60)
        for n in ("Atlas", "Mini"):
            until(n+" sees only Studio", lambda: online(lab, n) == {ids["Studio"]}, 45)
        print("PASS · separate network stacks, hostnames and IPs, offline startup recovered")

        for source, end in [("Atlas", "Mini"), ("Mini", "Atlas")]:
            fixture = stack.enter_context(child(
                [*net[source], sys.executable, Path(__file__).with_name("peer_demo.py"), "--name", source],
                stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True))
            url = fixture.stdout.readline().split()[-1]
            digest = fixture.stdout.readline().split()[-1]
            assert url.startswith("http://127.0.0.1:")
            job = lab.downloads(source, "add", url)["id"]

            def progress(n, size):
                return until(f"{size} MiB on {n}", lambda: lab.job(n, job, minimum=size*MIB), 75)

            def advance():
                fixture.stdin.write("\n")
                fixture.stdin.flush()

            snapshot = progress(end, 8)
            assert snapshot["state"] != "complete"
            assert snapshot["origin"] == ids[source]
            assert next(p for p in snapshot["progress"] if p["id"] == ids[end])["parent"] == ids["Studio"]
            if source == "Atlas":
                run("Mini", "ip", "link", "set", "in2", "down")
                run("Mini", "ip", "addr", "del", "10.163.2.2/24", "dev", "in2")
                until("receiver offline", lambda: not online(lab, "Mini"), 30)
            advance()
            progress("Studio", 16)
            if source == "Atlas":
                stalled = lab.job("Mini", job)
                assert next(p for p in stalled["progress"] if p["id"] == ids["Mini"])["verified_bytes"] == 8*MIB
                run("Mini", "ip", "addr", "add", "10.163.2.42/24", "dev", "in2")
                reconnect = time.monotonic()
                run("Mini", "ip", "link", "set", "in2", "up")
            progress(end, 16)
            if source == "Atlas":
                print(f"PASS · resumed at new address after {time.monotonic()-reconnect:.1f} s")
            advance()
            for n in names:
                result = until("complete on "+n, lambda: lab.job(n, job, "complete"), 60)
                assert status(lab, n)["downloads"]["device"]["id"] == ids[n]
                assert sha256(Path(result["path"]).read_bytes()).hexdigest() == result["sha256"] == digest
            advance()
            assert fixture.wait(timeout=6) == 0 and "Total upstream GETs 1" in fixture.stdout.read()
            print("PASS ·", source, "→ Studio →", end, "· 8 and 16 MiB before EOF, three hashes, one GET",
                  "· recovered after new IP" if source == "Atlas" else "")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    if os.environ.get("GOSYNC_PRIVATE_LAN") != "1":
        parser.error("use docs/demo/isolated.sh")
    main(args.binary)
