"""Record receiver-side workflows using isolated local processes."""
import os
from pathlib import Path
from clips import Clip
from peer_lab import Lab, MIB, until


def settings(ui):
    ui.send("\x1bOQ")
    ui.wait("Folder Transfers")
    ui.send("4")
    ui.wait("Destinations")


def inbox(binary, topic, ready, screen):
    with Lab(binary, size=24*MIB, delay=.002) as lab:
        if topic == "D07":
            if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
                raise RuntimeError("Use docs/demo/isolated.sh for this recording")
            for name in ("Atlas", "Studio"):
                lab.setup([name])
                # Direct URLs need no test indexer. Show the default source count.
                for filename in ("sources.json", "indexers.json"):
                    (lab.profile(name)/filename).unlink()
                lab.command(name, "--mode=background", "--name", name)
            ready(lab)
        else:
            lab.setup()
            aid = lab.start("Atlas")["device"]["id"]
            lab.start("Studio", "Atlas")
        ready(lab, "Studio")
        folder = lab.home("Studio") / "Cinema"
        folder.mkdir()

        def book(*args):
            return lab.command("Studio", "destinations", *(args or ["list"]))

        title = {
            "D38": "Use the current directory as the inbox",
            "D04": "Receive automatically in your chosen inbox",
            "D07": "Turn off receiving and keep downloading",
            "D08": "Add a destination with the folder picker",
            "D11": "Rename a destination",
            "D12": "Allow a sender and show a folder hint",
        }[topic]
        existing = topic in ("D11", "D12")
        if existing:
            d = book("add", "Media", folder)["entries"][0]
        with screen(lab, "Studio") as ui:
            c = Clip(binary, topic, title, ui, prerequisite="On the receiver, open **F2 → Settings**. Both devices are connected.")
            settings(ui)
            c.show("Settings", "Check the device name and the current receiving policy.", "Destinations")
            if topic == "D04":
                c.press("↓", "Highlight Destinations.", "› Destinations")
                c.press("Enter", "Open the list of places to save files.", "Default inbox")
            elif topic != "D07":
                c.press("d", "Open Destinations for incoming downloads.", "Default inbox")
            if topic == "D38":
                (folder/"Rushes").mkdir()
                c.press("Enter","Browse from the default inbox row.","Cinema")
                c.press("→","Open Cinema. The highlighted entry is a subfolder.","Rushes")
                c.press("Ctrl+D","Select Cinema itself as the inbox.","Default inbox saved")
                assert book()["default"]["path"] == str(folder)
                job=lab.downloads("Atlas","add",lab.feed.url("Short"))["id"]
                lab.verify(job,"Atlas","Studio")
                assert Path(lab.job("Studio",job)["path"]).parent == folder
                c.press("Esc","Return to Settings after the automatic transfer.")
                c.press("Esc","Inspect the incoming download.","Short.bin")
                c.press("Esc","Leave the search field to use transfer shortcuts.")
                c.press("f","Check the final path on Studio.","/Cinema/Short.bin")
                assert not list((folder/"Rushes").iterdir())
                c.finish("Studio stored the verified file in Cinema. The Rushes subfolder remained empty.",poster=4)
                return
            if topic == "D04":
                c.press("d", "Choose a default inbox for future downloads.", "Cinema")
                c.press("Enter", "Use the highlighted Cinema folder.", "Default inbox saved")
                assert book()["default"]["path"] == str(folder)
            elif topic == "D07":
                c.press("Enter", "Open Receiving to choose what to do with new downloads.", "Review each offer")
                c.press("↑", "Highlight Off.")
                c.press("Enter", "Save Off and return to Settings.", "› Receiving")
                assert book()["device"]["mode"] == "off"
            elif topic == "D08":
                c.press("a", "Start adding a named location.", "Cinema")
                c.press("Enter", "Choose the highlighted directory.", "Name this destination")
                c.type("Media", "Give it a short name for senders to recognize.")
                c.press("Enter", "Save the location. It starts out private.", "Destination added")
                entry = book()["entries"][0]
                assert entry["label"] == "Media" and entry["path"] == str(folder) and not entry.get("senders")
                c.finish("Studio now has a private Media entry. Select it and press Enter to allow a sender.")
                return
            elif existing:
                c.press("↓", "Select Media.", "Rename")
                if topic == "D11":
                    c.press("n", "Edit the label for the selected location.", "Name this destination")
                    c.press("Ctrl+U", "Clear the old label.")
                    c.type("Films", "Enter the new label.")
                    c.press("Enter", "Save the name and check the path below.", "Name saved")
                    renamed = book()["entries"][0]
                    assert renamed["id"] == d["id"] and renamed["path"] == str(folder) and renamed["label"] == "Films"
                    c.finish("The name changed to Films. The folder and its ID are unchanged.")
                else:
                    c.press("Enter", "Review trusted senders by name and device ID.", "Trusted senders")
                    c.press("Space", "Allow Atlas to request this destination.", "Sender permissions saved")
                    assert book()["entries"][0]["senders"] == [aid]
                    c.press("Esc", "Return to Media. Its path is still private.", "1 sender")
                    c.press("p", "Optionally share a short folder hint with allowed senders.", "Folder hint shared")
                    assert book()["entries"][0]["show_path"]
                    c.finish("Only Atlas has permission. Press p again to hide the hint.", poster=-3)
                return
        lab.feed.limit = 8*MIB
        job = lab.downloads("Atlas", "add", lab.feed.url("Coastline"))["id"]
        until("origin progress", lambda: lab.job("Atlas", job, minimum=6*MIB))
        if topic == "D04":
            until("unattended receipt", lambda: lab.job("Studio", job, minimum=6*MIB))
            with screen(lab, "Studio") as ui:
                c.ui = ui
                c.show("Reopen", "Studio received chunks while its terminal was closed.", "Coastline.bin")
                lab.feed.limit = lab.feed.size
                lab.verify(job, "Atlas", "Studio")
                c.show("Ready", "Wait for verification on both devices.", "All copies ready")
                c.press("Esc", "Leave the search field to use shortcuts.")
                c.press("f", "Read the finished file path under Save to.", "/Cinema/Coastline.bin")
                assert Path(lab.job("Studio", job)["path"]).parent == folder
                c.finish("Studio received the file without a prompt. Both SHA-256 checks match.", poster=-2)
        else:
            with screen(lab, "Studio") as ui:
                c.ui = ui
                c.show("Reopen", "Atlas started a job. Studio has no new copy.")
                assert not lab.job("Studio", job)
                c.paste(lab.feed.url("Local"), "Paste a different URL on Studio.")
                c.press("Enter", "Start a local download while receiving is off.", "Local.bin")
                lab.feed.limit = lab.feed.size
                lab.verify(job, "Atlas")
                local = lab.downloads("Studio", "list")["jobs"][0]["id"]
                lab.verify(local, "Studio", "Atlas")
                c.show("Ready", "Studio can still send its own download to Atlas.", "All copies ready")
                assert not lab.job("Studio", job)
                c.finish("Studio skipped the incoming job and completed its own. Atlas received Studio’s copy.", poster=0)
