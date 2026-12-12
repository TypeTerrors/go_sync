#!/usr/bin/env python3
"""Build an offline, searchable guide from the same evidence as the Markdown.

The package builder needs only the Python standard library. The standalone
archive adds the reviewed GIFs and stills without enlarging the installers.
"""
import argparse
import json
import re
from collections import defaultdict
from hashlib import sha256
from html import escape
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZIP_STORED, ZipFile, ZipInfo

from chapters import CHAPTERS, section

HERE = Path(__file__).resolve().parent
MEDIA = HERE.parent / "media" / "walkthroughs"
PLATFORMS = {"shared": "Terminal", "macOS": "macOS", "ubuntu": "Ubuntu"}
MANUALS = ("DESKTOP.md", "DESKTOP_DEPENDENCIES.md", "INSTALLING.md", "TRANSFER_SESSIONS.md",
           "DOWNLOADS.md", "GUIDE.md", "DOCKER.md")


def prose(value):
    # The recordings use bold, inline code and one link to the custom feed
    # example. Keep the example usable without a Markdown viewer or network.
    value = value.replace("[feed format](../DOWNLOADS.md#custom-feeds)",
                          'format `{"indexers":[{"name":"My archive","url":"https://example.org/feed?q={query}"}]}`')
    encoded = re.sub(r"\*\*([^*\n]+)\*\*", r"<strong>\1</strong>", escape(value))
    return re.sub(r"`([^`\n]+)`", r"<code>\1</code>", encoded)


def topic(key, entry, media):
    label = PLATFORMS[entry["platform"]]
    title = escape(entry["title"])
    slug, heading = CHAPTERS[section(entry["id"])]
    html = [f'<article id="{key}" tabindex="-1">',
            f'<div class="meta"><span>{entry["id"]}</span> {label} &nbsp;·&nbsp; {escape(heading)}</div>',
            f'<h1>{title}</h1>']
    if entry["prerequisite"]:
        html.append(f'<p>{prose(entry["prerequisite"])}</p>')
    if slug.endswith("-cli"):
        html.append('<p class="hint">Bash example in a test account. Replace sample paths, URLs and IDs. '
                    'Check the active profile before running commands.</p>')
    if media:
        w, h = map(int, entry["pixels"])
        seconds = round(entry["duration_ms"]/1000)
        html.extend([
            '<div class="controls">',
            f'<a class="play" href="media/{key}.gif">Play GIF · {seconds} s</a>',
            f'<a href="media/{key}.png" target="_blank" rel="noopener">Full-size still</a>',
            f'<a href="media/{key}.gif" target="_blank" rel="noopener">Open GIF</a></div>',
            f'<img loading="lazy" src="media/{key}.png" width="{w}" height="{h}" alt="{title}">'])
    html.append('<ol>')
    for step in entry["steps"]:
        html.append(f'<li><kbd>{escape(step["key"])}</kbd> {prose(step["text"])}')
        if "command" in step:
            html.append(f'<pre><code>{escape(step["command"])}</code></pre>')
        html.append('</li>')
    html.extend(['</ol>', f'<p class="result"><strong>Result</strong> {prose(entry["result"])}</p>',
                 f'<footer>Recorded with {escape(entry["build"])}</footer></article>'])
    return "\n".join(html)


def render(entries, media=True):
    chapters = defaultdict(list)
    for key, entry in sorted(entries.items()):
        if (not re.fullmatch(r"[a-f]\d{2}(-(ubuntu|macos))?", key)
                or entry["id"] != key[:3].upper()
                or entry["gif"] != key + ".gif" or entry["still"] != key + ".png"):
            raise ValueError(f"unexpected recording name {key!r}")
        chapters[section(entry["id"])].append(key)
    nav, body = [], []
    for group, (_, heading) in CHAPTERS.items():
        keys = chapters[group]
        if not keys:
            continue
        nav.append(f'<details><summary>{escape(heading)}</summary>')
        for key in keys:
            entry = entries[key]
            platform = entry["platform"]
            label = "" if platform == "shared" else f' <small>{PLATFORMS[platform]}</small>'
            nav.append(f'<a href="#{key}">{escape(entry["title"])}{label}</a>')
            body.append(topic(key, entry, media))
        nav.append('</details>')
    template = (HERE / "offline.html").read_text(encoding="utf-8")
    slots = {"count": str(len(entries)), "navigation": "\n".join(nav), "content": "\n".join(body)}
    return re.sub(r"<!--(count|navigation|content)-->", lambda m: slots[m[1]], template)


def archive(path, entries, source=MEDIA):
    """Use fixed ZIP metadata so two exports of the same guide are identical."""
    def add(name, data, compression=ZIP_STORED):
        info = ZipInfo("GoSync/" + name)
        info.create_system = 3
        info.external_attr = 0o100644 << 16
        output.writestr(info, data, compress_type=compression)

    index = render(entries).encode("utf-8")
    with ZipFile(path, "w") as output:
        add("index.html", index, ZIP_DEFLATED)
        for key, entry in sorted(entries.items()):
            for filename, field in ((entry["gif"], "sha256"), (entry["still"], "poster_sha256")):
                data = (source / filename).read_bytes()
                if sha256(data).hexdigest() != entry[field]:
                    raise ValueError(f"recording changed for {key} in {filename}")
                add("media/" + filename, data)


def manuals(destination, entries):
    """Point packaged Markdown to the matching local article, even offline."""
    first = {}
    for key, entry in sorted(entries.items()):
        slug, _ = CHAPTERS[section(entry["id"])]
        first.setdefault("walkthroughs/" + slug + ".md", key)

    def local(match):
        label, url = match.groups()
        filename, _, anchor = url.partition("#")
        if filename in first:
            target = anchor or first[filename]
            if target not in entries:
                raise ValueError(f"missing manual article for {url}")
            return f"[{label}](Walkthroughs.html#{target})"
        if filename in ("../readme.md", "walkthroughs/README.md"):
            return f"[{label}](Walkthroughs.html)"
        if not filename or filename in MANUALS or url.startswith(("https://", "http://")):
            return match[0]
        # Development notes, source files and qualification logs are only
        # present in the repository. Leave their descriptions as plain text.
        return label

    for name in MANUALS:
        text = (HERE.parent / name).read_text(encoding="utf-8")
        text = re.sub(r"^!\[[^\]]*\]\(media/[^)]+\)\n", "", text, flags=re.MULTILINE)
        text = re.sub(r"!\[([^\]]*)\]\(media/[^)]+\)", r"\1", text)
        text = re.sub(r"\[([^\]\n]+)\]\(([^()\s]+)\)", local, text)
        (destination / name).write_text(text, encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    target = parser.add_mutually_exclusive_group(required=True)
    target.add_argument("--zip", type=Path, help="Standalone HTML with local media")
    target.add_argument("--text", type=Path, help="Single HTML file without media")
    target.add_argument("--desktop", type=Path, help="Package a text guide and linked manuals in this directory")
    args = parser.parse_args()
    entries = json.loads((HERE / "walkthroughs.json").read_text(encoding="utf-8"))
    path = args.zip or args.text or args.desktop / "Walkthroughs.html"
    path.parent.mkdir(parents=True, exist_ok=True)
    temp = path.with_suffix(path.suffix + ".new")
    try:
        if args.zip:
            archive(temp, entries)
        else:
            temp.write_text(render(entries, media=False), encoding="utf-8")
            if args.desktop:
                manuals(args.desktop, entries)
        temp.replace(path)
    finally:
        temp.unlink(missing_ok=True)
    print(f"Wrote {len(entries)} walkthroughs to {path}")


if __name__ == "__main__":
    main()
