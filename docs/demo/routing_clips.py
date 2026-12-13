"""Automatic mirrors, optional receiver selection and manual offers."""

from pathlib import Path

from clips import Clip, KEYS
from commands import shell, line
from peer_lab import Lab, MIB, until
from receiving import settings
from transfer_clips import add


def keys(ui, *sequence):
    for k in sequence:
        ui.send(KEYS.get(k, k), 0.19)


def tree(ui):
    keys(ui, "Esc", "3")


def book(lab, *args, who="Studio"):
    return lab.command(who, "destinations", *(args or ["list"]))


def receive(lab, job, who="Studio", minimum=4):
    return until("bytes on " + who, lambda: lab.job(who, job, minimum=minimum * MIB))


def release(lab, job, *names):
    lab.feed.limit = lab.feed.size
    lab.verify(job, *(names or ["Atlas", "Studio"]))


def latest(lab, who="Atlas"):
    return until("queued job", lambda: (lab.downloads(who, "list")["jobs"] or [None])[0])["id"]


def routing(binary, topic, ready, screen):
    if topic in ("D16", "D17", "D18", "D19", "D20", "D26", "D34", "D35"):
        from move_clips import moves

        moves(binary, topic, ready, screen)
        return
    if topic in ("D13", "D15", "D21", "D22", "D23", "D24", "D25", "D28"):
        from choice_clips import choose

        choose(binary, topic, ready, screen)
        return
    names = ["Atlas", "Studio"] + (["Mini"] if topic in ("D02", "D03", "D36", "D37") else [])
    with Lab(binary, size=18 * MIB, delay=0.001) as lab:
        lab.setup(names)
        lab.feed.limit = 5 * MIB
        lab.start("Atlas")
        if topic != "D01":
            manual = topic in ("D05", "D06", "D30", "D31")
            lab.start("Studio", "Atlas", mode="manual" if manual else "automatic")
            if "Mini" in names:
                lab.start("Mini", "Atlas")
            ready(lab, "Atlas", len(names) - 1)
        if topic in ("D01", "D02", "D03", "D36", "D37"):
            routes(lab, topic, screen)
        elif topic in ("D05", "D06", "D31"):
            offers(lab, topic, screen)
        elif topic == "D10":
            command_line(lab)
        elif topic in ("D27", "D29", "D30", "D32", "D33"):
            manage(lab, topic, screen)
        else:
            raise ValueError(topic)


