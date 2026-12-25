#!/usr/bin/env python3
"""Record specific tasks from a real GoSync build and isolated, seeded peers."""
import argparse
import json
import os
from pathlib import Path
import sys
import time

from clips import Clip, REPO

sys.path.insert(1, str(REPO / "integration"))
from peer_lab import Lab, MIB, until


def ready(lab, name="Atlas", count=1):
    until("paired devices", lambda: sum(p["online"] for p in lab.downloads(name, "list")["peers"]) >= count)


def screen(lab, name="Atlas", *extra, cols=96, rows=28):
    ui = lab.terminal(name, "--mode=terminal", "--profile", lab.profile(name), *extra, cols=cols, rows=rows)
    ui.wait("Search or paste")
    ui.wait("peer" if cols >= 80 else "Search")
    time.sleep(.3)
    return ui


def navigation(binary, topic):
    with Lab(binary) as lab:
        lab.setup()
        lab.start("Atlas")
        lab.start("Studio", "Atlas")
        ready(lab)
        with screen(lab) as ui:
            if topic == "C16":
                ui.send("coast")
                c = Clip(binary, topic, "Switch tools without losing your place", ui)
                c.show("Search", "Keep a partial search in Downloads.", "coast")
                c.press("F2", "Open the menu from any screen.", "Folder Transfers")
                c.press("↓", "Highlight Folder Transfers.")
                c.press("Enter", "The same peer also handles folder transfers.", "Transfer Manager")
                c.press("F2", "Open the menu again.", "Folder Transfers")
                c.press("1", "Jump back to Downloads. The query is still there.", "coast")
                c.press("Enter", "Finish the search on the same device.", "Coastline After Dark")
                c.finish("The draft survived the switch and returned two results.", poster=2)
            elif topic == "C18":
                c = Clip(binary, topic, "Keep typing during an incoming transfer", ui)
                c.show("Atlas", "Start with a paired peer and search focused.")
                c.type("coast", "Leave the cursor at the end of the partial query.")
                lab.feed.limit = 3*MIB
                job = lab.downloads("Studio", "add", lab.feed.url("Northern-Lights"))["id"]
                until("mirrored chunks", lambda: lab.job("Atlas", job, minimum=2*MIB))
                c.show("Studio", "Another device starts a download. Atlas receives it.", "Incoming")
                c.type("line", "Continue typing without refocusing the field.")
                c.press("Enter", "Search while the job continues below.", "Coastline After Dark")
                lab.feed.limit = lab.feed.size
                lab.verify(job, "Studio", "Atlas")
                c.show("Ready", "Check both devices in the progress tree.", "All copies ready")
                c.finish("Both hashes match and the completed query has two results.", poster=6)
            else:
                raise ValueError(topic)


def menu_download(binary):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
        raise RuntimeError("Use docs/demo/isolated.sh for this recording")
    with Lab(binary, size=16*MIB, delay=.002) as lab:
        for name in ("Atlas", "Studio"):
            lab.setup([name])
            lab.command(name, "--mode=background", "--name", name)
        ready(lab)
        ready(lab, "Studio")
        lab.feed.limit = 6*MIB
        with screen(lab) as ui:
            c = Clip(binary, "C26", "Download using the menu", ui,
                     prerequisite="Atlas and Studio are connected. This example uses a private test catalog.")
            c.type("coast", "Search for a title.")
            c.press("Enter", "Check the selected result.", "Coastline After Dark")
            c.press("F2", "Open the menu. Actions depend on the current screen.", "Download selection")
            for name in ("Folder Transfers", "Peers", "Settings"):
                c.press("↓", "Move down to " + name + ".")
            c.press("↓", "Highlight Download selection.", "› d")
            c.press("Enter", "Start the download in the default inbox.", "Coastline.bin")
            job = lab.downloads("Atlas", "list")["jobs"][0]["id"]
            until("incoming data", lambda: lab.job("Studio", job, minimum=3*MIB))
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas", "Studio")
            assert sum(lab.feed.hits.values()) == 1
            c.show("Ready", "Both computers have a verified copy.", "All copies ready")
            c.finish("The menu and the d shortcut start the same download. Studio received chunks while Atlas was still downloading.", poster=10)


