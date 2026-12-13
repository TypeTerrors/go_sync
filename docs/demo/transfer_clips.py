"""Live views, controls, and failure recovery on an isolated cascade."""

from hashlib import sha256
from pathlib import Path

from clips import Clip
from peer_lab import MIB, Lab, until


def add(lab, name, source="Atlas", folder=None):
    options = ("--folder", folder) if folder else ()
    return lab.downloads(source, "add", lab.feed.url(name), *options)["id"]


def transfers(binary, topic, ready, screen):
    if topic == "C25":
        long_history(binary, screen)
        return
    three = topic in ("C05", "C19", "C22")
    names = ["Atlas", "Studio"] + (["Mini"] if three else [])
    with Lab(binary, size=24 * MIB, delay=0.0015) as lab:
        lab.setup(names)
        lab.start("Atlas")
        lab.start("Studio", "Atlas")
        ready(lab)
        if three:
            lab.start("Mini", "Studio")
            ready(lab, "Studio", 2)
        if topic in ("C23", "C24"):
            settings(lab, topic, screen)
            return
        lab.feed.limit = 6 * MIB
        folder = None
        if topic == "C12":
            folder = lab.home("Atlas") / "Archive"
            folder.mkdir()
        job = add(lab, "Spring Tide", folder=folder)
        until("incoming chunks", lambda: lab.job(names[-1], job, minimum=5 * MIB))
        if topic in ("C08", "C09", "C10", "C20"):
            multiple(lab, topic, screen, job)
        elif topic in ("C11", "C12", "C13", "C14", "C21"):
            controls(lab, topic, screen, job, folder)
        elif topic == "C19":
            interruption(lab, screen, job)
        else:
            views(lab, topic, screen, job, names)


