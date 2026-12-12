"""Send-only terminals, service handoff and returning peers on a private LAN."""
import os
from pathlib import Path
import time

from clips import Clip
from commands import execute, line, prompt, shell
from peer_automatic import connected
from peer_lab import Lab, MIB, until
from peer_roles import confirmed, quit_terminal, status, stopped


def job_id(lab, title, name="Atlas"):
    def find():
        return next((j["id"] for j in lab.downloads(name, "list")["jobs"] or []
                     if j["name"] == title + ".bin"), None)
    return until("download on " + name, find)


def prepare(lab, *names):
    # No shared credentials or manually inserted discovery records.
    lab.setup(["Atlas"])
    for name in names:
        lab.setup([name])
        lab.command(name, "--service", "--name", name)


def move_out(lab, name, job):
    src = Path(lab.job(name, job)["path"])
    assert src.resolve().is_relative_to(lab.home(name))
    dest = lab.home(name) / ("Moved-" + src.name)
    src.rename(dest)
    return src, dest


def transfer(ui, text):
    ui.wait(text)
    ui.send("\x1b", .15)
    ui.send("3", .15)
    ui.wait(text)


def roles(binary, topic):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1" or os.uname().nodename != "Atlas":
        raise RuntimeError("Use docs/demo/isolated.sh for the disposable LAN")
    with Lab(binary, size=12*MIB, delay=.002) as lab:
        {
            "A25": solo, "A26": promote, "A27": terminals, "A28": tomorrow, "A29": settings,
            "C27": keep, "C28": pause_exit, "C29": retry,
            "C30": local_removal, "C31": pending, "C32": lost, "C33": tiny,
            "D39": returning, "D40": newcomer,
        }[topic](lab)


def solo(lab):
    prepare(lab)
    with shell(lab) as ui:
        c = Clip(lab.binary, "A25", "Download without a receiver", ui,
                 prerequisite="No service is online. This example uses a fresh profile on a trusted LAN.")
        line(c, "gosync", "Check Send only and the peer count.", "Send only")
        c.type("coast", "Search for the title as usual.")
        c.press("Enter", "Select the title you want.", "Coastline After Dark")
        c.press("d", "Start a download on this computer.", "Coastline.bin")
        job = job_id(lab, "Coastline")
        lab.verify(job, "Atlas")
        c.press("3", "Local only means this is your only copy.", "Local only · no service copy")
        assert not lab.job("Atlas", job).get("delivery", {}).get("shared")
        path = Path(lab.job("Atlas", job)["path"])
        c.press("Ctrl+C", "Close the temporary peer. Keep the file.", "Atlas $")
        stopped(lab)
        execute(c, "gosync --status", "Confirm that no service stayed behind.", "Stopped")
        assert path.is_file()
        c.finish("The local file stays in the inbox. There is no confirmed backup on another computer.", poster=-3)


def promote(lab):
    prepare(lab)
    lab.feed.limit = 3*MIB
    with shell(lab) as first, shell(lab) as other:
        c = Clip(lab.binary, "A26", "Keep a live download running in the background", first,
                 prerequisite="Open two shells on Atlas. A service can also receive files. Use a trusted network.")
        line(c, "gosync", "Start in the first shell. Check Send only.", "Send only")
        first.send("coast\r")
        c.show("Search", "Search for coast and highlight the first match.", "Coastline After Dark")
        c.press("d", "Start the selected search result.", "Coastline.bin")
        job = job_id(lab, "Coastline")
        until("partial", lambda: lab.job("Atlas", job, minimum=2*MIB))
        pid = status(lab)["pid"]
        c.ui = other
        execute(c, "gosync --status", "In the second shell, note the PID and temporary role.", f"PID {pid}")
        prompt(c, "gosync --service", "Ask this same profile to stay up and receive files.")
        c.press("Enter", "The role changed. The PID stayed the same.", lambda s: s.count(f"PID {pid}") == 2)
        assert status(lab)["pid"] == pid and status(lab)["role"] == "service"
        c.ui = first
        c.show("Return", "Check Connected to service in the first shell.", "Connected to service")
        c.press("Ctrl+C", "Close the interface. The service stays up.", "Atlas $")
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas")
        execute(c, "gosync --status", "The original process finished the download.", "complete")
        assert status(lab)["pid"] == pid and lab.feed.hits["/Coastline.bin"] == 1
        c.finish("Atlas kept the same job and identity. Reopen with gosync. Use gosync peer stop to stop the service.", poster=6)


