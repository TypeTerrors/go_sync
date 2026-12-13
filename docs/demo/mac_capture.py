#!/usr/bin/env python3
"""Record a single task on an isolated, logged-in Mac. See MACOS.md."""

import argparse
import json
import os
import re
import subprocess
import sys
import time
from hashlib import sha256
from pathlib import Path

import clips
from controls import load_topics
from PIL import Image


def area(value):
    if re.fullmatch(r"window:[1-9][0-9]{0,9}", value) and int(value[7:]) < 2**32:
        return value
    if not re.fullmatch(r"\d+,\d+,\d+,\d+", value):
        raise argparse.ArgumentTypeError("use window:ID or x,y,width,height on the main display")
    _, _, w, h = map(int, value.split(","))
    if not (300 <= w <= 1400 and 180 <= h <= 1200):
        raise argparse.ArgumentTypeError("capture one complete menu or window at a readable size")
    return value


def capture_options(target):
    if target.startswith("window:"):
        # A single window excludes other apps and notifications. Do not
        # fall back to the display if the window closes during the delay.
        return ["-o", "-l" + target[7:]]
    return ["-C", "-R" + target]


def revision(binary):
    cli = subprocess.check_output([binary, "--version"], text=True).strip()
    desktop = subprocess.check_output([binary.with_name("gosync-desktop"), "--version"], text=True).strip()
    if not re.search(r"commit [0-9a-f]{40}\)", cli) or desktop != cli.replace("GoSync ", "GoSync Desktop ", 1):
        raise ValueError("use a matching desktop and bundled CLI with the full Git revision")
    return cli


def load_frames(folder, manifest):
    """Validate all original pixels before composing the caption bands."""
    frames = []
    for i, item in enumerate(manifest["steps"]):
        path = folder / f"frame-{i:02d}.png"
        if sha256(path.read_bytes()).hexdigest() != item["sha256"]:
            raise ValueError(f"changed screenshot {i}")
        with Image.open(path) as im:
            # Window captures have transparent corners. Use the same
            # backdrop there as in the margins of the guide.
            pic = Image.new("RGB", im.size, clips.BG)
            pic.paste(im, mask=im.getchannel("A") if "A" in im.getbands() else None)
        pic.thumbnail((930, 870), Image.Resampling.LANCZOS)
        frames.append(pic)
    if len(frames) < 2:
        raise ValueError("capture a starting screen and a visible result")
    width = max(904, max(im.width for im in frames))
    height = max(520, max(im.height for im in frames))
    for i, pic in enumerate(frames):
        canvas = Image.new("RGB", (width, height), clips.BG)
        canvas.paste(pic, ((width - pic.width) // 2, (height - pic.height) // 2))
        frames[i] = canvas
    return frames


def capture(args, folder, state):
    path = folder / f"frame-{len(state['steps']):02d}.png"
    if path.exists():
        raise ValueError("existing frame, inspect the unfinished recording first")
    print(f"Capturing {args.area} in {args.delay} seconds", flush=True)
    time.sleep(args.delay)
    subprocess.run(["/usr/sbin/screencapture", "-x", "-t", "png", *capture_options(args.area), path], check=True)
    with Image.open(path) as frame:
        frame.verify()
    step = {"key": args.key, "text": args.caption, "area": args.area, "ms": args.ms,
            "sha256": sha256(path.read_bytes()).hexdigest()}
    if args.command:
        step["command"] = args.command
    state["steps"].append(step)
    print(f"Check {path} for readability and privacy before finishing")


def finish(args, folder, state):
    frames = load_frames(folder, state)
    # The import tree contains only deliverables. Raw screen captures stay
    # private and out of both the working tree and the published guide.
    clips.BASE = args.out / "guide/docs/media/walkthroughs"
    clips.TRACE = args.out / "guide/docs/demo/walkthroughs.json"
    clips.TRACE.parent.mkdir(parents=True, exist_ok=True)
    c = clips.Clip(args.binary, args.topic, state["title"], variant="macOS", prerequisite=state["prerequisite"])
    for step, picture in zip(state["steps"], frames, strict=True):
        c.stage(step["key"], step["text"], [picture], step["ms"])
        if "command" in step:
            c.steps[-1]["command"] = step["command"]
    if args.poster and not 1 <= args.poster <= len(frames):
        raise ValueError("poster must be a step number")
    c.finish(args.result, poster=(args.poster or len(frames)) - 1)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("topic", type=str.upper, choices=[k for k, v in load_topics().items() if "macos" in v])
    parser.add_argument("--out", type=Path, required=True, help="Private directory outside the repository")
    parser.add_argument("--binary", type=Path, required=True, help="GoSync.app/Contents/MacOS/gosync")
    commands = parser.add_subparsers(dest="action", required=True)
    start = commands.add_parser("begin")
    start.add_argument("title")
    start.add_argument("prerequisite")
    snap = commands.add_parser("frame")
    snap.add_argument("area", type=area)
    snap.add_argument("key")
    snap.add_argument("caption")
    snap.add_argument("--command", help="A command that was visible in the recorded terminal")
    snap.add_argument("--delay", type=int, default=5)
    snap.add_argument("--ms", type=int, help="Optional dwell in milliseconds, e.g. 3200 for warnings")
    done = commands.add_parser("finish")
    done.add_argument("result", help="What you verified on this Mac")
    done.add_argument("--poster", type=int, help="One-based still frame, defaults to the last")
    args = parser.parse_args()
    if sys.platform != "darwin" or os.environ.get("GOSYNC_DISPOSABLE_MAC") != "1":
        parser.error("use a disposable Mac desktop account, see docs/demo/MACOS.md")
    args.binary = args.binary.resolve(strict=True)
    args.out = args.out.resolve()
    if args.out.is_relative_to(clips.REPO):
        parser.error("keep unreviewed screen captures outside the checkout")
    os.umask(0o077)
    folder = args.out / "private" / args.topic
    path = folder / "capture.json"
    build = revision(args.binary)
    if args.action == "begin":
        folder.mkdir(parents=True, exist_ok=False)
        state = {"title": args.title, "prerequisite": args.prerequisite, "build": build, "steps": []}
    else:
        state = json.loads(path.read_text())
        if state["build"] != build:
            parser.error("the installed build changed during recording")
        if args.action == "frame":
            capture(args, folder, state)
        else:
            finish(args, folder, state)
            return
    tmp = path.with_suffix(".new")
    tmp.write_text(json.dumps(state, indent=2) + "\n")
    tmp.replace(path)


if __name__ == "__main__":
    main()
