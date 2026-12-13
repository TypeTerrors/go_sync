"""Record the actual setup wizard. Use only disposable private homes and groups."""

import json
import os
import secrets

from clips import Clip
from commands import prompt, shell
from peer_lab import Lab
from setup_wizard import fresh


def wizard(binary, topic):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1" or os.uname().nodename != "Atlas":
        raise RuntimeError("Use docs/demo/isolated.sh")
    with Lab(binary) as lab:
        if topic == "A39":
            lab.setup(["Atlas", "Studio"])
            return extra_profile(lab)
        fresh(lab, "Atlas")
        if topic == "A36":
            return compare(lab)
        if topic == "A40":
            return receiver(lab)
        return sync(lab, topic)


def compare(lab):
    with shell(lab) as ui:
        c = Clip(
            lab.binary,
            "A36",
            "Choose how this computer shares files",
            ui,
            prerequisite="The wizard is optional. Bare `gosync` keeps the existing quick launch.",
        )
        prompt(
            c,
            "gosync --setup",
            "Open the wizard. Previewing a preset does not start a peer.",
        )
        ui.send("\r", 0.1)
        ui.wait("Setup wizard")
        c.motion("Enter", "Solo keeps each download on this computer.", 2.4)
        ui.send("\x1b[C", 0.1)
        ui.wait("NAS → Movies")
        c.motion(
            "→",
            "Cascade relays verified chunks. Each finished copy is independent.",
            4.6,
        )
        ui.send("\x1b[C", 0.1)
        ui.wait("Deletions sync too")
        c.motion("→", "Folder Sync keeps applying changes, including deletions.", 3.6)
        c.press("m", "Pause the diagrams. Press m again to animate.", "Static")
        c.press(
            "←",
            "Return to Cascade. The device starting a download is its origin.",
            "NAS → Movies",
        )
        c.press(
            "Esc",
            "Leave without creating a profile.",
            lambda x: x.count("Atlas $") >= 2,
        )
        assert not lab.profile("Atlas").parent.exists()
        c.finish(
            "Preview left the machine unchanged. Use **1**, **2**, **3**, **Tab** or **Shift+Tab** to choose. **↑↓** or **j/k** move between fields. **Space** or **e** edits. **Enter** opens review. **Esc** or **Backspace** returns to the draft. Only **a** on review applies it. Set `GOSYNC_REDUCED_MOTION=1` to start with static diagrams.",
            poster=29,
        )


def sync(lab, topic):
    join = topic == "A38"
    path = lab.home("Atlas") / "Work"
    path.mkdir()
    if join:
        lab.setup(["Issuer"])
        lab.run(
            "Issuer",
            "downloads",
            "invite",
            "--name",
            "Atlas",
            "--out",
            lab.home("Atlas") / "Invitation",
        )
    else:
        (path / "example.txt").write_text("example\n")
    title = (
        "Join a trusted Folder Sync group"
        if join
        else "Create a private Folder Sync group"
    )
    prerequisite = (
        "Start `gosync --setup` with an empty `~/Work` folder. Obtain a distinct identity and the same folder ID from the group owner. Here the ID is `workspace`."
        if join
        else "Back up and review `~/Work` first. Run `gosync --setup` on the computer with the initial files."
    )
    with lab.terminal("Atlas", "--setup") as ui:
        ui.wait("Setup wizard")
        c = Clip(lab.binary, topic, title, ui, prerequisite=prerequisite)
        c.press(
            "3",
            "Choose Folder Sync. Trusted devices can edit and delete files.",
            "Folder ID",
        )
        if join:
            c.press(
                "Space", "Switch from creating a group to joining one.", "Join a group"
            )
        c.press("↓", "Choose Sync folder.", "› Sync folder")
        c.press("Space", "Edit the local folder path.", "Ctrl+U clears")
        c.paste(
            "~/Work",
            "Use an existing empty folder."
            if join
            else "Point to the reviewed folder on this device.",
        )
        c.press("Enter", "Keep this path in the draft.", "› Sync folder")
        if join:
            c.press(
                "↓ × 2",
                "Keep the matching folder ID and highlight Identity.",
                "› Identity",
                input="\x1b[B" * 2,
            )
            c.press("Space", "Open the identity directory field.", "Ctrl+U clears")
            c.paste("~/Invitation", "Use only the directory issued to this computer.")
            c.press(
                "Enter × 2",
                "Keep the path and review what this group can change.",
                "Review setup",
                input="\r\r",
            )
        else:
            c.press(
                "↓",
                "Keep workspace or edit the shared folder ID with Space.",
                "› Folder ID",
            )
            c.press(
                "Enter", "Read the warning about edits and deletions.", "Review setup"
            )
        c.press(
            "a",
            "Save the profile. Enter starts sync and Esc closes this screen.",
            "✓ Saved",
        )
        config = json.loads((lab.profile("Atlas").parent / "default.json").read_text())
        assert (
            config["folder-id"] == "workspace"
            and config["receive-mode"] == "off"
            and not config.get("insecure")
        )
        assert not lab.command("Atlas", "--status", "--json")["running"]
        c.finish(
            "GoSync saved the private configuration. **Enter** runs Folder Sync in the foreground. **Esc** closes the wizard with the profile saved. Subsequent bare launches use the saved default. Scroll long summaries with **↑↓**.",
            poster=-2,
        )


