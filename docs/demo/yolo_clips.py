"""Record opted-in password peers using the production wizard, CLI and TUI."""

import os
from pathlib import Path
import secrets
import socket

from clips import Clip
from commands import prompt, shell
from peer_automatic import connected
from peer_lab import Lab
from peer_roles import status
from peer_yolo import draft, start_group
from setup_wizard import DOWN, ESC, exit_sender, fresh, press


def yolo(binary, topic):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1" or {n for _, n in socket.if_nameindex()} != {"lo", "mirror0"}:
        raise RuntimeError("Use docs/demo/isolated.sh")
    password = secrets.token_hex(24)
    with Lab(binary) as lab:
        fresh(lab, "Desktop", "Atlas" if topic == "A45" else "Laptop")
        if topic in ("A44", "A46"):
            return wizard(lab, password, sender=topic == "A46")
        if topic == "A47":
            return switch(lab, password)
        start_group(lab, "Desktop", password)
        if topic == "A45":
            return join(lab, password)
        start_group(lab, "Laptop", password)
        receiver = connected(lab, "Desktop", "Laptop")["Desktop"]
        folder = lab.home("Desktop") / "Projects"
        folder.mkdir()
        (lab.home("Desktop") / "Photos").mkdir()
        if topic == "D52":
            choose(lab, receiver, folder)
        else:
            create(lab, receiver, folder)


def wizard(lab, password, sender=False):
    name = "Laptop" if sender else "Desktop"
    with lab.terminal(name, "--setup") as ui:
        ui.wait("Setup wizard")
        c = Clip(lab.binary, "A46" if sender else "A44",
                 "Set up a send-only YOLO laptop" if sender else "Set up a YOLO group with shared controls", ui,
                 prerequisite="Run `gosync --setup` on a fresh profile. Use a long, unique password. Everyone who knows it can join on the LAN and manage receiving settings on each receiver.")
        c.press("2", "Choose Cascade for independent copies on several computers.", "Who can participate?")
        c.press("↓ × 3", "Highlight YOLO to share inbox and receiving controls.", "› ○ YOLO", input=DOWN * 3)
        c.press("Space", "Select YOLO. Each computer can choose its own role.", "● YOLO")
        c.press("↓ Space", "Open the masked password field.", "Shared password", input=DOWN + " ")
        c.paste(password, "Enter the password you will use on the other computers.")
        c.press("Enter", "Keep the password in this draft.", "› Password")
        if sender:
            c.press("↓ × 2", "Highlight Send only on this laptop.", "› ○ Send only", input=DOWN * 2)
            c.press("Space", "Select Send only. The laptop skips incoming copies.", "● Send only")
            c.press("Enter", "Review the private group and the local folder.", "Apply YOLO", ms=3400)
            assert "cannot browse" in ui.text() and not status(lab, name)["running"]
            c.press("a", "Start the sender. Closing the last terminal ends sharing.", "Search or paste")
            peer = status(lab, name)
            assert "Send only" in ui.text() and peer["role"] == "interactive" and peer["lan"] == "yolo"
            assert peer["downloads"]["device"]["mode"] == "off" and password.encode() not in ui.raw
            c.finish("On the server choose **Send and receive automatically** with the same YOLO password. The laptop can send downloads and manage receivers. It keeps its own folders private. Reopening `gosync` uses the same send-only profile.", poster=7)
            exit_sender(ui, peer)
            return
        c.press("Enter", "Check who can browse folders and change this inbox.", "Apply YOLO", ms=3300)
        assert not status(lab, "Desktop")["running"] and "browse folder names" in ui.text()
        c.press("a", "Start this peer. The terminal can now close.", "YOLO stays on")
        peer = status(lab, "Desktop")
        assert peer["role"] == "service" and peer["lan"] == "yolo"
        assert password.encode() not in ui.raw
        c.finish("The first computer is ready. On a fresh second computer, run `gosync --yolo` and enter the same password. Existing profiles can save a separate YOLO setup and choose whether to switch.", poster=2)


def switch(lab, password):
    name = "Laptop"
    old = start_group(lab, name, password)
    with lab.terminal(name, "--setup") as ui:
        draft(ui, password, sender=True)
        press(ui, "a", "Stop & switch")
        ui.send(ESC, 0)
        assert ui.process.wait(timeout=5) == 0 and password.encode() not in ui.raw
    with lab.terminal(name) as ui:
        ui.wait("Search or paste")
        c = Clip(lab.binary, "A47", "Switch from a running service to a saved sender", ui,
                 prerequisite="This laptop has an idle service and a saved **Send only** profile. You can also press **s** on the saved screen just after creating that profile. Close any other terminal attached to the service first.")
        c.press("F2", "Open the main menu on the current peer.", "Settings")
        c.press("4", "Open this computer’s settings.", "Saved profiles")
        c.press("p", "Find the service marked Running. Check its device ID.", "Choose a saved profile")
        c.press("↓", "Highlight the profile marked Send only.", "› Cascade")
        c.press("Enter", "Verify the old service ID and the new role before switching.", "Stop & switch", ms=3500)
        assert old["downloads"]["device"]["id"][:8] in ui.text()
        assert status(lab, name)["pid"] == old["pid"]
        c.press("s", "Stop the idle service and open the saved sender.", "Search or paste", ms=3100)
        peer = status(lab, name)
        assert peer["role"] == "interactive" and peer["pid"] != old["pid"]
        assert not lab.command(name, "--status", "--profile", lab.profile(name))["running"]
        c.finish("One peer is active. Both profiles and their files are preserved. **Esc** cancels before the switch. If the service is busy, finish its transfers and reopen Saved profiles. To go back, choose the old profile and confirm **Restart & make default**.", poster=4)
        exit_sender(ui, peer)


