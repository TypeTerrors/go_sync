"""Walk through search, selection and direct inputs with controlled local sources."""

from hashlib import sha256
import json
from pathlib import Path

from clips import Clip
from commands import shell, line
from peer_lab import Lab, MIB, BUILTINS, until


def catalog(lab):
    sections = {
        "Games": [("Moon Garden", 780, 52), ("Harbor Lines", 1810, 33)],
        "Movies": [("Coastline", 920, 91), ("Coastline After Dark", 2048, 62), ("Driftwood", 1450, 27)],
        "TV": [
            ("Open Air S01", 620, 46),
            ("High Water S02", 2870, 70),
            ("Lighthouse S01", 1560, 25),
            ("Daybreak S02", 2200, 88),
        ],
        "Anime": [("Paper Skies", 830, 64)],
    }
    lab.feed.section_delays = {"Games": 0.35, "TV": 0.35, "Anime": 0.35}
    providers = []
    for section, rows in sections.items():
        lab.feed.sections[section] = [(title, size * MIB, count) for title, size, count in rows]
        providers.append(
            {
                "name": "Studio " + section,
                "categories": [section],
                "url": lab.feed.base + "/feed?section=" + section + "&q={query}",
            }
        )
    (lab.profile("Atlas") / "indexers.json").write_text(json.dumps({"indexers": providers}))


def search(binary, topic, ready, screen):
    with Lab(binary, size=25 * MIB, delay=0.002) as lab:
        lab.setup()
        lab.start("Atlas")
        lab.start("Studio", "Atlas")
        ready(lab)
        lab.feed.limit = 8 * MIB
        if topic == "B23":
            return sfw(binary, lab, screen)
        if topic in ("B01", "B03", "B04", "B05"):
            return browse(binary, topic, lab, screen)
        if topic in ("B02", "B06", "B07", "B08"):
            return queue(binary, topic, lab, screen)
        if topic in ("B12", "B13", "B14"):
            return provider(binary, topic, lab, screen)
        return direct(binary, topic, lab, screen)


def sfw(binary, lab, screen):
    lab.feed.catalog.append("Coastline NSFW Sample")
    with screen(lab) as ui:
        c = Clip(
            binary, "B23", "Turn SFW only on or off", ui,
            prerequisite="A local test feed returns three fictional titles. One carries an NSFW label.",
        )
        c.type("coast", "Search the local feed.")
        c.press("Enter", "All three matches appear by default.", "1 of 3")
        assert "Coastline NSFW Sample" in ui.text()
        c.press("s", "Open Search sources. SFW only starts off.", "f SFW only  Off")
        c.press("f", "Turn on the title and tag check. It can miss adult content.", "f SFW only  On")
        toggle_frame = len(c.frames) - 1
        c.press("Enter", "Save for this profile. Two matches remain.", "1 of 2")
        assert "SFW only" in ui.text() and "Coastline NSFW Sample" not in ui.text()
        assert len(lab.downloads("Atlas", "search", "coast")) == 2
        c.press("s", "Reopen Search sources to change it back.", "f SFW only  On")
        c.press("f", "Turn SFW only off.", "f SFW only  Off")
        c.press("Enter", "Save and see the full list again.", "1 of 3")
        assert "Coastline NSFW Sample" in ui.text() and "SFW only" not in ui.text()
        assert len(lab.downloads("Atlas", "search", "coast")) == 3 and not lab.feed.hits
        c.finish("The terminal and shell both used the saved choice. No files were downloaded.", poster=toggle_frame)