def extra_profile(lab):
    lab.start("Atlas")

    def status():
        return lab.command("Atlas", "--status", "--json")

    initial = status()
    with lab.terminal("Atlas", "--mode=terminal") as ui:
        ui.wait("Connected to service")
        c = Clip(
            lab.binary,
            "A39",
            "Save a second profile from Settings",
            ui,
            prerequisite="Open the terminal on an existing profile. Use a separate local folder for the new one.",
        )
        c.press("F2", "Open the menu.", "Settings")
        c.press("4", "Open Settings.", "Setup wizard")
        c.press("↑", "Wrap to Setup wizard.", "› Setup wizard")
        c.press("Enter", "Create a separate Solo profile.", "Use this computer only")
        c.press("Space", "Edit where this new profile saves files.", "Ctrl+U clears")
        c.press("Ctrl+U", "Clear the proposed folder.")
        c.paste("~/Personal", "Use a separate download folder.")
        c.press(
            "Enter × 2",
            "Finish editing and review the new profile.",
            "Review setup",
            input="\r\r",
        )
        c.press(
            "a",
            "Save and note the command for opening this profile.",
            "previous profile",
        )
        c.press("Enter", "Return to Settings on the original peer.", "› Setup wizard")
        assert (
            status()["pid"] == initial["pid"]
            and status()["profile"] == initial["profile"]
        )
        c.finish(
            "The existing peer and its default stayed unchanged. The saved screen gives the exact command to open the new profile.",
            poster=8,
        )


def receiver(lab):
    phrase = secrets.token_hex(22)
    with lab.terminal("Atlas", "--setup") as ui:
        ui.wait("Setup wizard")
        c = Clip(
            lab.binary,
            "A40",
            "Set up a private Cascade receiver",
            ui,
            prerequisite="Run `gosync --setup` on the receiving computer. Use a strong private phrase shared only with your devices.",
        )
        c.press("2", "Choose Cascade. Any device can start a download.", "Send only")
        c.press(
            "Space",
            "Enable a receiving service that can stay on after you leave.",
            "Receive automatically",
        )
        c.press("↓", "Keep Named LAN as the trust method.", "› Trust")
        c.press("↓", "Highlight Phrase.", "› Phrase")
        c.press("Space", "Open the masked input.", "Private phrase")
        c.press(
            "Paste",
            "Use the same strong phrase on your own devices.",
            input="\x1b[200~" + phrase + "\x1b[201~",
        )
        c.press("Enter", "Keep the phrase in the draft.", "· set")
        c.press(
            "Enter", "Review the inbox, trust and service lifetime.", "Review setup"
        )
        c.press(
            "a", "Apply and connect to the receiving service.", "Connected to service"
        )
        assert phrase.encode() not in ui.raw
        c.finish(
            "GoSync connected to a running private service. Closing the terminal leaves it running. This choice does not install a login item. On a temporary origin choose **Send only** with the same phrase.",
            poster=7,
        )
    state = lab.command("Atlas", "--status", "--json")
    assert state["running"] and state["role"] == "service" and state["lan"] == "named"
