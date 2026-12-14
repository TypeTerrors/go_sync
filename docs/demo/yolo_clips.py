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
from peer_yolo import start_group
from setup_wizard import DOWN, fresh


def yolo(binary, topic):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1" or {n for _, n in socket.if_nameindex()} != {"lo", "mirror0"}:
        raise RuntimeError("Use docs/demo/isolated.sh")
    password = secrets.token_hex(24)
    with Lab(binary) as lab:
        fresh(lab, "Desktop", "Atlas" if topic == "A45" else "Laptop")
        if topic == "A44":
            return wizard(lab, password)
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


def wizard(lab, password):
    with lab.terminal("Desktop", "--setup") as ui:
        ui.wait("Setup wizard")
        c = Clip(lab.binary, "A44", "Set up a YOLO group with shared controls", ui,
                 prerequisite="Run `gosync --setup` on a fresh profile. Use a long, unique password. Everyone who knows it can join on the LAN and manage receiving settings on every member.")
        c.press("2", "Choose Cascade for independent copies on several computers.", "Who can participate?")
        c.press("↓ × 3", "Highlight YOLO to share inbox and receiving controls.", "› ○ YOLO", input=DOWN * 3)
        c.press("Space", "Select YOLO. This computer will send and receive.", "● YOLO")
        c.press("↓ Space", "Open the masked password field.", "Shared password", input=DOWN + " ")
        c.paste(password, "Enter the password you will use on the other computers.")
        c.press("Enter", "Keep the password in this draft.", "› Password")
        c.press("Enter", "Check who can browse folders and change this inbox.", "Apply YOLO", ms=3300)
        assert not status(lab, "Desktop")["running"] and "browse folder names" in ui.text()
        c.press("a", "Start this peer. The terminal can now close.", "YOLO stays on")
        peer = status(lab, "Desktop")
        assert peer["role"] == "service" and peer["lan"] == "yolo"
        assert password.encode() not in ui.raw
        c.finish("The first computer is ready. On a fresh second computer, run `gosync --yolo` and enter the same password. Existing profiles can save a separate YOLO setup and choose whether to switch.", poster=2)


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
        c.press("Enter", "Open Projects and check its free space.", "Use this folder")
        c.press("u", "Review the current and proposed paths on Desktop.", "Review default inbox", ms=2700)
        c.press("a", "Apply the choice and wait for Desktop to confirm.", "Applied on Desktop")
        assert Path(lab.downloads("Desktop", "list")["folder"]) == folder
        c.finish("Desktop uses Projects for new downloads and copies. Existing jobs and files stay in place. Use **↑↓** to move, **Enter** or **→** to open, **←** or **Backspace** to go up, **PgUp/PgDn** for more folders and **Esc** to go back.", poster=5)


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
        c.finish("Desktop confirmed the new inbox. A name already in use is rejected. To cancel before applying, press **Esc**.", poster=7)
