"""Two paired folder hosts in disposable homes, started and stopped as owned children."""

import json
import subprocess

from peer_lab import Lab, until


class PermanentLab(Lab):
    names = ("Atlas", "Studio")

    def __init__(self, binary, **options):
        super().__init__(binary, **options)
        self.processes = {}

    def folder(self, name):
        return self.home(name) / "Shared"

    def config(self, name):
        return self.home(name) / "Sync.json"

    def prepare(self, *, skip_init=()):
        # Reserve loopback ports and keep any other profile under the
        # temporary homes. No platform service or login entry is involved.
        self.setup(self.names)
        authority = self.root / "Issuer"
        self.run("Atlas", "trust", "init", "--out", authority)
        for i, name in enumerate(self.names):
            local = self.home(name)
            self.folder(name).mkdir()
            self.run(
                "Atlas", "trust", "issue", "--authority", authority, "--name", name, "--out", local / "Identity"
            )
            if name in skip_init:
                continue
            path = self.config(name)
            self.run(
                name,
                "init",
                "--config",
                path,
                "--sync-folder",
                self.folder(name),
                "--folder-id",
                "Studio",
                "--state-dir",
                local / "State",
                "--identity",
                local / "Identity",
                "--receive-folder",
                local / "Incoming",
            )
            cfg = json.loads(path.read_text())
            cfg.update(
                {
                    "no-mdns": True,
                    "no-dht": True,
                    "device-name": name,
                    "port": str(self.ports[name]),
                    "peers": "127.0.0.1:" + str(self.ports[self.names[1 - i]]),
                }
            )
            path.write_text(json.dumps(cfg))
            self.run(name, "config", "--config", path)

    def status(self, name="Atlas"):
        return self.command(name, "peer", "status", "--config", self.config(name))

    def downloads(self, name, *args):
        return self.command(name, "downloads", *args, "--config", self.config(name))

    def start(self, name, *extra):
        assert name not in self.processes
        sock = self.reservations.pop(name, None)
        if sock:
            sock.close()
        with (self.home(name) / "peer.log").open("ab") as out:
            p = subprocess.Popen(
                [self.binary, "--config", self.config(name), *extra],
                cwd=self.home(name),
                env=self.env(name),
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=subprocess.STDOUT,
                start_new_session=True,
            )
        self.processes[name] = p

        def healthy():
            if p.poll() is not None:
                raise AssertionError((self.home(name) / "peer.log").read_text()[-1000:])
            return self.ready(name, p.pid)

        until(name + " owns its service and folder", healthy)
        return p.pid

    def ready(self, name, pid):
        state = self.status(name)
        return state.get("pid") == pid and state["permanent"]["running"]

    def stop(self, name):
        p = self.processes.pop(name, None)
        if not p:
            return
        if p.poll() is None:
            p.terminate()
        try:
            rc = p.wait(timeout=18)
        except subprocess.TimeoutExpired:
            p.kill()
            p.wait(timeout=8)
            raise AssertionError("Graceful shutdown failed for " + name)
        if rc:
            raise AssertionError("Peer exited abnormally: " + str(rc))

    def pair(self):
        self.prepare()
        for n in self.names:
            self.start(n)
        until(
            "both folder hosts connected",
            lambda: all(any(p["online"] for p in self.downloads(n, "list")["peers"]) for n in self.names),
        )

    def __exit__(self, *args):
        try:
            for name in list(self.processes):
                self.stop(name)
        finally:
            super().__exit__(*args)