def routes(lab, topic, screen):
    with screen(lab) as ui:
        ui.send("coast\r")
        ui.wait("Coastline After Dark")
        if topic == "D01":
            c = Clip(
                lab.binary,
                topic,
                "Let another device join a download",
                ui,
                prerequisite="Studio is already paired and receives automatically. It starts offline.",
            )
            c.show("Atlas", "No peers are online yet. Choose a result as usual.")
            c.press("d", "Start the download. No receiver menu is needed.", "Coastline.bin")
            job = latest(lab)
            until("local bytes", lambda: lab.job("Atlas", job, minimum=5 * MIB))
            c.press("3", "The download is running locally.", "5.2 MB")
            assert not lab.job("Atlas", job).get("targets")
            lab.start("Studio", "Atlas")
            partial = receive(lab, job)
            assert Path(partial["folder"]).name == "GoSync" and partial["state"] != "complete"
            c.show("Online", "Studio connects and starts catching up automatically.", "Studio")
            c.press("↓", "Its copy goes to the receiver’s default inbox.", "Default inbox")
            release(lab, job)
            assert sum(lab.feed.hits.values()) == 1
            c.show("Ready", "Studio now has the same file. No one chose a folder.", "All copies ready")
            c.finish("The late receiver saved a verified copy in its own inbox without prompting.", poster=4)
            return
        if topic == "D36":
            c = Clip(
                lab.binary,
                topic,
                "Discard an unsaved receiver change",
                ui,
                prerequisite="Mini and Studio are online. Start in the search results.",
            )
            c.show("Start", "Choose a result without starting a job.")
            c.press("u", "Review the default selection.", "[✓]  All eligible")
            c.press("↓", "Highlight Mini.")
            c.press("Space", "Try a smaller receiver set. Studio is now unchecked.", "[ ]  Studio")
            c.press("Esc", "Leave without applying the draft.", "Coastline After Dark")
            c.press("u", "Reopen Receivers to check the original selection.", "[✓]  All eligible")
            c.press("Esc", "Keep both receivers and return to the search results.")
            c.press("d", "Start the file with automatic mirroring.", "Coastline.bin")
            job = latest(lab)
            receive(lab, job, "Mini")
            receive(lab, job)
            release(lab, job, "Atlas", "Mini", "Studio")
            c.press("3", "Check that both paired devices received a copy.", "All copies ready")
            assert not lab.job("Atlas", job).get("targets")
            c.finish(
                "The discarded subset did not limit this download. Both receivers verified their copies.",
                poster=5,
            )
            return
        if topic == "D37":
            c = Clip(
                lab.binary,
                topic,
                "Back out of a batch before it starts",
                ui,
                prerequisite="Start in the results for coast with two receivers online.",
            )
            c.show("Start", "Review the two results.")
            c.press("Space", "Mark the first title.")
            c.press("↓", "Highlight the next title.")
            c.press("Space", "Include it in the proposed batch.")
            c.press("d", "Review titles and the proposed recipients.", "Review 2 downloads")
            c.press("↓", "Inspect the next receiver’s destination.", "Studio")
            c.press("↑", "Compare with the first location.", "Mini")
            c.press("Esc", "Cancel the review and return to the selected results.", "Coastline After Dark")
            c.press("j", "No jobs were submitted.", "No downloads yet.")
            assert not lab.feed.hits and all(not lab.downloads(n, "list")["jobs"] for n in lab.ports)
            c.finish(
                "No payload was requested or mirrored. Return to the results to adjust the selection.",
                poster=5,
            )
            return
        if topic == "D02":
            c = Clip(
                lab.binary,
                topic,
                "Limit one download to selected receivers",
                ui,
                prerequisite="Mini and Studio are online. This choice applies to the next submission only.",
            )
            c.show("Atlas", "Choose one search result on the source.")
            c.press("u", "All eligible devices are included by default.", "All eligible devices")
            c.press("↓", "Highlight Mini without changing the routing yet.")
            c.press("Space", "Include Mini alone. Check that Studio is unchecked.", "[ ]  Studio")
            c.press("Enter", "Apply the subset to the next download.", "Receivers saved")
            c.press("d", "Check the selected receiver and its default inbox.", "Selected devices only")
            c.press("Enter", "Start the file with this receiver list.", "Coastline.bin")
            job = latest(lab)
            receive(lab, job, "Mini")
            c.press("3", "Check the tree. Only Mini receives a copy.", "Mini")
            release(lab, job, "Atlas", "Mini")
            c.show("Ready", "Both selected copies are verified.", "All copies ready")
            assert lab.job("Atlas", job)["targets"] == [lab.downloads("Mini", "list")["device"]["id"]]
            assert not lab.job("Studio", job) and not list(lab.home("Studio").rglob("Coastline.bin"))
            c.finish("Studio stayed online but had no job or file. Mini’s copy matched the source.", poster=3)
        else:
            keys(ui, "u", "↓", "Space", "Enter")
            c = Clip(
                lab.binary,
                topic,
                "Return to all eligible receivers",
                ui,
                prerequisite="A subset was selected with **u** for the next download. The job has not started.",
            )
            c.show("Start", "The receiver choice is still editable.", "Receivers saved")
            c.press("u", "Open Receivers and look for the unchecked top row.", "[ ]  All eligible")
            c.press("Space", "Restore All eligible devices, including future peers.", "[✓]  All eligible")
            c.press("Enter", "Apply this change.", "Receivers saved")
            c.press("d", "Start the selected download.", "Coastline.bin")
            job = latest(lab)
            receive(lab, job, "Mini")
            receive(lab, job)
            c.press("3", "Both paired receivers appear in the transfer tree.", "Studio")
            release(lab, job, "Atlas", "Studio", "Mini")
            assert not lab.job("Atlas", job).get("targets")
            c.show("Ready", "Check that both receivers finished.", "All copies ready")
            c.finish("The download had no receiver restriction. All three files matched.", poster=2)


