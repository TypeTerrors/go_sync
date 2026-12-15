#!/usr/bin/env python3
"""Qualify temporary sessions in real, isolated native daemon processes.

Three loopback peers use disposable mutual-TLS identities, private state, unused
ports, and test-owned receive inboxes. The default run covers automatic receiving,
receive capacity, and the earlier manual-approval lifecycle suite in separate
fresh fixtures.
A/B also run permanent synchronization; C starts without a permanent folder.
This is functional qualification, not a LAN or throughput benchmark.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import signal
import socket
import subprocess
import tempfile
import threading
import time


REPO = Path(__file__).resolve().parents[1]


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as source:
        while chunk := source.read(1024 * 1024):
            h.update(chunk)
    return h.hexdigest()


class Qualification:
    def __init__(self, binary=None):
        # macOS aliases /var and /tmp through /private. Match the daemon's
        # canonical folder identities before comparing accepted paths.
        self.root = Path(tempfile.mkdtemp(prefix="gosync-sessions-")).resolve()
        self.binary = Path(binary).resolve() if binary else self.root / "gosync"
        self.checks = []
        self.processes = {}
        self.writers = []
        self.stop_writers = threading.Event()
        self.logs = {}
        self.ports = {}
        self.reservations = {}
        self.writer_errors = []
        self.peer_ids = {}
        self.receive_modes = {name: "manual" for name in "abc"}
        self.receive_folders = {name: self.root / name / "receive-inbox" for name in "abc"}
        self.started = time.monotonic()
        self.scope = "Three native loopback daemons with disposable mutual TLS; A/B permanent sync plus temporary sessions; C sessions-only. Not physical LAN or performance measurement."
        # A supplied package still owns the primary host and all CLI/TUI
        # operations. Additional loopback hosts need separate virtual slots.
        self.companion = self.root / "gosync-lab" if binary else self.binary
        subprocess.run(["go", "build", "-tags=gosynclab", "-o", str(self.companion), "./cmd/server"],
                       cwd=REPO, env=dict(os.environ, CGO_ENABLED="0"), check=True)
        for name in "abc":
            peer = self.root / name
            (peer / "permanent").mkdir(parents=True)
            (peer / "state").mkdir(mode=0o700)
            self.logs[name] = peer / "daemon.log"
            reservation = socket.socket()
            reservation.bind(("127.0.0.1", 0))
            self.ports[name] = reservation.getsockname()[1]
            self.reservations[name] = reservation

    @staticmethod
    def env(home):
        return dict(os.environ, HOME=str(home), XDG_CONFIG_HOME=str(home / ".config"),
                    XDG_STATE_HOME=str(home / ".state"), XDG_CACHE_HOME=str(home / ".cache"))

    def run(self, *args, ok=True, timeout=30, binary=None):
        result = subprocess.run([str(binary or self.binary), *map(str, args)], capture_output=True,
                                text=True, timeout=timeout, env=self.env(self.root))
        if ok and result.returncode:
            raise AssertionError(f"Command failed ({result.returncode}): {result.stderr.strip()}")
        return result

    def command(self, peer, action, *args, ok=True):
        return self.run("session", action, *args, "--state-dir", self.root / peer / "state", ok=ok)

    def snapshot(self, peer):
        return json.loads(self.command(peer, "list", "--json").stdout)

    def session(self, peer, session_id):
        return next((s for s in self.snapshot(peer)["sessions"] if s["id"] == session_id), None)

    def check(self, name, predicate, timeout=40):
        start = time.monotonic()
        deadline = start + timeout
        last_error = None
        while time.monotonic() < deadline:
            try:
                if predicate():
                    self.checks.append({"test": name, "passed": True,
                                        "seconds": round(time.monotonic() - start, 3)})
                    print("PASS", name, flush=True)
                    return
            except (OSError, json.JSONDecodeError, AssertionError, StopIteration, TypeError) as error:
                last_error = str(error)
            time.sleep(.1)
        self.checks.append({"test": name, "passed": False, "detail": last_error})
        raise AssertionError(f"{name}: {last_error or 'condition did not become true'}")

    def observe(self, name, predicate, seconds=2.5):
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            if not predicate():
                self.checks.append({"test": name, "passed": False})
                raise AssertionError(name)
            time.sleep(.1)
        self.checks.append({"test": name, "passed": True, "observed_seconds": seconds})
        print("PASS", name, flush=True)

    def configure(self, receive_mode="manual"):
        # Existing acceptance-focused and native-launcher callers deliberately
        # retain manual coverage. No test daemon may use the real user's inbox.
        self.receive_modes = {name: receive_mode for name in "abc"}
        self.run("trust", "init", "--out", self.root / "authority")
        for name in "abc":
            peer = self.root / name
            self.run("trust", "issue", "--authority", self.root / "authority", "--name", name,
                     "--out", peer / "identity")

    def start(self, name, sessions_only=False, discovery=False):
        existing = self.processes.get(name)
        if existing is not None and existing.poll() is None:
            raise AssertionError("refusing to start a duplicate test daemon")
        reservation = self.reservations.pop(name, None)
        if reservation is not None:
            reservation.close()
        peer = self.root / name
        args = [str(self.binary if name == "a" else self.companion), "--state-dir", str(peer / "state"),
                "--port", str(self.ports[name]), "--debug",
                "--receive-folder", str(self.receive_folders[name]),
                "--tls-ca", str(peer / "identity/ca.pem"),
                "--tls-cert", str(peer / "identity/peer.pem"),
                "--tls-key", str(peer / "identity/peer-key.pem")]
        if self.receive_modes[name] is not None:
            args += ["--receive-mode", self.receive_modes[name]]
        if discovery:
            args += ["--device-name", "GoSync test " + name]
        else:
            args += ["--no-mdns"]
        if name in "ab" and not sessions_only:
            other = "b" if name == "a" else "a"
            args += ["--sync-folder", str(peer / "permanent"), "--folder-id", "session-qualification",
                     "--peers", f"127.0.0.1:{self.ports[other]}"]
        else:
            args += ["--sessions-only"]
        # A bounded sender makes interrupted-transfer assertions observable;
        # this is an explicit test setting, not a production-default change.
        if name == "a":
            args += ["--upload-limit", str(1024 * 1024)]
        with self.logs[name].open("ab") as log:
            process = subprocess.Popen(args, stdin=subprocess.DEVNULL, stdout=log, env=self.env(peer),
                                       stderr=subprocess.STDOUT, start_new_session=True)
        self.processes[name] = process
        self.check(f"{name}: local controller reports the owned daemon PID",
                   lambda: process.poll() is None and self.snapshot(name)["pid"] == process.pid)

    def stop(self, name, crash=False):
        process = self.processes.get(name)
        if process is None or process.poll() is not None:
            return
        # Popen retains ownership of this child; never signal a PID read from
        # an application/status file or another service's configuration.
        process.send_signal(signal.SIGKILL if crash else signal.SIGTERM)
        try:
            code = process.wait(timeout=20)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait(timeout=5)
            raise AssertionError(f"test daemon {name} did not stop gracefully")
        if not crash and code != 0:
            raise AssertionError(f"test daemon {name} exited with {code}")

    def pids_unchanged(self, expected):
        return all(self.processes[n].poll() is None and self.processes[n].pid == pid
                   and self.snapshot(n)["pid"] == pid for n, pid in expected.items())

    def create(self, source, targets):
        args = ["--source", str(source), "--json"]
        for target in targets:
            args += ["--peer", self.peer_ids[target]]
        return json.loads(self.command("a", "create", *args).stdout)["id"]

    def accept(self, peer, session_id, folder, ok=True):
        return self.command(peer, "accept", session_id, "--destination", folder, "--json", ok=ok)

    def start_writer(self, path, expected, block_size=128 * 1024):
        done = threading.Event()

        def write():
            try:
                with path.open("wb") as output:
                    for start in range(0, len(expected), block_size):
                        if self.stop_writers.is_set():
                            return
                        output.write(expected[start:start + block_size])
                        output.flush()
                        time.sleep(.2)
            except BaseException as error:
                self.writer_errors.append(repr(error))
            finally:
                done.set()

        thread = threading.Thread(target=write, name="session-download-writer", daemon=True)
        self.writers.append(thread)
        thread.start()
        return done

    @staticmethod
    def exact(path, data):
        return path.is_file() and path.read_bytes() == data

    @staticmethod
    def live_prefix(path, expected, done):
        if done.is_set() or not path.is_file():
            return False
        current = path.read_bytes()
        return 0 < len(current) < len(expected) and current == expected[:len(current)]

    def exercise(self):
        self.scope = "Manual-policy compatibility and lifecycle qualification: three native loopback daemons, disposable mutual TLS, private inboxes; A/B permanent sync plus sessions; C sessions-only. Not physical LAN or performance measurement."
        self.configure()
        for name in "abc":
            self.start(name)
        initial_pids = {n: p.pid for n, p in self.processes.items()}
        # Use a different listening port so an address-in-use failure cannot
        # disguise a missing state lock. Resolve the same state through a
        # symlink as well as its canonical path.
        with socket.socket() as reserved:
            reserved.bind(("127.0.0.1", 0))
            duplicate_port = reserved.getsockname()[1]
        alias = self.root / "same-state-alias"
        alias.symlink_to(self.root / "a/state", target_is_directory=True)
        duplicate = self.run("--sessions-only", "--state-dir", alias,
                             "--port", duplicate_port, "--no-mdns", "--insecure",
                             "--receive-mode", "manual", "--receive-folder", self.receive_folders["a"],
                             binary=self.companion, ok=False)
        if duplicate.returncode == 0 or "owns this state" not in duplicate.stderr:
            raise AssertionError(f"unexpected duplicate state response: {duplicate.stderr.strip()}")
        self.check("duplicate daemon cannot claim the same state through a symlink",
                   lambda: self.pids_unchanged(initial_pids))
        for name in "bc":
            peer = json.loads(self.command("a", "add-peer", f"127.0.0.1:{self.ports[name]}", "--json").stdout)
            self.peer_ids[name] = peer["id"]
        self.check("session-capable devices have distinct identities",
                   lambda: len({self.snapshot(n)["device"]["id"] for n in "abc"}) == 3)
        permanent = self.root / "a/permanent/background.txt"
        permanent.write_bytes(b"permanent synchronization remains enabled")
        self.check("permanent sync continues beside the session controller",
                   lambda: self.exact(self.root / "b/permanent/background.txt", permanent.read_bytes()))

        source = self.root / "a/downloads"
        source.mkdir()
        targets = {n: self.root / n / "incoming" for n in "bc"}
        for target in targets.values():
            target.mkdir()
        rejected = self.command("a", "create", "--source", self.root / "a/permanent",
                                "--peer", self.peer_ids["b"], "--json", ok=False)
        self.check("session source cannot overlap the permanent root", lambda: rejected.returncode != 0)
        private_folder = self.root / "a/state/private-state-sibling"
        private_folder.mkdir()
        private_rejected = self.command("a", "create", "--source", private_folder,
                                        "--peer", self.peer_ids["b"], "--json", ok=False)
        self.check("session source cannot expose a sibling of private session state",
                   lambda: private_rejected.returncode != 0)
        session_id = self.create(source, "bc")
        overlap = self.command("a", "create", "--source", source, "--peer",
                               self.peer_ids["b"], "--json", ok=False)
        self.check("two live sessions cannot own the same source directory",
                   lambda: overlap.returncode != 0)
        self.check("both receivers see pending offers without automatic acceptance",
                   lambda: all(self.session(n, session_id) is not None and
                               self.session(n, session_id)["state"] == "offered" for n in "bc"))
        permanent_rejection = self.accept("b", session_id, self.root / "b/permanent", ok=False)
        self.check("incoming sessions cannot claim the permanent receiver root",
                   lambda: permanent_rejection.returncode != 0)
        self.accept("b", session_id, targets["b"])
        occupied = self.root / "c/occupied"
        occupied.mkdir()
        (occupied / "unrelated.txt").write_bytes(b"must remain untouched")
        rejection = self.accept("c", session_id, occupied, ok=False)
        self.check("nonempty destination is rejected without overwriting unrelated contents",
                   lambda: rejection.returncode != 0 and self.exact(occupied / "unrelated.txt", b"must remain untouched"))
        self.check("starting a session creates no replacement daemon process", lambda: self.pids_unchanged(initial_pids))

        data = hashlib.shake_256(b"gosync-session-growing-download-v1").digest(4 * 1024 * 1024 + 37)
        partial = source / "download.bin.part"
        done = self.start_writer(partial, data)
        self.check("accepted receiver gets verified contents while the download is growing",
                   lambda: self.live_prefix(targets["b"] / partial.name, data, done), timeout=15)
        self.check("unaccepted receiver remains pending while source writes",
                   lambda: self.session("c", session_id)["state"] == "offered" and not list(targets["c"].iterdir()))
        self.accept("c", session_id, targets["c"])
        self.check("late receiver catches up before the source writer finishes",
                   lambda: self.live_prefix(targets["c"] / partial.name, data, done), timeout=15)
        self.check("controlled source writer completes successfully",
                   lambda: done.is_set() and not self.writer_errors, timeout=20)
        self.check("both receivers have the exact completed download",
                   lambda: all(self.exact(p / partial.name, data) for p in targets.values()))
        final = source / "download.bin"
        partial.rename(final)
        self.check("temporary download rename reaches both receivers",
                   lambda: all(self.exact(p / final.name, data) and not (p / partial.name).exists() for p in targets.values()))
        self.command("a", "permanent-stop")
        self.check("stopping permanent sync keeps the same daemon and live sessions",
                   lambda: not self.snapshot("a")["permanent"]["running"]
                   and self.pids_unchanged(initial_pids))
        permanent_before = (self.root / "b/permanent/background.txt").read_bytes()
        permanent.write_bytes(b"permanent edit queued while its job is stopped")
        nested = source / "nested/notes.txt"
        nested.parent.mkdir()
        nested.write_bytes(b"first version")
        self.check("session nested files transfer while permanent synchronization is stopped",
                   lambda: all(self.exact(p / "nested/notes.txt", b"first version") for p in targets.values()))
        self.observe("stopped permanent synchronization does not propagate new edits",
                     lambda: self.exact(self.root / "b/permanent/background.txt", permanent_before))
        self.command("a", "permanent-start")
        self.check("restarting only permanent sync catches up without replacing the daemon",
                   lambda: self.snapshot("a")["permanent"]["running"]
                   and self.pids_unchanged(initial_pids)
                   and self.exact(self.root / "b/permanent/background.txt", permanent.read_bytes()))
        nested.write_bytes(b"edited version")
        self.check("source edits propagate within the session",
                   lambda: all(self.exact(p / "nested/notes.txt", b"edited version") for p in targets.values()))
        nested.unlink()
        self.check("source removal deletes unchanged session-owned files",
                   lambda: all(not (p / "nested/notes.txt").exists() for p in targets.values()))
        self.observe("an idle download session does not claim completion",
                     lambda: self.session("a", session_id)["state"] != "complete")

        self.command("a", "cancel", session_id)
        self.check("cancel reaches the source and both receivers",
                   lambda: self.session("a", session_id)["state"] == "canceled"
                   and all(self.session(n, session_id)["state"] == "interrupted" for n in "bc"))
        self.check("canceling a session leaves the same daemons alive", lambda: self.pids_unchanged(initial_pids))
        tail = b"appended while the temporary session was canceled\x00\xff"
        with final.open("ab") as output:
            output.write(tail)
        self.observe("canceled sessions preserve received files without continuing transfer",
                     lambda: all(self.exact(p / final.name, data) for p in targets.values()))
        (self.root / "b/permanent/background.txt").write_bytes(b"permanent reverse edit during cancellation")
        self.check("canceling sessions does not stop permanent bidirectional sync",
                   lambda: permanent.read_bytes() == b"permanent reverse edit during cancellation")
        self.command("a", "resume", session_id)
        data += tail
        self.check("resuming reuses accepted destinations and catches up",
                   lambda: all(self.exact(p / final.name, data) for p in targets.values()))

        # Finalization cannot silently drop a selected, previously accepted peer.
        self.stop("c")
        self.command("a", "finish", session_id)
        self.observe("an offline selected receiver prevents premature completion",
                     lambda: self.session("a", session_id)["state"] != "complete")
        self.check("online receiver records its verified receipt while another peer is offline",
                   lambda: any(p["peer"]["id"] == self.peer_ids["b"] and p.get("receipt")
                               for p in self.session("a", session_id)["participants"]))
        changed_after_finish = b"source changed before all final receipts arrived"
        with final.open("ab") as output:
            output.write(changed_after_finish)
        data += changed_after_finish
        self.check("source changes invalidate the unfinished manifest and prior receipts",
                   lambda: not self.session("a", session_id).get("final_digest")
                   and not any(p.get("receipt") for p in self.session("a", session_id)["participants"]))
        self.check("an early acknowledging receiver continues after finalization was invalidated",
                   lambda: self.exact(targets["b"] / final.name, data))
        self.command("a", "finish", session_id)
        self.start("c")
        self.check("all receivers verify the sealed final manifest after reconnect",
                   lambda: all(self.session(n, session_id)["state"] == "complete" for n in "abc"))
        source_session = self.session("a", session_id)
        self.check("completion includes a receipt from each selected receiver",
                   lambda: bool(source_session["final_digest"]) and len(source_session["participants"]) == 2
                   and all(p.get("receipt") for p in source_session["participants"]))
        self.check("completed source and both replicas have identical SHA-256",
                   lambda: all(digest(p / final.name) == digest(final) for p in targets.values()))

        # Warm, already-accepted sessions must recover a partial file on restart.
        crash_source = self.root / "a/restart-source"
        crash_target = self.root / "b/restart-target"
        crash_source.mkdir()
        crash_target.mkdir()
        crash_id = self.create(crash_source, "b")
        self.check("restart scenario offer arrives", lambda: self.session("b", crash_id) is not None)
        self.accept("b", crash_id, crash_target)
        large = hashlib.shake_256(b"gosync-session-crash-data-v1").digest(8 * 1024 * 1024 + 19)
        (crash_source / "large.bin").write_bytes(large)
        self.check("receiver has received a bounded partial payload before crash",
                   lambda: 64 * 1024 <= self.session("b", crash_id)["metrics"]["payload_received_bytes"] < len(large)
                   and not (crash_target / "large.bin").exists())
        old_device = self.snapshot("b")["device"]["id"]
        self.stop("b", crash=True)
        self.start("b")
        self.check("receiver restart preserves device identity and session acceptance",
                   lambda: self.snapshot("b")["device"]["id"] == old_device
                   and self.session("b", crash_id) is not None and self.session("b", crash_id)["folder"] == str(crash_target))
        self.check("interrupted session resumes to exact contents",
                   lambda: self.exact(crash_target / "large.bin", large), timeout=60)
        self.check("receiver restart reuses retained payload",
                   lambda: self.session("b", crash_id)["metrics"]["payload_received_bytes"] < len(large))
        self.command("a", "finish", crash_id)
        self.check("restarted session finishes with verified receipt",
                   lambda: all(self.session(n, crash_id)["state"] == "complete" for n in "ab"))

        drift_source = self.root / "a/drift-source"
        drift_target = self.root / "b/drift-target"
        drift_source.mkdir()
        drift_target.mkdir()
        original = b"source contents remain authoritative"
        (drift_source / "file.txt").write_bytes(original)
        drift_id = self.create(drift_source, "b")
        self.check("a session may begin from an already populated source folder",
                   lambda: self.session("b", drift_id) is not None)
        self.accept("b", drift_id, drift_target)
        self.check("local-edit scenario reaches its initial snapshot",
                   lambda: self.exact(drift_target / "file.txt", original))
        destination_file = drift_target / "file.txt"
        before = destination_file.stat()
        local_edit = b"X" * len(original)
        destination_file.write_bytes(local_edit)
        os.utime(destination_file, ns=(before.st_atime_ns, before.st_mtime_ns))
        source_new = original + b" with later source growth"
        (drift_source / "file.txt").write_bytes(source_new)
        self.check("receiver edits require attention without overwriting them",
                   lambda: self.session("b", drift_id)["state"] == "attention"
                   and self.exact(destination_file, local_edit))
        self.observe("receiver edits never become source revisions",
                     lambda: self.exact(drift_source / "file.txt", source_new)
                     and self.exact(destination_file, local_edit))
        self.command("a", "cancel", drift_id)
        self.check("permanent service still works after temporary-session recovery",
                   lambda: self.exact(self.root / "b/permanent/background.txt", permanent.read_bytes()))

    def exercise_automatic(self):
        self.scope = "Automatic receiving: three native loopback daemons, disposable mutual TLS and private receive inboxes, sender-only creation, two unattended receivers, growing files, duplicate offers, distinct same-name sessions, receiver cancel/resume, restart, verified completion. Not GUI, physical LAN or performance measurement."
        self.configure(receive_mode="automatic")
        # C verifies the application's actual default rather than passing an
        # explicit automatic flag. Its receive folder is still test-owned.
        self.receive_modes["c"] = None
        for name in "abc":
            self.start(name)
        original_pids = {n: p.pid for n, p in self.processes.items()}
        self.check("omitting receive-mode enables automatic receiving by default",
                   lambda: self.snapshot("c")["receiving"]["mode"] == "automatic")
        for name in "bc":
            peer = json.loads(self.command("a", "add-peer", f"127.0.0.1:{self.ports[name]}", "--json").stdout)
            self.peer_ids[name] = peer["id"]
            self.receive_folders[name].mkdir(exist_ok=True)
            (self.receive_folders[name] / "unrelated.txt").write_bytes(b"existing inbox content")

        source = self.root / "a/first/downloads"
        source.mkdir(parents=True)
        session_id = self.create(source, "bc")
        self.check("two receivers assign destinations without any receiver UI or accept command",
                   lambda: all(bool((self.session(n, session_id) or {}).get("folder")) for n in "bc"))
        targets = {n: Path(self.session(n, session_id)["folder"]) for n in "bc"}
        self.check("automatic destinations are separate children of each private receive inbox",
                   lambda: all(p.is_dir() and p.parent == self.receive_folders[n].resolve()
                               and not list(p.iterdir()) for n, p in targets.items()))
        self.check("automatic setup preserves unrelated inbox contents and daemon PIDs",
                   lambda: all(self.exact(self.receive_folders[n] / "unrelated.txt", b"existing inbox content") for n in "bc")
                   and self.pids_unchanged(original_pids))
        directories = {n: set(self.receive_folders[n].iterdir()) for n in "bc"}
        self.observe("repeated offers retain exactly one destination and record per receiver",
                     lambda: all(set(self.receive_folders[n].iterdir()) == directories[n]
                                 and len(self.snapshot(n)["sessions"]) == 1
                                 and self.session(n, session_id)["folder"] == str(targets[n]) for n in "bc"), seconds=3)
        payload = hashlib.shake_256(b"gosync-automatic-growing-v1").digest(4 * 1024 * 1024 + 29)
        done = self.start_writer(source / "download.part", payload)
        for name in "bc":
            self.check(f"{name}: unattended receiver publishes an exact prefix while the source grows",
                       lambda name=name: self.live_prefix(targets[name] / "download.part", payload, done), timeout=15)
        self.check("automatic growing-file writer finishes without errors", lambda: done.is_set() and not self.writer_errors)
        self.check("both unattended receivers have exact complete bytes",
                   lambda: all(self.exact(p / "download.part", payload) for p in targets.values()))
        (source / "download.part").rename(source / "download.bin")
        self.check("download completion rename reaches both automatic destinations",
                   lambda: all(self.exact(p / "download.bin", payload) and not (p / "download.part").exists() for p in targets.values()))
        self.command("a", "finish", session_id)
        self.check("sender Finish collects verified completion from both unattended receivers",
                   lambda: all(self.session(n, session_id)["state"] == "complete" for n in "abc"))
        self.check("automatic transfers finish with identical SHA-256 on all three peers",
                   lambda: all(digest(p / "download.bin") == digest(source / "download.bin") for p in targets.values()))

        second = self.root / "a/second/downloads"
        second.mkdir(parents=True)
        second_id = self.create(second, "b")
        self.check("a second session with the same folder name receives automatically",
                   lambda: bool((self.session("b", second_id) or {}).get("folder")))
        second_target = Path(self.session("b", second_id)["folder"])
        self.check("same-named sessions cannot reuse or overwrite the earlier destination",
                   lambda: second_target != targets["b"] and second_target.parent == self.receive_folders["b"]
                   and self.exact(targets["b"] / "download.bin", payload))
        (second / "notes.txt").write_bytes(b"second automatic session")
        self.check("second session transfers to its own destination",
                   lambda: self.exact(second_target / "notes.txt", b"second automatic session"))
        self.command("b", "cancel", second_id)
        (second / "notes.txt").write_bytes(b"source changed while receiver canceled")
        before_cancel = set(self.receive_folders["b"].iterdir())
        self.observe("automatic policy never reactivates a locally canceled session on repeated offers",
                     lambda: self.session("b", second_id)["state"] == "canceled"
                     and self.exact(second_target / "notes.txt", b"second automatic session")
                     and set(self.receive_folders["b"].iterdir()) == before_cancel, seconds=3)
        self.command("b", "resume", second_id)
        self.check("explicit receiver Resume reuses its automatic destination and catches up",
                   lambda: self.session("b", second_id)["folder"] == str(second_target)
                   and self.exact(second_target / "notes.txt", b"source changed while receiver canceled"))
        old_identity = self.snapshot("b")["device"]["id"]
        self.stop("b", crash=True)
        self.start("b")
        self.check("restart preserves device identity and automatic destination history",
                   lambda: self.snapshot("b")["device"]["id"] == old_identity
                   and self.session("b", second_id)["folder"] == str(second_target)
                   and self.session("b", session_id)["state"] == "complete"
                   and set(self.receive_folders["b"].iterdir()) == before_cancel)
        (second / "after-restart.txt").write_bytes(b"no reapproval after daemon restart")
        self.check("new content transfers after receiver restart without another acceptance",
                   lambda: self.exact(second_target / "after-restart.txt", b"no reapproval after daemon restart"))
        self.command("a", "finish", second_id)
        self.check("restarted automatic session verifies and completes",
                   lambda: all(self.session(n, second_id)["state"] == "complete" for n in "ab"))
        self.check("completed earlier session and unrelated inbox files remain intact",
                   lambda: all(self.exact(p / "download.bin", payload) for p in targets.values())
                   and all(self.exact(self.receive_folders[n] / "unrelated.txt", b"existing inbox content") for n in "bc"))

    def exercise_capacity(self):
        # A visible completion receipt proves content equality, not that the
        # worker has finished closing its database and released its active slot.
        # Use fresh fixtures to test the exact eight-slot limit independently
        # of cleanup timing in the preceding growth/restart scenario. Never
        # retry Create: a rejected start may retain its recovery record.
        self.scope = "Automatic receive capacity in fresh native mutual-TLS fixtures: eight active jobs, a ninth sender, no duplicate allocation, automatic retry after a slot is released. No preceding completed workers or installed services. Not GUI, physical LAN or performance measurement."
        self.configure(receive_mode="automatic")
        for name in "abc":
            self.start(name)
        self.check("fresh capacity fixtures contain no previous session records",
                   lambda: all(not self.snapshot(name)["sessions"] for name in "abc"))
        peer = json.loads(self.command("a", "add-peer", f"127.0.0.1:{self.ports['b']}", "--json").stdout)
        self.peer_ids["b"] = peer["id"]

        # Fill B using A's independent source slots, then use C as a ninth
        # sender. This exercises the real receiver limit rather than merely
        # hitting A's source limit first. Empty jobs keep resource use bounded.
        active = []
        for index in range(8):
            folder = self.root / "a/capacity" / f"source-{index}"
            folder.mkdir(parents=True)
            active.append(self.create(folder, "b"))
        self.check("eight active automatic sessions occupy the receiver limit",
                   lambda: len(self.snapshot("a")["sessions"]) == 8
                   and len(self.snapshot("b")["sessions"]) == 8
                   and all((self.session("b", sid) or {}).get("state") == "watching"
                           and self.session("b", sid).get("folder") for sid in active))
        self.command("c", "add-peer", f"127.0.0.1:{self.ports['b']}", "--json")
        queued_source = self.root / "c/queued-source"
        queued_source.mkdir()
        queued = json.loads(self.command("c", "create", "--source", queued_source,
                                        "--peer", self.peer_ids["b"], "--json").stdout)["id"]
        def waiting_for_capacity():
            incoming = self.session("b", queued)
            return incoming is None or (incoming["state"] == "offered" and not incoming.get("folder"))
        self.check("receiver capacity rejects or queues a new offer without allocating another folder",
                   waiting_for_capacity)
        at_capacity = set(self.receive_folders["b"].iterdir())
        self.observe("capacity retries cannot allocate duplicate destination folders",
                     lambda: waiting_for_capacity()
                     and set(self.receive_folders["b"].iterdir()) == at_capacity, seconds=2)
        self.command("b", "cancel", active[0])
        self.check("queued automatic offer starts unattended when a receive slot becomes free",
                   lambda: bool((self.session("b", queued) or {}).get("folder")))
        queued_target = Path(self.session("b", queued)["folder"])
        (queued_source / "after-capacity.txt").write_bytes(b"automatic retry after capacity becomes available")
        self.check("retried offer transfers exact contents without local acceptance",
                   lambda: self.exact(queued_target / "after-capacity.txt", b"automatic retry after capacity becomes available"))
        self.check("freeing capacity does not reactivate the locally canceled session",
                   lambda: self.session("b", active[0])["state"] == "canceled")
        self.command("c", "finish", queued)
        self.check("capacity-retried session verifies and finishes",
                   lambda: all(self.session(n, queued)["state"] == "complete" for n in "bc"))
        for sid in active:
            self.command("a", "cancel", sid)
            self.command("b", "cancel", sid)

    def exercise_discovery(self):
        self.scope = "Two native sessions-only daemons on one host discover through mDNS and exchange a verified folder using disposable mutual TLS, with no explicit peer addresses. Not multi-host LAN or performance measurement."
        self.configure(receive_mode="automatic")
        for name in "ab":
            self.start(name, sessions_only=True, discovery=True)
        initial_pids = {n: p.pid for n, p in self.processes.items()}
        ids = {n: self.snapshot(n)["device"]["id"] for n in "ab"}
        self.check("mDNS discovers both session-only devices without explicit addresses",
                   lambda: all(any(p["id"] == ids[other] and p["compatible"]
                                   for p in self.snapshot(name)["peers"])
                               for name, other in (("a", "b"), ("b", "a"))), timeout=60)
        self.peer_ids["b"] = ids["b"]
        source = self.root / "a/downloads"
        source.mkdir()
        session_id = self.create(source, "b")
        self.check("automatically discovered receiver assigns its destination without an accept command",
                   lambda: self.session("b", session_id) is not None
                   and bool(self.session("b", session_id).get("folder")))
        target = Path(self.session("b", session_id)["folder"])
        payload = hashlib.shake_256(b"gosync-native-discovery-v1").digest(512 * 1024 + 13)
        (source / "download.bin").write_bytes(payload)
        self.check("automatically discovered peers transfer exact contents with mutual TLS",
                   lambda: self.exact(target / "download.bin", payload))
        self.command("a", "finish", session_id)
        self.check("discovered session verifies and finishes on both original daemons",
                   lambda: all(self.session(n, session_id)["state"] == "complete" for n in "ab")
                   and self.pids_unchanged(initial_pids))
        self.check("discovered session ends with identical SHA-256",
                   lambda: digest(source / "download.bin") == digest(target / "download.bin"))

    def finish(self, error=None):
        self.stop_writers.set()
        for thread in self.writers:
            thread.join(timeout=5)
        for reservation in self.reservations.values():
            reservation.close()
        cleanup_errors = []
        for name in self.processes:
            try:
                self.stop(name)
            except BaseException as cleanup_error:
                cleanup_errors.append(str(cleanup_error))
        report = {
            "environment": {"os": platform.system(), "architecture": platform.machine()},
            "scope": self.scope,
            "companion_hosts": "gosynclab build for B and C" if self.binary != self.companion else "gosynclab throughout",
            "duration_seconds": round(time.monotonic() - self.started, 3),
            "checks": self.checks,
            "error": str(error) if error else None,
            "cleanup_errors": cleanup_errors,
            "all_owned_processes_stopped": all(p.poll() is not None for p in self.processes.values()),
            "passed": error is None and not cleanup_errors,
        }
        (self.root / "results.json").write_text(json.dumps(report, indent=2) + "\n")
        print(f"Private logs, identities, and results: {self.root}", flush=True)
        if cleanup_errors and error is None:
            raise AssertionError("; ".join(cleanup_errors))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", help="Use this binary for A and the controls. B and C use a local gosynclab build.")
    parser.add_argument("--discovery-only", action="store_true",
                        help="Test native mDNS using two isolated sessions-only daemons instead")
    parser.add_argument("--automatic-only", action="store_true",
                        help="Run automatic receiving and capacity in separate fresh fixtures")
    parser.add_argument("--capacity-only", action="store_true",
                        help="Run only the isolated automatic receive-capacity scenario")
    parser.add_argument("--manual-only", action="store_true",
                        help="Run only the manual-approval compatibility scenario")
    args = parser.parse_args()
    if sum((args.discovery_only, args.automatic_only, args.capacity_only, args.manual_only)) > 1:
        parser.error("choose only one scenario selector")
    scenarios = (["exercise_discovery"] if args.discovery_only else
                 ["exercise_capacity"] if args.capacity_only else
                 ["exercise_automatic", "exercise_capacity"] if args.automatic_only else
                 ["exercise"] if args.manual_only else ["exercise_automatic", "exercise_capacity", "exercise"])
    for scenario in scenarios:
        qualification = Qualification(args.binary)
        error = None
        try:
            getattr(qualification, scenario)()
        except BaseException as caught:
            error = caught
            raise
        finally:
            qualification.finish(error)


if __name__ == "__main__":
    main()
