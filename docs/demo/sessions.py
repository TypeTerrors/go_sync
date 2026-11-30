#!/usr/bin/env python3
"""Record real Bubble Tea sessions and render their terminal cells as README GIFs.

The terminal contents are captured from real PTYs, never reconstructed from a
mock model. The surrounding headings/captions are editorial; observation lines
come from verified on-disk bytes and daemon snapshots. Requires Pillow and pyte.
No installed application, user service, folder, or identity is changed.
"""
import argparse
import fcntl
import hashlib
import json
import math
import os
from pathlib import Path
import pty
import select
import struct
import subprocess
import sys
import termios
import threading
import time

from PIL import Image, ImageDraw, ImageFont
import pyte

REPO = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO / "integration"))
from sessions import Qualification, digest

COLS, ROWS, FPS = 104, 30, 5
NAMES = {"a": "Atlas", "b": "Orbit", "c": "Vault"}
BG = "#0b1220"
TERMINAL_BG = "#101a2b"
TEXT = "#e6edf8"
TEAL = "#66edc1"
PURPLE = "#bba0ff"
COLORS = {"default": TEXT, "black": "#172236", "red": "#f28191",
          "green": TEAL, "brown": "#f0c874", "blue": "#81a7ff",
          "magenta": PURPLE, "cyan": "#6cd9e4", "white": TEXT,
          "brightblack": "#8292ac", "brightred": "#ff9daa", "brightgreen": "#9bf4ce",
          "brightbrown": "#ffe19b", "brightblue": "#aec5ff", "brightmagenta": "#d5bdff",
          "brightcyan": "#9cecf4", "brightwhite": "#ffffff"}


def font(size, mono=False, bold=False):
    root = Path("/usr/share/fonts/truetype/ubuntu")
    name = "UbuntuMono[wght].ttf" if mono else "Ubuntu[wdth,wght].ttf"
    if (root / name).exists():
        face = ImageFont.truetype(str(root / name), size)
        try:
            axes = face.get_variation_axes()
            face.set_variation_by_axes([700 if x["name"] == b"Weight" and bold else x["default"] for x in axes])
        except (OSError, AttributeError):
            pass
        return face
    name = "DejaVuSansMono" if mono else "DejaVuSans"
    if bold:
        name += "-Bold"
    return ImageFont.truetype("/usr/share/fonts/truetype/dejavu/" + name + ".ttf", size)


MONO, MONO_BOLD = font(18, True), font(18, True, True)
SYMBOLS = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", 18)
TITLE, SMALL, CAPTION = font(28, bold=True), font(15), font(18)
CELL = max(MONO.getlength("M"), MONO_BOLD.getlength("M"))
LINE = 22
WIDTH = math.ceil(COLS * CELL) + 72
HEIGHT = 126 + ROWS * LINE + 94


class Demo(Qualification):
    def start(self, name, sessions_only=False, discovery=True):
        if self.processes.get(name) is not None and self.processes[name].poll() is None:
            raise AssertionError("refusing to replace a live demo process")
        reservation = self.reservations.pop(name, None)
        if reservation:
            reservation.close()
        peer = self.root / name
        args = [str(self.binary), "--state-dir", str(peer / "state"), "--port", str(self.ports[name]),
                "--device-name", NAMES[name], "--tls-ca", str(peer / "identity/ca.pem"),
                "--tls-cert", str(peer / "identity/peer.pem"), "--tls-key", str(peer / "identity/peer-key.pem")]
        if name in "ab":
            other = "b" if name == "a" else "a"
            args += ["--sync-folder", str(peer / "permanent"), "--folder-id", "readme-demo-" + self.root.name,
                     "--peers", f"localhost:{self.ports[other]}"]
        else:
            args += ["--sessions-only"]
        if name == "a":
            args += ["--upload-limit", str(1024 * 1024)]
        with self.logs[name].open("ab") as log:
            self.processes[name] = subprocess.Popen(args, stdin=subprocess.DEVNULL, stdout=log,
                                                    stderr=subprocess.STDOUT, start_new_session=True)
        self.check(NAMES[name] + " starts with its own private controller",
                   lambda: self.snapshot(name)["pid"] == self.processes[name].pid)


