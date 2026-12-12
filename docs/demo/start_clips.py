"""Record the two first-use paths on an isolated LAN with independent profiles."""
import os
from pathlib import Path
import subprocess

from clips import Clip
from commands import shell, line
from peer_automatic import connected
from peer_lab import Lab, MIB, until
from roles_clips import job_id


def start_walkthrough(binary, topic):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1" or os.uname().nodename != "Atlas":
        raise RuntimeError("Use docs/demo/isolated.sh for the disposable LAN")
    with Lab(binary, size=12*MIB, delay=.002) as lab:
        lab.setup(["Atlas"])
        if topic == "A30":
            return tour(lab)
        lab.setup(["Plex"])
        if topic == "A31":
            return joining(lab)
        return folders(lab, topic)


def tour(lab):
    with shell(lab) as ui:
        c = Clip(lab.binary, "A30", "Take the quick tour", ui,
                 prerequisite="Start with a fresh profile on a trusted network.")
        line(c, "gosync", "Search is ready. The tour is optional.", "No receivers yet")
        c.press("F1", "The origin is the computer that starts a download.", "One computer is enough", ms=4000)
        c.press("Enter", "A second computer can save and forward verified chunks.", "Stores and relays", ms=4600)
        c.press("Enter", "In a shared project, edits and deletions go both ways.", "Work on a project", ms=4400)
        c.press("Enter", "Keep an independent backup so you can undo a deletion.", "gosync recover", ms=4400)
        c.press("Enter", "Return to Search. You can also leave at any time with Esc.", "Search or paste")
        assert not lab.downloads("Atlas", "list")["jobs"]
        c.finish("The tour leaves your settings alone. Open it again with F1.", poster=2)


def joining(lab):
    lab.feed.limit = 6*MIB
    with lab.terminal("Atlas") as ui, shell(lab, "Plex") as remote:
        c = Clip(lab.binary, "A31", "Add a receiver during a download", ui,
                 prerequisite="Run `gosync` on Atlas. Both computers are on the same trusted LAN.")
        c.show("Atlas", "Start a download even if the other computer is off.", "No receivers yet")
        c.type("coast", "Type a title on Atlas.")
        c.press("Enter", "Select a result.", "Coastline After Dark")
        c.press("d", "Start downloading here.", "Coastline.bin")
        job = job_id(lab, "Coastline")
        until("half on Atlas", lambda: lab.job("Atlas", job, minimum=5*MIB))
        c.ui = remote
        line(c, "gosync --service --name Plex", "On the second computer, start the receiving service.",
             "Running  ·  PID", ms=3300)
        connected(lab, "Atlas", "Plex")
        until("live receiver", lambda: lab.job("Plex", job, minimum=5*MIB))
        c.ui = ui
        c.press("3", "Back on Atlas, see Plex copying the first half automatically.", "Plex", ms=3500)
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Plex")
        c.show("Ready", "Wait for Safe to disconnect before leaving Atlas.", "Safe to disconnect")
        assert lab.feed.hits["/Coastline.bin"] == 1
        c.finish("Both computers have matching files. Plex received its copy without a second source download.", poster=-2)


def folders(lab, topic):
    movies = lab.home("Plex") / "private-films"
    tv = lab.home("Plex") / "private-tv"
    movies.mkdir()
    tv.mkdir()
    env = lab.env("Plex")
    env.update(GOSYNC_DESTINATIONS=f"Movies={movies}\nTV Shows={tv}", GOSYNC_ORIGINS="*")
    subprocess.run([lab.binary, "--service", "--name", "Plex"], cwd=lab.home("Plex"),
                   env=env, check=True, timeout=35, capture_output=True)
    with lab.terminal("Atlas") as ui:
        ui.wait("Automatic copies")
        ids = connected(lab, "Atlas", "Plex")
        c = Clip(lab.binary, topic, "Choose a Plex folder from the origin" if topic == "D41"
                 else "Return a receiver to its inbox", ui,
                 prerequisite="The Plex service offers Movies and TV Shows to Atlas. Open `gosync` on Atlas." +
                 (" Atlas already sends downloads to Movies." if topic == "D42" else ""))
        if topic == "D41":
            c.show("Atlas", "Check that Plex is online. You can choose a folder before downloading.")
            c.press("Ctrl+P", "Highlight Plex in Peers.", "Future downloads")
            c.press("→", "Open the folders this service offers.", "TV Shows")
            assert "private-films" not in ui.text() and "private-tv" not in ui.text()
            c.press("↓", "Highlight Movies. Leave the inbox for unsorted downloads.", "Movies")
            c.press("Enter", "Save Movies for future downloads to Plex.", lambda s: "Saved" in s and "Movies" in s)
            c.press("Esc", "Return to Search.", "Search or paste")
            c.type("coast", "Type a title.")
            c.press("Enter", "Check the highlighted result.", "Coastline After Dark")
            c.press("d", "Start the download. Plex will move its finished copy.", "Coastline.bin")
        else:
            ui.send("\x10")
            ui.wait("Future downloads")
            ui.send("\x1b[C")
            ui.wait("TV Shows")
            ui.send("\x1b[B")
            ui.send("\r")
            ui.wait("Saved")
            ui.send("\x1b")
            ui.wait("Search or paste")
            ui.send("coast\r")
            ui.wait("Coastline After Dark")
            ui.send("d")
        pref = lab.command("Atlas", "destinations", "list")["preferences"][ids["Plex"]]
        assert pref["label"] == "Movies"
        job = job_id(lab, "Coastline")
        lab.verify(job, "Atlas", "Plex")
        path = Path(lab.job("Plex", job)["path"])
        assert path.parent == movies
        ui.wait("Safe to disconnect")
        if topic == "D41":
            c.show("Ready", "Both copies are complete. Plex saved its copy in Movies.")
            c.finish("Plex placed the verified file in Movies. Choose TV Shows the same way before the next download.", poster=3)
            return
        c.show("Atlas", "This download already has a copy in Movies.")
        c.press("Ctrl+P", "Open Peers and select Plex.", "Inspect copy")
        c.press("→", "Open the folder list even when a transfer is selected.", "Current")
        c.press("↑", "Select Default inbox.", "Default inbox")
        c.press("Enter", "Reset the preference for future downloads.", lambda s: "Saved" in s and "Default inbox" in s)
        assert not lab.command("Atlas", "destinations", "list").get("preferences")
        c.press("u", "Check the next download’s receivers. All remain eligible.", "All eligible devices")
        c.press("Esc", "Leave the receiver selection unchanged.")
        assert path.is_file()
        c.finish("New copies can stay in the receiver’s inbox. The completed file remains in Movies.", poster=4)
