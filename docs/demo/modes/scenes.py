"""Draw the three GoSync concepts. Times are for storytelling, not benchmarks."""

from dataclasses import dataclass
from functools import cache
from html import escape
from math import atan2, cos, degrees, pi, sin
from pathlib import Path
from random import Random

ART = Path(__file__).with_name("art.svg").read_text().split("</svg>")[0]
WIDTH, HEIGHT = 1280, 720
INK, WHITE, ICE = "#0d1538", "#f9fbff", "#d1ddff"
PEACH, MINT, LILAC = "#ffbe79", "#63f4d0", "#c0a4ff"
DURATION = {"solo": 11, "cascade": 15, "folder-sync": 19}
# Lead with the outcome. These frames double as the reduced-motion stills.
POSTER = {"solo": 9.7, "cascade": 13.5, "folder-sync": 5.65}


def ramp(t, start, length):
    return min(1, max(0, (t - start) / length))


def ease(a):
    return a * a * (3 - 2 * a)


def pop(t):
    # A short overshoot, then hold the endpoint completely still.
    a = ramp(t, 0, .42) - 1
    return 1 + 2.4*a**3 + 1.4*a**2


def place(s, x=0, y=0, k=1, angle=0, opacity=1):
    if k <= .001 or opacity <= .001:
        return ""
    return (f'<g transform="translate({x:.2f} {y:.2f}) rotate({angle:.2f}) scale({k:.4f})" '
            f'opacity="{opacity:.3f}">{s}</g>')


def use(name, *args, fill="inherit", stroke="none", **kwargs):
    return place(f'<use xlink:href="#{name}" fill="{fill}" stroke="{stroke}"/>', *args, **kwargs)


def text(s, x, y, size, color=WHITE, weight=600, anchor="middle"):
    return (f'<text x="{x}" y="{y}" font-family="Avenir Next, DejaVu Sans, sans-serif" '
            f'font-size="{size}" font-weight="{weight}" text-anchor="{anchor}" '
            f'fill="{color}">{escape(s)}</text>')


def circle(x, y, r, color):
    return f'<circle cx="{x}" cy="{y}" r="{r}" fill="{color}"/>'


@cache
def sky():
    rng = Random(42)
    stars = []
    for _ in range(76):
        x, y = rng.randrange(25, 1250), rng.randrange(122, 505)
        stars.append(circle(x, y, rng.choice([1, 1.5, 2]), rng.choice(["#444b88", "#646daa"])))
    for x, y, k in [(57, 284, .7), (152, 142, .6), (333, 166, .95), (408, 443, .5),
                    (677, 154, .45), (863, 194, .75), (984, 510, .55), (1211, 345, .8)]:
        stars.append(use("shine", x, y, k, fill="#afc2ff"))
    return use("backdrop") + "".join(stars)


def heading(title, color, subtitle, x):
    logo = ('<path d="M0 1h8v18H0zM10-17h8V1h-8zM21-17h8V1h-8z" fill="#ffb678"/>'
            + text("GoSync", 41, 12, 33, WHITE, 700, "start"))
    return (sky() + text(title, 56, 96, 81, color, 800, "start")
            + text(subtitle, x, 88, 39, WHITE, 600, "start") + place(logo, 1052, 67))


def caption(t, cues):
    for start, line in reversed(cues):
        if t >= start:
            return text(line, 640, 687, 40)
    raise ValueError("missing caption")


def stamp(x, y, t, k=1):
    icon = use("ok", x, y, k*pop(t))
    a = ramp(t, 0, .6)
    if 0 < a < 1:
        for i in (0, 1, 3, 5):
            r = k*(22+39*ease(a))
            icon += use("shine", x+r*cos(i), y+r*sin(i), k*sin(pi*a)*.8, fill=MINT)
    return icon


@dataclass(frozen=True)
class Computer:
    x: int
    y: int
    scale: float
    desktop: bool = False

    def draw(self, contents, check=None, lift=1, lid=1):
        y = self.y + (1-lift)*92
        screen = use("bezel") + contents
        if self.desktop:
            device = screen + use("stand")
        else:
            # Open about the rear hinge. Perspective compresses the display
            # vertically until the screen faces the viewer.
            device = (f'<g transform="translate(0 101) scale(1 {lid:.4f}) translate(0 -101)">'
                      + screen + "</g>" + use("base"))
        if check is not None:
            device += stamp(141, 74, check, max(.8, min(1.3, 1/self.scale)))
        shadow = '<ellipse cy="155" rx="186" ry="16" fill="#080e25" opacity=".5"/>'
        return place(shadow + device, self.x, y, self.scale*(.82+.18*lift), opacity=min(1, lift*2))


