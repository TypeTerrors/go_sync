#!/usr/bin/env python3
"""Check a private Go and TypeScript project on two isolated test computers."""

import argparse
import hashlib
import json
import os
import platform
import subprocess
import tempfile
import time
import zipfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from lan import REPO, Peer

WORKER = (REPO / "integration/project_peer.py").read_text()
GO = "bill.go"
TS = "site/bill.ts"
NOTES = "handoff.md"
DELETE = "remove.txt"
SOURCES = {
    "go.mod": "module example.invalid/bill\n\ngo 1.22\n",
    GO: "package bill\n\nfunc Total(n int) int { return n * 7 }\n",
    "bill_test.go": 'package bill\n\nimport "testing"\n\nfunc TestTotal(t *testing.T) {\n'
    '    if Total(3) != 21 || Total(0) != 0 { t.Fatal("wrong bill") }\n}\n',
    TS: "export const total = (n: number): number => n * 7;\n",
    "site/test.ts": 'import { total } from "./bill";\n'
    'if (total(3) !== 21 || total(0) !== 0) throw Error("wrong bill");\n',
}
PROJECT = {
    **SOURCES,
    ".gosyncignore": ".git\n.env\n.env.*\nnode_modules/\n/dist/\n",
    "tools/check": "#!/bin/sh\nset -eu\ngo test ./...\n",
    NOTES: "ready\n",
    DELETE: "to remove after handoff\n",
}
IGNORED = [".env", ".env.local", ".git/config", "node_modules/pkg/index.js", "dist/output.js"]
IGNORED_ROOTS = {path.split("/")[0] for path in IGNORED}
LOCAL_SITE = ["site/.env.local", "site/node_modules/pkg/index.js"]


def sha(text):
    return hashlib.sha256(text.encode()).hexdigest()


def wait(label, predicate, seconds=60):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if result := predicate():
            return result
        time.sleep(0.2)
    raise AssertionError("timeout waiting for " + label)


def invoke(*cmd, **kw):
    return subprocess.run(cmd, check=True, capture_output=True, text=True, timeout=180, **kw).stdout.strip()


def executable(directory, packages, system, machine):
    osname = {"Darwin": "macos", "Linux": "linux"}[system]
    arch = {"aarch64": "arm64", "arm64": "arm64", "x86_64": "amd64", "AMD64": "amd64"}[machine]
    output = directory / f"gosync-{osname}-{arch}"
    if output.exists():
        return output
    if packages:
        archive = packages / f"GoSync-{osname}-{arch}.zip"
        expected = archive.with_suffix(".zip.sha256").read_text().split()[0]
        assert hashlib.sha256(archive.read_bytes()).hexdigest() == expected
        with zipfile.ZipFile(archive) as z:
            output.write_bytes(z.read("GoSync/gosync"))
        output.chmod(0o700)
    else:
        invoke(
            "go",
            "build",
            "-o",
            output,
            "./cmd/server",
            cwd=REPO,
            env=dict(os.environ, GOOS=system.lower(), GOARCH=arch, CGO_ENABLED="0"),
        )
    return output


class Project(Peer):
    area = "gosync-project-lan"

    def project(self, op, **kwargs):
        return self.call(op, helper=WORKER, **kwargs)

    def provision(self, work, packages, cli):
        self.call("prepare")
        self.copy(executable(work, packages, self.info["system"], self.info["machine"]), "gosync")
        bundle = work / ("identity-" + self.name)
        invoke(cli, "trust", "issue", "--authority", work / "ca", "--name", self.name, "--out", bundle)
        for pem in ("ca.pem", "peer.pem", "peer-key.pem"):
            self.copy(bundle / pem, "identity/" + pem)
        self.tools = self.project("tools")
        print(self.name, self.info["system"], self.info["machine"], self.tools, flush=True)

    def publish(self, files):
        self.project("publish", files=files)

    def matches(self, project):
        actual = self.call("inspect", names=list(project))
        return all(
            actual[n]
            and actual[n].get("sha256") == sha(text)
            and actual[n]["mode"] == (0o755 if n == "tools/check" else 0o644)
            for n, text in project.items()
        )

    def compile(self, project):
        return self.project("build", sources={n: project[n] for n in SOURCES})

    def healthy(self, other, port):
        status = self.call("status")
        return (
            status.get("running")
            and not status.get("scan_error")
            and not status.get("transfers")
            and any(
                p["address"] == f"{other.spec['address']}:{port}"
                and p.get("node_id")
                and not p.get("pending")
                and not p["last_success"].startswith("0001")
                for p in status.get("peers", [])
            )
        )

    def tracked(self):
        return {
            n: entry
            for n, entry in self.call("manifest").items()
            if n.split("/")[0] not in IGNORED_ROOTS
            and n != "site/.env.local" and n != "site/node_modules" and not n.startswith("site/node_modules/")
        }