def browse(binary, topic, lab, screen):
    catalog(lab)
    titles = {
        "B01": "Browse without typing a query",
        "B03": "Filter by category",
        "B04": "Change sort order and keep a title selected",
        "B05": "Inspect a result before downloading",
    }
    with screen(lab) as ui:
        c = Clip(
            binary,
            topic,
            titles[topic],
            ui,
            prerequisite="This example uses four local test feeds with different categories, sizes and seed counts.",
        )
        if topic == "B01":
            lab.feed.section_delays = {"Movies": 0.8, "Games": 1.8, "TV": 1.8, "Anime": 1.8}
            c.show("Start", "Leave the search field empty.")
            c.press("Enter", "Browse the enabled sources with no search terms.", "Searching…")
            c.show("First", "Review the first results while other sources respond.", "Coastline")
            c.show("Ready", "The list fills in as more sources finish.", "1 of 10")
            c.press("↓", "Move to the second title to begin browsing.", "2 of 10")
            assert len(lab.feed.catalog_hits) == 4
            c.finish("All four sources replied. Browsing alone started no downloads.", poster=3)
        else:
            ui.send("\r")
            ui.wait("1 of 10")
            c.show("All", "Start from ten results across four categories.")
            if topic == "B03":
                for category, count, title in [
                    ("Games", 2, "Moon Garden"),
                    ("Movies", 3, "Coastline"),
                    ("TV", 4, "High Water"),
                    ("Anime", 1, "Paper Skies"),
                ]:
                    c.press("→", f"Show {category} only. Check the count at the right.", title)
                    assert f"1 of {count}" in ui.text()
                c.press("→", "Return to All. The full result list is still here.", "1 of 10")
                assert sum(lab.feed.catalog_hits.values()) == 4
                c.press("→", "Choose Games again before starting another search.", "1 of 2")
                c.press("/", "Edit the search with Games selected.", "Enter ↵")
                c.type("coast", "Search for a title from the Movies feed.")
                c.press("Enter", "The new search starts on All and finds both matches.",
                        lambda view: "Coastline After Dark" in view and "1 of 2" in view)
                assert sum(lab.feed.catalog_hits.values()) == 8 and not lab.feed.hits
                c.finish("Changing tabs reused the list. The next query searched all four sources.", poster=2)
            elif topic == "B04":
                c.press("↓", "Highlight Daybreak S02 under the default seed order.", "› Daybreak")
                c.press("o", "Sort by size, largest first.", "SIZE ↓")
                assert "› Daybreak" in ui.text()
                c.press("o", "Sort by title in alphabetical order.", "TITLE ↑")
                assert "› Daybreak" in ui.text()
                c.press("o", "Return to the seed count order.", "SEEDS ↓")
                assert "› Daybreak" in ui.text()
                c.finish("Daybreak stayed selected while the sort order changed.", poster=3)
            else:
                c.press("↓", "Highlight Daybreak S02.", "› Daybreak")
                c.press("Enter", "Review its source, size, seed count and input type.", "Seeders")
                assert "Studio TV" in ui.text() and "88" in ui.text()
                c.show("Check", "Check the receiving devices and local save folder.", "Save to")
                c.press("Esc", "Return to the same highlighted result.", "› Daybreak")
                c.finish("The preview closed without starting a job.", poster=2)
        assert not lab.feed.hits and not lab.downloads("Atlas", "list").get("jobs")


def queue(binary, topic, lab, screen):
    title = {
        "B02": "Edit a search while a job is running",
        "B06": "Start a result in the default inbox",
        "B07": "Download two marked results together",
        "B08": "Pick a local folder before downloading",
    }[topic]
    target = lab.home("Atlas") / "Cinema"
    target.mkdir()
    if topic == "B02":
        job = lab.downloads("Atlas", "add", lab.feed.url("Lighthouse"))["id"]
        until("mirroring", lambda: lab.job("Studio", job, minimum=5 * MIB))
    with screen(lab) as ui:
        c = Clip(
            binary,
            topic,
            title,
            ui,
            prerequisite="Studio is a paired receiver in Automatic mode. Studio Archive is a local example feed.",
        )
        if topic == "B02":
            c.show("Start", "Lighthouse is already downloading. Keep the job visible.", "Lighthouse.bin")
            c.type("coast", "Type part of a title in the search field.")
            c.press("Enter", "Read both matching titles.", "1 of 2")
            c.press("/", "Edit the current query without leaving the job.")
            c.type("line a", "Add a few more characters.")
            c.press("Enter", "Narrow the list to one match.", "1 of 1")
            assert "Lighthouse.bin" in ui.text() and "Coastline After Dark" in ui.text()
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas", "Studio")
            c.show("Ready", "The original transfer has finished on both devices.", "All copies ready")
            c.finish("The query changed. Lighthouse kept its job ID and both copies match.", poster=-2)
            return
        ui.send("coast\r")
        ui.wait("1 of 2")
        c.show("Select", "Highlight the first result in the list.")
        if topic == "B07":
            c.press("Space", "Mark Coastline for download.", "✓ Coastline")
            c.press("Space", "Press Space again to clear this mark.", "› Coastline")
            c.press("Space", "Mark it again to include it in this batch.", "✓ Coastline")
            c.press("↓", "Move to the second title.", "› Coastline After Dark")
            c.press("Space", "Add the second title to the batch.", "✓ Coastline After Dark")
            c.press("d", "Review both titles and the receiving devices.", "Review 2 downloads")
            c.press("Enter", "Confirm the batch. Both jobs start together.", "Downloading")
            c.press("j", "Check the two distinct jobs in history.", "2 jobs")
        elif topic == "B08":
            c.press("D", "Use uppercase D to choose where to save the local copy.", "Cinema")
            c.press("→", "Open Cinema. Check the current directory.", "/Cinema")
            c.press("Ctrl+D", "Use the current directory and start the download.", "Coastline.bin")
        else:
            c.press("Enter", "Check the local destination before starting.", "Save to")
            c.press("Esc", "Return to this title.", "› Coastline")
            c.press("d", "Start downloading it with the saved defaults.", "Coastline.bin")
        jobs = until(
            "queued jobs",
            lambda: (
                rows
                if len(rows := lab.downloads("Atlas", "list")["jobs"]) == (2 if topic == "B07" else 1)
                else None
            ),
        )
        for j in jobs:
            until("mirrored", lambda: lab.job("Studio", j["id"], minimum=5 * MIB))
        if topic == "B06":
            c.press("3", "Follow both copies in Transfers.", "Studio")
        lab.feed.limit = lab.feed.size
        for j in jobs:
            lab.verify(j["id"], "Atlas", "Studio")
        assert sum(lab.feed.hits.values()) == len(jobs)
        if topic == "B07":
            c.show(
                "Ready", "Both jobs are complete. Each was fetched just once.", lambda v: v.count("complete") >= 2
            )
            c.finish("The history contains two completed jobs. Both files also match on Studio.", poster=7)
        else:
            folder = target if topic == "B08" else lab.home("Atlas") / "Downloads" / "GoSync"
            assert Path(lab.job("Atlas", jobs[0]["id"])["path"]).parent == folder
            c.show("Ready", "Wait for both devices to finish verification.", "All copies ready")
            c.press("f", "Read the final local path under Save to.", str(folder) + "/Coastline.bin")
            c.finish(
                "The completed file is in "
                + ("Cinema" if topic == "B08" else "the default download inbox")
                + ". Studio used its own inbox.",
                poster=2 if topic == "B08" else 4,
            )


