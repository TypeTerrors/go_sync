"""Source requests and local moves. Every final path and digest is checked."""

from pathlib import Path
import time

from clips import Clip
from commands import shell, line
from disposable_volume import drive
from peer_lab import Lab, MIB, until
from peer_moves import digest
from routing_clips import book, keys, tree, receive, release
from transfer_clips import add


def moves(binary, topic, ready, screen):
    with Lab(binary, size=(128 if topic == "D17" else 20) * MIB) as lab:
        lab.setup()
        sender = lab.start("Atlas")["device"]["id"]
        lab.start("Studio", "Atlas")
        ready(lab)
        lab.feed.limit = 7 * MIB
        if topic in ("D17", "D19"):
            with drive(lab) as (target, connect):
                book(lab, "add", "Vault", target, "--sender", sender)
                cross(lab, topic, screen, target, connect)
        elif topic == "D20":
            collision(lab, screen)
        elif topic in ("D18", "D34"):
            published(lab, topic, screen)
        else:
            book(lab, "add", "Media", lab.home("Studio") / "Media", "--sender", sender)
            active(lab, topic, screen)


def active(lab, topic, screen):
    job = add(lab, "Coastline")
    inbox = Path(receive(lab, job)["folder"])
    media = lab.home("Studio") / "Media"
    studio = book(lab)["device"]["id"]
    assert inbox.name == "GoSync"
    with screen(lab) as a, screen(lab, "Studio") as b:
        tree(a)
        tree(b)
        a.wait("Studio")
        if topic == "D16":
            c = Clip(
                lab.binary,
                topic,
                "Redirect a mirror while it is downloading",
                a,
                prerequisite="Start a normal download on Atlas. Studio is receiving automatically and has already shared Media.",
            )
            c.show("Start", "Studio is already receiving data into its inbox.", "Coastline.bin")
            c.press("↓", "Select the receiver on Atlas, the source.", "Request move")
            c.press("m", "Request a move once the file passes verification.", "Media")
            c.press("↓", "Highlight the approved folder on Studio.")
            c.press("Enter", "Send the change for this job. No receiver prompt is needed.", "Destination updated")
            current = lab.job("Studio", job)
            assert Path(current["staging_folder"]) == inbox and Path(current["folder"]) == media
            assert not list(media.iterdir()) and list(inbox.glob(".gosync-local-*"))
            c.ui = b
            c.show("Studio", "Studio shows where the verified file will go.", "After verification")
            release(lab, job)
            assert Path(lab.job("Studio", job)["path"]) == media / "Coastline.bin"
            until("inbox cleaned", lambda: not list(inbox.iterdir()))
            c.show("Ready", "The finished file is in Media. The inbox is clear.", "/Media/Coastline.bin")
            c.ui = a
            c.show("Atlas", "The source now sees this copy marked Published.", "Published")
            c.finish(
                "Studio staged data privately in the inbox and published one verified file in Media.", poster=5
            )
            return
        keys(a, "↓", "m")
        a.wait("Media")
        keys(a, "↓", "Enter")
        a.wait("Destination updated")
        b.wait("After verification")
        if topic == "D26":
            archive = lab.home("Studio") / "Archive"
            archive.mkdir()
            c = Clip(
                lab.binary,
                topic,
                "Keep a local choice on the receiver",
                b,
                prerequisite="Atlas asked Studio to save this download in Media. On Studio, select the local row in Transfers.",
            )
            c.show("Studio", "The pending destination is Media.", "/Media")
            c.press("m", "Choose another local location while receiving.", "Archive")
            c.press("Enter", "Use Archive instead. Studio controls this copy.", "Destination updated")
            assert Path(lab.job("Studio", job)["folder"]) == archive
            c.show("Check", "The pending local path now ends in Archive.", "/Archive")
            c.ui = a
            c.show("Atlas", "On the source, Studio is still receiving the same job.", "Request move")
            c.press("m", "Inspect the options for another request.", "Media")
            c.press("↑", "Highlight Default inbox.")
            c.press("Enter", "GoSync protects Studio’s local choice.", "move not applied")
            assert str(archive) not in a.text()
            release(lab, job)
            c.ui = b
            c.show("Studio", "The verified file appears in Archive.", "/Archive/Coastline.bin")
            assert Path(lab.job("Studio", job)["path"]).parent == archive and not list(media.iterdir())
            c.finish("The receiver kept its local override. Atlas did not learn the private path.", poster=3)
        else:
            c = Clip(
                lab.binary,
                topic,
                "Send an active copy back to the inbox",
                a,
                prerequisite="Atlas requested Media for this job, which is still in progress. No saved preference is changed.",
            )
            a.wait(lambda s: "Media" in s and "Request move" in s)
            c.show("Start", "The selected peer is currently scheduled to use Media.")
            c.press("m", "Open the available locations for this active job.", "Media")
            c.press("↑", "Highlight Default inbox.")
            c.press("Enter", "Withdraw the request for Media.", "Destination updated")
            assert studio not in (lab.job("Atlas", job).get("destinations") or {})
            assert not lab.job("Studio", job).get("staging_folder")
            c.ui = b
            c.show("Studio", "Check that the receiver is using its original inbox.", "Default inbox")
            release(lab, job)
            assert Path(lab.job("Studio", job)["path"]).parent == inbox and not list(media.iterdir())
            c.show("Ready", "The verified file stays in Studio’s inbox.", "/GoSync/Coastline.bin")
            c.finish("The source changed this active job back to the default. Media stayed empty.", poster=2)