def views(lab, topic, screen, job, names):
    titles = {
        "C01": "Expand search and keep a progress bar",
        "C02": "Bring back the split view",
        "C03": "Expand the transfer tree",
        "C04": "Switch focus without submitting a search",
        "C05": "Read the peer sidebar",
        "C15": "Check the keyboard shortcuts",
        "C17": "Keep your selection in a smaller terminal",
        "C22": "Find a receiver from the Peers menu",
    }
    with screen(lab) as ui:
        c = Clip(
            lab.binary,
            topic,
            titles[topic],
            ui,
            prerequisite="Start with Spring Tide downloading and at least one paired receiver.",
        )
        if topic == "C04":
            c.show("Start", "The search field is active. A transfer is running below.")
            c.type("coast", "Leave the draft in the field.")
            c.press("Esc", "Discard the draft without sending a search.", "/ edit")
            c.press("Tab", "Focus the transfer tree. Read its shortcuts at the bottom.", "Tab Search")
            c.press("↓", "Highlight the copy on Studio.", "Studio")
            c.press("Tab", "Return focus to the upper pane.", "Tab Transfers")
            c.press("/", "Return to the search field to type a new query.")
            assert "coast" not in ui.text() and not lab.feed.catalog_hits
            c.finish(
                "Esc canceled text entry. Switching between panes sent no request to the provider.", poster=8
            )
        else:
            ui.send("coast\r")
            ui.wait("Coastline After Dark")
            if topic in ("C01", "C02", "C03"):
                if topic == "C02":
                    ui.send("1")
                c.show("Start", "Look for Coastline above the download of Spring Tide.", "Spring-Tide.bin")
                c.press("↓", "Select Coastline After Dark without starting a new job.")
                if topic == "C01":
                    c.press("1", "Give the search results more rows. Keep progress below.")
                    assert "DEVICE" not in ui.text() and "Spring-Tide.bin" in ui.text()
                    c.press(
                        "Enter", "Read the result details without hiding the progress bar.", "Studio Archive"
                    )
                    c.press(
                        "Esc", "Return to the results with the same row selected.", "Coastline After Dark"
                    )
                    c.finish("Search has more room and the selected transfer remains visible.", poster=2)
                if topic == "C02":
                    c.press("2", "Restore Split. The source and receiver appear below.", "Studio")
                    c.press("Tab", "Switch focus to the tree without hiding the results.", "Tab Search")
                    lab.feed.limit = 14 * MIB
                    until("more chunks", lambda: lab.job("Studio", job, minimum=13 * MIB))
                    c.show("Watch", "Both devices have more verified chunks.", "14.7 MB")
                    c.press("Tab", "Return to your selected search result.", "› Coastline After Dark")
                    c.finish("The selected search result and the current transfer are visible together.")
                if topic == "C03":
                    c.press("3", "Expand Transfers. The query stays on the top line.", "Search   coast")
                    c.press("↓", "Highlight Studio to see its supplier.", "Studio")
                    c.press("Enter", "Inspect the receiver’s chunk map.", "Chunks")
                    c.press("Esc", "Return to the expanded tree.")
                    c.press(
                        "2", "Restore the results and find the same selected title.", "Coastline After Dark"
                    )
                    c.finish(
                        "The tree expanded without clearing the search or changing its selection.", poster=3
                    )
                assert "› Coastline After Dark" in ui.text()
            elif topic == "C05":
                c.show("Start", "Atlas reaches Mini through Studio.", "Mini")
                c.press("b", "Open the sidebar. LAN marks a direct connection.", "Relayed")
                assert "LAN" in ui.text()
                c.press("3", "Read the same route in the expanded transfer tree.", "Mini")
                lab.downloads("Mini", "stop")
                ui.wait("Offline")
                c.show("Offline", "Mini disconnects. Its last known progress stays visible.", "Offline")
                lab.start("Mini", "Studio")
                ui.wait(lambda s: "Relayed" in s and "Offline" not in s)
                c.show("Online", "Mini reconnects through Studio.")
                c.press("b", "Collapse the sidebar to give the tree more space.")
                assert "THIS DEVICE" not in ui.text()
                c.finish(
                    "The panel distinguished a direct connection, a relay and an offline receiver.", poster=2
                )
            elif topic == "C15":
                c.show("Start", "Read the search shortcuts along the bottom.")
                c.press("Tab", "Switch to Transfers for a different set of shortcuts.", "Tab Search")
                c.press(
                    "?", "Check keys for results, jobs, moves and destinations.", "GoSync downloads", ms=5000
                )
                c.press("Esc", "Return to the same focused pane.", "Tab Search")
                c.finish("Help closed without changing the selected transfer.", poster=2)
            elif topic == "C17":
                ui.send("3")
                c.show("Start", "Begin in Transfers at 96 columns and 28 rows.", "Studio")
                c.press("b", "Open the sidebar in the wider terminal.", "THIS DEVICE")
                c.press("↓", "Select the receiving peer.", "Studio")
                ui.resize(80, 24)
                # pyte trims the top of the old screen immediately. Wait for
                # Bubble Tea to repaint both the header and the compact body.
                ui.wait(lambda s: "Connected to service" in s.splitlines()[0] and "PEERS" not in s
                        and "Studio   ←" in s and "chunks verified" in s and "Tab" in s)
                c.show("80 × 24", "The sidebar folds. The selected copy stays visible.")
                assert "Studio   ←" in ui.text()
                c.press("Enter", "Inspect the same peer at the compact width.", "Chunks")
                c.press("Esc", "Close the detail view.")
                ui.resize(96, 28)
                c.show("96 × 28", "The sidebar returns with Studio still selected.", "THIS DEVICE")
                assert "Studio   ←" in ui.text() and "coast" in ui.text()
                c.finish("A real terminal resize kept the selection and restored the sidebar.", poster=3)
            elif topic == "C22":
                c.show("Start", "Mini is receiving this download through Studio.", "Mini")
                c.press("F2", "Open the menu to find Peers.", "Folder Transfers")
                c.press("3", "Open Peers. Check Direct and Relayed beside each name.", "Relayed")
                c.press("↓", "Choose Mini and check which file it is receiving.", "Spring-Tide.bin")
                c.press("Enter", "Jump to Mini in the transfer tree.", "Mini   ←")
                c.press("Enter", "Inspect its supplier and verified chunks.", "Chunks")
                c.press("Esc", "Close the detail view and keep Mini selected.", "Mini   ←")
                c.finish("The selected relay recipient opened directly on the right download.", poster=3)
        lab.feed.limit = lab.feed.size
        lab.verify(job, *names)