def point(path, u):
    a = 1-u
    return tuple(a**3*p[0] + 3*a*a*u*p[1] + 3*a*u*u*p[2] + u**3*p[3] for p in zip(*path))


def line(path, active=True):
    a, b, c, d = path
    curve = f'M{a[0]} {a[1]} C{b[0]} {b[1]} {c[0]} {c[1]} {d[0]} {d[1]}'
    tint = "#556da7" if active else "#3a487d"
    rail = (f'<path d="{curve}" fill="none" stroke="{INK}" stroke-width="11"/>'
            f'<path d="{curve}" fill="none" stroke="{tint}" stroke-width="5"/>')
    if not active:
        return rail
    x, y = point(path, .5)
    x2, y2 = point(path, .51)
    chevron = '<path d="M-5-9L5 0-5 9" stroke="#72f3d8" stroke-width="6" fill="none" stroke-linecap="round" stroke-linejoin="round"/>'
    return rail + place(chevron, x, y, angle=degrees(atan2(y2-y, x2-x)))


def fly(path, u, item, size, color, angle=0):
    if not 0 < u < 1:
        return ""
    # Keep the center of the flight fast and taper at both endpoints.
    def at(t):
        return point(path, .5*t+.5*ease(t))
    trail = ""
    for i in range(5, 0, -1):
        if u > i*.035:
            x, y = at(u-i*.035)
            trail += circle(x, y, (7-i)*1.17, color)
    x, y = at(u)
    scale = size * min(1, u*6, (1-u)*6)
    return place(trail, opacity=min(1, (1-u)*6)) + place(item, x, y, scale, angle)


def source(x, y, size, t, press=None):
    content = use("cloud") + use("photo", -6, 43, 1.12, -8)
    depth = 1
    if press is not None:
        depth -= .18*sin(pi*ramp(t, press, .27))
    arrow = (circle(0, 4, 39, INK) + circle(0, 0, 36, PEACH)
             + '<path d="M0-18V9M-13-2L0 11 13-2M-17 20H17" fill="none" '
               'stroke="#221b43" stroke-width="7" stroke-linejoin="round" stroke-linecap="round"/>')
    content += place(arrow, 88, 90, depth)
    if press is not None:
        visible = ramp(t, press-.96, .28)-ramp(t, press+.35, .27)
        p = 1-ease(ramp(t, press-.96, .93)) + ease(ramp(t, press+.26, .67))
        content += use("pointer", 95+40*p, 104+40*p, .95, opacity=visible)
    return place(content, x, y, size)


# Eight pieces of the same photo, transferred a column at a time.
PIECES = tuple((75*x, 90*y) for x in range(4) for y in range(2))


@cache
def fragment(i):
    x, y = PIECES[i]
    return (f'<svg width="75" height="90" viewBox="{x} {y} 75 90" overflow="hidden">'
            '<use xlink:href="#alpine"/></svg>')


@cache
def tile(i):
    return ('<rect x="-42" y="-50" width="85" height="100" rx="10" stroke="#0e1735" '
            'stroke-width="6" fill="#fff8e9"/>' + place(fragment(i), -37.5, -45))


def receiving(t, times):
    if t >= times[-1]:
        return use("alpine", -150, -90)
    if t < times[0]-.25:
        return ('<path d="M-147-69L-147 15 -66-87H-130Z M-147 44L-147 72 -20-87H-45Z" '
                'fill="#32497a"/><path d="M0-42V14M-24-8L0 17 24-8M-36 39H36" '
                'fill="none" stroke="#819ccc" stroke-width="13" stroke-linecap="round" stroke-linejoin="round"/>')
    image = ""
    for i, ((x, y), arrived) in enumerate(zip(PIECES, times)):
        if t >= arrived:
            image += place(fragment(i), x, y)
        else:
            image += (f'<rect x="{x+3}" y="{y+3}" width="69" height="84" rx="6" '
                      'fill="#425986" opacity=".65"/>')
    return place(image, -150, -90)