class Terminal:
    def __init__(self, q, peer, *args):
        self.q, self.peer = q, peer
        self.home = q.root / NAMES[peer]
        self.home.mkdir(exist_ok=True)
        self.master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
        self.screen = pyte.Screen(COLS, ROWS)
        self.stream = pyte.Stream(self.screen)
        self.lock = threading.Lock()
        self.raw = bytearray()
        env = dict(os.environ, HOME=str(self.home), XDG_CONFIG_HOME=str(self.home / ".config"),
                   TERM="xterm-256color", COLORTERM="truecolor", CLICOLOR_FORCE="1")
        env.pop("NO_COLOR", None)
        self.process = subprocess.Popen([str(q.binary), "tui", "--state-dir", str(q.root / peer / "state"), *args],
                                        stdin=slave, stdout=slave, stderr=slave, cwd=self.home,
                                        env=env, start_new_session=True)
        os.close(slave)
        self.stopped = threading.Event()
        self.reader = threading.Thread(target=self.read, daemon=True)
        self.reader.start()

    def read(self):
        import codecs
        decoder = codecs.getincrementaldecoder("utf-8")("replace")
        while not self.stopped.is_set():
            if not select.select([self.master], [], [], .1)[0]:
                continue
            try:
                data = os.read(self.master, 65536)
            except OSError:
                return
            if not data:
                return
            with self.lock:
                self.raw.extend(data)
                self.stream.feed(decoder.decode(data))
            if b"\x1b[6n" in data:
                os.write(self.master, b"\x1b[1;1R")
            if b"\x1b]11;?" in data:
                os.write(self.master, b"\x1b]11;rgb:1010/1a1a/2b2b\x1b\\")

    def cells(self):
        with self.lock:
            return [[self.screen.buffer[y][x] for x in range(COLS)] for y in range(ROWS)]

    def text(self):
        with self.lock:
            return "\n".join(self.screen.display)

    def wait(self, value, timeout=15):
        until = time.monotonic() + timeout
        while time.monotonic() < until:
            if value in self.text():
                return
            if self.process.poll() is not None:
                break
            time.sleep(.05)
        raise AssertionError(f"{NAMES[self.peer]} did not show {value!r}: {self.text()}")

    def send(self, value, delay=.4):
        os.write(self.master, value.encode())
        time.sleep(delay)

    def folder(self, value):
        self.send("\t\x15")
        for char in value:
            self.send(char, .045)
        self.send("\r")

    def detach(self):
        self.send("q")
        if self.process.wait(timeout=4) != 0:
            raise AssertionError("terminal failed to detach")

    def close(self):
        if self.process.poll() is None:
            self.send("q")
            try:
                self.process.wait(timeout=4)
            except subprocess.TimeoutExpired:
                self.process.terminate()
                self.process.wait(timeout=3)
        self.stopped.set()
        self.reader.join(2)
        (self.q.root / f"terminal-{self.peer}-{self.process.pid}.ansi").write_bytes(self.raw)
        os.close(self.master)


def color(value, background=False):
    if value == "default":
        return TERMINAL_BG if background else TEXT
    if value in COLORS:
        return COLORS[value]
    if len(value) == 6:
        try:
            int(value, 16)
            return "#" + value
        except ValueError:
            pass
    return TEXT


