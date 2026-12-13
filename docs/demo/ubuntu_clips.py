"""Live GTK, StatusNotifier, native windows and cursor on a private Ubuntu desktop."""

import argparse
import ctypes as ct
import json
import os
import re
import signal
from contextlib import contextmanager
import subprocess
import sys
import time
from pathlib import Path

import gi

gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
gi.require_version("Atspi", "2.0")
from gi.repository import Atspi, Gdk
from PIL import Image

from clips import Clip, BG, REPO

# linux_terminal imports integration/sessions.py. Keep it ahead of the
# historical demo script with the same name on a direct script launch.
sys.path.insert(0, str(REPO / "integration"))
from linux_desktop import isolated, x, key, click, point, write, find, locate, nodes, choose_directory
from peer_lab import Lab, MIB, until
from linux_terminal import TrayMenu


class Pointer(ct.Structure):
    _fields_ = (
        [(n, ct.c_short) for n in ("x", "y")]
        + [(n, ct.c_ushort) for n in ("width", "height", "xhot", "yhot")]
        + [("serial", ct.c_ulong), ("pixels", ct.POINTER(ct.c_ulong))]
    )


def screenshot():
    """Capture complete X11 content and the real XFixes pointer (absent from root pixmaps)."""
    root = Gdk.get_default_root_window()
    pb = Gdk.pixbuf_get_from_window(root, 0, 0, root.get_width(), root.get_height())
    im = Image.frombytes(
        "RGB", (pb.get_width(), pb.get_height()), bytes(pb.get_pixels()), "raw", "RGB", pb.get_rowstride(), 1
    )
    lib = ct.CDLL("libX11.so.6")
    lib.XOpenDisplay.argtypes = [ct.c_char_p]
    lib.XOpenDisplay.restype = ct.c_void_p
    lib.XFree.argtypes = [ct.c_void_p]
    lib.XCloseDisplay.argtypes = [ct.c_void_p]
    fixes = ct.CDLL("libXfixes.so.3")
    fixes.XFixesGetCursorImage.argtypes = [ct.c_void_p]
    fixes.XFixesGetCursorImage.restype = ct.POINTER(Pointer)
    display = lib.XOpenDisplay(None)
    assert display
    ptr = fixes.XFixesGetCursorImage(display)
    p = ptr.contents
    raw = b"".join((v & 0xFFFFFFFF).to_bytes(4, "little") for v in p.pixels[: p.width * p.height])
    cursor = Image.frombytes("RGBA", (p.width, p.height), raw, "raw", "BGRA")
    im.paste(cursor, (p.x - p.xhot, p.y - p.yhot), cursor)
    lib.XFree(ptr)
    lib.XCloseDisplay(display)
    return im


def active():
    return subprocess.run(
        ["xdotool", "getactivewindow", "getwindowname"], capture_output=True, text=True
    ).stdout.strip()


def geometry(window=None):
    window = window or x("getactivewindow")
    data = subprocess.check_output(["xwininfo", "-id", window], text=True)
    return tuple(
        int(re.search(field + r":\s+(-?\d+)", data).group(1))
        for field in ("Absolute upper-left X", "Absolute upper-left Y", "Width", "Height")
    )


def crop(view="window"):
    time.sleep(0.22)
    im = screenshot()
    if view == "menu":
        return im.crop((im.width - 454, 0, im.width, 648))
    if view == "submenu":
        return im.crop((im.width - 736, 0, im.width, 690))
    if view == "panel":
        return im.crop((im.width - 600, 0, im.width, 200))
    if isinstance(view, tuple):
        return im.crop(view)
    x0, y0, w, h = geometry()
    assert w > 140 and h > 50 and x0 >= -20 and y0 >= -20, (active(), x0, y0, w, h)
    if view == "dialog":
        pad = 20 if any(v in active() for v in ("Choose a download", "private invitation")) else 0
        return im.crop((x0, max(0, y0 - pad), x0 + w, y0 + h))
    return im.crop((max(0, x0 - 12), max(0, y0 - 32), min(im.width, x0 + w + 12), min(im.height, y0 + h + 12)))