def offers(lab, topic, screen):
    folder = lab.home("Studio") / "Archive"
    folder.mkdir()
    job = add(lab, "Coastline")
    until("offered", lambda: lab.job("Studio", job, "offered"))
    with screen(lab) as a, screen(lab, "Studio") as b:
        tree(a)
        tree(b)
        title = {
            "D05": "Choose a folder when accepting an offer",
            "D06": "Decline an incoming download",
            "D31": "Accept an offer into the default inbox",
        }[topic]
        c = Clip(
            lab.binary,
            topic,
            title,
            a,
            prerequisite="Studio has set Receiving to Manual. Atlas starts a download.",
        )
        c.show("Atlas", "The source sees Studio waiting for approval at zero percent.", "approval")
        assert not lab.job("Studio", job, minimum=1)
        c.ui = b
        c.show("Studio", "Open Transfers on the receiver. Check the pending filename.", "Needs approval")
        if topic == "D06":
            c.press("c", "Check which incoming offer you are declining.", "Decline this incoming")
            c.press("y", "Decline the offer on Studio.", "Canceled")
            c.ui = a
            c.show("Atlas", "The receiver row reports canceled. Atlas can continue.", "canceled")
            release(lab, job, "Atlas")
            assert not lab.job("Studio", job, minimum=1)
            assert not list(lab.home("Studio").rglob("Coastline.bin"))
            c.show("Ready", "Only the source published a file.", "Local complete")
            c.finish("Studio received no file content. Its decision appeared on Atlas.", poster=2)
        else:
            if topic == "D05":
                c.press("m", "Choose where to save this one incoming copy.", "Archive")
                c.press("Enter", "Review the highlighted Archive path.", "Accept this download here?")
                c.press("a", "Accept the offer using Archive.")
            else:
                c.press("a", "Accept the offer using Studio’s default inbox.")
                folder = Path(book(lab)["default"]["path"])
            receive(lab, job)
            c.show("Studio", "Studio is receiving verified chunks.", str(folder))
            release(lab, job)
            path = Path(lab.job("Studio", job)["path"])
            assert path.parent == folder
            c.press("f", "Read the finished path below the file list.", path.name)
            ui_text = b.text()
            assert folder.name in ui_text
            c.ui = a
            c.show("Atlas", "The source sees both copies ready.", "All copies ready")
            c.finish(
                "Studio accepted a verified copy in " + folder.name + ". Its general policy remains Manual.",
                poster=3,
            )


def command_line(lab):
    with shell(lab, "Studio") as ui:
        c = Clip(
            lab.binary,
            "D10",
            "Manage destinations from the shell",
            ui,
            prerequisite="Start a background peer. Use an empty directory owned by the receiver. This example uses Bash on Linux.",
        )
        line(c, "gosync destinations list", "Check the current inbox and policy.", "Default inbox")
        line(c, "mkdir ~/Media", "Prepare a private directory.")
        line(
            c,
            "gosync destinations add Media ~/Media",
            "Register the folder. Keep it private for now.",
            "0 senders",
        )
        entry = book(lab)["entries"][0]
        line(c, "gosync destinations list", "Find the full ID and revision under Media.", entry["id"])
        line(
            c,
            "gosync destinations remove " + entry["id"],
            "Remove by ID. Existing files stay where they are.",
        )
        line(c, "gosync destinations list", "Verify that the default inbox remains.")
        assert (lab.home("Studio") / "Media").is_dir() and not book(lab)["entries"]
        c.finish("The named location is gone. The folder still exists and the inbox is unchanged.", poster=3)