@dataclass(frozen=True)
class Delivery:
    target: Computer
    path: tuple
    start: float
    travel: float
    size: float

    def arrivals(self):
        return [self.start + self.travel + i*.78 for i in range(len(PIECES))]

    def packets(self, t):
        return "".join(fly(self.path, (t-at)/self.travel+1, tile(i), self.size, MINT)
                       for i, at in enumerate(self.arrivals()))

    def screen(self, t, **kwargs):
        times = self.arrivals()
        return self.target.draw(receiving(t, times), t-times[-1], **kwargs)


LAPTOP = Delivery(Computer(882, 348, 1.50), ((374, 348), (445, 288), (548, 288), (637, 348)), 1.94, 1.16, .73)
# Parent finishes checking each piece before it is available to either child.
# The pictured branches illustrate the preferred fanout, not a fixed topology.
BRANCHES = (
    Delivery(Computer(436, 363, .88), ((211, 362), (235, 344), (264, 344), (303, 362)), 2.32, .87, .38),
    Delivery(Computer(777, 244, .59, True), ((576, 350), (634, 350), (619, 247), (690, 247)), 3.48, 1.08, .39),
    Delivery(Computer(777, 489, .59, True), ((576, 379), (634, 379), (619, 488), (690, 488)), 3.73, 1.08, .39),
    Delivery(Computer(1120, 174, .45), ((863, 231), (958, 231), (949, 174), (1051, 174)), 4.81, 1.22, .37),
    Delivery(Computer(1120, 305, .45, True), ((863, 257), (958, 257), (949, 305), (1051, 305)), 5.03, 1.22, .37),
    Delivery(Computer(1120, 438, .45, True), ((863, 476), (958, 476), (949, 438), (1051, 438)), 5.19, 1.22, .37),
    Delivery(Computer(1120, 570, .45), ((863, 502), (958, 502), (949, 570), (1051, 570)), 5.44, 1.22, .37),
)


def solo(t):
    return (heading("Solo", PEACH, "Just this computer.", 286)
            + place(line(LAPTOP.path), opacity=ramp(t, .55, .28))
            + source(231, 326, 1.16, t, 1.57)
            + text("Summit.jpg", 231, 550, 31, ICE)
            + LAPTOP.screen(t, lid=.16+.84*ease(ramp(t, 0, .73))) + LAPTOP.packets(t)
            + caption(t, [(0, "Choose a file to download."),
                          (2.38, "The photo arrives piece by piece."),
                          (8.55, "Only your laptop keeps a copy.")]))


def cascade(t):
    mac, *peers = BRANCHES
    s = heading("Cascade", MINT, "Share as you download.", 438)
    for i, branch in enumerate(BRANCHES):
        s += place(line(branch.path, t >= branch.start-.2),
                   opacity=ramp(t, .95, .4) if i < 3 else 1)
    s += source(131, 352, .68, t, 2.04)
    s += text("Summit.jpg", 132, 501, 26, ICE)
    s += mac.screen(t, lift=pop(t-.32), lid=.1+.9*ease(ramp(t, .48, .53)))
    s += place(text("Your Mac", 436, 548, 31, MINT, 700), opacity=ramp(t, .54, .35))
    for branch in peers:
        s += branch.screen(t)
    for branch in BRANCHES:
        s += branch.packets(t)
    return s + caption(t, [(0, "Your Mac joins a group of six computers."),
                           (1.96, "Start a download on the Mac."),
                           (4.07, "Your Mac sends each piece to two computers."),
                           (6.75, "They pass the pieces on to four more."),
                           (12.19, "All seven computers keep their own copy.")])


WORKSPACE = (
    Computer(219, 391, .94),
    Computer(640, 328, 1.12, True),
    Computer(1061, 391, .94),
)
LEFT = ((248, 335), (264, 158), (498, 138), (555, 253))
RIGHT = tuple((WIDTH-x, y) for x, y in reversed(LEFT))
PHOTO_TRAVEL, CODE_TRAVEL = 1.50, 1.44
PHOTO_START, CODE_START, EDIT_START = 1.39, 7.56, 13.39
NEXT_HOP = 1.65
PHOTO_LANDS = (1.08, PHOTO_START + PHOTO_TRAVEL, PHOTO_START + NEXT_HOP + PHOTO_TRAVEL)
CODE_LANDS = (6.07, CODE_START + CODE_TRAVEL, CODE_START + NEXT_HOP + CODE_TRAVEL)
EDIT_LANDS = EDIT_START + CODE_TRAVEL


