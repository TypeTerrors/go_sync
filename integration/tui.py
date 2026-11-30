#!/usr/bin/env python3
"""Exercise the real Bubble Tea wizard and daemon detach behavior on a PTY.

Reuses the native session harness's disposable mutual-TLS identities, private
state, process ownership, port reservation, and cleanup. This verifies terminal
input/output and actual transfers, not macOS Terminal or a desktop screenshot.
Requires a POSIX host; no additional Python dependencies are needed.
Version checks compare real PTY output with this executable's --version and
require a fresh footer repaint after resizing. Exact terminal cell positions
are covered by the Go presentation tests, not inferred from this transcript.
"""
import argparse
import fcntl
import json
import os
from pathlib import Path
import pty
import re
import select
import signal
import struct
import subprocess
import termios
import time

from sessions import Qualification, digest


class Terminal:
    def __init__(self, qualification, peer, *args, capture_stderr=False):
        self.qualification = qualification
        self.master, slave = pty.openpty()
        self.stderr_path = None
        diagnostics = None
        if capture_stderr:
            # Darwin may discard unread PTY output when its last slave closes.
            # Preserve final signal-exit diagnostics separately while the real
            # interactive input and rendered output still use the PTY.
            self.stderr_path = qualification.root / f"signal-{peer}-{time.monotonic_ns()}.stderr"
            diagnostics = self.stderr_path.open("wb")
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 44, 110, 0, 0))
        try:
            self.process = subprocess.Popen(
                [str(qualification.binary), "tui", "--state-dir",
                 str(qualification.root / peer / "state"), *args],
                stdin=slave, stdout=slave, stderr=diagnostics if diagnostics else slave,
                env=dict(os.environ, TERM="xterm-256color", NO_COLOR="1"),
                start_new_session=True)
        except BaseException:
            os.close(self.master)
            raise
        finally:
            os.close(slave)
            if diagnostics:
                diagnostics.close()
        self.transcript = bytearray()
        self.peer = peer

    def drain(self, seconds=.2):
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            ready, _, _ = select.select(
                [self.master], [], [], min(.05, max(0, deadline - time.monotonic())))
            if not ready:
                continue
            try:
                data = os.read(self.master, 65536)
            except OSError:
                break
            if not data:
                break
            self.transcript.extend(data)
            # Answer the terminal queries used by Bubble Tea / Lip Gloss.
            if b"\x1b[6n" in data:
                os.write(self.master, b"\x1b[1;1R")
            if b"\x1b]11;?" in data:
                os.write(self.master, b"\x1b]11;rgb:0000/0000/0000\x1b\\")

    def wait(self, text, timeout=12):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            self.drain()
            if text.encode() in self.transcript:
                return
            if self.process.poll() is not None:
                break
        raise AssertionError(f"terminal did not show {text!r}: {self.text()[-4000:]}")

    def text(self):
        text = self.transcript.decode(errors="replace")
        text = re.sub(r"\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)", "", text)
        return re.sub(r"\x1b\[[0-?]*[ -/]*[@-~]", "", text)

    def send(self, text):
        os.write(self.master, text.encode())
        self.drain(.35)

    def resize(self, columns, rows):
        # Return an output boundary: the next assertion must see a fresh
        # repaint, not a version label left in the initial transcript.
        self.drain(.1)
        boundary = len(self.transcript)
        fcntl.ioctl(self.master, termios.TIOCSWINSZ,
                    struct.pack("HHHH", rows, columns, 0, 0))
        # The child owns no controlling terminal in this isolated harness, so
        # send SIGWINCH explicitly just as a real terminal would do on resize.
        self.process.send_signal(signal.SIGWINCH)
        return boundary

    def folder(self, path):
        self.send("\t\x15" + str(path) + "\r")

    def detach(self, key="q"):
        self.send(key)
        code = self.process.wait(timeout=4)
        if code != 0:
            raise AssertionError(f"terminal exited with {code} after {key!r}")

    def close(self):
        try:
            if self.process.poll() is None:
                self.send("q")
            try:
                self.process.wait(timeout=4)
            except subprocess.TimeoutExpired:
                # Only this test-owned UI child is signaled, never its daemon.
                self.process.terminate()
                try:
                    self.process.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    self.process.kill()
                    self.process.wait(timeout=3)
                    raise AssertionError("test terminal ignored normal detach and SIGTERM")
            self.drain(.05)
            path = self.qualification.root / f"terminal-{self.peer}-{self.process.pid}.txt"
            path.write_text(self.text())
        finally:
            os.close(self.master)