def settings(lab, topic, screen):
    with screen(lab) as ui:
        c = Clip(
            lab.binary,
            topic,
            "Check which peer you are using" if topic == "C23" else "Open Sources from Settings",
            ui,
        )
        c.show("Start", "Begin on the paired device you want to inspect.")
        c.press("F2", "Open the menu from the search field.", "Folder Transfers")
        c.press("4", "Open Settings. Start at Receiving.", "› Receiving")
        if topic == "C23":
            c.press("↑ × 2", "Move past Setup wizard to Connection details.", "› Connection details", input="\x1b[A"*2)
            c.press("Enter", "Check the device, discovery method and security.", "Mutual TLS")
            assert "Trust group" in ui.text() and "Manual addresses" in ui.text()
            c.press(
                "r", "Refresh the host information. Compare the PID and trust group.", "Trust group", ms=3500
            )
            assert str(lab.command("Atlas", "peer", "status")["pid"]) in ui.text()
            c.press("Esc", "Return to Settings with Connection details selected.", "› Connection details")
            c.press("Esc", "Return to the original search field.", "Search or paste")
            c.finish("The process ID in Connection details matched the running peer.", poster=5)
        else:
            c.press("↓", "Move down to Destinations.", "› Destinations")
            c.press("↓", "Select Search sources and check how many are enabled.", "› Search sources")
            c.press("Enter", "Open the source list. This example includes a custom feed.", "Studio Archive")
            c.press("a", "Check every provider, including Studio Archive.", "8 of 8 enabled")
            c.press("Enter", "Save the list and check the new count in Settings.", "› Search sources")
            assert "8 of 8 enabled" in ui.text()
            c.press("Esc", "Return to the search field.", "Search or paste")
            c.finish("All seven built-in sources and the example feed are enabled.", poster=6)