def terminals(lab):
    prepare(lab)
    with shell(lab) as first, shell(lab) as second:
        c = Clip(lab.binary, "A27", "Share one temporary peer between terminals", first,
                 prerequisite="Use two terminals with the same profile and no running service.")
        line(c, "gosync", "Open Downloads in the first shell.", "Send only")
        pid = status(lab)["pid"]
        c.ui = second
        line(c, "gosync", "Open another view in a second shell.", "Send only")
        assert status(lab)["terminals"] == 2 and status(lab)["pid"] == pid
        c.press("Esc", "With two windows open, the footer offers Detach.", "Detach")
        c.press("Ctrl+C", "Close only the second view.", "Atlas $")
        execute(c, "gosync --status", "One terminal still owns the temporary peer.", f"PID {pid}")
        c.ui = first
        c.press("Esc", "Go back to the first shell. The footer now offers Quit.", "Quit")
        c.press("Ctrl+C", "Close the last view. There is no pending work.", "Atlas $")
        stopped(lab)
        execute(c, "gosync downloads list", "Listing needs a live peer and leaves this one stopped.",
                "no peer is running", success=False)
        execute(c, "gosync --status", "Check that the temporary peer is still stopped.", "Stopped")
        assert not status(lab)["running"]
        c.finish("Only the final close ended this session. Neither inspection started a receiver.", poster=2)


def tomorrow(lab):
    prepare(lab, "Studio")
    with lab.terminal("Atlas") as previous:
        previous.wait("Send only")
        ids = connected(lab, "Atlas", "Studio")
        job = lab.downloads("Atlas", "add", lab.feed.url("Harbor"))["id"]
        lab.verify(job, "Atlas", "Studio")
        path = Path(lab.job("Atlas", job)["path"])
        assert path.resolve().is_relative_to(lab.home("Atlas"))
        confirmed(lab, "Atlas", job, ids["Studio"])
        quit_terminal(previous)
    stopped(lab)
    path.rename(lab.home("Atlas") / "Moved-Harbor.bin")
    foreign = lab.downloads("Studio", "add", lab.feed.url("Evening"))["id"]
    lab.verify(foreign, "Studio")
    with shell(lab) as ui:
        c = Clip(lab.binary, "A28", "Open the laptop again tomorrow", ui,
                 prerequisite="Atlas already sent Harbor to Studio and moved its local copy away. Studio downloaded Evening while Atlas was off.")
        line(c, "gosync", "Open Atlas again. It starts in Send only.", "Send only")
        assert connected(lab, "Atlas", "Studio") == ids
        c.show("History", "The old file is listed as removed. It stays off Atlas.", "Removed locally")
        c.press("Esc", "Leave the search field.")
        c.press("j", "Check Jobs. Studio’s Evening file is absent.", "Harbor.bin")
        assert "Evening" not in ui.text()
        c.press("Esc", "Return to the main view.")
        c.press("/", "Focus Search for a new download.", "Search or paste")
        c.type("coast", "Search for today’s title.")
        c.press("Enter", "Review the matching title.", "Coastline After Dark")
        c.press("d", "Send the new download to Studio.", "Coastline.bin")
        new = job_id(lab, "Coastline")
        lab.verify(new, "Atlas", "Studio")
        c.show("Ready", "The new copy is verified on Studio.", "Safe to disconnect")
        assert {j["id"] for j in lab.downloads("Atlas", "list")["jobs"]} == {job, new}
        assert not path.exists() and not (path.parent/"Evening.bin").exists()
        lab.verify(job, "Studio")
        c.finish("Atlas sent today’s file without importing Studio’s files or restoring yesterday’s local copy.", poster=3)