def manage(lab, topic, screen):
    title = {
        "D27": "Remove a destination without deleting files",
        "D29": "Review new downloads before receiving",
        "D30": "Go back to unattended receiving",
        "D32": "Hide a folder hint from a trusted sender",
        "D33": "Refresh a reconnected destination",
    }[topic]
    folder = lab.home("Studio") / "Cinema"
    location = topic in ("D27", "D32", "D33")
    if location:
        sender = book(lab, who="Atlas")["device"]["id"]
        receiver = book(lab)["device"]["id"]
        item = book(lab, "add", "Media", folder, "--sender", sender, "--show-path")["entries"][0]
        notes = folder / "Notes.txt"
        notes.write_text("Keep this file\n")
    with screen(lab, "Studio") as ui:
        settings(ui)
        c = Clip(
            lab.binary,
            topic,
            title,
            ui,
            prerequisite="Open **F2 → 4 Settings** on the receiver."
            + (" This example already has a shared location called Media." if location else ""),
        )
        c.show("Settings", "Make sure Studio is the selected device.", "Invitation group")
        c.press("d", "Open the receiving controls.", "Default inbox")
        if not location:
            automatic = topic == "D30"
            mode = "automatic" if automatic else "manual"
            c.press("m", "Open the policy for new download offers.", "Review each offer")
            c.press("↑" if automatic else "↓", "Highlight " + mode.title() + ".")
            c.press("Enter", "Use this policy for future incoming downloads.", "updated policy")
            assert book(lab)["device"]["mode"] == mode
            c.press("Esc", "Go back to Settings and check the Receiving row.", mode.title())
            c.press("Esc", "Return to Downloads before another device starts a job.", "Search or paste")
            job = add(lab, "Northern Lights")
            if automatic:
                receive(lab, job)
                c.show("Watch", "New chunks arrive without an approval prompt.", "Northern-Lights.bin")
                release(lab, job)
                c.show("Ready", "Both devices completed the download.", "All copies ready")
                c.finish("Studio accepted a new download automatically with its existing inbox.", poster=3)
            else:
                until("offer", lambda: lab.job("Studio", job, "offered"))
                c.show("Watch", "Studio now waits for approval before receiving any data.", "Needs approval")
                assert not lab.job("Studio", job, minimum=1)
                c.finish("The new download waited at zero bytes for a decision on Studio.", poster=3)
            return
        c.press("↓", "Highlight Media and check the folder path below.", "Rename")
        if topic == "D27":
            c.press("x", "Read the removal warning for Media.", "Remove Media?")
            c.press("Esc", "Keep the entry for now.", "Rename")
            c.press("x", "Check the name again before removing it.", "Remove Media?")
            c.press("y", "Remove the location from the list. Keep its files.", "Destination removed")
            assert not book(lab)["entries"] and notes.read_text() == "Keep this file\n"
            with shell(lab, "Studio") as sh:
                c.ui = sh
                line(c, "ls ~/Cinema", "The file in the old folder is still available.", "Notes.txt")
                c.finish(
                    "The location disappeared from the available choices. Notes.txt is unchanged.", poster=3
                )
        elif topic == "D32":

            def remote():
                return book(lab, "list", "--peer", receiver, who="Atlas")["entries"][0]

            assert remote()["path"]
            c.show("Check", "A folder hint is currently shared with one sender.", "Folder hint shared")
            c.press("p", "Hide the path while keeping the grant for Atlas.", "Folder hint updated")
            assert not remote().get("path") and remote()["label"] == "Media"
            c.press("Enter", "Verify that Atlas is still checked.", "Trusted senders")
            c.press("Esc", "The authorized sender now sees the label alone.", "1 sender")
            c.finish("A fresh request from Atlas returned Media without a folder path.", poster=4)
        else:
            hidden = folder.rename(folder.with_name("Unavailable"))
            c.press("r", "Refresh after the folder disconnects. Read its status.", "Unavailable")
            unavailable = book(lab)["entries"][0]
            assert not unavailable["available"] and unavailable["id"] == item["id"]
            hidden.rename(folder)
            c.press("r", "After reconnecting the same folder, refresh again.", "1 sender")
            assert "Unavailable" not in ui.text()
            entry = book(lab)["entries"][0]
            assert entry["available"] and entry["revision"] == item["revision"]
            c.finish("GoSync recognized the original folder with its existing permissions.", poster=3)