def multiple(lab, topic, screen, job):
    if topic == "C20":
        with screen(lab, "Studio") as ui:
            c = Clip(
                lab.binary,
                topic,
                "Start a second download from the receiver",
                ui,
                prerequisite="Atlas is sending Spring Tide to Studio. Both devices receive automatically.",
            )
            c.show("Studio", "This device already has an incoming copy of Spring Tide.", "Spring-Tide.bin")
            c.type("coast", "Search for a second item on Studio.")
            c.press("Enter", "Choose the first matching result.", "Coastline After Dark")
            c.press("d", "Start Coastline here. Studio now supplies Atlas.", "Coastline.bin")
            other = next(j["id"] for j in lab.downloads("Studio", "list")["jobs"] if j["id"] != job)
            until("reverse mirror", lambda: lab.job("Atlas", other, minimum=5 * MIB))
            c.press("3", "In the new tree Studio is at the top.", "Studio   ←   HTTP")
            c.press("]", "Spring Tide is still coming from Atlas.", "Studio   ←   Atlas")
            c.press("[", "Switch back to the download started on Studio.", "Coastline.bin")
            lab.feed.limit = lab.feed.size
            for ident, origin in ((job, "Atlas"), (other, "Studio")):
                lab.verify(ident, "Atlas", "Studio")
                assert lab.job("Atlas", ident)["origin"] == lab.downloads(origin, "list")["device"]["id"]
            assert sum(lab.feed.hits.values()) == 2
            c.show("Ready", "Both jobs are verified on both computers.", "All copies ready")
            c.finish("Each device fetched its own download once and mirrored the other one.", poster=7)
        return

    other = add(lab, "Northern Lights")
    until("second mirror", lambda: lab.job("Studio", other, minimum=5 * MIB))
    with screen(lab) as ui:
        ui.send("coast\r")
        ui.wait("Coastline After Dark")
        ui.send("3")
        ui.wait("Northern-Lights.bin")
        if topic == "C08":
            c = Clip(lab.binary, topic, "Open a job from transfer history", ui)
            c.show("Start", "The newest download is selected. Two jobs are active.", "1/2")
            c.press("j", "Open Jobs to compare size and local state.", "LOCAL STATE")
            c.press("↓", "Choose Spring Tide. Its details appear below.", "› Spring-Tide.bin")
            c.press("Enter", "Open its tree. The counter now reads 2 of 2.", "2/2")
            c.press("j", "Reopen history. Your previous row stays selected.", "› Spring-Tide.bin")
            c.press("Esc", "Close history without switching to another download.", "2/2")
            c.finish("The selection stayed on Spring Tide across both visits to Jobs.", poster=2)
        elif topic == "C09":
            c = Clip(lab.binary, topic, "Switch jobs without leaving the tree", ui)
            c.show("Start", "Look for the query at the top and the job number below it.", "Search   coast")
            c.press("]", "Advance one job. Spring Tide is second.", "2/2")
            c.press("↓", "Select its receiver. Pause and Request move are still available.", "Studio   ←")
            assert all(hint in ui.text() for hint in ("p Pause", "m Request move", "j Jobs"))
            c.press("[", "Return to the previous download.", "Northern-Lights.bin")
            c.press("2", "Restore the original matches above the selected transfer.", "Coastline After Dark")
            assert "Northern-Lights.bin" in ui.text() and sum(lab.feed.catalog_hits.values()) == 1
            c.finish("Both trees were available without issuing a second search.", poster=1)
        elif topic == "C10":
            c = Clip(lab.binary, topic, "Pause one job while another keeps going", ui)
            c.show("Start", "Select Northern Lights on the source device.", "1/2")
            c.press("p", "Pause only this job. Verified chunks remain in place.", "Paused")
            assert lab.job("Atlas", other, "paused")
            lab.feed.limit = 16 * MIB
            until("first job continued", lambda: lab.job("Studio", job, minimum=15 * MIB))
            c.press("]", "Switch to Spring Tide and check its increasing total.", "16.8 MB")
            c.press("j", "Compare the running and paused rows in Jobs.", "paused")
            c.press("Esc", "Return to Spring Tide.", "Spring-Tide.bin")
            c.press("[", "Northern Lights is still paused at its earlier position.", "Paused")
            assert lab.job("Atlas", other, "paused") and not lab.job("Atlas", other, minimum=7 * MIB)
            c.finish(
                "Spring Tide advanced on both devices while Northern Lights kept its partial copy.", poster=3
            )
            lab.downloads("Atlas", "resume", other)
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Studio")
        lab.verify(other, "Atlas", "Studio")