class Native(Clip):
    def __init__(self, topic, title, prerequisite="", size=(928, 708)):
        super().__init__("/usr/bin/gosync", topic, title, variant="ubuntu", prerequisite=prerequisite)
        self.size = size

    def add(self, label, caption, view="window", ms=None):
        self.stage(label, caption, [crop(view)], ms)

    def finish(self, result, poster=-1):
        for f in self.frames:
            original = f[0]
            fitted = original.copy()
            fitted.thumbnail(self.size, Image.Resampling.LANCZOS)
            canvas = Image.new("RGB", self.size, BG)
            canvas.paste(fitted, ((canvas.width - fitted.width) // 2, (canvas.height - fitted.height) // 2))
            f[0] = canvas
        super().finish(result, poster=poster)


def coords(node):
    r = node.get_component_iface().get_extents(Atspi.CoordType.SCREEN)
    return r.x, r.y, r.width, r.height


def panel_button():
    slots = set()
    for n in nodes():
        role = n.get_role_name()
        if role in ("push button", "filler"):
            a, b, w, h = coords(n)
            if a > 1250 and 0 <= b < 32 and w > 8 and h > 8:
                if role == "push button":
                    return a + w // 2, b + h // 2
                if w == 37 and h == 36 and b == 0:
                    slots.add((a + w // 2, b + h // 2))
    # At login the Xfce wrapper may expose only its container to AT-SPI.
    # This fixture has a single-icon tray. Confirm the installed D-Bus owner
    # and the exact occupied slot before opening it.
    if len(slots) == 1 and exported_menu():
        return slots.pop()


def panel():
    a, b = until("tray indicator", panel_button)
    x("mousemove", a, b)
    time.sleep(0.1)
    x("click", 3)
    time.sleep(0.4)


def pointer(a, b):
    x("mousemove", int(a), int(b))
    time.sleep(0.22)


def inspect():
    for node in nodes():
        try:
            if node.get_role_name() in (
                "table cell",
                "push button",
                "menu item",
                "label",
                "check menu item",
                "check box",
                "menu",
                "frame",
                "dialog",
                "toggle button",
            ):
                a, b, w, h = coords(node)
                if w > 0 and a >= 0 and b >= 0:
                    print(node.get_role_name(), node.get_name()[:60], a, b, w, h)
        except Exception:
            pass
    screenshot().save("screen.png")


def cli(*args):
    return json.loads(subprocess.check_output(["gosync", *args], text=True))


def status():
    return cli("peer", "status")


def must_be_guest():
    isolated()
    if (
        os.environ.get("GOSYNC_DISPOSABLE_GUEST") != "1"
        or os.uname().nodename != "mirror"
        or subprocess.check_output(["systemd-detect-virt", "--vm"], text=True).strip() != "kvm"
        or Path.home().name not in ("tester", "studio")
    ):
        raise RuntimeError("requires the disposable Ubuntu recording guest")


def exported_menu():
    from gi.repository import GLib

    expected = Path("/usr/bin/gosync-desktop").resolve(strict=True)
    raw = subprocess.check_output(["busctl", "--user", "--no-pager", "list"], text=True)
    entries = [
        l.split() for l in raw.splitlines() if l.startswith("org.kde.StatusNotifierItem-") and "gosync-desktop" in l
    ]
    if len(entries) != 1:
        return None
    pid = int(entries[0][1])

    class OwnedTray:
        def __init__(self, pid):
            self.pid = pid

        def poll(self):
            try:
                p = Path("/proc") / str(self.pid)
                if p.stat().st_uid == os.getuid() and (p / "exe").resolve(strict=True) == expected:
                    return None
            except OSError:
                pass
            return 1

    m = TrayMenu(OwnedTray(pid))
    if not m.items(True):
        return None
    _, layout = m.call("GetLayout", GLib.Variant("(iias)", (0, -1, [])))
    return [props.get("label", "") for identifier, props, kids in layout[2] if props.get("visible", True)]


def menu_windows():
    try:
        windows = x("search", "--onlyvisible", "--name", "^wrapper-2.0$").splitlines()
        return sorted((g for g in (geometry(w) for w in windows) if g[2] > 120 and g[3] > 40), key=lambda g: -g[2])
    except subprocess.CalledProcessError:
        return []


def hover(name):
    items = until("GoSync menu", exported_menu)
    assert name in items, items
    win = until("displayed Xfce indicator menu", menu_windows)[0]
    a, b, w, h = win
    # The panel uses its theme's uniform row height and one-pixel separators.
    row = (h - items.count("") - 8) // (len(items) - items.count(""))
    assert 20 <= row <= 42, (items, win)
    y = b + 4 + sum(row if item else 1 for item in items[: items.index(name)]) + row // 2
    pointer(a + min(w - 20, 152), y)
    return y


def reveal(c, item, caption, first="Open the GoSync indicator in the top panel."):
    if not menu_windows():
        panel()
    c.add("Tray", first, "menu")
    hover(item)
    c.add("Point", caption, "menu")


def select(name=None):
    x("click", 1)
    time.sleep(0.32)
    if name:
        until("window " + name, lambda: name in active())
        time.sleep(0.35)


def tty_text():
    for n in nodes():
        if n.get_role_name() == "terminal":
            return Atspi.Text.get_text(n, 0, -1)
    return ""


def tty(term):
    return until("GNOME Terminal contains " + term, lambda: term in tty_text())


def close_terminal():
    if "Terminal" in active():
        key("ctrl+c")
        time.sleep(0.35)


def open_indicator():
    subprocess.run(["gtk-launch", "gosync-desktop"], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    until("app indicator", exported_menu)
    until("tray on panel", panel_button)
    time.sleep(0.6)


def idle():
    if menu_windows():
        key("Escape")
    close_terminal()
    if not exported_menu():
        open_indicator()
    until("host attached", lambda: any("This device" in i for i in exported_menu() or []))
    return status()


def terminal_connection(c, before):
    key("F2")
    tty("Folder Transfers")
    c.add("F2", "Open the terminal menu to find Settings.")
    key("4")
    tty("This device")
    c.add("4", "Open Settings and check the device name.")
    key("Up")
    key("Up")
    tty("Check who can connect")
    c.add("↑ × 2", "Highlight Connection details.")
    key("Return")
    tty("PID " + str(before["pid"]))
    c.add("Enter", "Confirm the original process ID in Connection details.")


def search_tray():
    before = idle()
    c = Native("E02", "Open Downloads from the Ubuntu tray", size=(904, 654))
    reveal(c, "Search & Download…", "Select Search & Download. Keep the current peer running.")
    select("Terminal")
    tty("Search or paste")
    c.add("Click", "The selected peer opens in GNOME Terminal with search focused.")
    write("coast")
    tty("coast")
    c.add("Type", "Begin a search without clicking into the input field.")
    terminal_connection(c, before)
    assert status()["pid"] == before["pid"]
    c.finish("The terminal attached to the host that was already running behind the tray.", poster=2)
    close_terminal()


@contextmanager
def linked(size=24 * MIB, delay=0.002):
    """A real additional device receives a one-use identity inside the guest."""
    with Lab("/usr/bin/gosync", size=size, delay=delay) as lab:
        lab.setup(["Studio"])
        # Keep the simulated device identity stable between takes. Only one
        # instance of this local recording fixture may run at a time.
        must_be_guest()
        store = Path.home() / ".cache" / "recording-identities"
        store.mkdir(mode=0o700, parents=True, exist_ok=True)
        invitation = store / status()["group"]
        if not invitation.exists():
            subprocess.run(
                ["gosync", "downloads", "invite", "--name", "Studio", "--out", invitation],
                check=True,
                capture_output=True,
            )
        lab.run("Studio", "downloads", "join", "--identity", invitation)
        lab.reservations.pop("Studio").close()
        lab.downloads(
            "Studio",
            "start",
            "--port",
            str(lab.ports["Studio"]),
            "--no-mdns",
            "--no-dht",
            "--name",
            "Studio",
            "--peers",
            "127.0.0.1:" + str(status()["port"]),
        )
        device = lab.downloads("Studio", "list")["device"]["id"]
        until(
            "paired peer",
            lambda: any(p["online"] and p["id"] == device for p in status()["downloads"].get("peers", [])),
        )
        yield lab


def job_for(job, minimum=0, state=None):
    snap = cli("downloads", "list")
    for j in snap["jobs"]:
        if j["id"] == job and (not state or j["state"] == state):
            p = next(p for p in j["progress"] if p["id"] == snap["device"]["id"])
            if p["verified_bytes"] >= minimum:
                return j


def verify_pair(lab, job):
    from hashlib import sha256

    lab.feed.limit = lab.feed.size
    lab.verify(job, "Studio")
    result = until("verified local copy", lambda: job_for(job, state="complete"))
    assert sha256(Path(result["path"]).read_bytes()).hexdigest() == lab.feed.digest()
    assert sum(lab.feed.hits.values()) == 1
    return result


def quit_tray():
    before = idle()
    with linked() as lab:
        lab.feed.limit = 5 * MIB
        job = cli("downloads", "add", lab.feed.url("Moonlight"))["id"]
        until("receiving peer", lambda: lab.job("Studio", job, minimum=3 * MIB))
        until("live tray count", lambda: any("1 downloading" in s for s in exported_menu()))
        c = Native("E23", "Quit the tray and keep a transfer running", size=(904, 660))
        reveal(
            c,
            "Quit Tray · keep peer running",
            "Choose Quit Tray. Stop GoSync would interrupt the transfer.",
            "Look for the active download in the top panel.",
        )
        select()
        until("tray closed", lambda: exported_menu() is None)
        lab.feed.limit = 16 * MIB
        until("progress after closing the tray", lambda: lab.job("Studio", job, minimum=14 * MIB))
        subprocess.run(["gnome-terminal", "--", "gosync", "--mode=terminal"], check=True)
        tty("Moonlight")
        key("Escape", "3")
        tty("Studio")
        c.add("Reopen", "Run gosync --mode=terminal. The same job has progressed.")
        verify_pair(lab, job)
        tty("All copies ready")
        c.add("Ready", "Both peers finish verification while the tray is closed.")
        terminal_connection(c, before)
        assert status()["pid"] == before["pid"]
        c.finish(
            "Closing the tray left the host running. The same job reached both devices and their files match.",
            poster=1,
        )
        close_terminal()
    open_indicator()


def wait_window(title):
    until(title, lambda: title in active())
    time.sleep(0.45)


def terminal(*args):
    subprocess.run(["gnome-terminal", "--", *args], check=True)
    wait_window("Terminal")
    a, b, w, h = geometry()
    pointer(a + w - 18, b + 14)


def new_shell():
    terminal("env", "PS1=~/ $ ", "HISTFILE=/dev/null", "bash", "--norc", "--noprofile", "-i")
    tty("~/ $")


def command(c, cmd, caption, wait=None, *, run=True, label=None):
    write(cmd)
    if run:
        key("Return")
    if wait:
        tty(wait)
    c.add(label or ("Run" if run else "Type"), caption)
    c.steps[-1]["command"] = cmd


def leave_tray():
    if exported_menu():
        if not menu_windows():
            panel()
        hover("Quit Tray · keep peer running")
        select()
        until("tray closed", lambda: exported_menu() is None)
        time.sleep(0.45)


def show_menu(item, window):
    if not menu_windows():
        panel()
    hover(item)
    select(window)


def dashboard():
    before = idle()
    with linked(size=40 * MIB, delay=0.009) as lab:
        c = Native("E01", "Open the Ubuntu dashboard", size=(820, 804))
        reveal(c, "Open Dashboard", "Choose Open Dashboard to read the current rates.")
        select("Dashboard")
        until("idle", lambda: find("Peer ready"))
        c.add("Click", "Start with an idle peer. Check its name and trust mode.")
        lab.feed.limit = 19 * MIB
        job = cli("downloads", "add", lab.feed.url("Harbor"))["id"]
        until("reading", lambda: lab.job("Studio", job, minimum=7 * MIB))
        until("active", lambda: find("Transferring"))
        c.add("Watch", "A new download changes the icon, count and traffic graph.")
        lab.feed.limit = 31 * MIB
        until("fresh rates", lambda: lab.job("Studio", job, minimum=26 * MIB))
        c.add("Rates", "Read incoming and outgoing data separately.")
        verify_pair(lab, job)
        until("idle", lambda: find("Peer ready"))
        c.add("Idle", "Check Activity for individual copies when traffic settles.")
        key("Escape")
        assert status()["pid"] == before["pid"]
        c.finish("The dashboard showed live activity, then returned to idle. Both files match.", poster=4)


def desktop_start():
    before = status()
    assert before["running"] and not before["permanent"]["configured"]
    leave_tray()
    c = Native(
        "A04",
        "Start the desktop controls on Ubuntu",
        size=(904, 688),
        prerequisite="After the first launch, select GoSync from Applications or use the desktop flag shown here.",
    )
    new_shell()
    command(c, "gosync --tray", "Start the tray for the selected profile.", run=False)
    key("Return")
    until("icon", panel_button)
    until("ready", lambda: any("Peer ready" in item for item in exported_menu() or []))
    key("ctrl+d")
    time.sleep(0.6)
    panel()
    c.add("Tray", "Open the new indicator. Read the device name and status.", "menu")
    hover("Settings…")
    c.add("Point", "Open Settings to inspect this profile.", "menu")
    select("Settings")
    locate("Download Destinations…")
    c.add("Click", "The live peer already works with no permanent sync folder.")
    point("View Activity")
    c.add("Inspect", "Select View Activity to check the current peer and transfers.")
    select("Activity")
    c.add("Activity", "The Activity window can monitor downloads on its own.")
    assert status()["pid"] == before["pid"]
    key("Escape")
    if "Settings" in active():
        key("Escape")
    c.finish("Desktop mode attached to the same peer. A sync folder is optional.", poster=3)


def install():
    """First boot only. Requires a signed-off local package in the blank guest."""
    must_be_guest()
    assert Path.home().name == "tester" and not (Path.home() / ".config/gosync").exists()
    assert not Path("/usr/bin/gosync").exists()
    assert Path("gosync-desktop-linux-arm64.deb").is_file()
    c = Native(
        "A03",
        "Install the Ubuntu desktop package",
        size=(904, 650),
        prerequisite="Use a verified .deb for your CPU. Launch with gosync --tray for automatic discovery. This example chooses the optional invitation setup. The guest already has a terminal and indicator.",
    )
    new_shell()
    command(
        c,
        "sudo apt install --no-install-recommends -y ./gosync-desktop-linux-arm64.deb",
        "Use the local package for this computer’s architecture.",
        run=False,
    )
    key("Return")
    tty("Setting up gosync-desktop")
    until("shell prompt", lambda: tty_text().strip().endswith("$"))
    c.add("Enter", "Review the package name and wait for setup.")
    command(c, "gosync --version", "Check the installed build before launching it.", "commit ")
    command(c, "gosync --tray --setup", "Open the optional first-launch menu.", run=False)
    key("Return")
    wait_window("This device")
    c.add("Enter", "Choose how this device will receive files on first launch.")
    key("Home", "Down")
    c.add("↓", "Choose Create a group for invitation-only sharing.")
    key("Return")
    until("secure startup", lambda: status().get("group"))
    key("ctrl+d")
    time.sleep(0.5)
    panel()
    c.add("Tray", "Confirm with Enter, then open the indicator at the top right.", "menu")
    key("Escape")
    assert not status()["permanent"]["configured"]
    c.finish("The installed desktop package starts a peer without requiring a permanent sync folder.")


def tab(title):
    click(title, "radio button")


def job_row(name):
    tab("Transfers")
    locate(name, "table cell")
    point(name, "table cell")


def dismiss(title):
    # Some window managers leave the last active (hidden) XID selected.
    for _ in range(3):
        if subprocess.run(
            ["xdotool", "search", "--onlyvisible", "--name", "^" + title + "$"], capture_output=True
        ).returncode:
            return
        if title in active():
            key("Escape")
        time.sleep(0.2)
    raise AssertionError("window still visible " + title)


def activity():
    before = idle()
    with linked(size=56 * MIB, delay=0.006) as lab:
        c = Native("E03", "Read live traffic in Activity", size=(930, 850))
        reveal(c, "Activity…", "Choose Activity to see the last minute of traffic.")
        select("Activity")
        tab("Peers")
        locate("Studio", "table cell")
        c.add("Live", "Check the Live timestamp. Historical readings can be stale.")
        lab.feed.limit = 21 * MIB
        job = cli("downloads", "add", lab.feed.url("Cove"))["id"]
        until("receiving", lambda: lab.job("Studio", job, minimum=16 * MIB))
        until("traffic", lambda: find("Transferring"))
        c.add("Rates", "Watch the receive and send rates while a new job runs.")
        lab.feed.limit = 40 * MIB
        job_row("Cove.bin")
        click("Cove.bin", "table cell")
        until("mirrored", lambda: lab.job("Studio", job, minimum=35 * MIB))
        c.add("Select", "Select a transfer. Teal shows received data and purple shows sent data.")
        verify_pair(lab, job)
        until("idle", lambda: find("Peer ready"))
        c.add("Result", "Read the completion state. The graph keeps its recent history.")
        assert status()["pid"] == before["pid"]
        c.finish("The Activity graph and transfer list updated on the original host. Both files match.", poster=4)
        d = Native("E04", "Identify a paired peer", size=(930, 850))
        d.add("Activity", "Open Activity. Switch from the job list to Peers.")
        point("Peers", "radio button")
        d.add("Point", "Select Peers to list the devices this host has seen.")
        tab("Peers")
        locate("Studio", "table cell")
        d.add("Peers", "Online means the peer is responding. Read its receiving mode.")
        click("Studio", "table cell")
        d.add("Click", "Select Studio to display its trusted identity below the table.")
        lab.downloads("Studio", "stop")
        until("offline", lambda: not any(p["online"] for p in status()["downloads"]["peers"]), timeout=45)
        locate("Offline", "table cell")
        d.add("Offline", "After disconnection, check Last seen and the last known policy.")
        d.finish("Studio changed from online to offline. Its identity stayed selected.", poster=3)
        dismiss("GoSync Activity")


def transfer_link():
    before = idle()
    with linked() as lab:
        lab.feed.limit = 9 * MIB
        job = cli("downloads", "add", lab.feed.url("Glacier"))["id"]
        until("remote chunks", lambda: lab.job("Studio", job, minimum=6 * MIB))
        show_menu("Activity…", "Activity")
        tab("Peers")
        c = Native("E05", "Open a specific download from Activity", size=(930, 850))
        c.add("Activity", "Start in Activity while a download is running.")
        job_row("Glacier.bin")
        c.add("Transfers", "Find the transfer by name and check its local bytes.")
        click("Glacier.bin", "table cell")
        c.add("Select", "Read details for this row before opening it.")
        time.sleep(0.6)
        click("Glacier.bin", "table cell", count=2)
        wait_window("Terminal")
        tty("Glacier.bin")
        tty("Studio")
        c.add("Double-click", "Follow Glacier into its own transfer tree in the terminal.")
        verify_pair(lab, job)
        tty("All copies ready")
        c.add("Ready", "Check the destination and final state for both devices.")
        close_terminal()
        assert status()["pid"] == before["pid"]
        c.finish("The selected download opened in the terminal and both devices verified the file.", poster=2)
        dismiss("GoSync Activity")


def attach_terminal():
    before = idle()
    with linked() as lab:
        lab.feed.limit = 7 * MIB
        job = cli("downloads", "add", lab.feed.url("Islands"))["id"]
        until("remote chunks", lambda: lab.job("Studio", job, minimum=5 * MIB))
        show_menu("Activity…", "Activity")
        job_row("Islands.bin")
        c = Native("A15", "Attach the terminal to a busy tray peer", size=(930, 824))
        c.add("Activity", "In Activity, note the current job and verified size.")
        dismiss("GoSync Activity")
        reveal(
            c,
            "Search & Download…",
            "Choose Search & Download to attach a second interface.",
            "Close Activity and open the indicator. The peer is still busy.",
        )
        select("Terminal")
        tty("Islands.bin")
        c.add("Click", "The same job is active in the terminal.")
        key("Escape", "3")
        lab.feed.limit = 17 * MIB
        until("remote chunks", lambda: lab.job("Studio", job, minimum=15 * MIB))
        tty("Studio")
        c.add("3", "Expand Transfers. The verified byte count has increased.")
        terminal_connection(c, before)
        verify_pair(lab, job)
        assert status()["pid"] == before["pid"]
        c.finish("The tray and terminal shared one job, one peer process and one upstream request.", poster=4)
        close_terminal()


def attach_tray():
    before = idle()
    leave_tray()
    with linked() as lab:
        lab.feed.limit = 8 * MIB
        terminal("gosync", "--mode=terminal")
        tty("Search or paste")
        c = Native("A16", "Open the tray after starting a download", size=(930, 824))
        write(lab.feed.url("Sunset"))
        c.add("Paste", "In terminal mode, enter a direct download link.")
        key("Return")
        tty("Sunset.bin")
        job = next(j for j in status()["downloads"]["jobs"] if j["name"] == "Sunset.bin" and j["state"] != "complete")[
            "id"
        ]
        until("receiver", lambda: lab.job("Studio", job, minimum=6 * MIB))
        c.add("Enter", "Start the download. Leave the terminal running.")
        window = x("getactivewindow")
        x("windowminimize", window)
        open_indicator()
        until("indicator", lambda: any("1 downloading" in s for s in exported_menu()))
        reveal(
            c,
            "Activity…",
            "Choose Activity to inspect the running job.",
            "Launch GoSync from Applications. Open the new tray indicator.",
        )
        select("Activity")
        job_row("Sunset.bin")
        lab.feed.limit = 17 * MIB
        until("more data", lambda: lab.job("Studio", job, minimum=15 * MIB))
        time.sleep(1.1)
        c.add("Transfers", "Find Sunset with more bytes received on the same peer.")
        verify_pair(lab, job)
        until("idle", lambda: find("Peer ready"))
        c.add("Ready", "Both copies have finished. The tray shows the final state.")
        assert status()["pid"] == before["pid"]
        c.finish("The tray joined a running peer without restarting its download.", poster=4)
        dismiss("GoSync Activity")
        x("windowactivate", window)
        wait_window("Terminal")
        close_terminal()


def offer():
    before = idle()
    assert before["downloads"]["device"]["mode"] == "automatic"
    cli("destinations", "mode", "manual")
    try:
        with linked() as lab:
            lab.feed.limit = 8 * MIB
            job = lab.downloads("Studio", "add", lab.feed.url("Tidepool"))["id"]
            until("pending", lambda: job_for(job, state="offered"))
            until("attention", lambda: any("Needs attention" in i for i in exported_menu()))
            c = Native(
                "E06",
                "Review a download that needs attention",
                size=(930, 845),
                prerequisite="This receiver uses Manual. Automatic receivers normally skip this step.",
            )
            reveal(
                c,
                "Activity…",
                "Choose Activity to find the pending item.",
                "Open the indicator when it says Needs attention.",
            )
            select("Activity")
            tab("Attention")
            click("Tidepool.bin", "table cell")
            c.add("Attention", "Select the pending offer and check the file name.")
            time.sleep(0.5)
            click("Tidepool.bin", "table cell", count=2)
            wait_window("Terminal")
            tty("Tidepool")
            tty("Choose folder")
            c.add("Double-click", "Open the offer in the terminal and review who sent it.")
            key("a")
            until("approved", lambda: job_for(job, minimum=5 * MIB))
            c.add("a", "Accept into the receiver’s default inbox.")
            result = verify_pair(lab, job)
            assert Path(result["path"]).parent == Path(before["downloads"]["folder"])
            tty("All copies ready")
            c.add("Ready", "The file is now verified on this computer.")
            close_terminal()
            tab("Attention")
            locate("No issues reported in this snapshot")
            c.add("Check", "Return to Activity. The pending offer has cleared.")
            c.finish("Approval cleared the alert and the local file matches the sender’s copy.", poster=2)
            dismiss("GoSync Activity")
    finally:
        cli("destinations", "mode", "automatic")


def folder_launcher(new):
    before = idle()
    action = "Send a Folder…" if new else "Transfer Manager…"
    c = Native(
        "E08" if new else "E07",
        "Open the folder picker from the tray" if new else "Open Transfer Manager from the tray",
        size=(904, 682),
    )
    reveal(
        c,
        action,
        "Select Send a Folder to go straight to the picker."
        if new
        else "Select Transfer Manager to see this peer’s folder sessions.",
    )
    select("Terminal")
    tty("Choose a source folder" if new else "Transfer Manager")
    if new:
        c.add("Click", "The source picker opens before anything is sent.")
        key("Tab")
        tty("Ctrl+N")
        c.add("Tab", "Type a folder path when it is easier than browsing.")
        write(str(Path.home() / "Downloads"))
        c.add("Type", "Check the local path. Leave with Esc to cancel this setup.")
    else:
        c.add("Click", "Review the selected peer and its session list.")
        key("n")
        tty("Choose a source folder")
        c.add("n", "Open the picker for a new folder transfer.")
        key("Escape")
        tty("Transfer Manager")
        c.add("Esc", "Return to the manager without starting a session.")
    assert before.get("transfers") == status().get("transfers")
    c.finish(
        "GoSync opened the source picker. No session starts before review."
        if new
        else "This terminal shares the tray’s peer. Closing it keeps sessions running.",
        poster=2,
    )
    close_terminal()


def settings():
    before = idle()
    c = Native("E14", "Check the active profile in Settings", size=(880, 803))
    reveal(c, "Settings…", "Select Settings on the peer you want to inspect.")
    select("Settings")
    point("Download Destinations…")
    c.add("Click", "Read the device name and its download receiving policy.")
    point("Open Incoming Folder")
    c.add("Folders", "Incoming folder transfers have their own policy and path.")
    point("Start peer at login", "check box")
    c.add("Login", "Check the trust mode and two independent login switches.")
    x("click", "--repeat", 8, 5)
    time.sleep(0.4)
    point("Open Config Folder")
    c.add("Scroll", "Find the path for this profile in Existing configuration.")
    assert status()["pid"] == before["pid"]
    c.finish("You can identify the active host, policy and profile without changing any settings.", poster=2)
    x("click", "--repeat", 8, 4)
    dismiss("GoSync Settings")


def welcome():
    if "This device" not in active():
        assert not (
            Path(os.environ.get("XDG_CONFIG_HOME", Path.home() / ".config")) / "gosync" / "selected-peer.json"
        ).exists()
        subprocess.run(
            ["gosync", "--tray", "--setup"], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL
        )
    wait_window("This device")
    a, b, w, h = geometry()
    pointer(a + w - 80, b + 33)


def local_only():
    welcome()
    c = Native("E42", "Keep the first desktop launch local", size=(854, 676))
    c.add("Launch", "Run gosync --tray --setup on a fresh profile.")
    key("Home")
    a, b, w, h = geometry()
    pointer(a + w - 55, b + 96)
    c.add("Home", "Select Use this computer only for a local download host.")
    pointer(a + w * 3 / 4, b + h - 26)
    c.add("Confirm", "Confirm this choice with OK.")
    key("Return")
    before = idle()
    assert before["local_only"] and not before["discovery"]
    until("local mode", lambda: any("Local downloads only" in s for s in exported_menu()))
    panel()
    c.add("Tray", "Check for Local downloads only in the indicator.", "menu")
    hover("Settings…")
    select("Settings")
    locate("Local downloads only · pair securely for mirroring")
    c.add("Settings", "Inspect the saved policy. Receiving is off on this peer.")
    c.finish("This device can start downloads with LAN discovery and mirroring disabled.", poster=3)
    dismiss("GoSync Settings")


def service(command):
    return subprocess.run(
        ["systemctl", "--user", command, "gosync.service"], capture_output=True, text=True
    ).stdout.strip()


def autostart():
    return (Path.home() / ".config/autostart/gosync-desktop.desktop").is_file()


def checked(title):
    return locate(title, "check box").get_state_set().contains(Atspi.StateType.CHECKED)


def login(tray, enable):
    must_be_guest()
    before = idle()
    title = "Show GoSync in the tray at login" if tray else "Start peer at login"
    other = service("is-enabled") if tray else autostart()
    topic, description, caption, result = {
        (False, True): (
            "E21",
            "Start the Ubuntu peer at login",
            "Enable Start peer at login for the selected profile.",
            "The user service is enabled for future logins. The current host and tray preference stayed unchanged.",
        ),
        (False, False): (
            "E40",
            "Disable automatic peer startup",
            "Clear Start peer at login to disable the user service.",
            "The service is disabled for future logins. This does not stop the active peer.",
        ),
        (True, True): (
            "E22",
            "Show the Ubuntu tray at login",
            "Enable Show GoSync in the tray at login.",
            "The desktop autostart entry is installed. The peer’s user service preference stayed unchanged.",
        ),
        (True, False): (
            "E41",
            "Hide the Ubuntu tray at login",
            "Clear the tray checkbox to remove desktop autostart.",
            "The tray will stay hidden on the next login. The background service preference stayed unchanged.",
        ),
    }[(tray, enable)]
    c = Native(topic, description, size=(864, 797))
    reveal(c, "Settings…", "Open Settings for the selected peer.")
    select("Settings")
    locate(title)
    assert checked(title) != enable
    c.add("Click", "Find the two login options in Background peer.")
    point(title, "check box")
    c.add("Point", caption)
    select()
    until(
        "preference changed",
        lambda: autostart() == enable if tray else service("is-enabled") == ("enabled" if enable else "disabled"),
    )
    time.sleep(1.4)
    until("checkbox changed", lambda: checked(title) == enable)
    assert other == (service("is-enabled") if tray else autostart())
    assert status()["pid"] == before["pid"]
    c.add("Check", "Only the selected setting has changed. The current peer is still up.")
    dismiss("GoSync Settings")
    c.finish(result)


def login_choice(tray, after):
    """Record the two independent login preferences across a real session boundary."""
    must_be_guest()
    assert Path.home().name == "tester"
    topic = "E53" if tray else "E54"
    c = Native(
        topic,
        "Show only the tray at login" if tray else "Start the peer without a tray",
        size=(912, 800),
        prerequisite="Use an initialized downloads profile. This Ubuntu guest has one login and no lingering.",
    )
    store = Path.home() / topic
    tray_box = "Show GoSync in the tray at login"
    peer_box = "Start peer at login"
    epoch = subprocess.check_output(["systemctl", "--user", "show", "-p", "UserspaceTimestamp", "--value"])
    if not after:
        assert not status()["running"] and service("is-enabled") == "not-found"
        host = None
        if tray:
            assert not autostart() and not exported_menu()
            host = subprocess.Popen(["gosync", "downloads", "host"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        try:
            if tray:
                until("foreground peer", lambda: status()["pid"] == host.pid)
                open_indicator()
            else:
                assert exported_menu() and autostart()
            show_menu("Settings…", "Settings")
            locate(tray_box)
            until("peer login off", lambda: not checked(peer_box))
            assert checked(tray_box) != tray
            c.add("Settings", "Open Settings and find the two login checkboxes.")
            point(tray_box, "check box")
            c.add("Point", "Enable the tray icon only." if tray else "Clear the tray checkbox first.")
            select()
            until("tray preference", lambda: checked(tray_box) == tray and autostart() == tray)
            if not tray:
                c.add("Click", "The tray is off for the next login. The current icon stays.")
                point(peer_box, "check box")
                c.add("Point", "Turn on Start peer at login.")
                select()
                until("enabled", lambda: checked(peer_box) and service("is-enabled") == "enabled")
            time.sleep(0.5)
            assert checked(peer_box) != tray and checked(tray_box) == tray
            c.add("Check", "Leave Start peer at login off." if tray else "The peer alone will start next time.")
            dismiss("GoSync Settings")
            store.mkdir(exist_ok=True)
            for i, (img, _, _) in enumerate(c.frames):
                img.save(store / f"{i}.png")
            (store / "before.json").write_text(json.dumps([epoch.decode(), c.steps]))
        finally:
            if host:
                host.terminate()
                host.wait(timeout=15)
        until("peer stopped", lambda: not status()["running"])
        assert not (Path.home() / ".config/gosync/cascade/state/stopped.json").exists()
        if tray:
            entry = (Path.home() / ".config/autostart/gosync-desktop.desktop").read_text()
            assert " --login\n" in entry and service("is-enabled") == "not-found"
        print("Ready to end the last session", topic)
        return
    old, steps = json.loads((store / "before.json").read_text())
    assert old != epoch.decode(), "the same user manager is still running"
    for i, step in enumerate(steps):
        c.stage(step["key"], step["text"], [Image.open(store / f"{i}.png").convert("RGB")])
    if tray:
        until("autostart tray", exported_menu)
        until("indicator on panel", panel_button)
        until("offline", lambda: "This device · offline" in (exported_menu() or []))
        assert autostart() and service("is-enabled") == "not-found"
        panel()
        c.add("Sign in", "Sign out and back in. The tray opens with Start GoSync available.", "menu", ms=2700)
        key("Escape")
        new_shell()
        command(c, "gosync peer status", "Read status without waking the stopped peer.", "Stopped")
        key("ctrl+d")
        assert not status()["running"]
        c.finish("The tray started by itself. Use Start GoSync when you want to receive files.", poster=-2)
    else:
        before = until("running", lambda: s if (s := status())["running"] else None)
        assert not exported_menu() and not autostart() and before["owner"] == "service"
        new_shell()
        command(c, "systemctl --user is-active gosync", "Sign out and back in. Check the service from a terminal.", "active")
        command(c, "gosync peer status", "Confirm the background owner and note its process ID.", str(before["pid"]))
        key("ctrl+d")
        assert status()["pid"] == before["pid"] and not exported_menu()
        c.finish("The user service started on its own. You can open the terminal or tray later.", poster=-1)


def session_boundary(after=False):
    """Save the first half across a real user-manager shutdown and new login."""
    must_be_guest()
    assert Path.home().name == "studio"
    before = idle()
    assert before["owner"] == "service" and autostart() and service("is-enabled") == "enabled"

    def main_pid():
        return int(subprocess.check_output(["systemctl", "--user", "show", "gosync", "-p", "MainPID", "--value"]))

    assert main_pid() == before["pid"]
    c = Native(
        "A20",
        "Check the Linux service across logout",
        size=(914, 696),
        prerequisite="In this Ubuntu account, Start peer at login and Show tray at login are on. The user manager has no lingering and this is the last session. Other desktop and logout policies can differ.",
    )
    store = Path.home() / "boundary"
    if not after:
        store.mkdir(exist_ok=True)
        new_shell()
        command(
            c,
            "systemctl --user is-enabled gosync",
            "Check whether GoSync will start with your user service manager.",
            "enabled",
        )
        command(
            c,
            'loginctl show-user "$USER" -p Linger',
            "Check the logout policy. This account has no lingering.",
            "Linger=no",
        )
        command(
            c, "gosync peer status", "Note the service owner and process ID before signing out.", str(before["pid"])
        )
        key("ctrl+d")
        time.sleep(0.5)
        for i, (img, _, _) in enumerate(c.frames):
            img.save(store / f"{i}.png")
        data = [c.steps, before["pid"], before["downloads"]["device"]["id"], before["group"], before["version"]]
        (store / "before.json").write_text(json.dumps(data))
        print("Ready for logout. Old PID", before["pid"])
        return
    steps, old, device, group, version = json.loads((store / "before.json").read_text())
    assert before["pid"] != old and before["downloads"]["device"]["id"] == device
    assert before["group"] == group and before["version"] == version
    assert not Path(f"/proc/{old}").exists()
    for i, s in enumerate(steps):
        c.stage(s["key"], s["text"], [Image.open(store / f"{i}.png").convert("RGB")])
        c.steps[-1].update(s)
    panel()
    c.add("Sign in", "Sign out of the last session and back in. Find the tray icon.", "menu", ms=3000)
    key("Escape")
    new_shell()
    command(
        c,
        "systemctl --user show gosync -p ActiveState -p MainPID",
        "Check for an active service with a new process ID.",
        str(before["pid"]),
    )
    command(c, "gosync peer status", "Compare that ID with the peer, then check the device name.", str(before["pid"]))
    key("ctrl+d")
    c.finish(
        "The service ended after the last logout and started again with the same device identity. The tray reopened independently through desktop autostart.",
        poster=5,
    )
    print("Service restarted", old, before["pid"], "same device", device)


def book():
    return cli("destinations", "list")


def menu_option(index):
    key("Home", *(["Down"] * index))
    a, b, w, h = geometry()
    # Zenity handles input via its own toolkit. Select by keyboard, then
    # move the pointer clear of the highlighted option.
    pointer(a + w - 45, b + h - 25)


def open_destinations(c):
    idle()
    show_menu("Settings…", "Settings")
    point("Download Destinations…")
    c.add("Settings", "Choose Download Destinations on the receiving device.")
    select("Download destinations")


def destination_saved(c, text):
    wait_window("Download settings saved")
    a, b, w, h = geometry()
    pointer(a + w - 50, b + h - 20)
    c.add("Saved", text, "dialog")
    key("Return")
    wait_window("Settings")
    dismiss("GoSync Settings")
    return book()


def choose_download_inbox(default):
    topic = "E30" if default else "D09"
    c = Native(
        topic,
        "Set the receiver’s download inbox" if default else "Add a private location in Ubuntu Settings",
        "Start with the peer running. Open Settings from the tray.",
        size=(878, 778),
    )
    path = Path.home() / ("Screenings" if default else "Cinema")
    path.mkdir(exist_ok=True)
    open_destinations(c)
    menu_option(1 if default else 0)
    c.add("Select", "Highlight Choose default inbox." if default else "Highlight Add a destination.", "dialog")
    key("Return")
    wait_window("Choose a download folder")
    a, b, w, h = geometry()
    pointer(a + w - 36, b + h - 25)
    c.add("Enter", "Browse to an existing folder on this computer.", "dialog")
    choose_directory(path, lambda: c.add("Ctrl+L", "You can also paste the full local folder path here.", "dialog"))
    if not default:
        wait_window("Name destination")
        c.add("Enter", "The folder stays private until you grant access.", "dialog")
        write("Media")
        c.add("Type", "Use a label the sender can recognize. Confirm with Enter.", "dialog")
        key("Return")
    after = destination_saved(
        c, "Check the new default inbox." if default else "Check Media and its count of allowed senders."
    )
    if not default:
        d = next(e for e in after["entries"] if e["label"] == "Media")
        assert d["path"] == str(path) and not d.get("senders")
        c.finish("Media is saved locally. No sender has access yet.", poster=5)
    else:
        assert after["default"]["path"] == str(path)
        with linked() as lab:
            job = lab.downloads("Studio", "add", lab.feed.url("Cabin"))["id"]
            result = verify_pair(lab, job)
            assert Path(result["path"]).parent == path
            show_menu("Search & Download…", "Terminal")
            tty("Cabin")
            key("Escape", "3", "f")
            tty("Screenings")
            c.add("f", "Open the new job’s files. Its copy is in Screenings.")
            close_terminal()
            c.finish(
                "A download started on Studio arrived in the new default inbox without a folder prompt.", poster=4
            )


def receiving_mode(mode):
    index = ("automatic", "manual", "off").index(mode)
    topic, title, result = {
        "automatic": (
            "E33",
            "Restore automatic receiving",
            "The next incoming download will start without an approval prompt.",
        ),
        "manual": (
            "E31",
            "Ask before accepting downloads",
            "This peer now waits for approval on new download offers.",
        ),
        "off": (
            "E32",
            "Turn off incoming downloads",
            "New incoming jobs are skipped. This device can still start downloads.",
        ),
    }[mode]
    c = Native(topic, title, "Open Settings on the receiver. This preference controls new downloads.", size=(868, 775))
    before = status()
    open_destinations(c)
    menu_option(2)
    c.add("↓", "Highlight Change receiving mode.", "dialog")
    key("Return")
    wait_window("Receiving")
    c.add("Enter", "Read how the three options affect new jobs.", "dialog")
    menu_option(index)
    c.add("Select", "Choose " + mode.capitalize() + " and press Enter.", "dialog")
    key("Return")
    assert destination_saved(c, "Check the receiving mode under the device name.")["device"]["mode"] == mode
    current = status()
    assert (
        current["transfer_mode"] == before["transfer_mode"] and current["transfer_folder"] == before["transfer_folder"]
    )
    with linked(size=6 * MIB) as lab:
        if mode == "off":
            job = cli("downloads", "add", lab.feed.url("Dunes"))["id"]
            verify_pair(lab, job)
            show_menu("Search & Download…", "Terminal")
            tty("Dunes")
            key("Escape", "3")
            c.add("Check", "A job started here can still reach Studio.")
            close_terminal()
        else:
            job = lab.downloads("Studio", "add", lab.feed.url("Harbor-Dawn" if index else "Harbor-Night"))["id"]
            if mode == "manual":
                until("offer", lambda: job_for(job, state="offered"))
                show_menu("Activity…", "Activity")
                tab("Attention")
                locate("Harbor-Dawn.bin", "table cell")
                c.add("Check", "The incoming job now waits in Activity under Attention.")
                dismiss("GoSync Activity")
                cli("downloads", "accept", job)
            verify_pair(lab, job)
    c.finish(result + " Temporary folder transfers kept their original receiving policy.", poster=3)


def point_yes():
    a, b, w, h = geometry()
    pointer(a + w * 3 / 4, b + h - 18)


def stop_start():
    from hashlib import sha256

    before = idle()
    assert before["owner"] == "service"
    with Lab("/usr/bin/gosync", size=40 * MIB, delay=0.006) as lab:
        lab.feed.limit = 11 * MIB
        job = cli("downloads", "add", lab.feed.url("Promenade"))["id"]
        until("partial", lambda: job_for(job, minimum=9 * MIB))
        until("active in indicator", lambda: any("1 downloading" in item for item in exported_menu()))
        c = Native(
            "E13",
            "Stop the Ubuntu peer and its jobs",
            "Use Stop when you intend to interrupt work on this computer. Quit Tray keeps the peer running.",
            size=(870, 682),
        )
        reveal(
            c,
            "Stop GoSync",
            "Choose Stop GoSync to review what will be interrupted.",
            "Check for active work in the open tray menu.",
        )
        select("Stop GoSync?")
        c.add("Review", "Check the process ID and number of affected transfers.", "dialog", ms=3000)
        point_yes()
        c.add("Yes", "Choose Yes only when you are ready to stop this peer.", "dialog")
        select()
        until("service stopped", lambda: service("is-active") == "inactive")
        until("stopped in tray", lambda: any("Stopped" in s for s in exported_menu()))
        panel()
        c.add("Stopped", "The peer is stopped. The tray is still available.", "menu")
        assert not status()["running"]
        c.finish("The selected service stopped and its active download paused until the next start.", poster=2)
        c = Native("E12", "Start the selected Ubuntu service", size=(883, 694))
        reveal(
            c,
            "Start GoSync",
            "Choose Start GoSync for the selected profile.",
            "Check that this computer’s peer is stopped.",
        )
        select()
        until("active service", lambda: service("is-active") == "active")
        after = until("restarted host", lambda: status() if status()["running"] else None)
        assert after["owner"] == "service" and before["pid"] != after["pid"]
        assert before["group"] == after["group"]
        until("active again", lambda: any("1 downloading" in item for item in exported_menu()))
        panel()
        c.add("Started", "Wait for the transfer count to return.", "menu")
        hover("Search & Download…")
        c.add("Point", "Open the same host in the terminal.", "menu")
        select("Terminal")
        tty("Promenade")
        key("Escape", "3")
        c.add("3", "The original job resumes from its saved progress.")
        lab.feed.limit = lab.feed.size
        result = until("completed job", lambda: job_for(job, state="complete"))
        assert sha256(Path(result["path"]).read_bytes()).hexdigest() == lab.feed.digest()
        tty("complete" if "complete" in tty_text() else "100%")
        c.add("Ready", "Verify the file after the download finishes.")
        c.finish(
            "The new service process retained the device identity and job ID. The completed file matched the source.",
            poster=4,
        )
        close_terminal()


def edit_locations(topics):
    with linked() as lab:
        sender = lab.downloads("Studio", "list")["device"]["id"]
        receiver = status()["downloads"]["device"]["id"]

        def offered():
            return lab.command("Studio", "destinations", "list", "--peer", receiver).get("entries") or []

        for topic in topics:
            before = book()["entries"]
            assert len(before) == 1 and before[0]["path"] == str(Path.home() / "Cinema")
            row = before[0]
            index, title, choice, summary, result = {
                "E34": (
                    0,
                    "Share a destination with a sender",
                    "Select Manage trusted senders.",
                    "Check for one allowed sender.",
                    "Studio can request this folder. The full filesystem path remains private.",
                ),
                "E35": (
                    0,
                    "Revoke a sender’s access",
                    "Select Manage trusted senders.",
                    "Check that the allowed sender count fell to zero.",
                    "Studio can no longer select this location for new jobs.",
                ),
                "E36": (
                    1,
                    "Rename a location in Settings",
                    "Choose Rename.",
                    "Check the saved label and path.",
                    "The location’s ID and path stayed the same. Its new name is Films.",
                ),
                "E37": (
                    2,
                    "Share a short folder hint",
                    "Select Share a folder hint with allowed senders.",
                    "Check the hint confirmation.",
                    "Studio can see the final folder name, Cinema, alongside the label. It cannot browse the parent folder.",
                ),
                "E38": (
                    2,
                    "Return to labels only",
                    "Select Hide folder hint.",
                    "Only the label will be shared.",
                    "Studio still has access. Its list no longer includes the folder hint.",
                ),
                "E39": (
                    3,
                    "Remove a destination and keep its files",
                    "Choose Remove destination.",
                    "The saved location is gone. Files remain on disk.",
                    "The destination is gone from the list. Its existing file is intact.",
                ),
            }[topic]
            if topic == "E39":
                evidence = Path(row["path"]) / "Harbor.txt"
                evidence.write_text("Studio archive\n")
            c = Native(
                topic, title, "Open Settings on the receiver. This example has one named destination.", size=(884, 775)
            )
            open_destinations(c)
            menu_option(3)
            c.add("Select", "Highlight Edit next to " + row["label"] + ".", "dialog")
            key("Return")
            wait_window("Edit destination")
            menu_option(index)
            c.add("Enter", choice, "dialog")
            key("Return")
            if index == 0:
                wait_window("Trusted senders")
                menu_option(0)
                c.add(
                    "Review",
                    "Check Studio’s identity and select " + ("Allow" if topic == "E34" else "Revoke") + ".",
                    "dialog",
                )
                key("Return")
            if index == 1:
                wait_window("Rename destination")
                key("ctrl+a")
                write("Films")
                c.add("Type", "Enter the new label. The folder itself stays in place.", "dialog")
                key("Return")
            if index == 3:
                wait_window("Remove destination?")
                c.add("Review", "Check which destination you are removing.", "dialog")
                point_yes()
                c.add("Yes", "Confirm to stop offering this location.", "dialog")
                select()
            entries = destination_saved(c, summary)["entries"]
            remote = offered()
            if topic == "E39":
                assert not entries and not remote and evidence.read_text() == "Studio archive\n"
            else:
                saved = entries[0]
                assert saved["id"] == row["id"] and saved["path"] == row["path"]
                if topic == "E35":
                    assert not saved.get("senders") and not remote
                else:
                    assert saved["senders"] == [sender] and len(remote) == 1
                    assert remote[0]["id"] == saved["id"] and remote[0]["label"] == saved["label"]
                    assert remote[0].get("path", "") == ("Cinema" if topic == "E37" else "")
                if topic == "E36":
                    assert saved["label"] == "Films"
            c.finish(result, poster=3 if index in (0, 1, 3) else 2)


def folders(topic):
    before = idle()
    title = {
        "E09": "Find the current download inbox",
        "E18": "Open the incoming folder in Ubuntu",
        "E19": "Find the private profile folder",
        "E20": "Read recent service events",
    }[topic]
    c = Native(topic, title, size=(908, 778 if topic in ("E18", "E19") else 668))
    if topic == "E20":
        assert before["owner"] == "service"
        reveal(c, "View Logs…", "Select View Logs to inspect recent service events.")
        select("Recent daemon logs")
        c.add("Click", "Look for start and stop events with their timestamps.", "dialog")
        a, b, w, h = geometry()
        pointer(a + w - 28, b + h - 90)
        key("ctrl+End")
        c.add("End", "Go to the latest entry. Read the listening port after startup.", "dialog")
        logs = subprocess.check_output(["journalctl", "--user", "-u", "gosync", "--no-pager", "-n", "40"], text=True)
        assert str(before["pid"]) in logs and str(before["port"]) in logs
        key("Escape")
        assert status()["pid"] == before["pid"]
        c.finish(
            "The last startup event matches the current service PID and port. Review logs for private fields before sharing.",
            poster=3,
        )
        return
    if topic == "E09":
        path = Path(before["downloads"]["folder"])
        reveal(c, "Open Downloads Folder", "Choose Open Downloads Folder on the peer holding the file.")
        select("Thunar")
    else:
        show_menu("Settings…", "Settings")
        c.add("Settings", "Open the Settings window for the selected peer.")
        if topic == "E18":
            path = Path(before["transfer_folder"])
            button = "Open Incoming Folder"
            point(button)
            c.add("Point", "Find Open Incoming Folder under Incoming folder transfers.")
        else:
            path = Path(before["profile"])
            button = "Open Config Folder"
            point("Open Incoming Folder")
            x("click", "--repeat", 8, 5)
            time.sleep(0.3)
            point(button)
            c.add("Scroll", "Locate Open Config Folder below the profile path.")
        select("Thunar")
    assert path.name in active(), active()
    a, b, w, h = geometry()
    pointer(a + w - 24, b + 100)
    c.add("Click", "The file manager opens the selected folder.")
    key("ctrl+l")
    c.add("Ctrl+L", "Check the full path in the location bar.")
    key("Escape")
    if topic == "E09":
        key("Home")
        assert any(f.name.startswith("Promenade") for f in path.iterdir())
        c.add("Select", "Locate the finished Promenade file in the inbox.")
    time.sleep(1.1)
    assert "Thunar" in active(), active()
    key("ctrl+w")
    time.sleep(0.4)
    assert "Could not complete" not in active()
    if topic != "E09":
        point("Open Incoming Folder" if topic == "E18" else "Open Config Folder")
        x("click", "--repeat", 8, 4)
        dismiss("GoSync Settings")
    c.finish(
        {
            "E09": "This is the current inbox. For a job saved elsewhere, use f in Transfers.",
            "E18": "New automatic folder sessions get their own subfolders here. Download destinations are separate.",
            "E19": "The selected profile is open. Keep identity files and private state off shared drives.",
        }[topic],
        poster=2,
    )


def choose_incoming():
    before = idle()
    path = Path.home() / "Incoming"
    path.mkdir(exist_ok=True)
    assert not cli("peer", "stop")["running"]
    until("stopped", lambda: any("Stopped" in entry for entry in exported_menu()))
    show_menu("Settings…", "Settings")
    c = Native(
        "E17",
        "Change the temporary transfer inbox",
        "Stop this peer first. Existing sessions keep their own paths.",
        size=(914, 786),
    )
    c.add("Settings", "Find Incoming folder transfers on this stopped peer.")
    point("Choose Incoming Folder…")
    c.add("Point", "Choose Incoming Folder changes the base for new sessions.")
    select("Choose an incoming transfers folder")
    c.add("Click", "Choose an existing directory outside permanent sync folders.")
    choose_directory(path, lambda: c.add("Ctrl+L", "Enter the new incoming path and confirm the folder."))
    wait_window("Settings")
    until("updated configuration", lambda: str(path) in (Path(before["profile"]) / "host-options.json").read_text())
    time.sleep(1)
    c.add("Confirm", "Check the new path. The receiving policy stays the same.")
    click("Start", "push button")
    until("peer restart", lambda: status()["running"])
    after = status()
    assert before["transfer_mode"] == after["transfer_mode"] and after["transfer_folder"] == str(path)
    assert before["downloads"]["folder"] == after["downloads"]["folder"]
    time.sleep(1.4)
    c.add("Start", "Restart this peer. The download destination has not changed.")
    c.finish(
        "New automatic folder transfers will use Incoming. Existing jobs and the download inbox are unchanged.",
        poster=4,
    )
    dismiss("GoSync Settings")


def desktop_join():
    import tempfile

    must_be_guest()
    assert not exported_menu() and not status()["running"]
    old = os.environ.get("XDG_CONFIG_HOME")
    with (
        tempfile.TemporaryDirectory(dir=Path.home() / ".cache", prefix="record-") as tmp,
        Lab("/usr/bin/gosync", size=5 * MIB) as lab,
    ):
        lab.setup(["Studio"])
        invite = Path.home() / "Pairing"
        assert not invite.exists()
        lab.run(
            "Studio", "downloads", "invite", "--profile", lab.profile("Studio"), "--name", "Harbor", "--out", invite
        )
        try:
            os.environ["XDG_CONFIG_HOME"] = tmp
            welcome()
            c = Native(
                "E43",
                "Join a trusted group from Ubuntu",
                "Use a fresh invitation created for this computer. Transfer it privately and keep the issuer key on the first device.",
                size=(921, 824),
            )
            c.add("Launch", "Run gosync --tray --setup on the new device.")
            key("Down")
            c.add("↓", "Create a group is for the first device in a new group.")
            key("Down")
            c.add("↓", "Highlight Join a group on this device.")
            key("Return")
            wait_window("private invitation")
            c.add("Enter", "Choose the invitation directory without opening any key files.", "dialog")
            choose_directory(invite, lambda: c.add("Ctrl+L", "Enter the folder’s path and confirm it.", "dialog"))
            joined = idle()
            assert joined["running"] and not joined["local_only"]
            lab.reservations.pop("Studio").close()
            lab.downloads(
                "Studio",
                "start",
                "--port",
                str(lab.ports["Studio"]),
                "--no-mdns",
                "--no-dht",
                "--name",
                "Studio",
                "--peers",
                "127.0.0.1:" + str(joined["port"]),
            )
            until("paired", lambda: any(p["online"] for p in status()["downloads"].get("peers", [])))
            peer = lab.command("Studio", "peer", "status", "--profile", lab.profile("Studio"))
            assert (
                joined["group"] == peer["group"]
                and joined["downloads"]["device"]["id"] != peer["downloads"]["device"]["id"]
            )
            show_menu("Activity…", "Activity")
            tab("Peers")
            click("Studio", "table cell")
            c.add("Activity", "Open Activity and check the paired sender on the Peers tab.")
            job = lab.downloads("Studio", "add", lab.feed.url("Signal"))["id"]
            verify_pair(lab, job)
            job_row("Signal.bin")
            c.add("Check", "A download started on Studio now arrives automatically.")
            c.finish(
                "The devices share one trust group, have different identities and verified the same file.", poster=2
            )
            dismiss("GoSync Activity")
        finally:
            import shutil

            if exported_menu():
                leave_tray()
            if (Path(tmp) / "gosync/selected-peer.json").exists() and status()["running"]:
                cli("peer", "stop", "--force")
            if old is None:
                os.environ.pop("XDG_CONFIG_HOME", None)
            else:
                os.environ["XDG_CONFIG_HOME"] = old
            shutil.rmtree(invite)


def remove_service():
    from hashlib import sha256

    before = idle()
    assert before["owner"] == "service" and not before["downloads"]["active"]
    file = Path(before["downloads"]["folder"]) / "Promenade.bin"
    original = sha256(file.read_bytes()).hexdigest()
    profile = Path(before["profile"])
    config = (profile / "host-options.json").read_bytes()
    c = Native(
        "E24",
        "Remove the Ubuntu user service",
        "Use this on your own test installation after transfers finish. This action stops the managed peer and removes login integration.",
        size=(881, 784),
    )
    show_menu("Settings…", "Settings")
    c.add("Settings", "Check the selected peer and verify that its work has finished.")
    point("Open Incoming Folder")
    x("click", "--repeat", 8, 5)
    time.sleep(0.4)
    point("Remove Service…")
    c.add("Scroll", "Find Remove Service at the bottom of Settings.")
    select("Remove background service?")
    c.add("Review", "Read the warning about stopping the service and closing the tray.", "dialog", ms=3500)
    point_yes()
    c.add("Yes", "Confirm only when you want to remove login integration.", "dialog")
    select()
    until("tray removed", lambda: exported_menu() is None)
    assert not autostart() and not (Path.home() / ".config/systemd/user/gosync.service").exists()
    assert not status()["running"]
    new_shell()
    command(c, "gosync peer status", "Check that the peer is stopped without waking it.", str(profile))
    command(c, "ls -lh ~/Downloads/GoSync", "Check the downloaded file in its original directory.", "Promenade")
    key("ctrl+d")
    assert (profile / "host-options.json").read_bytes() == config and sha256(file.read_bytes()).hexdigest() == original
    c.finish(
        "The service and autostart entry are gone. The profile settings and downloaded file are byte-for-byte unchanged.",
        poster=2,
    )


def terminal_unavailable():
    import tempfile

    assert not exported_menu()
    subprocess.run(["gosync", "--mode=background"], check=True, capture_output=True)
    before = status()
    with tempfile.TemporaryDirectory() as tools:
        for name in ("zenity", "systemctl", "dbus-send", "xdg-open"):
            (Path(tools) / name).symlink_to("/usr/bin/" + name)
        tray = subprocess.Popen(
            ["/usr/bin/gosync-desktop"],
            env=dict(os.environ, PATH=tools),
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        try:
            until("tray", exported_menu)
            idle()
            c = Native(
                "E25",
                "Use an existing terminal on Ubuntu",
                "The tray on this test desktop cannot locate a supported terminal launcher. A shell is already available.",
                size=(900, 688),
            )
            reveal(c, "Search & Download…", "Select Search & Download.")
            select("Could not complete")
            c.add("Read", "Check which terminal launchers your desktop can install.", "dialog", ms=3400)
            key("Return")
            new_shell()
            command(c, "gosync --mode=terminal", "Or run GoSync in your existing shell.", run=False)
            key("Return")
            tty("Search or paste")
            c.add("Enter", "The terminal interface opens on your running peer.")
            terminal_connection(c, before)
            key("ctrl+c")
            tty("~/ $")
            key("ctrl+d")
            assert status()["pid"] == before["pid"]
            c.finish("The existing shell connected successfully without changing the running peer.", poster=2)
            leave_tray()
        finally:
            if tray.poll() is None:
                tray.terminate()
            tray.wait(timeout=5)
    cli("peer", "stop")


def foreground():
    assert not exported_menu() and not status()["running"]
    host = subprocess.Popen(["gosync", "downloads", "host"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        until("foreground peer", lambda: status()["pid"] == host.pid)
        before = idle()
        assert before["owner"] == "foreground"
        c = Native("E26", "Identify an externally supervised peer", size=(895, 769))
        reveal(
            c,
            "Settings…",
            "Check the selected profile in Settings.",
            "Find the running peer. Stop GoSync is unavailable here.",
        )
        select("Settings")
        c.add("Click", "Look for foreground on the device line.")
        point("Start", "push button")
        c.add("Owner", "The tray cannot take over the foreground process.")
        dismiss("GoSync Settings")
        new_shell()
        command(c, "gosync peer status", "Confirm the owner and process ID from the shell.", str(host.pid))
        assert status()["pid"] == host.pid
        key("ctrl+d")
        c.finish(
            "Use the original terminal or supervisor to stop the foreground process. The tray left it running.",
            poster=2,
        )
        leave_tray()
    finally:
        host.send_signal(signal.SIGTERM)
        host.wait(timeout=15)


def setup_folder():
    must_be_guest()
    assert not status()["running"]
    path = Path.home() / "Archive"
    path.mkdir(exist_ok=True)
    assert not list(path.iterdir())
    show_menu("Settings…", "Settings")
    c = Native(
        "E15",
        "Prepare a permanent folder without starting",
        "Stop the current peer before switching profiles. Choose Folder creates an Open LAN configuration. Use Existing lets you select a configuration with mutual TLS.",
        size=(917, 810),
    )
    c.add("Settings", "Open Settings on a stopped peer with no sync folder.")
    point("Choose Folder…")
    c.add("Point", "Select Choose Folder for permanent synchronization.")
    select("Choose a synchronization folder")
    c.add("Click", "Choose a folder outside private state and incoming paths.")
    choose_directory(path, lambda: c.add("Ctrl+L", "Here we choose an empty Archive folder."))
    wait_window("Set up this folder?")
    c.add("Review", "Read the Open LAN warning. Anyone in this group can change files.", "dialog", ms=4200)
    point_yes()
    c.add("Yes", "Approve creating the configuration on this isolated test LAN.", "dialog", ms=2300)
    select("Settings")
    locate("Choose New Folder…")
    time.sleep(0.4)
    c.add("Stopped", "Check the selected path and security mode. Leave sync stopped.")
    assert not status()["running"] and service("is-active") != "active"
    assert Path(status()["config"]).is_file()
    c.finish("GoSync prepared a separate folder profile. No files were sent. Start is a separate action.", poster=6)
    dismiss("GoSync Settings")


def secure_profile():
    """Initialize a second, pre-existing mTLS profile with one historical job."""
    must_be_guest()
    root = Path.home() / "Work"
    path = root / "Studio.json"
    if not path.exists():
        root.mkdir(exist_ok=True, mode=0o700)
        (root / "Shared").mkdir(exist_ok=True)
        (root / "Shared" / "Cut-list.txt").write_text("Cove · first pass\n")

        def run(*args):
            subprocess.run(["gosync", *args], check=True, capture_output=True)

        run("trust", "init", "--out", root / "Authority")
        for label in ("Studio", "Desk"):
            run("trust", "issue", "--authority", root / "Authority", "--name", label, "--out", root / label)
        run(
            "init",
            "--config",
            path,
            "--identity",
            root / "Studio",
            "--sync-folder",
            root / "Shared",
            "--folder-id",
            "cinema",
            "--bootstrap",
            "seed",
            "--receive-folder",
            Path.home() / "Incoming",
        )
        data = json.loads(path.read_text())
        data.update({"device-name": "Studio", "port": 51348, "no-mdns": True})
        path.write_text(json.dumps(data))
    if not (root / "history.json").exists():
        with Lab("/usr/bin/gosync", size=3 * MIB) as lab, open("seed.log", "w") as log:
            daemon = subprocess.Popen(["gosync", "--config", path], stdout=log, stderr=log)
            try:
                before = until(
                    "seed", lambda: s if (s := cli("peer", "status", "--config", path))["running"] else None
                )
                assert not before["local_only"] and before["permanent"]["configured"]
                job = cli("downloads", "add", lab.feed.url("Overlook"), "--config", path)["id"]
                until(
                    "history",
                    lambda: any(
                        j["state"] == "complete" and j["id"] == job
                        for j in cli("peer", "status", "--config", path)["downloads"].get("jobs", [])
                    ),
                )
                (root / "history.json").write_text(json.dumps([job, before["downloads"]["device"]["id"]]))
            finally:
                daemon.terminate()
                daemon.wait(timeout=12)
    return path


def import_profile():
    path = secure_profile()
    job, device = json.loads((path.parent / "history.json").read_text())
    show_menu("Settings…", "Settings")
    c = Native(
        "E16",
        "Reuse an existing secure configuration",
        "Use a trusted local configuration with the original state and identity files. Stop the current peer before switching.",
        size=(916, 805),
    )
    c.add("Settings", "Open Settings on the stopped profile.")
    point("Open Incoming Folder")
    x("click", "--repeat", 8, 5)
    time.sleep(0.45)
    point("Use Existing…")
    c.add("Scroll", "Find Use Existing under Existing configuration.")
    select("Use an existing")
    c.add("Click", "Choose a YAML or JSON configuration for this device.")
    choose_directory(
        path, lambda: c.add("Ctrl+L", "Select the original configuration file. Keep its history in place.")
    )
    wait_window("Settings")
    until("selected", lambda: status().get("config") == str(path))
    locate("Mutual TLS · authenticated and encrypted")
    c.add("Check", "Check the imported path and mutual TLS before starting.")
    assert not status()["running"]
    point("Open Config Folder")
    x("click", "--repeat", 8, 4)
    click("Start", "push button")
    until("running", lambda: status()["running"])
    locate("Stop", "push button")
    c.add("Start", "Start only after confirming the folder and its access policy.")
    dismiss("GoSync Settings")
    show_menu("Activity…", "Activity")
    job_row("Overlook.bin")
    c.add("Activity", "Find the historical download in the original job list.")
    after = status()
    assert after["downloads"]["device"]["id"] == device and any(r["id"] == job for r in after["downloads"]["jobs"])
    c.finish("The imported configuration kept its previous job, device identity and history.", poster=4)
    dismiss("GoSync Activity")


def sync_option(c, index, caption):
    if not menu_windows():
        panel()
    c.add("Tray", "Open the indicator for the permanent folder profile.", "menu")
    hover("Folder Sync")
    wins = until("submenu", lambda: w if len(w := menu_windows()) == 2 else None)
    c.add("Point", "Move to Folder Sync for permanent folder controls.", "submenu")
    a, b, w, h = wins[1]
    pointer(a + w - 34, b + 4 + (h - 8) / 3 * (index + 0.5))
    c.add("Select", caption, "submenu")


def folder_snapshot():
    return json.loads((Path(status()["state_dir"]) / "status.json").read_text())


def sync_actions():
    before = idle()
    shared = Path.home() / "Work" / "Shared"
    assert before["permanent"]["running"] and Path(folder_snapshot()["root"]) == shared
    c = Native("E10", "Open the permanent sync folder", size=(857, 680))
    sync_option(c, 0, "Select Open Sync Folder to see the current workspace.")
    select("Thunar")
    assert shared.name in active() and (shared / "Cut-list.txt").is_file()
    c.add("Click", "The file manager opens the selected shared folder.")
    key("ctrl+l")
    c.add("Check", "Read its location before changing any files.")
    c.finish("The opened directory is the same permanent root the live service reported.", poster=2)
    key("ctrl+w")
    time.sleep(0.5)
    c = Native("E11", "Ask the service to rescan now", size=(872, 685))
    sync_option(c, 1, "Select Rescan Now to request a fresh local scan.")
    previous = folder_snapshot()["last_scan"]
    select("Rescan")
    until("fresh scan", lambda: folder_snapshot()["last_scan"] != previous)
    c.add("Confirm", "The dialog confirms the local scan. Peers can still be catching up.", "dialog", ms=3400)
    key("Return")
    time.sleep(0.6)
    panel()
    c.add("Status", "Open the indicator again to see current traffic and peer status.", "menu")
    key("Escape")
    assert before["pid"] == status()["pid"]
    c.finish("The local scan timestamp advanced on the same service process.", poster=3)


def toggle_sync():
    from hashlib import sha256

    before = idle()
    assert before["permanent"]["running"]
    with Lab("/usr/bin/gosync", size=32 * MIB, delay=0.005) as lab:
        lab.feed.limit = 7 * MIB
        job = cli("downloads", "add", lab.feed.url("Rivers"))["id"]
        until("active", lambda: job_for(job, minimum=5 * MIB))
        until("visible", lambda: any("1 downloading" in s for s in exported_menu()))
        c = Native("E27", "Pause only the permanent sync folder", size=(898, 664))
        sync_option(c, 2, "Choose Pause or Resume Sync while a download is active.")
        select()
        until("paused", lambda: not status()["permanent"]["running"])
        lab.feed.limit = 20 * MIB
        until("more data", lambda: job_for(job, minimum=19 * MIB))
        show_menu("Transfer Manager…", "Terminal")
        tty("Permanent sync: stopped")
        c.add("Check", "In Transfer Manager the permanent folder is stopped.")
        key("F2", "1")
        tty("Rivers")
        key("Escape", "3")
        c.add("F2 → 1", "Open Downloads. Rivers has continued to receive data.")
        lab.feed.limit = lab.feed.size
        result = until("completed", lambda: job_for(job, state="complete"))
        assert sha256(Path(result["path"]).read_bytes()).hexdigest() == lab.feed.digest()
        assert not status()["permanent"]["running"]
        time.sleep(0.6)
        c.add("Ready", "The download finishes while permanent sync stays paused.")
        c.finish("Pausing the permanent folder left the peer and its download running.", poster=4)
        close_terminal()
    c = Native("E28", "Resume permanent sync from the tray", size=(890, 668))
    sync_option(c, 2, "Choose Pause or Resume Sync with permanent sync paused.")
    select("Resume folder sync?")
    point_yes()
    c.add("Review", "Confirm that you want to resume exchanging folder changes.", "dialog", ms=3000)
    select()
    until("resumed", lambda: status()["permanent"]["running"])
    until("fresh", lambda: folder_snapshot()["running"])
    show_menu("Transfer Manager…", "Terminal")
    tty("Permanent sync: running")
    c.add("Check", "Open Transfer Manager and confirm permanent sync is running.")
    assert before["pid"] == status()["pid"]
    c.finish("The folder resumed on the same host. The completed download stayed in place.", poster=3)
    close_terminal()


def folder_link():
    before = idle()
    assert before["permanent"]["running"]
    with Lab("/usr/bin/gosync") as lab:
        lab.setup(["Desk"])
        lab.run(
            "Desk", "downloads", "join", "--profile", lab.profile("Desk"), "--identity", Path.home() / "Work" / "Desk"
        )
        lab.start("Desk")
        source = Path.home() / "Rushes"
        source.mkdir(exist_ok=True)
        (source / "Notes.txt").write_text("Scene 3, take 2\n")
        session = cli(
            "session",
            "create",
            "--source",
            source,
            "--label",
            "Rushes",
            "--peer",
            "127.0.0.1:" + str(lab.ports["Desk"]),
        )["id"]

        def incoming():
            snap = lab.command("Desk", "session", "list")
            return next((s for s in snap["sessions"] if s["id"] == session and s.get("folder")), None)

        root = Path(until("incoming folder", incoming)["folder"])
        until("received notes", lambda: (root / "Notes.txt").is_file())
        c = Native("E29", "Inspect a folder session from Activity", size=(925, 840))
        show_menu("Activity…", "Activity")
        tab("Transfers")
        locate("Rushes", "table cell")
        c.add("Transfers", "Open Activity and look for the Folder row in Transfers.")
        click("Rushes", "table cell")
        c.add("Click", "Select Rushes. Check its role and state below the table.")
        time.sleep(0.4)
        click("Rushes", "table cell", count=2)
        wait_window("Terminal")
        tty("Session: " + session)
        c.add("Double-click", "Inspect this exact session in Transfer Manager.")
        key("f")
        c.add("f", "After the writer closes, review Finish and Verify.")
        key("Return")
        tty("final receipt verified")
        c.add("Enter", "Find the final receipt from Desk in the same session.")
        final = cli("session", "inspect", session)
        assert final["state"] == "complete" and final["final_digest"] == incoming()["final_digest"]
        assert (root / "Notes.txt").read_bytes() == (source / "Notes.txt").read_bytes()
        c.finish("Activity opened the selected session by ID. The manifest digests and both files match.", poster=2)
        close_terminal()
        dismiss("GoSync Activity")


@contextmanager
def fresh_launch():
    """Give welcome dialogs a never-used profile directory, with no service owner."""
    import tempfile

    must_be_guest()
    assert not exported_menu() and not status()["running"]
    assert service("is-active") != "active" and service("is-enabled") != "enabled"
    old = os.environ.get("XDG_CONFIG_HOME")
    with tempfile.TemporaryDirectory(dir=Path.home() / ".cache", prefix="record-") as temp:
        os.environ["XDG_CONFIG_HOME"] = temp
        folder = Path(temp) / "gosync"
        try:
            yield folder
        finally:
            try:
                if exported_menu():
                    if active() and "GoSync Settings" in active():
                        dismiss("GoSync Settings")
                    leave_tray()
                if (folder / "selected-peer.json").exists() and status()["running"]:
                    assert status()["owner"] == "detached" and status().get("profile") == str(folder / "cascade")
                    cli("peer", "stop")
            finally:
                if old is None:
                    os.environ.pop("XDG_CONFIG_HOME", None)
                else:
                    os.environ["XDG_CONFIG_HOME"] = old


def start_group():
    with fresh_launch() as folder:
        welcome()
        c = Native(
            "E44",
            "Create a group at desktop startup",
            "On the first device, use a fresh profile. Each other device should join using its own invitation.",
            size=(884, 770),
        )
        c.add("Launch", "Run gosync --tray --setup on the first device.")
        key("Home", "Down")
        c.add("↓", "Choose Create a group for a new set of devices.")
        key("Return")
        until("group created", lambda: status().get("group"))
        before = idle()
        assert before["discovery"] and not before["insecure"] and not before["permanent"]["configured"]
        assert before["profile"] == str(folder / "cascade") and before["downloads"]["device"]["mode"] == "automatic"
        panel()
        c.add("Enter", "Confirm, then open the tray to check the new peer.", "menu")
        hover("Settings…")
        c.add("Point", "Find Settings to review the receiving policy.", "menu")
        select("Settings")
        locate("Mutual TLS · authenticated and encrypted")
        c.add("Check", "Read the peer name, automatic receiving and trust mode.")
        assert not checked("Start peer at login") and status()["pid"] == before["pid"]
        c.finish(
            "The desktop created a paired-downloads profile and began discovery. The first peer can now issue invitations. Login startup stayed off."
        )
        dismiss("GoSync Settings")


def welcome_folders(existing):
    from hashlib import sha256

    must_be_guest()
    if existing:
        path = secure_profile()
        snapshot = sha256(path.read_bytes()).digest()
        history = path.with_name("history.json").read_bytes()
    with fresh_launch():
        welcome()
        topic = "E46" if existing else "E45"
        c = Native(
            topic,
            "Import a workspace at first launch" if existing else "Open folder setup at first launch",
            "Use a trusted local configuration with its original history."
            if existing
            else "Choose Folder creates an Open LAN workspace. For mutual TLS, use an existing secure configuration instead.",
            size=(927, 805),
        )
        c.add("Launch", "Run gosync --tray --setup on a fresh profile.")
        key("End")
        if not existing:
            key("Up")
        c.add(
            "End" if existing else "End ↑",
            "Highlight Use existing configuration." if existing else "Select Set up folder sync.",
        )
        key("Return")
        if existing:
            wait_window("Choose existing configuration")
            c.add("Enter", "Choose your existing JSON or YAML file.")
            choose_directory(path, lambda: c.add("Ctrl+L", "Choose the original local workspace configuration."))
        wait_window("Settings")
        if existing:
            until("selected", lambda: status().get("config") == str(path))
            locate("Mutual TLS · authenticated and encrypted")
            c.add("Check", "Review the selected folder and trust mode.")
            point("Start", "push button")
            c.add("Start", "Start is available when you are ready. Leave it stopped for now.")
            assert not checked("Start peer at login")
            assert (
                snapshot == sha256(path.read_bytes()).digest()
                and history == path.with_name("history.json").read_bytes()
            )
        else:
            point("Choose Folder…")
            c.add("Enter", "Settings opens. Locate Choose Folder for a new workspace.")
            select("Choose a synchronization folder")
            c.add("Click", "Review the folder browser. No job starts while you browse.")
            key("Escape")
            wait_window("Settings")
            point("Choose Folder…")
            x("click", "--repeat", 8, 5)
            time.sleep(0.4)
            point("Use Existing…")
            c.add("Cancel", "Use Existing is available if you already have a configuration.")
        assert not status()["running"] and service("is-active") != "active" and service("is-enabled") != "enabled"
        c.finish(
            "GoSync selected the original workspace without starting it or enabling login."
            if existing
            else "The wizard closed without creating a workspace. The peer and login service remain stopped.",
            poster=-2,
        )
        dismiss("GoSync Settings")


def welcome_profiles():
    path = secure_profile()
    with fresh_launch() as folder:
        folder.mkdir(mode=0o700)
        # Reproduce a legacy workspace alongside an initialized downloads
        # profile before either interface has saved a unified selection.
        (folder / "desktop.json").write_text(json.dumps({"config": str(path)}))
        subprocess.run(
            [
                "gosync",
                "downloads",
                "invite",
                "--profile",
                folder / "cascade",
                "--name",
                "Studio",
                "--out",
                folder / "Pairing",
            ],
            check=True,
            capture_output=True,
        )
        assert not (folder / "selected-peer.json").exists()
        subprocess.run(
            ["gtk-launch", "gosync-desktop"], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL
        )
        wait_window("Choose profile")
        c = Native(
            "E47",
            "Choose among existing desktop profiles",
            "This upgrade has two existing profiles and no saved preference. Check each path before choosing.",
            size=(910, 776),
        )
        c.add("Launch", "GoSync found both a workspace and a downloads profile.")
        key("Home")
        c.add("Home", "The first entry points to the permanent workspace.")
        key("End")
        c.add("End", "Highlight the downloads profile ending in cascade.")
        key("Return")
        until("choice saved", lambda: (folder / "selected-peer.json").exists())
        before = idle()
        assert (
            before["profile"] == str(folder / "cascade") and before["running"] and not before["permanent"]["configured"]
        )
        assert not cli("peer", "status", "--config", path)["running"]
        panel()
        c.add("Enter", "Open the tray to inspect the selected peer.", "menu")
        hover("Settings…")
        select("Settings")
        locate("Mutual TLS · authenticated and encrypted")
        point("Open Incoming Folder")
        x("click", "--repeat", 8, 5)
        time.sleep(0.5)
        c.add("Settings", "Scroll to the profile path and check the directory name.")
        assert status()["pid"] == before["pid"]
        c.finish(
            "The tray and CLI use the selected downloads profile. The other workspace stayed stopped.",
            poster=2,
        )
        dismiss("GoSync Settings")


def main():
    groups = {
        "tester": ("install", "intro", "activity", "destinations", "join", "errors", "welcome",
                   "tray-before", "tray-after", "peer-before", "peer-after"),
        "studio": ("login", "before-logout", "after-login", "service", "permanent", "folder-session"),
    }
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("group", choices=groups["tester"] + groups["studio"])
    args = parser.parse_args()
    must_be_guest()
    if Path.cwd() != Path.home() or args.group not in groups[Path.home().name]:
        parser.error("run in the matching disposable guest account’s home directory")
    if args.group == "install":
        install()
    elif args.group == "intro":
        search_tray()
        quit_tray()
        desktop_start()
        dashboard()
    elif args.group == "activity":
        activity()
        transfer_link()
        attach_terminal()
        attach_tray()
        settings()
        folder_launcher(False)
        folder_launcher(True)
        offer()
    elif args.group == "destinations":
        choose_download_inbox(False)
        choose_download_inbox(True)
        for mode in ("manual", "off", "automatic"):
            receiving_mode(mode)
        edit_locations("E34 E37 E38 E36 E35 E39".split())
        leave_tray()
        cli("peer", "stop")
    elif args.group == "join":
        desktop_join()
    elif args.group == "welcome":
        start_group()
        welcome_folders(False)
        welcome_folders(True)
        welcome_profiles()
    elif args.group == "errors":
        terminal_unavailable()
        foreground()
    elif args.group in ("tray-before", "tray-after", "peer-before", "peer-after"):
        login_choice(args.group.startswith("tray"), args.group.endswith("after"))
    elif args.group == "login":
        local_only()
        login(False, True)
        login(True, True)
        # Exercise a clean user service start. An existing detached process
        # can outlive logout under some logind policies.
        leave_tray()
        cli("peer", "stop")
    elif args.group == "before-logout":
        session_boundary()
    elif args.group == "after-login":
        session_boundary(True)
        login(True, False)
        login(False, False)
    elif args.group == "service":
        stop_start()
        folders("E20")
        folders("E09")
        folders("E19")
        choose_incoming()
        folders("E18")
        remove_service()
    elif args.group == "permanent":
        subprocess.run(["gosync", "--mode=background"], capture_output=True, check=True)
        cli("peer", "stop")
        open_indicator()
        setup_folder()
        secure_profile()
        time.sleep(2)
        import_profile()
        sync_actions()
        toggle_sync()
    elif args.group == "folder-session":
        folder_link()


if __name__ == "__main__":
    main()
