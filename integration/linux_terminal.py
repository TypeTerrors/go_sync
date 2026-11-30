#!/usr/bin/env python3
"""Opt-in native Ubuntu tray → GNOME Terminal smoke test.

Run with /usr/bin/python3 in a logged-in GNOME desktop session, after building
the desktop bundle. Activates only this test tray's real D-Bus menu; uses
private preferences and disposable mTLS peers, never installed user services.
This verifies native launcher behavior, not pixel appearance or mouse input.
"""
import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import signal
import subprocess
import time

from gi.repository import Gio, GLib

from sessions import Qualification, digest


class TrayMenu:
    def __init__(self, process):
        self.process = process
        self.bus = Gio.bus_get_sync(Gio.BusType.SESSION, None)
        self.name = f"org.kde.StatusNotifierItem-{process.pid}-1"

    def call(self, method, parameters):
        return self.bus.call_sync(self.name, "/StatusNotifierItem/menu",
                                  "com.canonical.dbusmenu", method, parameters,
                                  None, Gio.DBusCallFlags.NONE, 3000, None).unpack()

    def items(self):
        if self.process.poll() is not None:
            raise AssertionError("owned tray exited before menu activation")
        try:
            # Require the kernel-reported D-Bus owner to be our child process.
            owner = self.bus.call_sync(
                "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus",
                "GetConnectionUnixProcessID", GLib.Variant("(s)", (self.name,)),
                None, Gio.DBusCallFlags.NONE, 3000, None).unpack()[0]
            if owner != self.process.pid:
                raise AssertionError("tray D-Bus name belongs to another process")
            _, layout = self.call("GetLayout", GLib.Variant("(iias)", (0, -1, [])))
        except GLib.Error:
            return {}
        items = {}

        def walk(node):
            identifier, properties, children = node
            if properties.get("visible", True) and properties.get("enabled", True):
                items[properties.get("label", "")] = identifier
            for child in children:
                walk(child)

        walk(layout)
        return items

    def activate(self, label):
        identifier = self.items()[label]
        self.call("Event", GLib.Variant("(isvu)",
                                       (identifier, "clicked", GLib.Variant("i", 0), 0)))


def command_line(pid):
    try:
        return Path(f"/proc/{pid}/cmdline").read_bytes().rstrip(b"\0").decode().split("\0")
    except (OSError, UnicodeError):
        return []


def find_terminal_child(args):
    for candidate in Path("/proc").iterdir():
        if candidate.name.isdigit() and command_line(candidate.name) == args:
            return int(candidate.name)
    return None


def live_terminal(pid):
    try:
        tty = os.readlink(f"/proc/{pid}/fd/0")
        parent = int(Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()[1])
        parent_args = command_line(parent)
        return tty.startswith("/dev/pts/") and any("gnome-terminal-server" in arg for arg in parent_args)
    except (OSError, ValueError):
        return False