def sources(binary, topic):
    with Lab(binary) as lab:
        lab.setup()
        lab.start("Atlas")
        lab.start("Studio", "Atlas")
        ready(lab)
        p = lab.profile("Atlas")
        (p / "sources.json").unlink()
        (p / "indexers.json").unlink()
        if topic == "B10":
            (p / "sources.json").write_text('{"YTS":true,"Nyaa":true}')
        with screen(lab) as ui:
            title = {"B09": "Choose search sources", "B10": "Enable every search source",
                     "B11": "Discard changes to search sources"}[topic]
            c = Clip(binary, topic, title, ui)
            c.show("Start", "Begin in the search field.")
            c.press("Esc", "Leave text entry to use navigation keys.")
            c.press("s", "Open the list of search sources.", "Search sources")
            if topic == "B10":
                c.press("a", "Enable all seven built-in sources.", "7 of 7 enabled")
            else:
                c.press("↓", "Highlight YTS.")
                c.press("Space", "Uncheck YTS. Six sources are still enabled.", "6 of 7 enabled")
            if topic == "B11":
                c.press("Esc", "Return without applying the change.")
                assert not (p / "sources.json").exists()
            else:
                c.press("Enter", "Save this selection for future searches.")
                assert bool(json.loads((p / "sources.json").read_text()).get("YTS")) == (topic == "B09")
            count = 6 if topic == "B09" else 7
            c.press("s", "Reopen the menu to confirm the saved selection.", f"{count} of 7 enabled")
            c.finish(f"The saved settings leave {count} of 7 built-in sources enabled.", poster=-3)


def record(binary, topic):
    if topic in ("A44", "A45", "A46", "A47", "D52", "D53"):
        from yolo_clips import yolo
        yolo(binary, topic)
    elif topic in ("A36", "A37", "A38", "A39", "A40", "A41", "A42", "A43"):
        from setup_clips import wizard
        wizard(binary,topic)
    elif topic in ("D43", "D44", "D45", "D46", "D47", "D48", "D49", "D50", "D51"):
        from peer_settings_clips import settings
        settings(binary,topic)
    elif topic in ("F96", "F97", "F98", "F99"):
        from backup_clips import backup
        backup(binary, topic)
    elif topic in ("F94", "F95"):
        from project_clips import project
        project(binary, topic)
    elif topic in ("A30", "A31", "D41", "D42"):
        from start_clips import start_walkthrough
        start_walkthrough(binary, topic)
    elif topic in ("A25", "A26", "A27", "A28", "A29", "C27", "C28", "C29",
                 "C30", "C31", "C32", "C33", "D39", "D40"):
        from roles_clips import roles
        roles(binary, topic)
    elif topic in ("A01", "C06", "D14"):
        from first import first
        first(binary, topic, ready, screen)
    elif topic in ("A32","A33","A35","B15","B16","B21","B24","C07"):
        from metadata import metadata
        metadata(binary, topic, ready, screen)
    elif topic.startswith("A"):
        from launch_clips import startup
        startup(binary, topic, ready, screen)
    elif topic in ("D04", "D07", "D08", "D11", "D12", "D38"):
        from receiving import inbox
        inbox(binary, topic, ready, screen)
    elif topic.startswith("D"):
        from routing_clips import routing
        routing(binary, topic, ready, screen)
    elif topic.startswith("F") and (14 <= int(topic[1:]) <= 16 or int(topic[1:]) >= 23):
        from command_clips import commands
        commands(binary, topic)
    elif topic.startswith("F"):
        from folder_clips import folders
        folders(binary, topic, ready, screen)
    elif topic == "C26":
        menu_download(binary)
    elif topic in ("C16", "C18"):
        navigation(binary, topic)
    elif topic.startswith("C"):
        from transfer_clips import transfers
        transfers(binary, topic, ready, screen)
    elif topic in ("B09", "B10", "B11"):
        sources(binary, topic)
    elif topic.startswith("B"):
        from search_clips import search
        search(binary, topic, ready, screen)
    else:
        raise ValueError(f"Unknown topic {topic}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("topics", nargs="+")
    args = parser.parse_args()
    for t in args.topics:
        record(args.binary.resolve(), t.upper())