def render(cells, title, subtitle, peer, caption, observation):
    image = Image.new("RGB", (WIDTH, HEIGHT), BG)
    d = ImageDraw.Draw(image)
    d.text((30, 17), title, font=TITLE, fill=TEXT)
    d.text((31, 55), subtitle, font=SMALL, fill="#9baccc")
    top = 91
    d.rounded_rectangle((20, top, WIDTH - 20, top + 31 + ROWS * LINE), radius=12, fill=TERMINAL_BG, outline="#283850", width=1)
    for n, c in enumerate(["#f58497", "#f2c879", TEAL]):
        d.ellipse((35 + n * 18, top + 12, 43 + n * 18, top + 20), fill=c)
    d.text((103, top + 6), NAMES[peer] + "  /  GoSync Transfer Manager", font=SMALL, fill="#9baccc")
    x0, y0 = 36, top + 34
    for y, row in enumerate(cells):
        for x, cell in enumerate(row):
            fg, bg = color(cell.fg), color(cell.bg, True)
            if cell.reverse:
                fg, bg = bg, fg
            left, upper = x0 + x * CELL, y0 + y * LINE
            if bg != TERMINAL_BG:
                d.rectangle((int(left), upper, math.ceil(left + CELL), upper + LINE), fill=bg)
            if cell.data.strip():
                face = SYMBOLS if any(c in cell.data for c in "←→↑↓↔↕") else MONO_BOLD if cell.bold else MONO
                d.text((left, upper - 3), cell.data, font=face, fill=fg)
                if cell.underscore:
                    d.line((left, upper + 18, left + CELL, upper + 18), fill=fg)
    footer = top + 42 + ROWS * LINE
    d.text((30, footer), caption, font=CAPTION, fill=TEAL)
    d.text((31, footer + 30), observation, font=SMALL, fill="#9baccc")
    return image