def controls(lab, topic, screen, job, folder):
    if topic == "C11":
        pid = lab.command("Atlas", "peer", "status")["pid"]
        with screen(lab) as ui:
            ui.send("\x1b")
            ui.send("3")
            c = Clip(lab.binary, topic, "Resume after closing the terminal", ui)
            c.show("Start", "Begin with the job selected in Transfers.", "Spring-Tide.bin")
            c.press("p", "Pause before leaving. The host stores your progress.", "Paused")
            ui.send("q")
            assert ui.process.wait(timeout=4) == 0
        with screen(lab) as ui:
            c.ui = ui
            c.show("Reopen", "After q, open GoSync again with gosync --mode=terminal.", "Paused")
            c.press("Esc", "Leave the search field.")
            c.press("3", "Open Transfers and check the same file and byte count.", "Paused")
            c.press("p", "Resume this paused download.", "Downloading")
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas", "Studio")
            assert lab.command("Atlas", "peer", "status")["pid"] == pid
            c.show("Ready", "Check the completed copy on Studio too.", "All copies ready")
            c.finish("The same process resumed the same job. Both devices verified the file.", poster=4)
        return
    if topic == "C14":
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Studio")
        published = Path(lab.job("Atlas", job)["path"])
    with screen(lab, "Studio" if topic == "C13" else "Atlas") as ui:
        ui.send("\x1b")
        ui.send("3")
        ui.wait("Spring-Tide.bin")
        if topic == "C12":
            c = Clip(
                lab.binary,
                topic,
                "Retry after restoring a missing folder",
                ui,
                prerequisite="This example temporarily disconnects the local Archive directory during a download.",
            )
            c.show("Start", "The selected job is saving its data in Archive.", "Archive")
            hidden = folder.rename(folder.with_name("Disconnected"))
            lab.feed.limit = lab.feed.size
            until("needs folder", lambda: lab.job("Atlas", job, "needs folder"))
            c.show("Wait", "If the folder disappears, look for Needs folder.", "Needs folder", ms=3100)
            c.press("j", "Open Jobs to read the storage error.", "no such file")
            hidden.rename(folder)
            c.press("Esc", "Return to Transfers after reconnecting the same folder.", "Needs folder")
            c.press("r", "Retry the same job. Leave the existing data in place.")
            lab.verify(job, "Atlas", "Studio")
            assert Path(lab.job("Atlas", job)["path"]).parent == folder
            c.show("Ready", "Archive is available again. Both copies are ready.", "All copies ready")
            c.finish(
                "Restoring the original folder allowed the same job to finish with matching hashes.", poster=1
            )
        elif topic == "C13":
            c = Clip(
                lab.binary,
                topic,
                "Cancel only the incoming copy",
                ui,
                prerequisite="On Studio select a partial, disposable download supplied by Atlas.",
            )
            c.show("Studio", "Select the local receiving row in Transfers.", "Studio   ←   Atlas")
            c.press("c", "Check the filename and the warning about partial data.", "Cancel the local")
            c.press("Esc", "Back out. The job is still present.", "Studio   ←")
            assert lab.job("Studio", job, minimum=5 * MIB)
            c.press("c", "Reopen the confirmation for this copy.", "Cancel the local")
            c.press("y", "Remove only this partial copy on Studio.", "Canceled")
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas")
            assert lab.job("Studio", job, "canceled")
            with screen(lab) as source:
                source.send("\x1b")
                source.send("3")
                c.ui = source
                c.show("Atlas", "The source finished. Studio did not publish a file.", "100%")
                c.finish("Studio canceled the local copy. Atlas retained its verified download.", poster=1)
        elif topic == "C14":
            c = Clip(lab.binary, topic, "Forget a job and keep the finished file", ui)
            c.show("Start", "Choose a completed job in Transfers.", "All copies ready")
            c.press("j", "Inspect the path in Jobs before removing the entry.", "complete")
            c.press("x", "Check the name. Forget also stops sharing on this device.", "Finished files")
            c.press("y", "Remove this local entry from the list.", "No downloads yet")
            assert not lab.job("Atlas", job)
            assert sha256(published.read_bytes()).hexdigest() == lab.feed.digest()
            lab.verify(job, "Studio")
            from commands import line, shell

            with shell(lab) as sh:
                c.ui = sh
                line(
                    c,
                    "ls -lh ~/Downloads/GoSync/Spring-Tide.bin",
                    "Check that the finished file is still on disk.",
                    "24M",
                )
                c.finish(
                    "The job disappeared from local history and both published files still match.", poster=2
                )
        elif topic == "C21":
            c = Clip(
                lab.binary,
                topic,
                "Tell local completion from mirror completion",
                ui,
                prerequisite="Studio pauses its own copy while Atlas continues to download.",
            )
            c.show("Start", "Check the two rows for this download.", "Studio")
            lab.downloads("Studio", "pause", job)
            c.press("↓", "Studio has paused. Its progress can fall behind Atlas.", "paused")
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas")
            c.show(
                "Atlas",
                "Local complete means Atlas is done. Studio still needs data.",
                "Local complete",
                ms=3400,
            )
            assert lab.job("Studio", job, "paused")
            lab.downloads("Studio", "resume", job)
            lab.verify(job, "Studio")
            c.show("Studio", "After Studio resumes, check for All copies ready.", "All copies ready", ms=3400)
            c.finish("The source finished first. Both files matched once the receiver resumed.", poster=2)


