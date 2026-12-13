"""Small readable GIFs from real terminal cells or native display captures.

Each step retains its own dwell time. Waiting for an application state and
timing its presentation are independent, so even a fast local fixture leaves
time for the reader. The title and key strip sit outside the terminal grid.
"""
import fcntl
import json
import os
import re
import subprocess
import time
from functools import lru_cache
from hashlib import sha256
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw, ImageFont, ImageSequence, ImageStat

REPO = Path(__file__).resolve().parents[2]
BASE = REPO / "docs/media/walkthroughs"
TRACE = REPO / "docs/demo/walkthroughs.json"
BG, BAND, FG = "#10192a", "#1d2b43", "#f3f3ff"
MINT, MUTED, PEACH = "#66dfc1", "#9caec9", "#ffb680"
LINE = "#32445f"
ANSI = {"black": "#181c28", "red": "#f78191", "green": MINT, "brown": PEACH, "blue": "#82aaff",
            "magenta": "#b8adfa", "cyan": "#81caff", "white": FG, "brightblack": MUTED,
            "brightred": "#ffa09a", "brightgreen": MINT, "brightbrown": PEACH, "brightblue": "#9abaff",
            "brightmagenta": "#c2b0ff", "brightcyan": "#96deff", "brightwhite": "#ffffff"}
FONT = Path(os.environ.get("JETBRAINS_MONO", "/usr/share/fonts/truetype/jetbrains-mono"))
MONO = FONT / "JetBrainsMono-Regular.ttf"
BOLD = FONT / "JetBrainsMono-Bold.ttf"
SYMBOL = Path(os.environ.get("DEJAVU_MONO", "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"))
KEYS = {"F1": "\x1bOP", "Ctrl+P": "\x10", "Esc": "\x1b", "Enter": "\r", "Space": " ", "Tab": "\t", "F2": "\x1bOQ",
        "↑": "\x1b[A", "↓": "\x1b[B", "→": "\x1b[C", "←": "\x1b[D",
        "Ctrl+O": "\x0f", "Ctrl+D": "\x04", "Ctrl+S": "\x13", "Ctrl+C": "\x03",
        "Ctrl+U": "\x15", "Ctrl+N": "\x0e", "PgDn": "\x1b[6~", "PgUp": "\x1b[5~",
        "Home": "\x1b[H", "End": "\x1b[F", "Backspace": "\x7f"}


@lru_cache(maxsize=16)
def font(size=15, bold=False, symbol=False):
    path = SYMBOL if symbol else BOLD if bold else MONO
    return ImageFont.truetype(str(path), size, layout_engine=ImageFont.Layout.BASIC)


@lru_cache(maxsize=512)
def face(char, bold):
    f = font(15, bold)
    if ord(char[0]) > 127 and bytes(f.getmask(char)) == bytes(f.getmask("\uffff")):
        f = font(15, False, True)
        if bytes(f.getmask(char)) == bytes(f.getmask("\uffff")):
            raise ValueError(f"missing glyph for {char!r}")
    return f


def color(value, default):
    if re.fullmatch("[a-fA-F0-9]{6}", value):
        return "#" + value
    return ANSI.get(value, default)


@lru_cache(maxsize=8192)
def glyph(cell):
    fg, bg = color(cell.fg, FG), color(cell.bg, BG)
    if cell.reverse:
        fg, bg = bg, fg
    tile = Image.new("RGB", (9, 19), bg)
    if cell.data.strip():
        draw = ImageDraw.Draw(tile)
        draw.text((0, 0), cell.data, font=face(cell.data, cell.bold), fill=fg)
        if cell.underscore:
            draw.line((0, 17, 8, 17), fill=fg)
    return tile


