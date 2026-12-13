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
            prerequisite="On fresh profiles, `gosync --service` receives new downloads from `gosync` on a trusted LAN. No invitation is required. Use the optional wizard to compare sharing options before starting.",
        )
        prompt(
            c,
            "gosync --setup",
            "Open the wizard. Previewing a preset does not start a peer.",
        )
        ui.send("\r", 0.1)
        ui.wait("Setup wizard")
        c.motion("Enter", "Solo saves Guide.pdf on this computer only.", 2.8)
        ui.send("\x1b[C", 0.1)
        ui.wait("Desktop PC")
        c.motion(
            "→",
            "The laptop and desktop get copies as this computer downloads.",
            5.0,
        )
        ui.send("\x1b[C", 0.1)
        ui.wait("Deletions sync too")
        c.motion("→", "Add a file here. An edit on the other computer comes back.", 4.4)
        c.press("m", "Use a still example. Press m again to animate.", "Static")
        c.press(
            "←",
            "Choose who can join. Then choose how this computer receives files.",
            "Desktop PC",
        )
        c.press(
            "Enter",
            "Review Open LAN. Use it only if you trust every connected network.",
            "Apply Open LAN",
            ms=3000,
        )
        assert "automatically accept files" in ui.text()
        c.press(
            "q",
            "Leave without creating a profile.",
            lambda x: x.count("Atlas $") >= 2,
        )
        assert not lab.profile("Atlas").parent.exists()
        c.finish(
            "Preview left the machine unchanged. Use **1**, **2**, **3**, **Tab** or **Shift+Tab** to choose a preset. **↑↓** or **j/k** move the cursor. **Space** or **e** selects an answer or edits a field. **Enter** on a selected answer opens review. **Esc** or **Backspace** returns to the draft. Only **a** on review applies it. Set `GOSYNC_REDUCED_MOTION=1` to start with static diagrams.",
            poster=31,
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
            prerequisite="Use `gosync --setup` on a fresh profile. For a private Named LAN, share one strong password with your computers. You can skip invitations.",
        )
        c.press("2", "Choose Cascade. Keep automatic sending and receiving.", "Who can participate?")
        c.press("↓", "Highlight the shared password option for a private group.", "› ○ Computers")
        c.press(
            "Space",
            "Select it. Only computers with the same password can join.",
            "● Computers with a shared password",
        )
        c.press("↓ × 2", "Highlight Password.", "› Password", input="\x1b[B" * 2)
        c.press("Space", "Open the masked input.", "Shared password")
        c.press(
            "Paste",
            "Use the same strong password on each computer.",
            input="\x1b[200~" + phrase + "\x1b[201~",
        )
        c.press("Enter", "Keep the password in the draft.", "· set")
        c.press(
            "Enter", "Check Named LAN, the download folder and the receiving service.", "Review setup", ms=3000,
        )
        assert "Named LAN" in ui.text() and "Apply Open LAN" not in ui.text()
        c.press(
            "a", "Apply and connect to the receiving service.", "Connected to service"
        )
        assert phrase.encode() not in ui.raw
        c.finish(
            "The private service stays running when the terminal closes. Setup leaves login items unchanged. Choose **Send only** on a temporary sender and enter the same password. The shell prompt for `--network -` calls it a shared network phrase.",
            poster=6,
        )
    state = lab.command("Atlas", "--status", "--json")
    assert state["running"] and state["role"] == "service" and state["lan"] == "named"
