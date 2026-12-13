"""Permanent synchronization and a concurrent mirrored download on the same hosts."""

from clips import Clip
from commands import shell, line
from folder_clips import matching
from peer_lab import MIB, until
from permanent_lab import PermanentLab
from routing_clips import keys, receive, release
from transfer_clips import add


def permanent(binary, topic):
    with PermanentLab(binary, size=20 * MIB, delay=0.002) as lab:
        lab.pair()
        before = {n: lab.status(n)["pid"] for n in lab.names}
        if topic == "F12":
            changes(lab)
        elif topic == "F13":
            recovery(lab)
            assert lab.status("Studio")["pid"] != before["Studio"]
            before["Studio"] = lab.processes["Studio"].pid
        else:
            toggle(lab, topic)
        assert all(lab.status(n)["pid"] == pid for n, pid in before.items())


def toggle(lab, topic):
    lab.feed.limit = 5 * MIB
    job = add(lab, "Coastline")
    receive(lab, job)
    remote = lab.folder("Studio") / "Notes.txt"
    here = lab.folder("Atlas") / "Notes.txt"
    pausing = topic == "F10"
    with lab.terminal("Atlas", "tui", "--config", "Sync.json") as ui:
        ui.wait("Permanent sync: running")
        if not pausing:
            keys(ui, "p", "Enter")
            ui.wait("Permanent sync: stopped")
            remote.write_text("Changed during the pause\n")
            lab.run("Studio", "rescan", "--state-dir", "State")
            assert not here.exists()
        c = Clip(
            lab.binary,
            topic,
            "Pause sync without pausing a download" if pausing else "Resume the permanent sync folder",
            ui,
            prerequisite="Open Folder Transfers on Atlas with a configured sync folder and a mirrored download in progress.",
        )
        if pausing:
            c.show("Atlas", "The configured permanent folder is currently running.")
            c.press("p", "Check which job will stop. The peer will keep running.", "Stop permanent")
            c.press("Enter", "Stop permanent sync only.", "Permanent sync: stopped")
            assert not lab.status()["permanent"]["running"]
            c.press("F2", "Open the menu without closing the peer.", "Folder Transfers")
            c.press("1", "Return to Downloads on the same host.", "Coastline.bin")
            lab.feed.limit = 14 * MIB
            receive(lab, job, minimum=13)
            c.show("Check", "The download continued on Atlas and Studio.", "14.7 MB")
            release(lab, job)
            c.show("Ready", "Both copies finished with permanent sync still paused.", "All copies ready")
            assert not lab.status()["permanent"]["running"]
            c.finish("The download finished on both devices and the permanent folder remained paused.", poster=1)
        else:
            c.show("Start", "While Atlas was paused, Studio created Notes.txt.")
            c.press("p", "Review the restart of permanent sync.", "Start permanent")
            c.press("Enter", "Resume changes on the same peer.", "Permanent sync: running")
            until("caught up", lambda: matching(here, remote.read_bytes()))
            assert lab.status()["permanent"]["running"]
            with shell(lab) as sh:
                c.ui = sh
                line(
                    c,
                    "cat ~/Shared/Notes.txt",
                    "The file created on Studio is now on Atlas.",
                    "Changed during the pause",
                )
                line(
                    c,
                    "gosync peer status --config Sync.json",
                    "Check that permanent sync is running beside the download.",
                    "permanent sync running",
                )
            release(lab, job)
            c.finish("Atlas reconciled the missed change. The download continued on the same peer.", poster=2)


def changes(lab):
    a = lab.folder("Atlas") / "Notes.txt"
    b = lab.folder("Studio") / "Notes.txt"
    with shell(lab) as source, shell(lab, "Studio") as other:
        c = Clip(
            lab.binary,
            "F12",
            "Create, edit, rename and delete a synced file",
            source,
            prerequisite="Both disposable Shared folders are paired and running. Deleting a synced file propagates that deletion.",
        )
        line(c, "cd ~/Shared", "Start inside the permanent sync folder on Atlas.")
        line(c, "echo Draft > Notes.txt", "Create a disposable text file.")
        until("create", lambda: matching(b, b"Draft\n"))
        c.ui = other
        line(c, "cd ~/Shared && cat Notes.txt", "Check the new file on Studio.", "Draft")
        line(c, "echo Reviewed > Notes.txt", "Edit it on the other device.")
        until("edit", lambda: matching(a, b"Reviewed\n"))
        c.ui = source
        line(c, "cat Notes.txt", "Read Studio’s edit on Atlas.", "Reviewed")
        line(c, "mv Notes.txt Final.txt", "Rename the file on Atlas.")
        dest = b.with_name("Final.txt")
        until("rename", lambda: matching(dest, b"Reviewed\n") and not b.exists())
        c.ui = other
        line(c, "ls -l Final.txt", "Look for the new name on Studio.", "-rw")
        line(c, "rm Final.txt", "Delete this test file only. The deletion will also sync.", ms=2800)
        until("delete", lambda: not a.with_name("Final.txt").exists())
        c.ui = source
        line(c, "ls -l", "Check that the test folder on Atlas is empty.", "total 0")
        assert not any(f.exists() for f in [a, b, a.with_name("Final.txt"), dest])
        c.finish("Both devices exchanged changes in both directions, including the deletion.", poster=6)


def recovery(lab):
    a = lab.folder("Atlas") / "Notes.txt"
    b = lab.folder("Studio") / "Notes.txt"
    a.write_text("First draft\n")
    until("initial copy", lambda: matching(b, a.read_bytes()))
    studio = lab.status("Studio")["downloads"]["device"]["id"]
    with shell(lab, "Studio") as other, shell(lab) as source:
        c = Clip(
            lab.binary,
            "F13",
            "Catch up after a peer goes offline",
            other,
            prerequisite="Atlas and Studio have synced Notes.txt. The test stops and restarts Studio’s original foreground host.",
        )
        line(c, "cat ~/Shared/Notes.txt", "Check the original content on Studio.", "First draft")
        lab.stop("Studio")
        line(
            c,
            "gosync peer status --config Sync.json",
            "Studio has gone offline. Its previous files remain.",
            "Stopped",
        )
        c.ui = source
        line(c, "echo Updated > ~/Shared/Notes.txt", "Edit only the copy on Atlas while Studio is away.")
        line(c, "cat ~/Shared/Notes.txt", "Read the new content on Atlas.", "Updated")
        assert matching(b, b"First draft\n")
        c.ui = other
        line(c, "cat ~/Shared/Notes.txt", "Studio still has its original copy.")
        lab.start("Studio")
        line(
            c,
            "gosync peer status --config Sync.json",
            "Restart Studio with its original configuration and state.",
            "Running  ·  PID",
        )
        until("reconnected", lambda: matching(b, b"Updated\n"), 30)
        line(c, "cat ~/Shared/Notes.txt", "Read the missed edit on Studio.", "Updated")
        assert lab.status("Studio")["downloads"]["device"]["id"] == studio
        c.finish("Studio rejoined with the same device identity and caught up with the edit on Atlas.")