class NativeTerminal:
    """Read and focus only the native terminal containing our unique test path."""
    def __init__(self, pid, marker, excluded=()):
        self.pid, self.marker, self.match = pid, marker, None
        self.excluded = excluded
        parent = int(Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()[1])
        session = Gio.bus_get_sync(Gio.BusType.SESSION, None)
        address = session.call_sync("org.a11y.Bus", "/org/a11y/bus", "org.a11y.Bus", "GetAddress",
                                    None, None, Gio.DBusCallFlags.NONE, 3000, None).unpack()[0]
        self.bus = Gio.DBusConnection.new_for_address_sync(
            address, Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT |
            Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION, None, None)
        self.names = []
        names = self.bus.call_sync("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus",
                                   "ListNames", None, None, 0, 3000, None).unpack()[0]
        for name in names:
            try:
                owner = self.bus.call_sync("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus",
                                           "GetConnectionUnixProcessID", GLib.Variant("(s)", (name,)),
                                           None, 0, 3000, None).unpack()[0]
            except GLib.Error:
                continue
            if owner == parent:
                self.names.append(name)

    def call(self, name, path, interface, method, args=None):
        return self.bus.call_sync(name, path, "org.a11y.atspi." + interface,
                                  method, args, None, 0, 2000, None).unpack()

    def screen(self):
        self.match = None
        found = []

        def visit(name, path, ancestors):
            try:
                text = self.call(name, path, "Text", "GetText", GLib.Variant("(ii)", (0, -1)))[0]
                if ((name, path) not in self.excluded and "GoSync · Transfer Manager" in text
                        and (self.marker is None or self.marker in text)):
                    found.append((name, path, ancestors, text))
            except GLib.Error:
                pass
            try:
                for child in self.call(name, path, "Accessible", "GetChildren")[0]:
                    if child[0] == name:
                        visit(name, child[1], ancestors + [path])
            except GLib.Error:
                pass

        for name in self.names:
            visit(name, "/org/a11y/atspi/accessible/root", [])
        if len(found) != 1:
            return ""
        self.match = found[0]
        return self.match[3]

    def key(self, symbol):
        if not self.screen():
            raise AssertionError("cannot uniquely identify the owned terminal screen")
        name, path, ancestors, _ = self.match
        if not self.call(name, path, "Component", "GrabFocus")[0]:
            raise AssertionError("owned terminal refused native keyboard focus")
        focused = self.call(name, path, "Accessible", "GetState")[0][0] & (1 << 12)
        active = any(self.call(name, ancestor, "Accessible", "GetState")[0][0] & (1 << 1)
                     for ancestor in ancestors)
        if not focused or not active:
            raise AssertionError("refusing keyboard injection: owned terminal is not focused and active")
        self.bus.call_sync("org.a11y.atspi.Registry", "/org/a11y/atspi/registry/deviceeventcontroller",
                           "org.a11y.atspi.DeviceEventController", "GenerateKeyboardEvent",
                           GLib.Variant("(isu)", (symbol, "", 3)), None, 0, 3000, None)


def existing_terminal_objects():
    """Exclude all pre-existing terminal widgets, without reading their text."""
    session = Gio.bus_get_sync(Gio.BusType.SESSION, None)
    address = session.call_sync("org.a11y.Bus", "/org/a11y/bus", "org.a11y.Bus", "GetAddress",
                                None, None, 0, 3000, None).unpack()[0]
    bus = Gio.DBusConnection.new_for_address_sync(
        address, Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT |
        Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION, None, None)
    names = bus.call_sync("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus",
                          "ListNames", None, None, 0, 3000, None).unpack()[0]
    seen = set()

    def visit(name, path):
        if (name, path) in seen:
            return
        seen.add((name, path))
        try:
            children = bus.call_sync(name, path, "org.a11y.atspi.Accessible", "GetChildren",
                                     None, None, 0, 2000, None).unpack()[0]
            for child in children:
                if child[0] == name:
                    visit(*child)
        except GLib.Error:
            pass

    for name in names:
        try:
            pid = bus.call_sync("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus",
                                "GetConnectionUnixProcessID", GLib.Variant("(s)", (name,)),
                                None, 0, 3000, None).unpack()[0]
            if any("gnome-terminal-server" in arg for arg in command_line(pid)):
                visit(name, "/org/a11y/atspi/accessible/root")
        except GLib.Error:
            continue
    return seen


def connected_to_daemon(pid, state):
    # The client and its accepted server socket have paired kernel inode IDs.
    # This checks a live API connection, not merely a matching command line.
    lines = subprocess.run(["ss", "-xnpH"], capture_output=True, text=True, check=True).stdout.splitlines()
    clients = [line.split() for line in lines if f"pid={pid}," in line]
    socket = str(state / "control/daemon.sock")
    for client in clients:
        if len(client) < 8:
            continue
        for line in lines:
            server = line.split()
            if len(server) >= 8 and server[4] == socket and server[5] == client[7] and server[7] == client[5]:
                return True
    return False


