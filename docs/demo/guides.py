#!/usr/bin/env python3
"""Decode every frame, check the manifest and generate small task guides."""
import argparse
from collections import Counter
import csv
import json
from pathlib import Path
import re
import shutil

from clips import BASE, REPO, TRACE, verify

DOCS = REPO / "docs" / "walkthroughs"
CHAPTERS = {
    "A": ("startup", "Start, pair and run in the background"),
    "B": ("search", "Find and start downloads"),
    "C": ("transfers", "Inspect transfers and control jobs"),
    "D": ("receiving", "Receive files and choose destinations"),
    "E": ("desktop", "Use the tray and desktop settings"),
    "F": ("folders", "Transfer a folder or keep a shared folder in sync"),
    "downloads": ("downloads-cli", "Shell commands for downloading and mirroring"),
    "storage": ("destinations-cli", "Shell commands for receiver storage"),
    "sessions": ("sessions-cli", "Shell commands for folder sessions"),
    "hosts": ("peers-cli", "Shell commands for selecting and running peers"),
    "maintenance": ("maintenance-cli", "Shell commands for setup, checks and recovery"),
}


def section(topic):
    if topic[0] != "F":
        return topic[0]
    n = int(topic[1:])
    if n == 83:
        return "storage"
    if n in (84, 85, 86):
        return "hosts"
    if n <= 13 or 17 <= n <= 22:
        return "F"
    for last, name in ((35, "downloads"), (45, "storage"), (59, "sessions"), (68, "hosts")):
        if n <= last:
            return name
    return "maintenance"


def chapter(entries, group):
    path, heading = CHAPTERS[group]
    selected = [(key, d) for key, d in sorted(entries.items()) if section(d["id"]) == group]
    if not selected:
        return None
    page = [f"# {heading}", "", "[All walkthroughs](README.md) · [GoSync](../../readme.md)", "",
            "Select a title to jump to the steps. Each still opens its own animation.", ""]
    if path.endswith("-cli"):
        page.extend(["These examples use Bash in disposable Linux home directories. Replace the sample IDs, paths and URLs with your own. "
                     "Confirm the active profile and the full ID before changing a job. Examples with `jq` use it to select fields from GoSync’s JSON output.", ""])
    for key, data in selected:
        page.append(f"- [{data['title']}](#{key})")
    for key, data in selected:
        length = round(data["duration_ms"]/1000)
        gif = "../media/walkthroughs/" + data["gif"]
        still = "../media/walkthroughs/" + data["still"]
        page.extend(["", f'<a id="{key}"></a>', "", f"## {data['title']}", "",
                     f"[Play {length} s GIF]({gif}) · [Full-size still]({still})", ""])
        if data["prerequisite"]:
            page.extend([data["prerequisite"], ""])
        page.extend([f"[![{data['title']}]({still})]({gif})", ""])
        for i, step in enumerate(data["steps"], 1):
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
        row["guide"] = "../go_sync/docs/walkthroughs/" + CHAPTERS[section(topic)][0] + ".md#" + Path(matches[0]["gif"]).stem
        row["build"] = " | ".join(sorted({d["build"].split("commit ")[-1][:7] for d in matches}))
        row["verification"] = "../go_sync/docs/demo/walkthroughs.json"
    with tracker.open("w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0].keys(), lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    print("Coverage", dict(Counter(r["status"] for r in rows)))


def check(entries, base=BASE):
    names = set()
    for key, entry in entries.items():
        assert re.fullmatch(r"[a-f][0-9]{2}(-[a-z0-9]+)?", key), key
        assert key[:3].upper() == entry["id"] and entry["steps"] and entry["result"]
        assert re.search(r"commit [a-f0-9]{40}", entry["build"]), key
        assert entry["gif"] == key + ".gif" and entry["still"] == key + ".png", key
        names.update((entry["gif"], entry["still"]))
        stats = verify(base / entry["gif"], base / entry["still"])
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
             "Open a guide for short demonstrations and keyboard steps. The images stay still until you choose a GIF.", "",
             "[Back to GoSync](../../readme.md)", ""]
    pages = {}
    for group, (_, heading) in CHAPTERS.items():
        result = chapter(entries, group)
        if result:
            name, contents = result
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