def join(lab, password):
    with shell(lab, "Atlas") as ui:
        c = Clip(lab.binary, "A45", "Join a YOLO group from the terminal", ui,
                 prerequisite="Desktop is already using YOLO. On Atlas, start with a fresh profile on the same trusted LAN. A regular Named LAN with the same password remains separate.")
        prompt(c, "gosync --yolo", "On the next computer, start YOLO.")
        c.press("Enter", "Read what the group can change on this computer.", "YOLO group password:", ms=2700)
        ui.send(password + "\r", 0.15)
        receiver = connected(lab, "Atlas", "Desktop")["Desktop"]
        c.show("Password", "Enter the same password privately. GoSync finds Desktop.", "Automatic copies")
        assert password.encode() not in ui.raw
        c.press("Ctrl+P", "Open Peers and check Desktop’s device ID.", receiver)
        c.press("s", "Open its settings without an individual grant.", "shares these controls")
        assert receiver in ui.text() and "Default inbox" in ui.text()
        c.finish("Both computers can send, receive and manage each other’s inbox. For a background-only start, use `gosync --service --yolo`. Keep the password out of the command line.", poster=3)


def choose(lab, receiver, folder):
    archive = folder / "Archive"
    archive.mkdir()
    original = archive / "unchanged.txt"
    original.write_text("synthetic")
    with lab.terminal("Laptop", "--mode=terminal") as ui:
        ui.wait("Search or paste")
        c = Clip(lab.binary, "D52", "Choose a folder on a YOLO peer", ui,
                 prerequisite="Both computers use the same YOLO password. On Laptop, open `gosync`. This changes Desktop’s default inbox for future downloads and incoming copies.")
        c.press("Ctrl+P", "Select Desktop and check the device ID.", receiver)
        c.press("s", "Open Desktop’s receiving settings.", "shares these controls")
        c.press("↓", "Highlight the current default inbox.", "› Default inbox")
        c.press("Enter", "Browse locations on Desktop.", "Starting places")
        c.press("Enter", "Open the home folder. Only folder names appear.", "Projects/")
        c.press("↓", "Highlight Projects.", "› Projects/")
        c.press("Space", "Review Projects without descending into Archive.", "Review default inbox", ms=2800)
        c.press("Esc", "Go back and see Archive inside Projects.", "Use this folder")
        assert "Archive/" in ui.text() and "unchanged.txt" not in ui.text()
        assert Path(lab.downloads("Desktop", "list")["folder"]) != folder
        c.press("Enter", "Choose Use this folder. Check the full path ends in Projects.", "Review default inbox", ms=3000)
        c.press("a", "Apply the choice and wait for Desktop to confirm.", "Applied on Desktop")
        assert Path(lab.downloads("Desktop", "list")["folder"]) == folder and original.read_text() == "synthetic"
        c.finish("Desktop uses Projects for new downloads and copies. Archive and its files stay in place. **Space** reviews a highlighted folder. **Enter** opens a folder or selects **Use this folder**. **u** also reviews the open folder. Use **←** or **Backspace** to go up, **PgUp/PgDn** for more folders and **Esc** to go back.", poster=7)


def create(lab, receiver, folder):
    with shell(lab, "Laptop", RECEIVER=receiver) as ui:
        c = Clip(lab.binary, "D53", "Create a new inbox on a YOLO peer", ui,
                 prerequisite="Open an online YOLO receiver from **Activity → Peers** with a double-click. The equivalent command below uses `RECEIVER` set to the full ID shown in **Ctrl+P**.")
        prompt(c, 'gosync downloads --peer-settings "$RECEIVER"', "Open the exact peer selected in Activity.")
        c.press("Enter", "Verify the receiver’s ID before editing.", "shares these controls")
        assert receiver in ui.text()
        c.press("↓ Enter", "Choose Default inbox.", "Starting places", input=DOWN + "\r")
        c.press("Enter", "Open Desktop’s home folder.", "Projects/")
        c.press("↓ Enter", "Open Projects as the parent of the new inbox.", "Use this folder", input=DOWN + "\r")
        c.press("n", "Start a new folder inside Projects.", "New inbox folder")
        c.paste("Team copies", "Enter one new folder name.")
        c.press("Enter", "Review the full location before creating anything.", "Create and use", ms=2700)
        inbox = folder / "Team copies"
        assert not inbox.exists()
        c.press("a", "Create the folder and set it as Desktop’s inbox.", "Applied on Desktop")
        assert inbox.is_dir() and Path(lab.downloads("Desktop", "list")["folder"]) == inbox
        assert "› Team copies/" in ui.text()
        (folder / "Reports").mkdir()
        c.press("r", "Refresh the parent to see a folder added on Desktop.", "Reports/")
        assert "› Team copies/" in ui.text()
        c.finish("Desktop confirmed the new inbox. GoSync refreshed Projects and highlighted Team copies. Press **r** to check for later changes or **Esc** to return to settings.", poster=8)
