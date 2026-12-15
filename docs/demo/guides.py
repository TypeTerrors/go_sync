#!/usr/bin/env python3
"""Decode every frame, check the manifest and generate small task guides."""
import argparse
import csv
import json
import re
import shutil
from collections import Counter
from pathlib import Path

from chapters import CHAPTERS, instructions, section
from clips import BASE, REPO, TRACE, verify
from controls import load_topics

DOCS = REPO / "docs" / "walkthroughs"


def chapter(entries, group):
    path, heading = CHAPTERS[group]
    selected = [(key, d) for key, d in sorted(entries.items()) if section(d["id"]) == group]
    if not selected:
        return None
    page = [f"# {heading}", "", "[All walkthroughs](README.md) · [GoSync](../../readme.md)", "",
            "Select a title to jump to the steps. Each still opens its own animation.", ""]
    if group in ("A", "D", "E"):
        page.extend(["Desktop clips identify their operating system. See the [desktop guide](../DESKTOP.md) for platform differences.", ""])
    if path.endswith("-cli"):
        page.extend([("These examples use Bash in disposable Linux home directories. Replace the sample IDs, paths and URLs with your own. "
                     "Confirm the active profile and the full ID before changing a job. Examples with `jq` use it to select fields from GoSync’s JSON output."), ""])
    for key, data in selected:
        platform = {"ubuntu": " · Ubuntu", "macOS": " · macOS", "shared": ""}[data["platform"]]
        page.append(f"- [{data['title']}](#{key}){platform}")
    for key, data in selected:
        length = round(data["duration_ms"]/1000)
        gif = "../media/walkthroughs/" + data["gif"]
        still = "../media/walkthroughs/" + data["still"]
        links = [f"[Play {length} s GIF]({gif})", f"[Full-size still]({still})"]
        if data["platform"] != "shared":
            links.insert(0, "Ubuntu" if data["platform"] == "ubuntu" else "macOS")
            for alt, other in selected:
                if other["id"] == data["id"] and alt != key:
                    name = "Ubuntu" if other["platform"] == "ubuntu" else "macOS"
                    links.append(f"[Watch on {name}](#{alt})")
        page.extend(["", f'<a id="{key}"></a>', "", f"## {data['title']}", "",
                     " · ".join(links), ""])
        if data["prerequisite"]:
            page.extend([data["prerequisite"], ""])
        page.extend([f"[![{data['title']}]({still})]({gif})", ""])
        for i, step in enumerate(instructions(data), 1):
            page.append(f"{i}. **{step['key']}** · {step['text']}")
            if step.get("command"):
                page.extend(["", "   ```sh", "   "+step["command"], "   ```", ""])
        page.extend(["", data["result"]])
    return DOCS / (path + ".md"), "\n".join(page) + "\n"


