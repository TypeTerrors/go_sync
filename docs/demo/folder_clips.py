"""Folder Transfer Manager examples with actual paired peers and growing files."""

from contextlib import contextmanager
from pathlib import Path

from clips import Clip
from peer_lab import Lab, MIB, until
from routing_clips import keys


def address(lab, name):
    return "127.0.0.1:" + str(lab.ports[name])


def session(lab, who, sid=None):
    jobs = lab.command(who, "session", "list")["sessions"]
    return next((j for j in jobs if not sid or j["id"] == sid), None)


def create(lab, source, names=("Studio",)):
    peers = [x for n in names for x in ("--peer", address(lab, n))]
    return lab.command("Atlas", "session", "create", "--source", source, "--label", source.name, *peers)["id"]


def matching(file, data):
    try:
        return file.read_bytes() == data
    except FileNotFoundError:
        return False


def targets(lab, sid, names, file):
    def accepted(name):
        j = session(lab, name, sid)
        return Path(j["folder"]) if j and j.get("folder") else None

    folders = [until(n + " accepts", lambda: accepted(n), 25) for n in names]
    assert len({p.name for p in folders}) == len(folders)
    for n, p in zip(names, folders):
        assert p.is_relative_to(lab.home(n))
    check_data(file, folders)
    return folders


def check_data(file, folders):
    original = file.read_bytes()
    until("all received current file", lambda: all(matching(f / file.name, original) for f in folders), 30)


@contextmanager
def manager(screen, lab, who="Atlas"):
    with screen(lab, who) as ui:
        keys(ui, "F2", "2")
        ui.wait("Connected · " + who)
        yield ui


def folders(binary, topic, ready, screen):
    if topic in ("F10", "F11", "F12", "F13"):
        from permanent_clips import permanent

        permanent(binary, topic)
        return
    if topic in ("F14", "F15", "F16"):
        from command_clips import commands

        commands(binary, topic)
        return
    manual = topic in ("F05", "F19")
    names = ["Studio"] if manual else ["Studio", "Mini"]
    if topic == "F06":
        names += ["Desk", "Lounge", "Field", "Edit", "Cabin", "Lake", "Bay"]
    with Lab(binary) as lab:
        lab.setup(["Atlas", *names])
        lab.start("Atlas")
        for name in names:
            lab.start(name, "Atlas", mode="manual" if manual else "automatic")
            lab.command("Atlas", "session", "add-peer", address(lab, name))
        source = lab.home("Atlas") / "Clips"
        source.mkdir()
        file = source / "Coastline.bin"
        if topic not in ("F01", "F02", "F21"):
            file.write_bytes(lab.feed.block * 16)
        if topic in ("F01", "F02", "F03", "F04", "F18", "F21", "F22"):
            with manager(screen, lab) as ui:
                wizard(lab, topic, ui, source, file, names, screen)
        elif manual:
            manual_offer(lab, topic, screen, source, file)
        elif topic in ("F17", "F20"):
            find(lab, topic, screen, source, file)
        elif topic in ("F06", "F07", "F08", "F09"):
            details(lab, topic, screen, source, file, names)
        else:
            raise ValueError(topic)