def published(lab, topic, screen):
    job = add(lab, "Coastline")
    release(lab, job)
    old = Path(lab.job("Studio", job)["path"])
    archive = lab.home("Studio") / "Archive"
    archive.mkdir()
    history = topic == "D34"
    if history:
        newer = add(lab, "River")
        release(lab, newer)
        other = Path(lab.job("Studio", newer)["path"])
    with screen(lab, "Studio") as ui:
        tree(ui)
        c = Clip(
            lab.binary,
            topic,
            "Move an older download from Jobs" if history else "Move a finished copy on its own device",
            ui,
            prerequisite="Use the terminal on Studio, where this download is already complete. Create Archive in the home directory first.",
        )
        if history:
            c.show("Start", "A more recent download is currently selected.", "River.bin")
            c.press("j", "Open Jobs to find an older copy.", "2 jobs")
            c.press("↓", "Select Coastline. Its current path is shown below.", "› Coastline.bin")
        else:
            c.show("Start", "Highlight Studio’s own row. Check the completed path.", str(old))
        c.press("m", "Choose a different local folder.", "Archive")
        c.press("Enter", "Review the filename and the new location.", "Move the finished copy")
        assert old.exists() and not list(archive.iterdir())
        if not history:
            c.press("Esc", "Keep the old location without moving the copy.")
            assert old.exists() and not list(archive.iterdir())
            c.press("m", "Open the folder picker again.", "Archive")
            c.press("Enter", "Verify the proposed folder once more.", "Move the finished copy")
        c.press("y", "Allow this local move.")
        until("published in Archive", lambda: (archive / old.name).is_file() and not old.exists())
        release(lab, job)
        if history:
            assert other.exists() and digest(other) == lab.feed.digest()
        assert Path(lab.job("Studio", job)["path"]) == archive / old.name
        c.show("Ready", "Read the updated local path in Transfers.", "/Archive/Coastline.bin")
        c.finish(
            "Studio moved only Coastline after confirmation. Its contents still match the source.",
            poster=4 if history else 2,
        )


def collision(lab, screen):
    inbox = Path(book(lab)["default"]["path"])
    inbox.mkdir(exist_ok=True, parents=True)
    original = inbox / "Coastline.bin"
    original.write_text("Original file\n")
    with shell(lab, "Studio") as sh:
        c = Clip(
            lab.binary,
            "D20",
            "Keep both files when names collide",
            sh,
            prerequisite="Studio has a small file with the same name as an incoming download.",
        )
        line(c, "cd ~/Downloads/GoSync", "Open the receiver’s default inbox.")
        line(c, "ls -lh Coastline.bin", "Check the existing filename and size.", "14 ")
        job = add(lab, "Coastline")
        receive(lab, job)
        with screen(lab, "Studio") as ui:
            tree(ui)
            c.ui = ui
            c.show("Studio", "The incoming download has the same name.", "Coastline.bin")
            release(lab, job)
            assert Path(lab.job("Studio", job)["path"]) == inbox / "Coastline (1).bin"
            c.show("Ready", "The new copy receives a number in its final path.", "Coastline (1).bin")
        c.ui = sh
        line(c, "ls -lh Coastline*", "Compare the two final sizes.", "Coastline (1).bin")
        line(c, "cat Coastline.bin", "The original small text file is unchanged.", "Original file")
        assert original.read_text() == "Original file\n"
        c.finish("The new file was published as Coastline (1).bin. The original contents are unchanged.", poster=4)