def service_snapshot():
    result = subprocess.run(
        ["systemctl", "--user", "show", "gosync.service",
         "--property=MainPID,ActiveState,UnitFileState,LoadState,FragmentPath"],
        capture_output=True, text=True, check=True)
    return result.stdout


def exercise(q, tray_binary):
    error, tray, terminals = None, None, []
    before_service = service_snapshot()
    q.scope = (
        "Real Ubuntu tray D-Bus menu actions launch GNOME Terminal Manager and New Transfer "
        "clients, with verified native PTYs, accessible screen text, ordinary Escape/q input, "
        "and live connections to disposable mTLS daemons. "
        "Private desktop preferences; installed service inspected read-only. No pixel or mouse "
        "verification. Loopback functional test, not a LAN benchmark.")
    try:
        q.configure(receive_mode="automatic")
        for name in "ab":
            q.start(name)
        pids = {name: process.pid for name, process in q.processes.items()}
        q.peer_ids["b"] = q.snapshot("b")["device"]["id"]
        q.command("a", "add-peer", f"127.0.0.1:{q.ports['b']}", "--json")
        source = q.root / "source"
        source.mkdir()
        session = q.create(source, "b")
        q.check("receiver starts automatically before any tray or terminal opens",
                lambda: bool((q.session("b", session) or {}).get("folder")))
        destination = Path(q.session("b", session)["folder"])
        if not destination.is_relative_to(q.receive_folders["b"]):
            raise AssertionError("automatic destination escaped the private incoming folder")
        payload = os.urandom(128 * 1024 + 7)
        (source / "before-tray.bin").write_bytes(payload)
        q.check("test session transfers before tray opens",
                lambda: q.exact(destination / "before-tray.bin", payload))

        config, cache = q.root / "desktop-config", q.root / "desktop-cache"
        for directory in (config / "gosync", cache):
            directory.mkdir(parents=True, mode=0o700)
        state = q.root / "a/state"
        profile = {"sync-folder": str(q.root / "a/permanent"), "state-dir": str(state),
                   "receive-folder": str(q.receive_folders["a"]), "receive-mode": "automatic",
                   "folder-id": "session-qualification", "port": q.ports["a"], "no-mdns": True}
        for key, name in (("tls-ca", "ca.pem"), ("tls-cert", "peer.pem"), ("tls-key", "peer-key.pem")):
            profile[key] = str(q.root / "a/identity" / name)
        (config / "gosync/default.json").write_text(json.dumps(profile))
        env = dict(os.environ, XDG_CONFIG_HOME=str(config), XDG_CACHE_HOME=str(cache))
        with (q.root / "tray.log").open("wb") as log:
            tray = subprocess.Popen([str(tray_binary)], env=env, stdout=log, stderr=subprocess.STDOUT,
                                    stdin=subprocess.DEVNULL, start_new_session=True)
        menu = TrayMenu(tray)
        q.check("owned real tray publishes Transfer Manager and New Transfer menu items",
                lambda: all(label in menu.items() for label in ("Transfer Manager…", "New Transfer…")))
        # Config discovery is asynchronous; wait for its persisted selection.
        q.check("isolated tray selects only the disposable profile",
                lambda: json.loads((config / "gosync/desktop.json").read_text())["config"]
                == str(config / "gosync/default.json"))
        for label, extra in (("Transfer Manager…", []), ("New Transfer…", ["--new"])):
            args = [str(q.binary), "tui", "--state-dir", str(state), *extra]
            if find_terminal_child(args):
                raise AssertionError("test TUI already exists before menu activation")
            excluded = existing_terminal_objects()
            menu.activate(label)
            q.check(label + " starts the exact bundled CLI and selected state",
                    lambda: find_terminal_child(args) is not None)
            pid = find_terminal_child(args)
            terminals.append((pid, args))
            q.check(label + " runs in an actual GNOME Terminal PTY", lambda: live_terminal(pid))
            q.check(label + " connects to the intended live daemon", lambda: connected_to_daemon(pid, state))
            # New Transfer starts in the user's home, which the picker reads
            # without changing it. Never capture that directory listing. The
            # accessible terminal must still be unique within the proven native
            # terminal parent; ambiguous matches refuse all keyboard input.
            native = NativeTerminal(pid, None if extra else q.root.name, excluded)
            expected = "Choose a source folder" if extra else "Temporary folder transfers"
            q.check(label + " renders the connected native screen",
                    lambda: expected in native.screen() and "Connected" in native.screen())
            if extra:
                native.key(0xff1b)  # Escape: leave the picker without creating a session.
                q.check("Escape returns the native wizard to the transfer overview",
                        lambda: "Temporary folder transfers" in native.screen())
                native.marker = q.root.name
            (q.root / f"native-terminal-{pid}.txt").write_text(native.screen())
            native.key(ord("q"))
            q.check(label + " exits independently", lambda: command_line(pid) != args)
            q.check(label + " leaves both daemon PIDs unchanged", lambda: q.pids_unchanged(pids))

        menu.activate("Quit Tray · keep syncing")
        q.check("Quit Tray exits normally", lambda: tray.poll() == 0)
        q.check("Quit Tray leaves both daemon PIDs unchanged", lambda: q.pids_unchanged(pids))
        (source / "after-tray.bin").write_bytes(os.urandom(128 * 1024 + 11))
        q.check("another file transfers after terminal and tray exit",
                lambda: (destination / "after-tray.bin").exists()
                and digest(source / "after-tray.bin") == digest(destination / "after-tray.bin"))
        q.command("a", "finish", session)
        q.check("session finishes with verified receipts after UI detachment",
                lambda: all(q.session(name, session)["state"] == "complete" for name in "ab"))
        q.check("installed user service state remains unchanged", lambda: service_snapshot() == before_service)
    except BaseException as caught:
        error = caught
        raise
    finally:
        for pid, args in terminals:
            if command_line(pid) == args:
                try:
                    os.kill(pid, signal.SIGTERM)
                except ProcessLookupError:
                    continue
                deadline = time.monotonic() + 4
                while command_line(pid) == args and time.monotonic() < deadline:
                    time.sleep(.05)
                if command_line(pid) == args:
                    try:
                        os.kill(pid, signal.SIGKILL)
                    except ProcessLookupError:
                        pass
                    if error is None:
                        error = AssertionError("owned terminal required forced cleanup")
        if tray is not None and tray.poll() is None:
            tray.terminate()
            try:
                tray.wait(timeout=10)
            except subprocess.TimeoutExpired:
                tray.kill()
                tray.wait(timeout=5)
        q.finish(error)
        report_path = q.root / "results.json"
        report = json.loads(report_path.read_text())
        report["all_owned_ui_processes_stopped"] = (
            (tray is None or tray.poll() is not None)
            and all(command_line(pid) != args for pid, args in terminals))
        report["passed"] = report["passed"] and report["all_owned_ui_processes_stopped"]
        report_path.write_text(json.dumps(report, indent=2) + "\n")
        if error is not None:
            raise error
        if not report["passed"]:
            raise AssertionError("owned desktop processes were not completely cleaned up")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle", required=True, type=Path,
                        help="Native desktop bundle's bin directory, containing gosync and gosync-desktop")
    args = parser.parse_args()
    if platform.system() != "Linux" or not os.environ.get("DISPLAY") or not os.environ.get("DBUS_SESSION_BUS_ADDRESS"):
        parser.error("requires a logged-in Linux desktop session with DISPLAY and session D-Bus")
    if not shutil.which("gnome-terminal"):
        parser.error("GNOME Terminal is required for this native launcher test")
    bundle = args.bundle.resolve()
    exercise(Qualification(bundle / "gosync"), bundle / "gosync-desktop")


if __name__ == "__main__":
    main()
