"""The first download and its two more detailed views."""
import os
from clips import Clip
from peer_lab import Lab, MIB, until
from peer_routes import destinations


def first(binary, topic, ready, screen):
    relay = topic == "C06"
    with Lab(binary, size=(112 if relay else 36)*MIB, delay=.0015) as lab:
        names = ["Atlas", "Studio"] + (["Mini"] if relay else [])
        if topic == "A01":
            if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
                raise RuntimeError("Use docs/demo/isolated.sh for this recording")
            for name in names:
                lab.setup([name])
            lab.command("Studio", "--service", "--name", "Studio")
        else:
            lab.setup(names)
            destinations(lab, {"Studio": "Media"} if topic == "D14" else {"Studio": "Archive"})
        if relay:
            lab.start("Mini", "Studio")
            ready(lab, "Studio", 2)
            inspect(binary, lab, screen)
            return
        lab.feed.limit = 12*MIB
        with screen(lab) as ui:
            if topic == "A01":
                ready(lab)
                ready(lab, "Studio")
                ui.wait("1 peer")
                c = Clip(binary, topic, "Download once and watch both copies grow", ui,
                         prerequisite="On a trusted LAN, run `gosync --service` on Studio, then `gosync` on Atlas. Leave Studio on Automatic.")
                c.show("Start", "Atlas is send only. Search is ready and Studio is online.")
                c.type("coast", "Search by title. You can also paste a link or a hash.")
                c.press("Enter", "Read the matches and check the highlighted title.", "Coastline After Dark")
                c.press("d", "Start the selected result. Studio joins automatically.", "Coastline.bin")
            else:
                c = Clip(binary, topic, "Choose where one receiver will save a copy", ui,
                         prerequisite="Studio has shared Media with Atlas. The other devices keep their own defaults.")
                ui.send("coast\r")
                c.show("Select", "Highlight a title in the search results.", "Coastline After Dark")
                c.press("u", "Open Receivers. Leave All eligible devices checked.", "All eligible devices")
                c.press("↓", "Highlight Studio without changing who receives a copy.")
                c.press("→", "See the locations Studio has approved for Atlas.", "Media")
                c.press("↓", "Highlight Media. No remote filesystem is exposed.")
                c.press("Enter", "Use this choice for the selected receiver.", "All eligible devices")
                c.press("Enter", "Keep the receiver list and return to results.", "Coastline")
                c.press("d", "Review the destination before starting.", "Media")
                c.press("Enter", "Start the job after Studio confirms the location.", "Coastline.bin")
            job = lab.downloads("Atlas", "list")["jobs"][0]["id"]
            partial = until("verified receiver", lambda: lab.job("Studio", job, minimum=10*MIB))
            assert partial["state"] != "complete" and lab.job("Atlas", job)["state"] != "complete"
            if topic == "A01":
                c.press("3", "Expand Transfers. Studio already has verified chunks.", "Studio")
                poster = len(c.frames)-1
                lab.feed.limit = lab.feed.size
                c.motion("Watch", "Follow the two progress bars as the source keeps downloading.", 2)
            else:
                assert partial["folder"].endswith("/Media") and partial["staging_folder"].endswith("/GoSync")
                lab.feed.limit = lab.feed.size
            lab.verify(job, *names)
            assert sum(lab.feed.hits.values()) == 1
            if topic == "D14":
                c.show("Ready", "Both devices have finished checking their files.", "All copies ready")
                assert lab.job("Studio", job)["path"].endswith("/Media/Coastline.bin")
                c.finish("Studio staged the file in its inbox, then moved the verified copy to Media.", poster=7)
            else:
                c.show("Ready", "Studio confirmed a verified file. It’s safe to close Atlas.", "Safe to disconnect")
                c.finish("The receiver got its first chunks before the source finished. Both files have the same SHA-256 digest.", poster=poster)


def inspect(binary, lab, screen):
    lab.feed.limit = 48*MIB
    job = lab.downloads("Atlas", "add", lab.feed.url("Coastline"))["id"]
    partial = until("relayed chunks", lambda: lab.job("Mini", job, minimum=46*MIB))
    studio = lab.downloads("Studio", "list")["device"]["id"]
    mini = lab.downloads("Mini", "list")["device"]["id"]
    assert next(p for p in partial["progress"] if p["id"] == mini)["parent"] == studio
    with screen(lab) as ui:
        ui.wait("Mini")
        ui.send("\x1b")
        c = Clip(binary, "C06", "Follow a relay and inspect its chunks", ui,
                 prerequisite="In this example Atlas can reach Studio. Mini is connected through Studio.")
        c.show("Start", "Read the branches under the source in Split view.")
        c.press("3", "Expand the transfer tree.", "Mini")
        c.press("↓", "Select Studio, the peer forwarding chunks to Mini.")
        c.press("↓", "Follow the branch to the last receiver.", "Mini")
        c.press("Enter", "Inspect Mini’s current range of verified chunks.", "Chunks")
        c.press("→", "Move right by 32 chunks. Empty cells still need data.", "Chunks")
        c.press("←", "Return to the earlier range.", "Chunks")
        c.press("Esc", "Return to the full file map and tree.")
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Studio", "Mini")
        c.show("Ready", "All three copies have finished verification.", "All copies ready")
        assert sum(lab.feed.hits.values()) == 1
        c.finish("Mini received data from Studio while Atlas was still downloading. All three files match.", poster=4)