def settings(lab):
    prepare(lab, "Studio")
    with lab.terminal("Atlas") as ui:
        ui.wait("Send only")
        connected(lab, "Atlas", "Studio")
        c = Clip(lab.binary, "A29", "Check the role of each computer", ui,
                 prerequisite="Atlas is a temporary sender. Studio is running gosync --service.")
        c.show("Start", "Read the role beside the LAN name.", "1 peer")
        c.press("F2", "Find Peers in the menu.", "Folder Transfers")
        c.press("3", "Studio is a service with automatic receiving.", "Service · automatic")
        c.press("Esc", "Return to Downloads.", "Search or paste")
        c.press("F2", "Find Settings for this device.", "Search sources and connection")
        c.press("4", "Atlas can choose search sources and check its connection.", "› Search sources")
        assert "Receiving" not in ui.text() and "Destinations" not in ui.text()
        c.press("↓", "Highlight Connection details.", "› Connection details")
        c.press("Enter", "Check Atlas’s role and trust mode together.", "Send only")
        c.finish("Only a receiving service shows Receiving and Destinations. Open gosync on that computer to change them.", poster=2)


def partial(lab, ui):
    ui.wait("Send only")
    connected(lab, "Atlas", "Studio")
    lab.feed.limit = 4*MIB
    job = lab.downloads("Atlas", "add", lab.feed.url("Harbor"))["id"]
    until("live receiver", lambda: lab.job("Studio", job, minimum=3*MIB))
    transfer(ui, "Harbor.bin")
    return job


def keep(lab):
    prepare(lab, "Studio")
    with lab.terminal("Atlas") as ui:
        job = partial(lab, ui)
        c = Clip(lab.binary, "C27", "Stay online when work is unfinished", ui,
                 prerequisite="Open Transfers during a download from a send-only terminal.")
        c.show("Start", "Studio has only part of the file.", "Studio")
        c.press("Ctrl+C", "Check the warning. Keep running is selected.", "Still working on 1 download", ms=3000)
        c.press("↓", "Compare the option to save progress and leave.")
        c.press("↑", "Go back to Keep running.")
        c.press("Enter", "Continue sending the current file to Studio.", "Harbor.bin")
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Studio")
        c.show("Ready", "Studio confirmed its saved file. It’s safe to close.", "Safe to disconnect")
        quit_terminal(ui)
        stopped(lab)
        c.finish("Keep running returned to the same transfer. Escape also dismisses the warning.", poster=1)


def pause_exit(lab):
    prepare(lab, "Studio")
    with shell(lab) as ui:
        ui.send("gosync\r")
        job = partial(lab, ui)
        c = Clip(lab.binary, "C28", "Quit now and resume from a saved chunk", ui,
                 prerequisite="A partial download is open in Transfers. Studio is still online.")
        c.show("Start", "Atlas has received only part of Harbor.", "Studio")
        c.press("Ctrl+C", "Review the unfinished download.", "Still working on 1 download", ms=2700)
        c.press("Tab", "Choose Quit and resume later.", "Quit and resume later")
        c.press("Enter", "Close the last terminal and keep its checkpoint.", "Atlas $")
        stopped(lab)
        lab.feed.limit = lab.feed.size
        line(c, "gosync", "Reopen GoSync. The old job is paused.", "Paused")
        connected(lab, "Atlas", "Studio")
        assert lab.job("Atlas", job, "paused")["history"]
        c.press("Esc", "Leave the search field.")
        c.press("3", "Open Transfers for Harbor.", "Harbor.bin")
        c.press("p", "Resume from the verified partial file.")
        lab.verify(job, "Atlas", "Studio")
        c.show("Ready", "Studio now has a verified copy.", "Safe to disconnect")
        assert lab.feed.offsets["/Harbor.bin"][-1] >= 3*MIB
        c.finish("The second request resumed from a verified offset. Both completed files match.", poster=4)