class Group:
    def __init__(self, inventory, packages, port, explicit):
        self.root = Path(tempfile.mkdtemp(prefix="gs-project-"))
        self.name = self.root.name
        self.port = port
        self.explicit = explicit
        self.cli = executable(self.root, packages, platform.system(), platform.machine())
        invoke(self.cli, "trust", "init", "--out", self.root / "ca")
        self.a, self.b = self.peers = [Project(spec, self.name) for spec in inventory]
        print("Private test directory", self.root, flush=True)
        for peer in self.peers:
            peer.provision(self.root, packages, self.cli)
        assert self.a.tools["cli"] == self.b.tools["cli"]
        assert (self.root / f"identity-{self.a.name}/peer.pem").read_bytes() != (
            self.root / f"identity-{self.b.name}/peer.pem"
        ).read_bytes()

    def initialize(self):
        for i, peer in enumerate(self.peers):
            other = self.peers[1 - i].spec["address"]
            peer.project(
                "initialize",
                group=self.name,
                bootstrap="join" if i else "seed",
                port=self.port,
                other=f"{other}:{self.port}" if self.explicit else "",
            )

    def start(self):
        for peer in self.peers:
            if not peer.started:
                peer.start()
        wait(
            "mutual TLS on LAN",
            lambda: self.a.healthy(self.b, self.port) and self.b.healthy(self.a, self.port),
        )

    def stop(self):
        for p in self.peers:
            p.stop()

    def check(self, label, project, build=True):
        for p in self.peers:
            p.project("refresh")
        wait(label, lambda: all(p.matches(project) for p in self.peers))
        wait("identical file sets, hashes and modes", lambda: self.a.tracked() == self.b.tracked())
        if build:
            with ThreadPoolExecutor(2) as pool:
                assert all(pool.map(lambda p: p.compile(project), self.peers))
        print("PASS ·", label, flush=True)


def offline_edits(group, project):
    """Independent offline editor saves must survive even with identical size and timestamp."""
    a, b = group.peers
    group.stop()
    project[GO] = project[GO].replace("price", "scale")
    project[TS] = project[TS].replace("7 * n", "n * 7")
    a.project("publish", files={GO: project[GO]}, same_time=True)
    b.project("publish", files={TS: project[TS]}, same_time=True)
    # /dist/ applies only at the root. The nested file is a real source.
    project["site/dist/kept.ts"] = "export const kept = true;\n"
    a.publish({"site/dist/kept.ts": project["site/dist/kept.ts"]})
    private = {}
    for peer, marker in ((a, "A"), (b, "B")):
        private[peer] = dict.fromkeys(IGNORED + LOCAL_SITE, f"offline on {marker}\n")
        peer.publish(private[peer])
    group.start()
    group.check("independent offline saves with unchanged lengths and timestamps build on both hosts", project)
    for peer in group.peers:
        assert peer.matches(private[peer])
        assert not peer.project("conflict", name=GO) and not peer.project("conflict", name=TS)

    # A broken policy must not publish new files under a weaker default.
    a.publish({".gosyncignore": "!unsupported\n"})
    wait("invalid ignore policy reported", lambda: ".gosyncignore" in a.call("status").get("scan_error", ""))
    private[a]["site/.env.local"] = "local edit during invalid policy\n"
    a.publish({"site/.env.local": private[a]["site/.env.local"], "pending.txt": "delayed edit\n"})
    assert "rescan is still pending" in a.project("blocked_refresh")
    assert not b.call("inspect", names=["pending.txt"])["pending.txt"]
    assert b.matches(private[b])
    a.publish({".gosyncignore": project[".gosyncignore"]})
    project["pending.txt"] = "delayed edit\n"
    group.check("invalid ignore policy blocked publication, corrected rules retained private files", project, build=False)
    for peer in group.peers:
        assert peer.matches(private[peer])
        assert not peer.project("conflict", name="site/.env.local")
        assert not any(Path(name).name.startswith(".editor-") for name in peer.tracked())