def folder(t):
    # The photograph slides behind the lip of each folder.
    open_amount = ease(ramp(t, -.3, .6))
    photo = use("photo", 0, -49-14*(1-open_amount), .72*pop(t), -7+4*open_amount)
    return place(use("back") + photo + use("front", y=7*open_amount), y=13, k=.81)


def code(written, edited):
    # Short strokes of color keep the new line visible on small screens.
    contents = use("paper") + text("app.js", -10, -26, 27, INK, 700, "start")
    for x, y, width, color in [
        (-72, -5, 43, "#9255c9"), (-14, -5, 67, "#457cca"),
        (-50, 14, 66*ramp(written, 0, .48), "#e26a4c"),
        (31, 14, 32*ramp(written, .5, .25), "#9255c9"),
        (-50, 34, 105*ramp(edited, 0, .79), "#0e9e96"),
        (-72, 50, 22, "#457cca"),
    ]:
        if width:
            contents += f'<rect x="{x}" y="{y}" width="{width}" height="9" fill="{color}" rx="4"/>'
    return contents


def project_screen(i, t):
    photo_at, code_at = PHOTO_LANDS[i], CODE_LANDS[i]
    status = None
    if t < code_at:
        screen = folder(t-photo_at)
        if photo_at+.45 <= t < 5.77:
            status = t-photo_at-.45
    else:
        # A remote screen changes only when the saved version lands.
        written = t - 6.46 if i == 0 else 1
        edited = t - 12.11 if i == 1 else int(t >= EDIT_LANDS)
        screen = place(code(written, edited), k=pop(t-code_at))
        status = t - EDIT_LANDS - .50
    return WORKSPACE[i].draw(screen, status)


def sync(t):
    s = heading("Folder Sync", LILAC, "Work on any computer.", 579)
    reverse = t >= 12.93
    dest = LEFT[::-1] if reverse else LEFT
    s += line(dest, t >= 1.1) + line(RIGHT, t >= 2.75)
    for i, label in enumerate(("Laptop", "Desktop", "Another laptop")):
        s += project_screen(i, t)
        s += text(label, WORKSPACE[i].x, 590 if i != 1 else 555, 31, ICE, 700)
    q = ease(ramp(t, .24, .94))
    s += use("photo", 176+43*q, 191+170*q, .79-.32*q, -11+4*q, 1-ramp(t, 1.02, .18))
    for delay, path in [(0, LEFT), (NEXT_HOP, RIGHT)]:
        s += fly(path, (t-PHOTO_START-delay)/PHOTO_TRAVEL, use("photo"), .57, PEACH, -7)
        s += fly(path, (t-CODE_START-delay)/CODE_TRAVEL, use("code", stroke=LILAC), .74, LILAC, -7)
    for path in (LEFT[::-1], RIGHT):
        s += fly(path, (t-EDIT_START)/CODE_TRAVEL, use("code", stroke=MINT), .74, MINT, 7)
    for i, start, end, dy in [(0, 6.46, 7.45, 18), (1, 12.11, 13.28, 38)]:
        pc = WORKSPACE[i]
        progress = ramp(t, start, .79)
        s += use("pencil", pc.x+pc.scale*(-50+110*progress), pc.y+pc.scale*dy+3*sin(progress*6*pi),
                 .94*(pop(t-start+.37)-ease(ramp(t, end-.31, .31))))
    return s + caption(t, [(0, "Add a photo to one shared folder."),
                           (3.11, "One save updates all three folders."),
                           (5.95, "Save your code on the laptop."),
                           (8.95, "Open the same file on the desktop."),
                           (11.44, "Keep coding there, then save."),
                           (13.46, "The edit travels back to both laptops."),
                           (16.18, "All three folders are up to date.")])


def svg(mode, t):
    body = {"solo": solo, "cascade": cascade, "folder-sync": sync}[mode](t)
    return f"{ART}{body}</svg>"