def retry(lab):
    prepare(lab)
    lab.setup(["Studio"])
    lab.command("Studio", "--service", "--name", "Studio", "--receive-mode", "manual")
    with shell(lab) as ui:
        ui.send("gosync\r")
        ui.wait("Send only")
        ids = connected(lab, "Atlas", "Studio")
        job = lab.downloads("Atlas", "add", lab.feed.url("Waves"), "--peer", ids["Studio"])["id"]
        lab.verify(job, "Atlas")
        until("review", lambda: lab.job("Studio", job, "offered"))
        transfer(ui, "Waves.bin")
        c = Clip(lab.binary, "C29", "Retry delivery from a completed local file", ui,
                 prerequisite="Studio uses Manual and has not accepted Waves yet. Keep the local file on Atlas.")
        c.show("Check", "Atlas has finished. Studio has no verified copy yet.", "Service copy unconfirmed")
        c.press("Ctrl+C", "Leaving now may interrupt the transfer to Studio.", "Waiting for a verified service copy", ms=3000)
        c.press("↓", "Choose Quit and resume later only if you need to leave.")
        c.press("Enter", "Keep the local file so you can send it later.", "Atlas $")
        stopped(lab)
        lab.downloads("Studio", "accept", job)
        line(c, "gosync", "Studio has since accepted. Reopen GoSync on Atlas.", "Waves.bin")
        connected(lab, "Atlas", "Studio")
        assert lab.job("Atlas", job)["history"] and not lab.job("Studio", job, minimum=MIB)
        c.press("Esc", "Leave Search to navigate.")
        c.press("3", "Select the completed local file in Transfers.", "Waves.bin")
        c.press("F2", "Find Retry delivery under Actions.", "Retry delivery")
        c.press("r", "Send the saved file to the original receiver.")
        lab.verify(job, "Atlas", "Studio")
        c.show("Ready", "Studio confirmed a verified copy.", "Safe to disconnect")
        assert lab.feed.hits["/Waves.bin"] == 1 and lab.job("Atlas", job)["targets"] == [ids["Studio"]]
        c.finish("Retry delivery reused the local file and its original target. Atlas fetched the source only once.", poster=7)


def saved(lab, ui):
    ui.wait("Send only")
    ids = connected(lab, "Atlas", "Studio")
    job = lab.downloads("Atlas", "add", lab.feed.url("Harbor"))["id"]
    lab.verify(job, "Atlas", "Studio")
    confirmed(lab, "Atlas", job, ids["Studio"])
    transfer(ui, "Harbor.bin")
    ui.wait("Safe to disconnect")
    return job


def local_removal(lab):
    prepare(lab, "Studio")
    with lab.terminal("Atlas") as ui, shell(lab) as other:
        job = saved(lab, ui)
        c = Clip(lab.binary, "C30", "Move a local file and keep the server copy", ui,
                 prerequisite="Use an ordinary download outside any synchronized folder. Check Studio’s verified copy before moving the file.")
        c.show("Check", "Harbor is verified on Studio.", "Verified on Studio")
        c.ui = other
        execute(c, "ls ~/Downloads/GoSync", "In another shell on Atlas, locate the finished file.", "Harbor.bin")
        before = Path(lab.job("Atlas", job)["path"])
        assert before == lab.home("Atlas") / "Downloads/GoSync/Harbor.bin"
        execute(c, "mv ~/Downloads/GoSync/Harbor.bin ~/Moved-Harbor.bin",
                "Move only the local file to a new name in your home folder.")
        c.ui = ui
        c.show("Return", "GoSync marks the old path Removed locally.", "Removed locally")
        c.press("↓", "Inspect Studio’s row on the server branch.", "Studio")
        with shell(lab, "Studio") as receiver:
            c.ui = receiver
            execute(c, "ls ~/Downloads/GoSync", "On Studio, the original file is still present.", "Harbor.bin")
        lab.verify(job, "Studio")
        assert not before.exists() and (lab.home("Atlas") / "Moved-Harbor.bin").exists()
        c.finish("Moving or deleting a standalone download stays local. Permanent folder sync has separate deletion rules.", poster=3)