def provider(binary, topic, lab, screen):
    folder = lab.profile("Atlas")
    index = folder / "indexers.json"
    feed = json.loads(index.read_text())
    if topic == "B13":
        with screen(lab) as ui:
            ui.send("\x1b")
            ui.wait("/ edit")
        index.unlink()
        example = lab.home("Atlas") / "Studio.json"
        example.write_text(json.dumps(feed, indent=2))
        with shell(lab) as ui:
            c = Clip(
                binary,
                topic,
                "Add a custom RSS or Atom feed",
                ui,
                prerequisite="This Linux example starts with no indexers.json. Prepare Studio.json with a trusted feed URL and the {query} placeholder. Use the [feed format](../DOWNLOADS.md#custom-feeds) for your own source.",
            )
            line(c, "cat Studio.json", "Check the source name, category and query placeholder.", "Studio Archive")
            line(
                c,
                "cp -n Studio.json ~/.config/gosync/cascade/indexers.json",
                "Copy the file into the standalone profile. Keep any existing file.",
            )
            assert json.loads(index.read_text()) == feed
            line(c, "gosync --mode=terminal", "Reopen the terminal to read the new feed.", "Search or paste")
            c.type("coast", "Search for a title supplied by the new feed.")
            c.press("Enter", "Review the matching results.", "Coastline After Dark")
            c.press("Enter", "Check the source in the selected result’s details.", "Studio Archive")
            assert lab.feed.catalog_hits["", "coast"] == 1 and not lab.feed.hits
            c.finish(
                "The selected result came from Studio Archive. With an existing indexers.json, add an entry to its indexers array.",
                poster=-1,
            )
        return
    if topic == "B12":
        (folder / "sources.json").write_text(json.dumps(dict.fromkeys([*BUILTINS, "Studio Archive"], True)))
        with screen(lab) as ui:
            c = Clip(binary, topic, "Start a link with every search source off", ui)
            c.show("Start", "With every source unchecked there are no search results.", "enable search sources")
            c.paste(lab.feed.url("Lantern"), "Paste a direct link into the search field.")
            c.press("Enter", "Start the file without querying a provider.", "Lantern.bin")
            job = lab.downloads("Atlas", "list")["jobs"][0]["id"]
            until("receiver", lambda: lab.job("Studio", job, minimum=5 * MIB))
            c.press("s", "Check which providers are active.", "0 of 8 enabled")
            c.press("a", "Restore the seven built-ins and the custom feed.", "8 of 8 enabled")
            c.press("Enter", "Save the choices for your next search.", "Lantern.bin")
            lab.feed.limit = lab.feed.size
            lab.verify(job, "Atlas", "Studio")
            assert not lab.feed.catalog_hits and not json.loads((folder / "sources.json").read_text())
            c.press("s", "Reopen Sources to confirm all eight are enabled.", "8 of 8 enabled")
            c.finish("The link worked with all providers disabled. Search is available again.", poster=3)
        return
    if topic != "B14":
        raise ValueError(topic)
    feed["indexers"].insert(
        0, {"name": "Weekend Archive", "categories": ["Movies"], "url": lab.feed.base + "/maintenance?q={query}"}
    )
    index.write_text(json.dumps(feed))
    with screen(lab) as ui:
        c = Clip(
            binary,
            topic,
            "Review an unavailable search provider",
            ui,
            prerequisite="A local example feed returns HTTP 404 while a second one answers normally.",
        )
        c.show("Start", "Search the two enabled sources from the same field.")
        c.type("coast", "Enter a term both providers would normally handle.")
        c.press("Enter", "Find two usable results and the unavailable count.", "1 unavailable · 1 of 2")
        c.press("s", "Check the affected provider and its HTTP status.", "HTTP 404")
        assert "Weekend Archive" in ui.text()
        c.press("Esc", "Close Sources without changing any checkboxes.", "Coastline After Dark")
        c.press("Enter", "Inspect a result from the working source.", "Studio Archive")
        c.finish("Studio Archive still returned both matches. No provider credentials were displayed.", poster=-3)