def interruption(lab, screen, job):
    devices = {n: lab.downloads(n, "list")["device"]["id"] for n in lab.ports}

    def supplier():
        copy = lab.job("Mini", job)
        return next(r for r in copy["progress"] if r["id"] == devices["Mini"])["parent"]

    assert supplier() == devices["Studio"]
    with screen(lab, "Mini") as ui:
        ui.send("\x1b")
        ui.send("3")
        c = Clip(
            lab.binary,
            "C19",
            "Recover when a relay disconnects",
            ui,
            prerequisite="Mini can initially reach only Studio. A direct route to Atlas becomes available later. Here it is added by address.",
        )
        c.show("Mini", "Read Mini’s supplier under the tree. It is Studio.", "Mini   ←   Studio")
        c.press("b", "Check the direct and relayed peers in the sidebar.", "Relayed")
        lab.downloads("Studio", "stop")
        ui.wait(lambda s: "Offline" in s and "Waiting" in s, 12)
        c.show("Offline", "Studio disconnects. Mini waits with six verified chunks.")
        assert lab.job("Mini", job, minimum=6 * MIB)
        lab.command("Mini", "session", "add-peer", "127.0.0.1:" + str(lab.ports["Atlas"]))
        lab.feed.limit = 15 * MIB
        until("direct chunks", lambda: lab.job("Mini", job, minimum=15 * MIB))
        assert supplier() == devices["Atlas"]
        ui.wait(lambda s: "Mini   ←   Atlas" in s and "15 / 24" in s)
        c.show("Atlas", "A direct connection lets Mini continue from Atlas.")
        lab.start("Studio", "Atlas")
        until("relay catches up", lambda: lab.job("Studio", job, minimum=15 * MIB))
        ui.wait(lambda s: "Offline" not in s and s.count("62%") + s.count("63%") >= 3, 16)
        c.show("Studio", "The relay comes back and catches up on its own.")
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Studio", "Mini")
        assert sum(lab.feed.hits.values()) == 1
        c.show("Ready", "All three devices have verified the same file.", "All copies ready")
        c.finish(
            "Mini switched suppliers without restarting the source download. All three SHA-256 hashes match.",
            poster=3,
        )


def long_history(binary, screen):
    with Lab(binary, size=128 * 1024) as lab:
        lab.setup(["Atlas"])
        lab.start("Atlas")
        for n in range(1, 24):
            job = add(lab, f"Scene-{n:02}")
            lab.verify(job, "Atlas")
        assert len(lab.downloads("Atlas", "list")["jobs"]) == 23
        with screen(lab) as ui:
            ui.send("\x1b")
            c = Clip(
                binary,
                "C25",
                "Page through a long download history",
                ui,
                prerequisite="This peer has 23 finished jobs. Leave text entry with Esc.",
            )
            c.show("Start", "The newest job is selected on this device.")
            c.press("j", "Open history and check the job count.", "23 jobs")
            c.press("Home", "Go to the first row.", "› Scene-23.bin")
            c.press("PgDn", "Move down one page.", "› Scene-06.bin")
            c.press("End", "Reach the oldest job.", "› Scene-01.bin")
            c.press("PgUp", "Return one page toward the newest job.", "› Scene-18.bin")
            c.press("Enter", "Inspect the highlighted job in Transfers.", "Scene-18.bin")
            c.press("f", "Confirm the exact file path.", "/Scene-18.bin")
            c.finish(
                "The opened transfer matched the selected history row. Paging left all files in place.",
                poster=4,
            )