def cross(lab, topic, screen, target, connect):
    job = add(lab, "Coastline")
    local = receive(lab, job)
    inbox = Path(local["folder"])
    assert inbox.stat().st_dev != target.stat().st_dev
    studio = book(lab)
    d = studio["entries"][0]
    route = f"{studio['device']['id']}={d['id']}@{d['revision']}"
    lab.downloads("Atlas", "move", job, "--destination", route)
    assert not list(target.iterdir())
    (original,) = inbox.glob(".gosync-local-*")
    with screen(lab, "Studio") as ui, shell(lab, "Studio") as sh:
        tree(ui)
        c = Clip(
            lab.binary,
            topic,
            "Recover after a drive disconnects" if topic == "D19" else "Publish a mirror on a second volume",
            ui,
            prerequisite="Atlas requested Vault during receipt. This Linux example mounts a private second filesystem at ~/Vault. The inbox is on the original disk.",
        )
        c.show("Studio", "Check the planned location under After verification.", "After verification")
        c.ui = sh
        line(
            c,
            "stat -c '%d %n' ~/Downloads/GoSync ~/Vault",
            "Different device numbers identify two separate filesystems.",
            "Vault",
        )
        if topic == "D19":
            connect(False)
            assert not target.is_mount()
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas")
            until("volume unavailable", lambda: lab.job("Studio", job, "needs folder"))
            assert not list(target.iterdir()) and digest(original) == lab.feed.digest()
            c.ui = ui
            c.show("Offline", "Vault disconnects. Studio waits for the original volume.", "Needs folder", ms=2800)
            c.ui = sh
            line(
                c,
                "du -sh ~/Downloads/GoSync ~/Vault",
                "The data stays in the inbox. The mount point has no files.",
            )
            connect(True)
            c.ui = ui
            c.show("Reconnect", "Reconnect the same drive before retrying.", "Needs folder")
            c.press("r", "Retry publication without downloading again.")
        else:
            # Capture du during the real copy. No delays or fake progress are
            # injected into publication. The inbox still holds all 128 MiB.
            lab.feed.limit = lab.feed.size
            deadline = time.monotonic() + 55
            while time.monotonic() < deadline:
                stages = list(target.glob(".gosync-local-move-*"))
                if stages and stages[0].stat().st_blocks * 512 >= 6 * MIB:
                    break
                time.sleep(0.002)
            else:
                raise AssertionError("missed the second-volume copy")
            assert not (target / "Coastline.bin").exists() and original.stat().st_size == lab.feed.size
            line(
                c,
                "du -sk ~/Downloads/GoSync ~/Vault",
                "Compare KiB in use. The inbox retains the full copy as Vault fills.",
                ms=3000,
            )
            sizes = [
                int(r.split()[0])
                for r in sh.text().splitlines()
                if r.split() and r.split()[0].isdigit() and "/Studio/" in r
            ]
            assert sizes[-2] >= 128 * 1024 and 0 < sizes[-1] < 128 * 1024, sizes
            assert stages[0].name.startswith(".gosync-local-move-")
        lab.verify(job, "Atlas", "Studio")
        assert Path(lab.job("Studio", job)["path"]) == target / "Coastline.bin"
        assert sum(lab.feed.hits.values()) == 1
        until("verified original released", lambda: not original.exists())
        assert len(list(target.iterdir())) == 1
        c.ui = ui
        c.show("Ready", "The receiver has verified and published the file on Vault.", "/Vault/Coastline.bin")
        c.ui = sh
        line(c, "ls -lh ~/Vault", "Only the finished file is now visible in Vault.", "Coastline.bin")
        line(c, "du -sh ~/Downloads/GoSync ~/Vault", "The temporary inbox copy has now been removed.")
        c.finish(
            "The original stayed in the inbox until publication succeeded. Both devices have matching files from one request.",
            poster=2,
        )