class Clip:
    def __init__(self, q, filename, title, subtitle, terminal):
        self.q, self.filename, self.title, self.subtitle = q, filename, title, subtitle
        self.terminal = terminal
        self.caption = ""
        self.observation = "Real terminal recording · disposable peers · mutual TLS"
        self.frames, self.events, self.frame_times = [], [], []
        self.stop = threading.Event()
        self.start = time.monotonic()
        self.last_cells = None
        self.thread = threading.Thread(target=self.capture, daemon=True)
        self.thread.start()

    def annotate(self, caption, observation=None, terminal=None):
        self.caption = caption
        if observation is not None:
            self.observation = observation
        if terminal is not None:
            self.terminal = terminal
        self.events.append({"seconds": round(time.monotonic() - self.start, 2), "caption": caption,
                            "observation": self.observation, "device": NAMES[self.terminal.peer]})

    def capture(self):
        while not self.stop.is_set():
            start = time.monotonic()
            cells = self.terminal.cells()
            self.frame_times.append(time.monotonic())
            self.frames.append(render(cells, self.title, self.subtitle, self.terminal.peer, self.caption, self.observation))
            self.stop.wait(max(0, 1 / FPS - (time.monotonic() - start)))

    def finish(self, destination):
        self.stop.set()
        self.thread.join()
        if not self.frames:
            raise AssertionError("empty recording")
        # One shared palette prevents color flicker; geometry/content is never
        # changed. The rendered terminal cells come directly from the PTY.
        palette = self.frames[0].quantize(colors=128)
        frames = [frame.quantize(palette=palette, dither=Image.Dither.NONE) for frame in self.frames]
        destination.mkdir(parents=True, exist_ok=True)
        path = destination / self.filename
        durations = [max(20, round((b - a) * 1000 / 10) * 10) for a, b in zip(self.frame_times, self.frame_times[1:])] + [round(1000 / FPS)]
        frames[0].save(path, save_all=True, append_images=frames[1:], duration=durations,
                       optimize=True, loop=0, disposal=1)
        for label, index in [("first", 0), ("middle", len(self.frames) // 2), ("last", len(self.frames) - 1)]:
            self.frames[index].save(self.q.root / f"{path.stem}-{label}.png")
        self.frames.clear()
        print(f"GIF {path.name}: {path.stat().st_size:,} bytes, {sum(durations) / 1000:.1f}s", flush=True)
        return {"file": path.name, "captured_frames": len(frames), "encoded_frames": Image.open(path).n_frames, "target_fps": FPS, "duration_seconds": round(sum(durations) / 1000, 2), "bytes": path.stat().st_size,
                "events": self.events}


def exercise(q, destination):
    terminals, clips, evidence, observations = [], [], [], []
    error = None
    def terminal(peer, *args):
        item = Terminal(q, peer, *args)
        terminals.append(item)
        return item
    def exact_both(name, data):
        return all((dest / name).is_file() and (dest / name).read_bytes() == data for dest in targets.values())
    try:
        q.configure()
        for name in "abc":
            (q.root / NAMES[name]).mkdir()
            q.start(name)
        pids = {name: p.pid for name, p in q.processes.items()}
        ids = {name: q.snapshot(name)["device"]["id"] for name in "abc"}
        q.check("mDNS discovers both selected recipients", lambda: {p["id"] for p in q.snapshot("a")["peers"]} >= {ids['b'], ids['c']})
        # Same-host demo: replace the discovered transport endpoint with its
        # real localhost alias, so no private LAN address appears in the UI.
        # Device identities were discovered and authenticated above, not faked.
        for name in "bc":
            q.command("a", "add-peer", f"localhost:{q.ports[name]}", "--json")
        source = q.root / "Atlas" / "Downloads"
        source.mkdir()
        targets = {n: q.root / NAMES[n] / "Incoming" for n in "bc"}
        for path in targets.values():
            path.mkdir()
        sender = terminal("a", "--new")
        sender.wait("Choose a source folder")
        clip = Clip(q, "session-setup.gif", "A download folder. Your choice of computers.",
                    "Choose the folder now. The file does not need to exist yet.", sender)
        clips.append(clip)
        clip.annotate("1  Pick an empty source folder", "Atlas / Downloads is empty. Existing files would be included too.")
        time.sleep(1.5)
        sender.folder("~/Downloads")
        sender.wait("Select receiving computers")
        clip.annotate("2  Select one receiver — or several", "Orbit and Vault were discovered through mDNS; both run the same GoSync daemon.")
        time.sleep(1.5)
        sender.send(" "); sender.send("\x1b[B"); sender.send(" ")
        time.sleep(.8)
        sender.send("\r"); sender.wait("Review transfer")
        clip.annotate("3  Review the one-way copy", "Originals stay on Atlas. Each receiver chooses and accepts its own destination.")
        time.sleep(2)
        sender.send("\r")
        q.check("terminal wizard creates the selected two-receiver session", lambda: len(q.snapshot("a")["sessions"]) == 1)
        sid = q.snapshot("a")["sessions"][0]["id"]
        for name in "bc":
            q.check(NAMES[name] + " receives a pending offer", lambda name=name: (q.session(name, sid) or {}).get("state") == "offered")
        receiver = terminal("b", "--session", sid)
        receiver.wait("Choose destination and accept")
        clip.annotate("4  Accept on the receiving computer", "An offer does not write files until its receiver selects a destination.", receiver)
        time.sleep(1.2)
        receiver.send("a"); receiver.wait("Choose an empty destination folder")
        receiver.folder("~/Incoming")
        q.check("Orbit accepts through the real terminal folder picker", lambda: q.session("b", sid)["folder"] == str(targets["b"]))
        vault = terminal("c", "--session", sid)
        vault.wait("Choose destination and accept")
        clip.annotate("Repeat on Vault. One source, two receivers.", "The same session can target more than two computers.", vault)
        vault.send("a"); vault.wait("Choose an empty destination folder"); vault.folder("~/Incoming")
        q.check("Vault accepts through its terminal folder picker", lambda: q.session("c", sid)["folder"] == str(targets["c"]))
        q.check("both recipients accepted before the first file exists", lambda: all(p['destination'] for p in q.session('a', sid)['participants']) and not list(source.iterdir()))
        clip.annotate("Ready before the download begins", "Two accepted receivers. Three unchanged daemon processes. No extra service per session.", sender)
        time.sleep(2)
        evidence.append(clip.finish(destination))
        clips.remove(clip)

        # Record control behavior while the session is still open; the later
        # growing-file clip ends it explicitly, avoiding fake post-finish edits.
        sender.wait("Finish and verify")
        clip = Clip(q, "session-controls.gif", "Close the menu. Keep the transfer.",
                    "The daemon owns the work. Menus are just controls.", receiver)
        clips.append(clip)
        clip.annotate("Quit the sender's menu — leave GoSync running", "The receiving menu remains open while the source UI detaches.")
        time.sleep(1)
        sender.detach()
        after = b"A new file written after the sender menu closed.\n" * 2048
        (source / "after-menu.txt").write_bytes(after)
        q.check("new content transfers after the sender terminal exits", lambda: exact_both("after-menu.txt", after))
        q.check("detaching keeps all original daemon PIDs", lambda: q.pids_unchanged(pids))
        clip.annotate("A new file arrived after the sender menu closed", "after-menu.txt matched on Orbit and Vault. All three daemon PIDs stayed the same.")
        time.sleep(2)
        sender = terminal("a", "--session", sid); sender.wait("Finish and verify")
        clip.annotate("Cancel only this session; keep its files and history", "Permanent synchronization and the other daemon jobs remain independent.", sender)
        sender.send("c"); sender.wait("Cancel this session?"); time.sleep(1.5); sender.send("\r")
        q.check("cancel stops only the selected session", lambda: q.session("a", sid)["state"] == "canceled")
        waiting = b"Written while this session was canceled.\n" * 2048
        (source / "resume.txt").write_bytes(waiting)
        q.observe("canceled session does not copy new source files", lambda: all(not (p / "resume.txt").exists() for p in targets.values()), 1.5)
        clip.annotate("Resume picks up the changes made while canceled", "resume.txt is still only on Atlas until Resume is selected.")
        sender.send("r")
        q.check("resume catches up without another daemon", lambda: exact_both("resume.txt", waiting) and q.pids_unchanged(pids))
        clip.annotate("Resume caught up with the changes", "resume.txt now matches on Atlas, Orbit, and Vault. The original daemons are still running.")
        time.sleep(1)
        clip.annotate("Stop permanent sync independently", "Temporary sessions remain available inside the same daemon.")
        sender.send("\x1b"); time.sleep(.5); sender.send("p"); sender.wait("Stop permanent folder synchronization?")
        time.sleep(1.2); sender.send("\r")
        q.check("permanent job stops independently", lambda: not q.snapshot("a")["permanent"]["running"])
        live = b"The temporary session continues while permanent sync is stopped.\n"
        (source / "independent.txt").write_bytes(live)
        q.check("temporary transfer continues while permanent synchronization is stopped", lambda: exact_both("independent.txt", live))
        clip.annotate("Permanent sync: stopped. Temporary transfer: delivered.", "independent.txt matched on both receivers, with the original daemon PIDs.")
        time.sleep(2)
        sender.send("p"); sender.wait("Start permanent folder synchronization?"); sender.send("\r")
        q.check("permanent sync restarts without replacing the daemon", lambda: q.snapshot("a")["permanent"]["running"] and q.pids_unchanged(pids))
        clip.annotate("One daemon. Separate controls for each kind of work.", "Permanent sync is running again; the temporary session stays open.")
        time.sleep(1.5)
        evidence.append(clip.finish(destination)); clips.remove(clip)
        sender.close(); terminals.remove(sender)
        sender = terminal("a", "--session", sid); sender.wait("Finish and verify")

        clip = Clip(q, "session-growing.gif", "Still downloading. Already arriving.",
                    "A simulated 8 MiB download, sent to two receivers over mutual TLS.", receiver)
        clips.append(clip)
        clip.annotate("The source starts growing — both receivers follow", "The UI shows measured payload, not a made-up completion percentage.")
        expected = hashlib.shake_256(b"gosync-readme-download-v1").digest(8 * 1024 * 1024)
        done = q.start_writer(source / "download.part", expected, block_size=128 * 1024)
        progressed = {n: False for n in "bc"}
        attention = []
        while not done.is_set():
            values = []
            sample = {"seconds": round(time.monotonic() - clip.start, 3), "verified_bytes": {}}
            for n in "bc":
                current = q.session(n, sid)
                if current["state"] == "attention":
                    attention.append(current.get("error", "attention"))
            for n in "abc":
                path = (source if n == "a" else targets[n]) / "download.part"
                try:
                    data = path.read_bytes()
                except FileNotFoundError:
                    data = b""
                if not expected.startswith(data):
                    raise AssertionError("observed replica bytes were not a verified prefix")
                values.append(f"{NAMES[n]} {len(data) / 1048576:.1f} MiB")
                sample["verified_bytes"][NAMES[n]] = len(data)
                if n in progressed and 0 < len(data) < len(expected):
                    progressed[n] = True
            observations.append(sample)
            clip.observation = "  ·  ".join(values) + "  ·  observed bytes checked against the source"
            time.sleep(.35)
        q.check("both receivers publish exact prefixes before the writer finishes", lambda: all(progressed.values()))
        q.check("normal growing transfers do not report user-action errors", lambda: not attention, timeout=.1)
        q.check("completed simulated download matches on both receivers", lambda: exact_both("download.part", expected))
        clip.annotate("The downloader finishes and renames its file", "download.part becomes release.iso on Atlas, Orbit, and Vault.")
        (source / "download.part").rename(source / "release.iso")
        q.check("download completion rename reaches both receivers", lambda: exact_both("release.iso", expected) and all(not (p / "download.part").exists() for p in targets.values()))
        time.sleep(1)
        (source / "notes").mkdir(); (source / "notes" / "readme.txt").write_text("Original note\n")
        q.check("nested files reach both receivers", lambda: exact_both("notes/readme.txt", b"Original note\n"))
        (source / "notes" / "readme.txt").write_text("Edited note\n")
        q.check("edits reach both receivers", lambda: exact_both("notes/readme.txt", b"Edited note\n"))
        (source / "notes" / "readme.txt").unlink()
        q.check("source deletions remove unchanged session-owned files", lambda: all(not (p / "notes/readme.txt").exists() for p in targets.values()))
        clip.annotate("Edits, subfolders, renames, and deletions follow too", "Verified notes/readme.txt creation, edit, and deletion on both receivers.")
        time.sleep(1.5)
        clip.annotate("Finish explicitly after the downloader has stopped", "An idle transfer queue alone never proves that a download is complete.", sender)
        sender.send("f"); sender.wait("Finish and verify this session?"); time.sleep(1.5); sender.send("\r")
        q.check("all three sessions finish with the same verified manifest", lambda: all(q.session(n,sid)['state']=='complete' for n in 'abc'))
        hashes = [digest((source if n == 'a' else targets[n]) / 'release.iso') for n in 'abc']
        q.check("final SHA-256 hashes match on all three peers", lambda: len(set(hashes))==1)
        sender.wait("Complete · the declared final manifest was verified.")
        clip.annotate("Verified on every selected receiver", "Atlas = Orbit = Vault  ·  SHA-256 " + hashes[0][:20] + "…  ·  same daemon processes")
        time.sleep(3)
        evidence.append(clip.finish(destination)); clips.remove(clip)
        q.check("the complete demo retains all original daemon PIDs", lambda: q.pids_unchanged(pids))
    except BaseException as caught:
        error = caught
        raise
    finally:
        for clip in clips:
            clip.stop.set(); clip.thread.join()
        for item in terminals:
            try:
                item.close()
            except BaseException as caught:
                if error is None:
                    error = caught
        q.finish(error)
        if error is None:
            report = {"schema":1, "scope":"Actual Bubble Tea PTY output from three native same-host peers; mutual TLS, mDNS discovery, disposable fixtures. Not a physical-LAN or throughput benchmark.",
                      "terminal":{"columns":COLS,"rows":ROWS,"fps":FPS,"renderer":"pyte VT cell replay + Pillow; no mocked UI"},
                      "editorial":"Headings and captions are outside the terminal. File progress lines are checked observed bytes. Runtime is shown at captured speed; no transfer rates are invented.",
                      "privacy":"Peers are named Atlas, Orbit, Vault. Discovered identities use real localhost endpoint aliases for this same-host recording. HOME and all paths belong to disposable fixtures.",
                      "binary_sha256":digest(q.binary), "clips":evidence,"checks":q.checks,
                      "download":{"bytes":len(expected),"source_sha256":hashes[0],"observations":observations},
                      "all_owned_processes_stopped":all(p.poll() is not None for p in q.processes.values())}
            (REPO / 'docs/demo/transfer-session-trace.json').write_text(json.dumps(report,indent=2)+'\n')
        print("Private terminal transcripts and preview frames:",q.root,flush=True)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--binary',help='Already-built native GoSync binary')
    parser.add_argument('--out',type=Path,default=REPO/'docs/media')
    args=parser.parse_args()
    exercise(Demo(args.binary),args.out)


if __name__=='__main__':
    main()