def pending(lab):
    prepare(lab)
    for name in ("Studio", "Mini"):
        lab.setup([name])
        lab.command(name, "--service", "--name", name, "--fanout", "1")
    with shell(lab) as ui:
        ui.send("gosync\r")
        ui.wait("Send only")
        ids = connected(lab, "Atlas", "Studio", "Mini")
        # With fanout one, the child with the lower fingerprint relays first.
        first, second = sorted(("Studio", "Mini"), key=ids.get)
        lab.feed.limit = 4*MIB
        job = lab.downloads("Atlas", "add", lab.feed.url("Tide"))["id"]
        early = until("partial", lambda: lab.job(second, job, minimum=3*MIB))
        assert any(p["id"] == ids[second] and p.get("parent") == ids[first] for p in early["progress"])
        lab.downloads(second, "pause", job)
        transfer(ui, "Tide.bin")
        c = Clip(lab.binary, "C31", "Disconnect with another receiver still pending", ui,
                 prerequisite=f"Atlas is sending to two services. {second} has paused its copy. Leave {first} online to supply the rest.")
        c.show("Start", "Both services received chunks before the download finished.", second)
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", first)
        confirmed(lab, "Atlas", job, ids[first])
        c.show("Check", f"Verified on {first} is enough for a handoff.", "Safe to disconnect")
        assert "1 pending" in ui.text() and lab.job(second, job, "paused")
        c.press("Ctrl+C", f"Close Atlas. {first} still has a complete file.", "Atlas $")
        stopped(lab)
        with lab.terminal(second) as target:
            c.ui = target
            transfer(target, "Paused")
            c.show("Switch", f"Open Transfers on {second}. Its copy is still paused.", "Paused")
            c.press("p", f"Resume the remaining chunks from {first}.")
            lab.verify(job, second)
            c.show("Ready", f"{second} has finished while Atlas is offline.",
                   lambda s: "Tide.bin" in s and "100%" in s and "Paused" not in s)
            assert not status(lab)["running"] and lab.feed.hits["/Tide.bin"] == 1
        c.finish("A confirmed service can continue the cascade. Safe to disconnect does not mean every receiver has finished.", poster=1)


def lost(lab):
    prepare(lab, "Studio")
    with lab.terminal("Atlas") as ui:
        job = saved(lab, ui)
        c = Clip(lab.binary, "C32", "Recover when the service copy disappears", ui,
                 prerequisite="Studio’s saved file moves out of reach after handoff. Atlas still has the original download.")
        c.show("Start", "Studio has confirmed its copy.", "Verified on Studio")
        path, dest = move_out(lab, "Studio", job)
        c.press("Ctrl+C", "Exit checks again. Studio can no longer verify the file.",
                "Waiting for a verified service copy", ms=3100)
        c.press("Shift+Tab", "Review Quit and resume later.", input="\x1b[Z")
        c.press("Esc", "Stay online. Keep the local file on Atlas.", "Service copy unconfirmed")
        until("removed", lambda: lab.job("Studio", job, "removed locally"))
        dest.rename(path)
        c.show("Restore", "Restore the original file on Studio and wait for verification.", "Safe to disconnect")
        lab.verify(job, "Studio", "Atlas")
        quit_terminal(ui)
        c.finish("The last exit check asks the service for fresh proof. The warning cleared once the original copy was verified again.", poster=1)


def tiny(lab):
    prepare(lab, "Studio")
    with lab.terminal("Atlas") as ui:
        job = partial(lab, ui)
        c = Clip(lab.binary, "C33", "Read an exit warning in a very small window", ui,
                 prerequisite="This temporary sender is still working. The normal minimum size is 72 × 20 cells.")
        c.show("Start", "Check the unfinished download before resizing.", "Studio")
        ui.resize(68, 18)
        c.show("68 × 18", "Make more room to see the full transfer view.", "enlarge terminal")
        c.press("Ctrl+C", "At this width, read the short warning.", "Work may pause")
        c.press("Esc", "Stay online to continue the download.", "enlarge terminal")
        c.press("Ctrl+C", "Check again if you have to leave.", "Work may pause")
        ui.send("q")
        assert ui.process.wait(timeout=6) == 0
        stopped(lab)
        with shell(lab) as other:
            c.ui = other
            execute(c, "gosync --status", "After q, confirm that the temporary peer stopped.", "Stopped", label="q")
        with lab.terminal("Atlas") as later:
            c.ui = later
            c.show("Return", "Reopen in a larger window. The checkpoint is paused.", "Paused")
            assert lab.job("Atlas", job, "paused")
            lab.feed.limit = lab.feed.size
            transfer(later, "Paused")
            later.send("p")
            lab.verify(job, "Atlas", "Studio")
        c.finish("In a narrow exit prompt, q confirms and Escape stays. In a full window choose a row and press Enter.", poster=2)


