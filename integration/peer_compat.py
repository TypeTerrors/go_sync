#!/usr/bin/env python3
"""A real pre-destination binary relays a reserved download in both directions."""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import ssl
import subprocess

from peer_lab import Lab, MIB, until


def fingerprint(lab, name):
    pem = (lab.profile(name) / "group/identity/peer.pem").read_text()
    return sha256(ssl.PEM_cert_to_DER_cert(pem)).hexdigest()[:32]


def compatibility(binary, old):
    with Lab(binary, size=24*MIB, delay=.001) as lab:
        names = ["Atlas", "Studio", "Mini"]
        lab.setup(names)
        ids = {name: fingerprint(lab, name) for name in names}
        # With a fanout of one the first non-origin ID serves the third host.
        relay, left, right = sorted(names, key=ids.get)

        def legacy(*args, check=True):
            proc = subprocess.run([old, "downloads", *args, "--profile", lab.profile(relay)],
                                  cwd=lab.home(relay), env=lab.env(relay), timeout=30,
                                  capture_output=True, text=True)
            if check:
                assert proc.returncode == 0, proc.stderr
                return json.loads(proc.stdout)

        def options(name, *others):
            lab.reservations.pop(name).close()
            return ["start", "--name", name, "--port", str(lab.ports[name]), "--no-mdns",
                    "--no-dht", "--fanout", "1", "--peers",
                    ",".join(f"127.0.0.1:{lab.ports[n]}" for n in others)]

        def connected(name):
            peers = lab.downloads(name, "list")["peers"] or []
            return (len(peers) == 2 and all(p["online"] for p in peers)
                    and all(bool(p.get("destinations")) == (p["id"] != ids[relay]) for p in peers))

        try:
            legacy(*options(relay))
            lab.downloads(left, *options(left, relay))
            lab.downloads(right, *options(right, left, relay))
            until("mixed-version discovery", lambda: connected(left) and connected(right))
            for source, target in [(left, right), (right, left)]:
                result = lab.run(source, "destinations", "list", "--peer", ids[relay], check=False)
                assert result.returncode != 0 and "update the receiver" in result.stderr
                folder = lab.home(target) / "Archive"
                book = lab.command(target, "destinations", "add", "Archive", folder,
                                   "--sender", ids[source])
                entry = book["entries"][0]
                public = lab.command(source, "destinations", "list", "--peer", ids[target])
                remote = public["entries"][0]
                assert remote["id"] == entry["id"] and "path" not in remote
                ref = f"{ids[target]}={entry['id']}@{entry['revision']}"
                lab.feed.limit = 8*MIB
                job = lab.downloads(source, "add", lab.feed.url(source), "--destination", ref)["id"]
                partial = until("early receiver progress", lambda: lab.job(target, job, minimum=3*MIB))
                progress = next(p for p in partial["progress"] if p["id"] == ids[target])
                assert progress["parent"] == ids[relay] and partial["folder"] == str(folder)
                on_relay = next(j for j in legacy("list")["jobs"] if j["id"] == job)
                assert "Archive" not in json.dumps(on_relay)
                lab.feed.limit = lab.feed.size
                lab.verify(job, source, target)
                assert Path(lab.job(target, job)["path"]).parent == folder
                done = until("relay publishes", lambda: next((j for j in legacy("list")["jobs"]
                              if j["id"] == job and j["state"] == "complete"), None))
                assert sha256(Path(done["path"]).read_bytes()).hexdigest() == lab.feed.digest()
                print(f"PASS · {source} → {relay} (legacy) → {target}, early chunks and three verified copies")
            assert sum(lab.feed.hits.values()) == 2
        finally:
            legacy("stop", check=False)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary", type=Path)
    p.add_argument("old", type=Path)
    args = p.parse_args()
    compatibility(args.binary, args.old.resolve(strict=True))
