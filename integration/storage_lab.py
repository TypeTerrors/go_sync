"""Storage tests use disposable, explicitly selected invitation profiles only."""
import json
import os
import socket
import subprocess
import sys
from hashlib import sha256

from peer_lab import Lab, until


class StorageLab(Lab):
    """No implicit profile selection, automatic LAN fallback or personal settings."""

    def __init__(self, binary, *, discovery=False, **options):
        if discovery and not (sys.platform == "linux" and os.getenv("GOSYNC_PRIVATE_LAN") == "1"
                              and {n for _, n in socket.if_nameindex()} == {"lo", "mirror0"}):
            raise RuntimeError("run the discovery fixture in docs/demo/isolated.sh")
        super().__init__(binary, **options)
        self.root = self.root.resolve(strict=True)  # /private/tmp on macOS
        self.discovery = discovery
        self.identities = {}

    def profile(self, name):
        # Deliberately different from the default on every platform.
        return self.home(name) / ".storage-test"

    def env(self, name):
        return {k: v for k, v in super().env(name).items() if not k.startswith("GOSYNC_")}

    def setup(self, names=("Atlas", "Studio")):
        if (self.ports or len(set(names)) != len(names) or len(names) < 2
                or any(not name.isalnum() for name in names)):
            raise ValueError("storage tests need at least two distinct fixture peers")
        super().setup(names)
        identities = {name: self._identity(name) for name in names}
        if len({i[0] for i in identities.values()}) != 1 or len({i[1] for i in identities.values()}) != len(names):
            raise RuntimeError("expected separate identities from one invitation group")
        self.identities = identities

    def _identity(self, name):
        profile = self.profile(name)
        group = profile / "group"
        if name not in self.ports or os.path.lexists(group / "lan.json"):
            raise RuntimeError("expected an invitation-only fixture")
        result = []
        for filename in ("ca.pem", "peer.pem", "peer-key.pem"):
            path = group / "identity" / filename
            if not path.is_file() or path.resolve(strict=True) != path or not path.stat().st_size:
                raise RuntimeError("missing or redirected fixture identity")
            result.append(sha256(path.read_bytes()).digest())
        return tuple(result)

    def _selector(self, name, args):
        if name not in self.identities or self._identity(name) != self.identities[name]:
            raise RuntimeError("storage test identity changed or was never provisioned")
        for arg in args:
            flag = str(arg).lstrip("-").split("=", 1)[0]
            if flag in {"profile", "state-dir", "config", "network", "peers", "invite-only",
                        "no-mdns", "no-dht", "local-only", "setup"}:
                raise ValueError("storage fixture owns the profile and network flags")
        return ("--profile", self.profile(name))

    def status(self, name):
        selector = self._selector(name, ())
        result = super().run(name, "peer", "status", "--json", *selector)
        status = json.loads(result.stdout)
        if status["profile"] != str(self.profile(name)) or status["state_dir"] != str(self.profile(name) / "state"):
            raise RuntimeError("wrong storage fixture profile")
        if status["running"] and (status.get("lan") or status["insecure"]
                                  or status["discovery"] is not self.discovery or not status.get("group")):
            raise RuntimeError("unexpected storage fixture network")
        return status

    def _attached(self, name, args):
        selector = self._selector(name, args)
        if not self.status(name)["running"]:
            raise RuntimeError("refusing to auto-start a stopped storage fixture")
        return selector

    def run(self, name, *args, check=True):
        # Lab.setup explicitly selects each profile for invite/join. Its
        # cleanup uses stop, which cannot start a host, even on partial setup.
        if args[:2] in (("downloads", "invite"), ("downloads", "join"), ("downloads", "stop")):
            if (name not in self.ports or args[2:4] != ("--profile", self.profile(name))
                    or any(str(a).lstrip("-").split("=", 1)[0] in ("profile", "config", "state-dir", "network")
                           for a in args[4:]) or self.profile(name).resolve() != self.profile(name)):
                raise ValueError("missing storage fixture profile")
            return super().run(name, *args, check=check)
        if (len(args) < 2 or args[0] not in ("downloads", "destinations")
                or args[0] == "downloads" and args[1] not in ("add", "list", "accept", "move", "retry")):
            raise ValueError("use the storage fixture launcher or status method")
        return super().run(name, *args, *self._attached(name, args), check=check)

    def downloads(self, name, *args):
        if args == ("stop",):
            return self.command(name, "downloads", "stop", *self._selector(name, ()))
        return self.command(name, "downloads", *args)

    def _host(self, name, others, incoming=None, folder=None):
        selector = self._selector(name, ())
        flags = [*selector, "--invite-only", "--no-dht", "--name", name, "--port", str(self.ports[name])]
        if not self.discovery:
            flags.append("--no-mdns")
        if others:
            flags.extend(["--peers", ",".join(f"127.0.0.1:{self.ports[n]}" for n in others)])
        if incoming:
            flags.extend(["--incoming-folder", incoming])
        if folder:
            flags.extend(["--folder", folder])
        reservation = self.reservations.pop(name, None)
        if reservation:
            reservation.close()
        return flags

    def start(self, name, *others, **options):
        flags = self._host(name, others, **options)
        result = super().run(name, "downloads", "start", *flags, binary=self.host_binary(name))
        if not self.status(name)["running"]:
            raise RuntimeError("storage fixture failed to start")
        return json.loads(result.stdout)

    def start_receiver(self, name, *, origin):
        # Keep the multicast trial independent of any known address.
        if self.discovery:
            return self.start(name)
        return self.start(name, origin)

    def foreground(self, name):
        flags = self._host(name, ())
        return subprocess.Popen([self.host_binary(name), "downloads", "host", *flags], env=self.env(name),
                                cwd=self.home(name), stdout=subprocess.DEVNULL)

    def host_binary(self, name):
        # check-storage.sh builds its own additional loopback hosts locally.
        return self.binary if name == "Atlas" else os.getenv("GOSYNC_STORAGE_COMPANION", self.binary)

    def stop(self, name):
        self.downloads(name, "stop")
        until("private peer shutdown", lambda: not self.status(name)["running"])

    def terminal(self, name, *args, fresh=False, **options):
        if args[:1] not in (("--mode=terminal",), ("downloads",)):
            raise ValueError("choose the terminal or a download explicitly")
        if fresh:
            selector = self._selector(name, args)
            if self.status(name)["running"]:
                raise RuntimeError("the terminal must start a fresh test host")
            # This TUI launches the host itself. Keep the launch invitation-only
            # even if the profile loses its group between the checks and exec.
            settings = {"invite-only": "true", "no-dht": "true"}
            if not self.discovery:
                settings.update({"no-mdns": "true", "port": str(self.ports[name]), "name": name})
            with (self.profile(name) / "host-options.json").open("x") as out:
                json.dump(settings, out)
            if not self.discovery and name in self.reservations:
                self.reservations.pop(name).close()
        else:
            selector = self._attached(name, args)
        return super().terminal(name, *args, *selector, **options)