def direct(binary, topic, lab, screen):
    title = {
        "B17": "Download a file with no declared length",
        "B18": "Choose a local folder for a pasted link",
        "B19": "Mirror a local file with the file picker",
        "B20": "Paste a local file path",
        "B22": "Cancel the file picker without sharing",
    }[topic]
    local = topic in ("B19", "B20", "B22")
    name = "Take-01.raw" if local else "Headland.bin"
    if local:
        folder = lab.home("Atlas") / "Rushes"
        folder.mkdir()
        source = folder / name
        with source.open("wb") as writer:
            for _ in range(lab.feed.size // len(lab.feed.block)):
                writer.write(lab.feed.block)
    if topic == "B18":
        folder = lab.home("Atlas") / "Cinema"
        folder.mkdir()
    lab.feed.unknown_size = topic == "B17"
    with screen(lab) as ui:
        c = Clip(binary, topic, title, ui, prerequisite="Studio is paired and uses Automatic receiving.")
        c.show("Start", "Start in the search field. Direct inputs skip search providers.")
        if topic in ("B19", "B22"):
            c.press("Ctrl+O", "Browse this device for an existing file.", "Rushes")
            c.press("→", "Open Rushes and check the selected file.", name)
            if topic=="B22":
                c.press("←","Return to the parent directory.","Rushes")
                c.press("Esc","Cancel the picker without selecting a file.","Search or paste")
                c.press("j","Check that no download was created.","No downloads yet.")
                assert all(not lab.downloads(n,"list")["jobs"] for n in lab.ports)
                assert sha256(source.read_bytes()).hexdigest()==lab.feed.digest()
                c.finish("The file stayed on Atlas and the job lists on both devices remained empty.",poster=2)
                return
            c.press("Enter", "Start a local job and share it with eligible receivers.", name)
        elif topic == "B20":
            c.paste("~/Rushes/" + name, "Paste an existing file path. You can also use a file URL.")
            c.press("Enter", "Start the job directly, without waiting for results.", name)
        else:
            c.paste(lab.feed.url("Headland"), "Paste a direct HTTP or HTTPS file URL.")
            if topic == "B18":
                c.press("Ctrl+D", "Choose where to save this one local copy.", "Cinema")
                c.press("Enter", "Confirm Cinema as the local destination.", name)
            else:
                c.press("Enter", "Read the verified byte count while the total is unknown.", name)
        job = until("created job", lambda: r[0]["id"] if (r := lab.downloads("Atlas", "list")["jobs"]) else None)
        until("verified receiver", lambda: lab.job("Studio", job, minimum=6 * MIB))
        c.press("3", "Inspect Studio in the transfer tree.", "Studio")
        if topic == "B17":
            assert lab.job("Atlas", job)["total"] < 0
            lab.feed.limit = 18 * MIB
            until("unknown length transfer", lambda: lab.job("Studio", job, minimum=16 * MIB))
            c.show("Watch", "More chunks arrive. Percentages wait for the final size.", "18.9 MB")
        lab.feed.limit = lab.feed.size
        lab.verify(job, "Atlas", "Studio")
        c.show("Ready", "Wait for completion and verification on both devices.", "All copies ready")
        c.press("f", "Inspect the finished file and its local folder.", name)
        assert not lab.feed.catalog_hits
        if topic == "B18":
            assert Path(lab.job("Atlas", job)["path"]).parent == folder
        if local:
            assert not lab.feed.hits and sha256(source.read_bytes()).hexdigest() == lab.feed.digest()
            c.finish(
                "The original file stayed intact. Both completed copies match it and no search provider was contacted.",
                poster=-3,
            )
        else:
            assert sum(lab.feed.hits.values()) == 1 and lab.job("Atlas", job)["total"] == lab.feed.size
            c.finish(
                "The final length and hashes match on both devices."
                if topic == "B17"
                else "Atlas saved this file in Cinema. Studio received its verified copy automatically.",
                poster=-3,
            )
