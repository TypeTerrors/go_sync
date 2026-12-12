#!/usr/bin/env python3
"""Exercise native GoSync settings on a private X11 display and session bus.

Run only in a disposable display, e.g. Xvfb, Openbox and dbus-run-session,
using a scratch HOME and XDG_RUNTIME_DIR. Never point this at a real session.
"""
import argparse
import os
from pathlib import Path
import subprocess
import time

import gi
gi.require_version("Atspi", "2.0")
from gi.repository import Atspi

from peer_lab import Lab, until
from peer_lifetime import tray


def isolated():
    if os.getenv("GOSYNC_ISOLATED_DESKTOP") != "1" or not os.getenv("DISPLAY"):
        raise RuntimeError("requires an isolated X11 desktop with GOSYNC_ISOLATED_DESKTOP=1")
    Atspi.init()


def nodes(parent=None):
    if parent is None:
        parent = Atspi.get_desktop(0)
    try:
        for i in range(parent.get_child_count()):
            child = parent.get_child_at_index(i)
            if child:
                yield child
                yield from nodes(child)
    except Exception:
        # The toolkit can destroy a transient dialog during enumeration.
        return


def find(name, role=None):
    for node in nodes():
        try:
            if (not role or node.get_role_name() == role) and node.get_name() == name:
                return node
        except Exception:
            continue
    return None


def locate(name, role=None):
    try:
        return until(name, lambda: find(name, role), timeout=7)
    except AssertionError:
        print(x("search", "--onlyvisible", "--name", ".", "getwindowname", "%@"))
        print([(n.get_role_name(), n.get_name()) for n in nodes() if n.get_name()][:76])
        raise


def x(*args):
    return subprocess.check_output(["xdotool", *map(str, args)], text=True).strip()


def key(*keys):
    x("key", "--clearmodifiers", *keys)
    time.sleep(.18)


def write(value):
    x("type", "--delay", "6", "--clearmodifiers", "--", value)
    time.sleep(.2)


def point(name, role=None):
    node = locate(name, role)
    rect = node.get_component_iface().get_extents(Atspi.CoordType.SCREEN)
    assert rect.width > 0 and rect.height > 0 and min(rect.x, rect.y) >= 0, (name, rect.x, rect.y)
    # --sync waits forever when the pointer is already over this cell.
    x("mousemove", rect.x + rect.width//2, rect.y + rect.height//2)
    time.sleep(.18)


def click(name, role=None, count=1):
    point(name, role)
    x("click", "--repeat", count, 1)
    time.sleep(.3)


def choose_directory(path, before_submit=None):
    time.sleep(.45)
    key("ctrl+l")
    def focused():
        return next((n for n in nodes() if n.get_state_set().contains(Atspi.StateType.FOCUSED)
                     and n.get_editable_text_iface()), None)
    entry = until("editable path", focused)
    gi.require_version("Gtk", "3.0")
    gi.require_version("Gdk", "3.0")
    from gi.repository import Gtk, Gdk
    clipboard = Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD)
    clipboard.set_text(str(path), -1)
    key("ctrl+a")
    x("key", "ctrl+v")
    end = time.monotonic() + .5
    while time.monotonic() < end:
        while Gtk.events_pending():
            Gtk.main_iteration_do(False)
        time.sleep(.01)
    length = Atspi.Text.get_character_count(entry)
    actual = Atspi.Text.get_text(entry, 0, length)
    if actual.rstrip("/") != str(path):
        print("edits", [(n.get_role_name(), n.get_name(), Atspi.Text.get_text(n, 0, Atspi.Text.get_character_count(n))) for n in nodes() if n.get_editable_text_iface()])
    assert actual.rstrip("/") == str(path), (actual, str(path))
    if before_submit:
        before_submit()
    key("Return")
    time.sleep(.4)


def add_destination(lab, menu, name="Studio"):
    path = lab.home(name) / "Cinema"
    path.mkdir()
    menu.activate("Settings…")
    locate("Download Destinations…")
    time.sleep(.3)
    click("Download Destinations…")
    locate("Add a destination…")
    key("Home", "Return")
    locate("GoSync · Choose a download folder")
    choose_directory(path)
    locate("GoSync · Name destination")
    time.sleep(.35)
    write("Media")
    key("Return")
    locate("GoSync · Download settings saved")
    key("Return")
    b = lab.command(name, "destinations", "list")
    assert len(b["entries"]) == 1
    entry = b["entries"][0]
    assert entry["path"] == str(path) and entry["label"] == "Media" and not entry.get("senders"), entry
    print("PASS · native tray, GTK settings, folder selection and private destination on the live host")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary", type=Path)
    args = p.parse_args()
    isolated()
    with Lab(args.binary) as lab:
        lab.setup(["Studio"])
        lab.start("Studio")
        with tray(lab, "Studio", True) as menu:
            add_destination(lab, menu)