def handoff(group):
    a, b = group.peers
    project = PROJECT.copy()
    a.publish({**project, **dict.fromkeys(IGNORED, "local to A\n")})
    group.initialize()
    group.start()
    group.check("seed and empty join, executable bit, Go tests and TypeScript tests on both hosts", project)
    assert not any(b.call("inspect", names=IGNORED).values())
    b.publish(dict.fromkeys(IGNORED, "local to B\n"))

    b.stop()
    project[GO] = project[GO].replace("return n * 7", "const price = 7; return price * n")
    a.publish({GO: project[GO]})
    a.project("refresh")
    assert b.matches(PROJECT)
    group.start()
    group.check("atomic Go save on A catches up on B after restart", project)

    a.stop()
    project[TS] = project[TS].replace("n * 7", "7 * n")
    b.publish({TS: project[TS]})
    b.call("delete", name=DELETE)
    b.project("refresh")
    deleted = project.pop(DELETE)
    assert a.matches({TS: PROJECT[TS], DELETE: deleted})
    group.start()
    wait("intentional deletion", lambda: a.call("inspect", names=[DELETE])[DELETE] is None)
    group.check("TypeScript change and deletion from B converge on A", project)
    for p, marker in ((a, "A"), (b, "B")):
        assert p.matches(dict.fromkeys(IGNORED, f"local to {marker}\n"))
    print("PASS · .env, .env.local, .git, node_modules and root build outputs stay local", flush=True)

    group.stop()
    versions = a.project("history", args=["--path", DELETE])
    saved = next(v for v in versions if v["hash"] == sha(deleted))
    a.project("restore", args=["--path", DELETE, "--version", saved["id"]])
    project[DELETE] = deleted
    group.start()
    group.check("recover the retained version and synchronize the fresh edit", project, build=False)

    offline_edits(group, project)
    group.stop()
    variants = {sha(s): s for s in ("offline work on A\n", "offline work on B\n")}
    for peer, text in zip(group.peers, variants.values(), strict=True):
        peer.publish({NOTES: text})
    group.start()
    wait(
        "preserve both variants",
        lambda: all(set(p.call("conflicts", name=NOTES)) == set(variants) for p in group.peers),
    )
    wait("agree on conflict data", lambda: a.tracked() == b.tracked())
    group.stop()
    for p in group.peers:
        assert p.project("verify") == []
    conflicts = b.project("conflict", name=NOTES)
    ((cid, digest),) = conflicts.items()
    assert a.matches({NOTES: next(t for h, t in variants.items() if h != digest)})
    group.start()
    for peer in group.peers:
        assert peer.project("conflict", name=NOTES) == conflicts
        assert set(peer.call("conflicts", name=NOTES)) == set(variants)
    group.stop()
    print("PASS · reconnect preserved both offline variants without multiplying conflicts", flush=True)
    b.project("restore", args=["--conflict", cid])
    project[NOTES] = variants[digest]
    group.start()
    group.check("offline edits preserved, losing bytes restored and built on both machines", project)
    group.stop()
    for peer in group.peers:
        assert peer.project("verify") == []
    return project


def check_case(group):
    # A case-insensitive host cannot create both names locally. Diverge on
    # two disconnected hosts so each starts with one unambiguous entry.
    names = ["ReadMe.md", "README.md"]
    for peer, name in zip(group.peers, names, strict=True):
        peer.publish({name: name})
        peer.start()

    def error(p):
        return "case-fold collision" in json.dumps(p.call("status"))

    wait("both sides reject conflicting spellings", lambda: all(error(p) for p in group.peers))
    group.stop()
    for p, name in zip(group.peers, names, strict=True):
        recorded = {k: v for k, v in p.tracked().items() if k in names}
        assert recorded == {name: [sha(name), 0o644]}, recorded
    print("PASS · conflicting filename case reported, neither local file overwritten", flush=True)
    resolved = {"guide-first.md": names[0], "guide-second.md": names[1]}
    for p, (new, old) in zip(group.peers, resolved.items(), strict=True):
        p.call("rename", source=old, destination=new)
    group.start()
    group.check("distinct filenames restored both variants", resolved, build=False)
    group.stop()
    for p in group.peers:
        assert not any(p.call("inspect", names=names).values())
        assert p.project("verify") == []


def parser_for_trial(description):
    parser = argparse.ArgumentParser(description=description)
    parser.add_argument(
        "--inventory", type=Path, required=True, help="two isolated hosts in LAN inventory format"
    )
    parser.add_argument(
        "--packages", type=Path, help="trusted release directory with CLI zips and SHA-256 files"
    )
    parser.add_argument("--port", type=int, default=54261)
    parser.add_argument(
        "--explicit-peers", action="store_true", help="use listed addresses in place of mDNS"
    )
    return parser


def inventory(path):
    specs = json.loads(path.read_text())
    if len(specs) != 2 or len({p["name"] for p in specs}) != 2 or len({p["address"] for p in specs}) != 2:
        raise ValueError("expected two separate test hosts")
    return specs


def main():
    if not __debug__:
        raise SystemExit("Use Python with assertions enabled.")
    args = parser_for_trial(__doc__).parse_args()
    if not 1 <= args.port <= 65535:
        raise ValueError("invalid port")
    group = Group(inventory(args.inventory), args.packages, args.port, args.explicit_peers)
    try:
        handoff(group)
        check_case(group)
    finally:
        group.stop()


if __name__ == "__main__":
    main()