def returning(lab):
    prepare(lab, "Studio", "Mini")
    lab.command("Atlas", "--service", "--name", "Atlas")
    ids = connected(lab, "Studio", "Atlas", "Mini")
    lab.command("Atlas", "peer", "stop")
    connected(lab, "Studio", "Mini")
    prior = lab.downloads("Studio", "add", lab.feed.url("Tide"))["id"]
    lab.verify(prior, "Studio", "Mini")
    # Test after the fresh Open LAN offer window, including a holder restart.
    time.sleep(16)
    lab.command("Studio", "peer", "stop")
    lab.command("Mini", "peer", "stop")
    lab.command("Mini", "--service")
    with shell(lab) as ui:
        c = Clip(lab.binary, "D39", "Catch up after a service returns", ui,
                 prerequisite="Atlas was a known automatic receiver before it went offline. Studio sent Tide to Mini in the meantime. Only Mini remains online.")
        execute(c, "gosync --status", "Atlas was stopped during the download.", "Stopped")
        prompt(c, "gosync --service", "Start the same service with its saved identity.")
        c.press("Enter", "Check Automatic and the service role.", "Running  ·  PID")
        assert connected(lab, "Atlas", "Mini")["Atlas"] == ids["Atlas"]
        lab.verify(prior, "Atlas")
        line(c, "gosync", "Open the service. Tide arrived from Mini.", "Tide.bin")
        c.press("Esc", "Leave Search and keep the restored transfer selected.")
        c.press("3", "Inspect the copy on Atlas and its supplier.", "Mini")
        ui.wait("100%")
        assert not status(lab, "Studio")["running"] and lab.feed.hits["/Tide.bin"] == 1
        c.finish("A known service received a missed download from another service. The original sender stayed offline.", poster=-1)


def newcomer(lab):
    prepare(lab, "Studio", "Mini")
    connected(lab, "Studio", "Mini")
    prior = lab.downloads("Studio", "add", lab.feed.url("Tide"))["id"]
    lab.verify(prior, "Studio", "Mini")
    time.sleep(16)
    with shell(lab) as ui:
        c = Clip(lab.binary, "D40", "Add a new receiver on Open LAN", ui,
                 prerequisite="Studio and Mini finished Tide before the new computer joined. Both are online on a private Open LAN.")
        line(c, "gosync --service", "Start a new receiving service on Atlas.", "Running  ·  PID")
        connected(lab, "Atlas", "Studio", "Mini")
        line(c, "gosync", "Open the interface. Both services are visible.", "2 peers")
        assert not lab.downloads("Atlas", "list")["jobs"] and "Tide.bin" not in ui.text()
        c.press("F2", "Open the menu to inspect the network.", "Folder Transfers")
        c.press("3", "Find Studio and Mini on this LAN.", "Studio")
        ui.wait("Mini")
        lab.feed.limit = 4*MIB
        job = lab.downloads("Studio", "add", lab.feed.url("Morning"))["id"]
        until("partial receipt", lambda: lab.job("Atlas", job, minimum=3*MIB))
        c.press("Esc", "A new Studio download arrives at once.", "Morning.bin")
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Studio", "Atlas", "Mini")
        c.show("Ready", "Atlas now has Morning. The old download is absent.", "All copies ready")
        assert {j["id"] for j in lab.downloads("Atlas", "list")["jobs"]} == {job}
        c.finish("Open LAN accepts new downloads automatically. A brand-new service cannot fetch the old archive after the discovery window.")