def wizard(lab, topic, ui, source, file, names, screen):
    start = "Open **F2 → 2 Folder Transfers** on Atlas. Mini and Studio belong to the same group."
    if topic in ("F01", "F02", "F21"):
        title = {
            "F01": "Select an empty folder for a growing download",
            "F02": "Type a path and create a folder",
            "F21": "Browse up and refresh a folder",
        }[topic]
        c = Clip(lab.binary, topic, title, ui, prerequisite=start)
        c.show("Start", "Check the connected device in Transfer Manager.")
        c.press("n", "Begin a new temporary transfer.", "Choose a source folder")
        if topic == "F02":
            c.press("Tab", "Switch to the editable path.", "Ctrl+N Create typed folder")
            c.type("/Takes", "Append a new directory name to the current path.")
            typed = source.with_name("Takes")
            assert not typed.exists()
            c.press("Ctrl+N", "Create Takes deliberately and enter it.", str(typed))
            until("directory created", lambda: typed.is_dir())
            c.press("Enter", "Choose the typed directory.", "Select receiving computers")
            assert str(typed) in ui.text()
            c.finish(
                "The new source exists and is ready for receiver selection. No session has started.", poster=-2
            )
        else:
            c.press("End", "In this example Clips is the last directory. Highlight it.", "│ Clips/")
            c.press("Enter", "Open Clips. It can be empty when the transfer starts.", "Folder: " + str(source))
            if topic == "F21":
                extra = source.with_name("Takes")
                c.press("←", "Go back to the parent directory.", "Clips/")
                extra.mkdir()
                c.press("r", "Refresh after another app creates a folder called Takes.", "Takes/")
                c.press("End", "Highlight the new folder in the browser.", "│ Takes/")
                c.press("Enter", "Check the new path above the directory list.", "Folder: " + str(extra))
                c.finish("The browser found the new folder without restarting the wizard.", poster=5)
            else:
                c.press(
                    "Ctrl+S",
                    "Use the current folder. Check the source on the next screen.",
                    "Select receiving computers",
                )
                assert "Source: " + str(source) in ui.text() and not list(source.iterdir())
                c.finish("An empty source folder is selected and can receive new files from the downloading app.")
        assert not session(lab, "Atlas")
        return
    keys(ui, "n", "End", "Enter", "Ctrl+S")
    ui.wait("Select receiving computers")
    assert str(source) in ui.text()
    if topic == "F03":
        c = Clip(
            lab.binary,
            topic,
            "Select the receivers for a folder transfer",
            ui,
            prerequisite=start + " Choose Clips as the source.",
        )
        c.show("Start", "Check each computer’s receive policy and inbox label.", "Automatic → GoSync")
        c.press("Space", "Mark the first receiver, Mini.", "[x] Mini")
        c.press("↓", "Highlight Studio.")
        c.press("Space", "Add Studio and check the selected count.", "2 selected")
        c.press("Enter", "Review both names and the one-way transfer direction.", "Review transfer")
        assert all(n in ui.text() for n in names) and not session(lab, "Atlas")
        c.finish("Both devices appear in review. Starting the transfer is a separate action.", poster=3)
        return
    if topic == "F18":
        c = Clip(
            lab.binary,
            topic,
            "Find a folder receiver by name",
            ui,
            prerequisite=start + " Choose Clips as the source.",
        )
        c.show("Start", "Begin with the list of receiving computers.", "[ ] Studio")
        c.press("/", "Filter by device name.", "Filter:")
        c.type("Studio", "Narrow the list to Studio.")
        c.press("Enter", "Keep the filter active while selecting devices.", "Esc Clear filter")
        assert "Mini" not in ui.text()
        c.press("Space", "Mark only Studio.", "[x] Studio")
        c.press("Esc", "Clear the filter. Studio stays checked.", "[ ] Mini")
        assert "[x] Studio" in ui.text()
        c.press("Enter", "Review the single intended receiver.", "Review transfer")
        assert "Studio" in ui.text() and "Mini" not in ui.text()
        c.finish("The checked receiver stayed selected across filter changes.", poster=-2)
        return
    keys(ui, "Space", "↓", "Space", "Enter")
    ui.wait("Review transfer")
    if topic == "F22":
        c = Clip(
            lab.binary,
            topic,
            "Revise the folder transfer before sending",
            ui,
            prerequisite="Select Mini and Studio and open Review transfer.",
        )
        c.show("Start", "Both receivers are in the proposed transfer.")
        c.press("Esc", "Go back to the receiver list without sending files.", "2 selected")
        c.press("Space", "Uncheck the highlighted receiver, Studio.", "1 selected")
        c.press("Enter", "Review the revised list. Only Mini remains.", "Review transfer")
        assert "Studio" not in ui.text() and "Mini" in ui.text()
        c.press("Esc", "You can still go back before starting.", "1 selected")
        assert not any(session(lab, n) for n in lab.ports)
        c.finish("No peer created a session or received files while the selection changed.", poster=3)
        return
    c = Clip(
        lab.binary,
        topic,
        "Start a one-way folder transfer",
        ui,
        prerequisite="Select Clips and mark Mini and Studio. Both receivers are in Automatic mode.",
    )
    c.show("Review", "Confirm the source, receivers and one-way direction.", "Review transfer")
    c.press("Enter", "Start watching the source directory.", "State: watching")
    sid = session(lab, "Atlas")["id"]
    dest = targets(lab, sid, names, file)
    ui.wait(lambda s: s.count("accepted") >= 2)
    c.show("Check", "Look for two accepted rows and distinct directory names.")
    for root, n in zip(dest, names):
        with manager(screen, lab, n) as receiver:
            receiver.wait("Clips · watching")
            c.ui = receiver
            c.press("Enter", "On " + n + ", inspect the folder allocated for this session.", str(root))
    c.ui = ui
    c.show("Atlas", "Leave the session watching until the external download finishes.", "Finish and verify")
    c.finish("Both peers received the same data in separate directories. No approval was required.", poster=2)