def update_tracker(tracker, entries):
    rows = list(csv.DictReader(tracker.read_text().splitlines()))
    topics = {r["id"] for r in rows}
    for key, entry in entries.items():
        assert entry["id"] in topics, f"untracked {key}"
    for row in rows:
        topic = row["id"]
        matches = [d for d in entries.values() if d["id"] == topic]
        if not matches:
            if row["status"] not in ("planned", "blocked", "pilot"):
                row["status"] = "stale"
            continue
        platforms = {d["platform"].lower() for d in matches}
        wanted = set(row["target"].lower().split(" + "))
        row["status"] = "verified" if wanted <= platforms else "recorded"
        for field in ("gif", "still"):
            row[field] = " | ".join("../go_sync/docs/media/walkthroughs/"+d[field] for d in matches)
        guide = "../go_sync/docs/walkthroughs/" + CHAPTERS[section(topic)][0] + ".md#"
        row["guide"] = " | ".join(guide + Path(d["gif"]).stem for d in matches)
        row["build"] = " | ".join(sorted({d["build"].split("commit ")[-1][:7] for d in matches}))
        row["verification"] = "../go_sync/docs/demo/walkthroughs.json"
    with tracker.open("w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0].keys(), lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    print("Coverage", dict(Counter(r["status"] for r in rows)))


def check(entries, base=BASE):
    names = set()
    topics = load_topics()
    for key, entry in entries.items():
        assert re.fullmatch(r"[a-f][0-9]{2}(-[a-z0-9]+)?", key), key
        assert key[:3].upper() == entry["id"] and entry["steps"] and entry["result"]
        platform = entry["platform"].lower()
        assert platform in topics[entry["id"]], f"incorrect target {key}"
        assert key[3:] == ("" if platform == "shared" else "-" + platform), key
        if platform == "shared":
            assert entry["pixels"] == [904, 664], f"wrong terminal size {key}"
        assert all(step["key"] and step["text"] for step in entry["steps"])
        assert re.search(r"commit [a-f0-9]{40}", entry["build"]), key
        private = r"/(?:home|Users)/|BEGIN [A-Z ]*PRIVATE KEY|github_pat_|gh[pousr]_|Authorization:|://[^/ ]+:[^/ ]+@"
        assert not re.search(private, json.dumps(entry), re.IGNORECASE), f"check {key} for private data"
        assert entry["gif"] == key + ".gif" and entry["still"] == key + ".png", key
        names.update((entry["gif"], entry["still"]))
        stats = verify(base / entry["gif"], base / entry["still"], len(entry["steps"]))
        assert all(entry[k] == value for k, value in stats.items()), f"{key} changed since capture"
    orphans = {p.name for p in base.iterdir() if p.suffix in (".gif", ".png")} - names
    assert not orphans, f"untracked artwork {orphans}"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true", help="Refresh generated pages")
    parser.add_argument("--import-captures", type=Path, nargs="+", help="Copy validated native captures from isolated recording trees")
    parser.add_argument("--tracker", type=Path, help="Update the external project tracker")
    args = parser.parse_args()
    entries = json.loads(TRACE.read_text())
    if args.import_captures:
        if not args.write:
            parser.error("import requires --write")
        staged = {}
        for folder in args.import_captures:
            base = folder / "docs/media/walkthroughs"
            data = json.loads((folder / "docs/demo/walkthroughs.json").read_text())
            check(data, base)
            for key, entry in data.items():
                assert entry["platform"] in ("ubuntu", "macOS") and key.endswith("-"+entry["platform"].lower())
                assert key not in staged, f"duplicate import for {key}"
                staged[key] = base, entry
        for key, (base, entry) in staged.items():
            for name in (entry["gif"], entry["still"]):
                shutil.copyfile(base / name, BASE / name)
            entries[key] = entry
        TRACE.write_text(json.dumps(entries, sort_keys=True, ensure_ascii=False, indent=2)+"\n")
    check(entries)
    index = ["# GoSync walkthroughs", "",
             "[Back to GoSync](../../readme.md) · [Installation](../INSTALLING.md) · [Desktop controls](../DESKTOP.md)", "",
             "Choose any still to play its GIF. Each task also has text instructions and a result to check.", "",
             "## Start here", "",
             "1. **[Download a torrent here](startup.md#a32)** · Run `gosync` and paste a magnet or [search for a title](startup.md#a25).",
             "2. **[Send a copy while downloading](startup.md#a33)** · Add a [background receiver](startup.md#a06) or use [Docker](../DOCKER.md). Choose an [approved folder](receiving.md#d41) from the origin.",
             "3. **[Continue a project on another computer](folders.md#f94)** · [Set up private sync](../PROJECTS.md) for edits in either direction. Deletions travel too.",
             "4. **[Back up and recover](maintenance-cli.md#f96)** · [Protect a backup](maintenance-cli.md#f98), [check and recover it](maintenance-cli.md#f99) or [restore one deleted file](folders.md#f95).", "",
             "On fresh profiles, run `gosync --service` on the receivers and `gosync` on the sender. Open LAN needs no invitations. Use it only if you trust every connected LAN. To choose first, run [`gosync --setup`](startup.md#a36). See [Solo, Cascade and Folder Sync](../SETUP.md) or [play the F1 tour](startup.md#a30).", "",
             "## Common tasks", "",
             "| I want to… | Start here |", "| --- | --- |",
             "| Set up this device | [Solo](startup.md#a11) · [Cascade](startup.md#a36) · [Folder Sync](startup.md#a37) · [Join Folder Sync](startup.md#a38) · [Add a profile](startup.md#a39) |",
             "| Switch profiles | [Use saved Cascade](startup.md#a41) · [Set the default](startup.md#a42) · [Open once](startup.md#a43) · [Stop & switch](startup.md#a47) |",
             "| Deliver one job to two folders | [Choose receivers](receiving.md#d43) · [Review destination rows](receiving.md#d44) |",
             "| Share controls by password | [YOLO receiver](startup.md#a44) · [Send-only laptop](startup.md#a46) · [Join from Terminal](startup.md#a45) · [Choose a parent folder](receiving.md#d52) · [Create an inbox](receiving.md#d53) |",
             "| Give a device limited access | [Grant access](receiving.md#d45) · [Change receiving](receiving.md#d47) · [Choose an inbox](receiving.md#d48) · [Recover locally](../PEER_SETTINGS.md#recover-locally) |",
             "| Use the menu | [Start a download](transfers.md#c26) · [Change receiving](receiving.md#d07) · [Choose sources](transfers.md#c24) |",
             "| Send from a laptop | [First download](startup.md#a01) · [No receiver online](startup.md#a25) · [Return tomorrow](startup.md#a28) |",
             "| Start a receiver | [Start in the background](startup.md#a06) · [Add a receiver mid-download](startup.md#a31) · [Automatic discovery](startup.md#a23) · [Use a shared phrase](startup.md#a24) |",
             "| Choose a network | [Automatic LAN](startup.md#a23) · [Shared password](startup.md#a40) · [Choose a private LAN interface](startup.md#a34) · [Individual invitations](startup.md#a08) |",
             "| Check what stays running | [Read the roles](startup.md#a29) · [Two terminals](startup.md#a27) · [Switch to a service](startup.md#a26) |",
             "| Close the laptop | [Check delivery](transfers.md#c31) · [Keep running](transfers.md#c27) · [Move a local file](transfers.md#c30) |",
             "| Continue later | [Resume](transfers.md#c28) · [Retry delivery](transfers.md#c29) · [Lost service copy](transfers.md#c32) |",
             "| Understand catch-up | [Returning service](receiving.md#d39) · [New service](receiving.md#d40) |",
             "| Paste a link or hash | [Magnet](search.md#b15) · [Info hash](search.md#b16) · [File URL](search.md#b17) |",
             "| Find a file | [Receiver inbox](receiving.md#d04) · [Files in a job](transfers.md#c07) |",
             "| Change where a copy ends up | [Choose a location](receiving.md#d14) · [Remember it](receiving.md#d23) · [Reset to inbox](receiving.md#d42) · [Change it during transfer](receiving.md#d16) |",
             "| Fix a blocked transfer | [Disconnected drive](receiving.md#d19) · [Unavailable destination](receiving.md#d28) · [Retry](transfers.md#c12) |",
             "| Follow a relay | [Inspect chunks](transfers.md#c06) · [See a relay disconnect](transfers.md#c19) |",
             "| Mirror a folder written by another program | [Select folders](folders.md#f01) · [Finish and verify](folders.md#f07) |", "",
             "## All guides", ""]
    pages = {}
    for group, (_, heading) in CHAPTERS.items():
        result = chapter(entries, group)
        if result:
            name, contents = result
            if group == "downloads":
                index.extend(["", "## Command line", ""])
            index.append(f"- [{heading}]({name.name})")
            pages[name] = contents
    pages[DOCS / "README.md"] = "\n".join(index)+"\n"
    for name, contents in pages.items():
        if args.write:
            name.parent.mkdir(parents=True, exist_ok=True)
            name.write_text(contents)
        else:
            assert name.read_text() == contents, f"regenerate {name.name}"
    if args.tracker:
        update_tracker(args.tracker, entries)
    print(f"Checked {len(entries)} GIFs, stills and step sequences")


if __name__ == "__main__":
    main()