def exercise(q):
    terminals = []

    def terminal(peer, *args, **options):
        result = Terminal(q, peer, *args, **options)
        terminals.append(result)
        return result

    def identical(source, destination):
        return destination.exists() and digest(source) == digest(destination)

    error = None
    cleanup_errors = []
    version_output = None
    version_label = None

    def version_visible(client, page, heading, boundary=0, size="110x44"):
        def repainted():
            client.drain(.1)
            output = client.transcript[boundary:]
            if version_label.encode() not in output or heading.encode() not in output:
                raise AssertionError(f"{page} repaint lacks version or heading: {output[-1500:]!r}")
            return True

        q.check(f"{page} PTY at {size} renders this binary's version label", repainted, timeout=8)

    try:
        version_output = q.run("--version").stdout.strip()
        match = re.fullmatch(r"GoSync (\S+) \(commit (?:[0-9a-f]{40}|unknown)\)", version_output)
        if not match:
            raise AssertionError(f"unexpected executable version output: {version_output!r}")
        version_label = match[1]
        q.configure(receive_mode="automatic")
        q.start("a")
        q.start("b")
        q.command("a", "add-peer", f"127.0.0.1:{q.ports['b']}", "--json")
        source = q.root / "ui-source"
        source.mkdir()
        pids = {name: process.pid for name, process in q.processes.items()}

        sender = terminal("a")
        sender.wait("Temporary folder transfers")
        version_visible(sender, "home", "Temporary folder transfers")
        for columns, rows in ((80, 26), (48, 20), (110, 44)):
            boundary = sender.resize(columns, rows)
            version_visible(sender, "resized home", "Temporary folder transfers",
                            boundary, f"{columns}x{rows}")
        sender.send("n")
        sender.wait("Choose a source folder")
        sender.folder(source)
        sender.wait("Select receiving computers")
        sender.send(" ")
        sender.send("\r")
        sender.wait("Review transfer")
        sender.send("\r")
        q.check("PTY wizard creates exactly one session after review",
                lambda: len(q.snapshot("a")["sessions"]) == 1)
        session = q.snapshot("a")["sessions"][0]["id"]
        q.check("sender-only PTY flow assigns an automatic receiver destination",
                lambda: bool((q.session("b", session) or {}).get("folder")))
        destination = Path(q.session("b", session)["folder"])
        q.check("automatic destination belongs to the receiver's private inbox",
                lambda: destination.parent == q.receive_folders["b"] and destination.is_dir())
        (source / "first.bin").write_bytes(os.urandom(128 * 1024))
        q.check("PTY-created session transfers real payload without opening any receiver UI",
                lambda: identical(source / "first.bin", destination / "first.bin"))
        sender.wait("Payload received:")
        version_visible(sender, "sending detail", "Session:")
        for columns, rows in ((80, 26), (48, 20), (110, 44)):
            boundary = sender.resize(columns, rows)
            version_visible(sender, "resized sending detail", "Session:",
                            boundary, f"{columns}x{rows}")
        # Monitoring on the receiver is optional and happens only after files
        # already arrived. No receiver acceptance command or picker is used.
        receiver = terminal("b", "--session", session)
        receiver.wait("Payload received:")
        version_visible(receiver, "receiving detail", "Session:")

        sender.detach()
        q.check("q detaches UI and leaves daemon PIDs unchanged",
                lambda: q.pids_unchanged(pids))
        (source / "after-ui-quit.bin").write_bytes(os.urandom(128 * 1024))
        q.check("a new file transfers after sender UI quits",
                lambda: identical(source / "after-ui-quit.bin", destination / "after-ui-quit.bin"))
        # Real subprocess signals exercise the race between context cancellation
        # and the terminal event loop. Previously the CLI and Bubble Tea both
        # handled these signals, intermittently deadlocking shutdown.
        for index in range(24):
            interrupted = terminal("a", *(["--new"] if index % 2 else []), capture_stderr=True)
            interrupted.wait("Connected")
            if index % 2:
                interrupted.wait("Choose a source folder")
            interrupted.process.send_signal(signal.SIGTERM if index % 3 else signal.SIGINT)
            deadline = time.monotonic() + 4
            while interrupted.process.poll() is None and time.monotonic() < deadline:
                interrupted.drain(.025)
            code = interrupted.process.wait(timeout=.1)
            interrupted.drain(.05)
            diagnostic = interrupted.stderr_path.read_text()
            if code not in (0, 1) or (code == 1 and "context canceled" not in diagnostic):
                raise AssertionError(f"signal-detached terminal {index} exited unexpectedly: {code}; "
                                     f"stderr: {diagnostic[-2000:]!r}; "
                                     f"terminal output: {interrupted.text()[-2000:]!r}")
        q.check("24 repeated SIGTERM/SIGINT terminal shutdowns preserve daemon PIDs",
                lambda: q.pids_unchanged(pids))
        (source / "after-signals.bin").write_bytes(os.urandom(128 * 1024))
        q.check("another file transfers after repeated signal detachment",
                lambda: identical(source / "after-signals.bin", destination / "after-signals.bin"))
        sender = terminal("a", "--session", session)
        sender.wait("Finish and verify")
        sender.send("f")
        sender.wait("Finish and verify this session?")
        sender.send("\r")
        q.check("PTY Finish verifies and completes both peers",
                lambda: all(q.session(name, session)["state"] == "complete" for name in "ab"))
        receiver.detach("\x03")
        q.check("Ctrl+C detaches UI and leaves daemon PIDs unchanged",
                lambda: q.pids_unchanged(pids))

        fresh = terminal("a", "--new")
        fresh.wait("Choose a source folder")
        fresh.send("\x1b")
        fresh.drain(1)
        fresh.detach()
        q.check("canceling folder selection creates no session",
                lambda: len(q.snapshot("a")["sessions"]) == 1)
    except BaseException as caught:
        error = caught
        raise
    finally:
        for item in terminals:
            try:
                item.close()
            except BaseException as caught:
                cleanup_errors.append(str(caught))
        if cleanup_errors and error is None:
            error = AssertionError("Terminal cleanup: " + "; ".join(cleanup_errors))
        q.finish(error)
        report_path = q.root / "results.json"
        report = json.loads(report_path.read_text())
        report["scope"] = (
            "Two native mutual-TLS loopback peers, real Bubble Tea clients on "
            "pseudoterminals, sender-only creation with automatic receiving in "
            "private inboxes, permanent jobs plus temporary transfers. "
            "Executable version matched on home and detail PTY output and "
            "re-emitted on real SIGWINCH resize/repaint; exact footer cell "
            "placement is covered separately by Go presentation unit tests. "
            "No GUI or physical LAN qualification.")
        report["executable_version"] = version_output
        report["tui_version_label"] = version_label
        report_path.write_text(json.dumps(report, indent=2) + "\n")
        if cleanup_errors:
            raise AssertionError("; ".join(cleanup_errors))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", help="Use an already-built native gosync binary")
    args = parser.parse_args()
    exercise(Qualification(args.binary))


if __name__ == "__main__":
    main()