def manual_offer(lab, topic, screen, source, file):
    sid = create(lab, source)
    until("manual offer", lambda: session(lab, "Studio", sid))
    folder = lab.home("Studio") / "Box"
    folder.mkdir()
    accept = topic == "F05"
    with manager(screen, lab, "Studio") as ui:
        c = Clip(
            lab.binary,
            topic,
            "Accept a folder into an empty directory" if accept else "Decline a folder transfer",
            ui,
            prerequisite="Studio receives folder transfers manually. Atlas offered a folder called Clips.",
        )
        c.show("Studio", "Open Folder Transfers and find the pending offer.", "Clips · offered")
        c.press("Enter", "Check the session ID and source before deciding.", "Source computer: Atlas")
        if accept:
            c.press("a", "Choose a directory reserved for this session.", "Choose an empty destination")
            c.press("End", "In this example Box is the last empty folder.", "│ Box/")
            c.press("Enter", "Open Box and check its path.", "Folder: " + str(folder))
            c.press("Ctrl+S", "Accept the transfer into the current folder.", "State: watching")
            check_data(file, [folder])
            assert session(lab, "Studio", sid)["folder"] == str(folder)
            c.show("Ready", "Studio now receives changes while Atlas watches the source.", "1.0 MiB")
            c.finish("Studio saved the first file in Box. Only this session owns the directory.", poster=4)
        else:
            c.press("c", "Review the offer you are about to decline.", "Cancel this session?")
            c.press("Enter", "Decline on Studio.", "State: canceled")
            assert not session(lab, "Studio", sid).get("folder")
            with manager(screen, lab) as a:
                a.wait("Clips")
                c.ui = a
                c.press("Enter", "Check the canceled receiver row on Atlas.", "Studio · canceled")
                c.finish(
                    "Studio declined the session without allocating a folder or receiving any content.", poster=2
                )


def find(lab, topic, screen, source, file):
    if topic == "F20":
        with manager(screen, lab) as ui:
            c = Clip(lab.binary, topic, "Refresh the session list", ui)
            c.show("Start", "Check the device and the empty list.", "No transfer sessions")
            sid = create(lab, source)
            c.press("r", "Ask the running host for a fresh list of sessions.", "Clips ·")
            targets(lab, sid, ["Studio"], file)
            c.press("Enter", "Inspect Clips and look for Studio’s acceptance.", "Studio · accepted")
            c.press("Esc", "Return to the live list. The session is still watching.", "Clips · watching")
            c.finish("The refreshed row opened the same active session the host reported.", poster=2)
        return
    sid = create(lab, source)
    second = source.with_name("Drafts")
    second.mkdir()
    other = create(lab, second)
    targets(lab, sid, ["Studio"], file)
    with manager(screen, lab) as ui:
        c = Clip(
            lab.binary,
            topic,
            "Search the session list",
            ui,
            prerequisite="Atlas has two active folder sessions called Drafts and Clips.",
        )
        c.show("Start", "Locate the list of temporary transfers.", "Drafts")
        c.press("/", "Open the list filter.", "Filter:")
        c.type("Clips", "Narrow the list to the older transfer.")
        c.press("Enter", "Keep the filter and check the matching name.", "Esc Clear filter")
        assert "Drafts" not in ui.text()
        c.press("Enter", "Open the matching session and check its full ID.", sid)
        assert other not in ui.text()
        c.press("Esc", "Return to the filtered list.", "Esc Clear filter")
        c.press("Esc", "Clear the filter. Both rows are visible again.", "Drafts")
        assert "│ Clips" in ui.text()
        c.finish("Opening and clearing a search kept the original Clips session selected.", poster=-2)