def terminal(cells):
    cols, rows = len(cells[0]), len(cells)
    image = Image.new("RGB", (40 + 9*cols, 24 + 19*rows), BG)
    for y, row in enumerate(cells):
        for x, c in enumerate(row):
            if c.data == " " and c.bg in ("default", "10192a") and not c.reverse:
                continue
            image.paste(glyph(c), (20 + 9*x, 12 + 19*y))
    if (cols, rows) in ((80, 24), (68, 18)):
        # The compact terminal keeps the same cell dimensions inside a
        # fixed-size movie. Its border distinguishes window from backdrop.
        canvas = Image.new("RGB", (904, 556), BAND)
        canvas.paste(image, ((canvas.width-image.width)//2, (canvas.height-image.height)//2))
        return canvas
    return image


def captioned(image, title, key, caption, index, count):
    width, height = image.width, image.height + 108
    result = Image.new("RGB", (width, height), BAND)
    result.paste(image, (0, 48))
    draw = ImageDraw.Draw(result)
    title_font = font(18, True)
    if title_font.getlength(title) > width - 300:
        raise ValueError("Title too wide: " + title)
    draw.text((20, 11), title, font=title_font, fill=FG)
    draw.text((width-85, 13), f"{index:02} / {count:02}", font=font(15, True), fill=MUTED)
    for n in range(count):
        x = width-110-(count-n)*18
        draw.rectangle((x, 22, x+13, 25), fill=MINT if n < index else LINE)
    draw.line((0, height-60, width, height-60), fill=LINE)
    key_width = max(80, int(font(15, True).getlength(key))+26)
    if 60+key_width+font(16).getlength(caption) > width:
        raise ValueError("Caption too wide: " + caption)
    draw.rectangle((20, height-45, 20+key_width, height-16), fill=PEACH)
    draw.text((20+key_width//2, height-31), key, font=font(15, True), fill=BG, anchor="mm")
    draw.text((40+key_width, height-31), caption, font=font(16), fill=FG, anchor="lm")
    return result


def digest(path):
    return sha256(path.read_bytes()).hexdigest()


def verify(path, poster, steps):
    # Independent of fonts and recorder state. Read the visible step counter
    # from every decoded frame, including frames stored as partial updates.
    assert steps > 1
    dwell = [0] * steps
    previous = 0
    best = float("inf")
    with Image.open(poster) as still:
        dims = still.size
        target = still.convert("RGB").resize((226, 166), Image.Resampling.NEAREST)
    with Image.open(path) as image:
        assert image.is_animated and image.info.get("loop") == 0
        durations = []
        for frame in ImageSequence.Iterator(image):
            frame.load()
            assert frame.size == dims
            rgb = frame.convert("RGB")
            marks = [rgb.getpixel((dims[0] - 107 - (steps - n)*18, 23))[1] > 145 for n in range(steps)]
            step = sum(marks)
            assert step and marks == sorted(marks, reverse=True), (path, marks)
            assert previous <= step <= previous+1, (path, previous, step)
            previous = step
            dwell[step-1] += frame.info["duration"]
            thumb = rgb.resize(target.size, Image.Resampling.NEAREST)
            # Allow the small quantization error of the shared GIF palette.
            error = ImageStat.Stat(ImageChops.difference(target, thumb)).mean
            best = min(best, sum(error)/3)
            durations.append(frame.info["duration"])
        assert best < 3, f"{poster} doesn't match a frame of {path}"
        assert dwell[0] >= 2000 and min(dwell) >= 1500, (path, dwell)
        assert durations[-1] >= 3000 and min(durations) >= 100, durations
        assert 12000 <= sum(durations) <= 25000, (path, durations)
        assert path.stat().st_size < 1024*1024, path
        return {"pixels": list(dims), "frames": len(durations), "duration_ms": sum(durations),
                "bytes": path.stat().st_size, "sha256": digest(path), "poster_sha256": digest(poster)}


class Clip:
    def __init__(self, binary, topic, title, ui=None, *, variant="shared", prerequisite=""):
        self.ui, self.topic, self.title = ui, topic, title
        self.variant, self.prerequisite = variant, prerequisite
        self.binary = Path(binary)
        self.steps = []
        self.frames = []

    def stage(self, key, caption, pictures, ms=None):
        if ms is None:
            ms = 2300 if not self.steps else 2100
        self.steps.append({"key": key, "text": caption})
        for i, image in enumerate(pictures):
            self.frames.append([image, len(self.steps), 200 if i < len(pictures)-1 else ms])

    def show(self, key, caption, wait=None, ms=None):
        if wait is not None:
            self.ui.wait(wait)
        self.stage(key, caption, [terminal(self.ui.cells())], ms)

    def press(self, key, caption, wait=None, *, ms=None, input=None):
        self.ui.send(input if input is not None else KEYS.get(key, key), .2)
        self.show(key, caption, wait, ms)

    def type(self, value, caption):
        pictures = []
        for char in value:
            self.ui.send(char, .2)
            pictures.append(terminal(self.ui.cells()))
        self.stage("Type", caption, pictures, 1600)

    def paste(self, value, caption):
        self.press("Paste", caption, input="\x1b[200~"+value+"\x1b[201~")

    def motion(self, key, caption, duration):
        pictures = []
        start = time.monotonic()
        for i in range(round(duration*5)):
            pictures.append(terminal(self.ui.cells()))
            time.sleep(max(0, start+(i+1)*.2-time.monotonic()))
        self.stage(key, caption, pictures, 200)

    def finish(self, result, *, poster=-1):
        BASE.mkdir(parents=True, exist_ok=True)
        last = self.frames[-1]
        last[2] = max(3200, last[2])
        gap = 12000 - sum(f[2] for f in self.frames)
        if gap > 0:
            # Short paths leave extra time on the action and its result.
            amount = ((gap+len(self.steps)*10-1)//(len(self.steps)*10))*10
            for idx, (_, step, _) in enumerate(self.frames):
                if idx+1 == len(self.frames) or self.frames[idx+1][1] != step:
                    self.frames[idx][2] += amount
        images, delays = [], []
        for pic, n, duration in self.frames:
            step = self.steps[n-1]
            images.append(captioned(pic, self.title, step["key"], step["text"], n, len(self.steps)))
            delays.append(duration)
        assert len({im.size for im in images}) == 1
        stem = self.topic.lower() + ("" if self.variant == "shared" else "-" + self.variant.lower())
        path = BASE / (stem + ".gif")
        still = BASE / (stem + ".png")
        images[poster].save(still, optimize=True)
        # Learn one palette from the entire sequence, including highlighted
        # selections. Dithering would make unchanged terminal cells flicker.
        sampler = Image.new("RGB", (images[0].width, len(images)*60))
        for i, im in enumerate(images):
            sampler.paste(im.resize((im.width, 60), Image.Resampling.NEAREST), (0, i*60))
        palette = sampler.quantize(256, method=Image.Quantize.MEDIANCUT)
        pal = [im.quantize(palette=palette, dither=Image.Dither.NONE) for im in images]
        pal[0].save(path, save_all=True, append_images=pal[1:], loop=0, duration=delays, disposal=1, optimize=True)
        stats = verify(path, still, len(self.steps))
        build = subprocess.check_output([self.binary, "--version"], text=True).strip()
        if "commit unknown" in build:
            raise ValueError("Stamp the CLI with its local Git revision before recording")
        # Multiple isolated fixtures can finish at once. Serialize the trace
        # update using the stable script inode and publish the JSON atomically.
        with open(__file__, "rb") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            entries = json.loads(TRACE.read_text()) if TRACE.exists() else {}
            entries[stem] = dict(id=self.topic, title=self.title, platform=self.variant,
                                 build=build, prerequisite=self.prerequisite, steps=self.steps,
                                 result=result, gif=path.name, still=still.name, **stats)
            temp = TRACE.with_suffix(".json.new")
            temp.write_text(json.dumps(entries, sort_keys=True, ensure_ascii=False, indent=2)+"\n")
            temp.replace(TRACE)
        print(f"{self.topic} · {self.title} · {stats['duration_ms']/1000:.1f} s · {stats['bytes']/1024:.0f} KiB", flush=True)