def finish(lab, sid, names, file, folders):
    until("receipt verification", lambda: session(lab, "Atlas", sid)["state"] == "complete", 40)
    result = session(lab, "Atlas", sid)
    assert result["final_digest"] and len(result["participants"]) == len(names)
    assert all(p["receipt"] and p["state"] == "complete" for p in result["participants"])
    until(
        "receivers finish local verification",
        lambda: all(session(lab, n, sid)["state"] == "complete" for n in names),
        30,
    )
    assert all(session(lab, n, sid)["final_digest"] == result["final_digest"] for n in names)
    check_data(file, folders)


def details(lab, topic, screen, source, file, names):
    sid = create(lab, source, names)
    folders = targets(lab, sid, names, file)
    title = {
        "F06": "Inspect a growing file across receivers",
        "F07": "Finish and verify the folder session",
        "F08": "Cancel a folder session and keep the files",
        "F09": "Resume the same folder session",
    }[topic]
    if topic == "F09":
        lab.command("Atlas", "session", "cancel", sid)
        until("interrupted", lambda: all(session(lab, n, sid)["state"] == "interrupted" for n in names))
        with file.open("ab") as writer:
            writer.write(lab.feed.block * 16)
        assert all((root / file.name).stat().st_size == MIB for root in folders)
    with manager(screen, lab) as ui:
        required = {
            "F06": "Nine receivers are following Clips while another app appends to a file.",
            "F07": "Stop the external download or writer first. The receiver copies are already up to date.",
            "F08": "Atlas is sending Clips to two paired receivers.",
            "F09": "The writer appended data while the session was canceled. The receiver directories were retained.",
        }
        c = Clip(lab.binary, topic, title, ui, prerequisite=required[topic])
        c.show("Start", "Select Clips on Atlas, the source of this folder session.", "Clips ·")
        c.press("Enter", "Read the session ID, state and current counters.", sid)
        if topic == "F06":
            ui.wait("PgUp/PgDn")
            with file.open("ab", buffering=0) as writer:
                for size in [2, 3]:
                    writer.write(lab.feed.block * 16)
                    check_data(file, folders)
                    c.show(
                        "Watch",
                        "The file is still open. Look for more snapshot bytes.",
                        f"Snapshot bytes: {size}.0 MiB",
                    )
                c.press("PgDn", "Scroll through the receiver list to the last device.", "Finish and verify")
                assert all(n + " · accepted" in ui.text() for n in names)
                c.press("Home", "Return to the top to compare the updated totals.", sid)
                assert not writer.closed and all(session(lab, n, sid)["state"] != "complete" for n in names)
            c.finish(
                "All nine receivers matched the growing file before its writer closed. The session kept watching.",
                poster=-2,
            )
        elif topic == "F08":
            prev = file.read_bytes()
            c.press("c", "Review the cancellation. Existing files are retained.", "Cancel this session?")
            c.press("Esc", "Go back without interrupting the session.", "State: watching")
            c.press("c", "Check the session once more before stopping it.", "Cancel this session?")
            c.press("Enter", "Stop only this session. Its resume record stays available.", "State: canceled")
            until("interrupted", lambda: all(session(lab, n, sid)["state"] == "interrupted" for n in names))
            with file.open("ab") as writer:
                writer.write(lab.feed.block)
            assert all(matching(root / file.name, prev) for root in folders)
            c.press("Esc", "The canceled row remains available for later.", "Clips · canceled")
            c.finish("Atlas stopped sending changes. Both receivers retained their earlier files.", poster=2)
        else:
            if topic == "F09":
                c.press("r", "Resume the existing session after the writer has closed.", "State: watching")
                check_data(file, folders)
                assert all(session(lab, n, sid)["folder"] == str(root) for n, root in zip(names, folders))
                c.show(
                    "Check", "The original directories have caught up with the source.", "Snapshot bytes: 2.0 MiB"
                )
            c.press(
                "f",
                "Review Finish and Verify only after the writer closes.",
                "Finish and verify this session?",
                ms=3000,
            )
            c.press("Enter", "Ask every selected receiver to verify the final manifest.")
            finish(lab, sid, names, file, folders)
            ui.wait(lambda text: text.count("final receipt verified") == len(names), 30)
            c.show("Done", "Look for a verified final receipt from each receiver.")
            if "PgUp/PgDn" in ui.text():
                c.press("PgDn", "Read the final manifest and completion message.", "Complete · the declared")
            c.finish("Both receivers returned verified receipts. Their files match the closed source.", poster=-1)
