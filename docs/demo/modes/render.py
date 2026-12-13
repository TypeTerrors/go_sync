"""Render the README illustrations and, optionally, a continuous silent presentation."""

import argparse
import subprocess
from concurrent.futures import ThreadPoolExecutor
from io import BytesIO
from pathlib import Path

from PIL import Image

from scenes import DURATION, HEIGHT, POSTER, WIDTH, svg

MEDIA = Path(__file__).resolve().parents[2] / "media" / "modes"
FPS = 20


def storyboard(mode):
    """Hold the complete opening illustration for one second, then show how it happens."""
    frame, ticks = svg(mode, POSTER[mode]), FPS
    for i in range(DURATION[mode] * FPS):
        current = svg(mode, i / FPS)
        if current != frame:
            yield frame, ticks
            frame, ticks = current, 0
        ticks += 1
    yield frame, ticks


def draw(frame):
    markup, ticks = frame
    png = subprocess.check_output(["rsvg-convert"], input=markup.encode())
    return png, ticks


def rgb(png):
    with Image.open(BytesIO(png)) as image:
        return image.convert("RGB")


def palette(frames):
    # Sample across the whole story, including the photos and the code edit.
    # Keep a free index for transparent pixels in changed regions.
    w, h = WIDTH // 2, HEIGHT // 2
    samples = Image.new("RGB", (w, 12 * h))
    for i in range(12):
        png, _ = frames[i * (len(frames) - 1) // 11]
        samples.paste(rgb(png).resize((w, h), Image.Resampling.NEAREST), (0, i * h))
    # An octree keeps small saturated details (the checkmarks and the new
    # line of code). Reserve 40 shades for large areas such as the night sky.
    colors = samples.quantize(colors=214, method=Image.Quantize.FASTOCTREE)
    sky = samples.quantize(colors=40, method=Image.Quantize.MEDIANCUT)
    colors.putpalette(colors.getpalette()[:214 * 3] + sky.getpalette()[:40 * 3])
    return colors


def slide(mode, directory, movie):
    with ThreadPoolExecutor(max_workers=6) as pool:
        frames = list(pool.map(draw, storyboard(mode)))
    colors = palette(frames)
    indexed, durations = [], []
    for png, ticks in frames:
        if movie:
            for _ in range(ticks):
                movie.write(png)
        indexed.append(rgb(png).quantize(palette=colors, dither=Image.Dither.NONE))
        durations.append(ticks * 1000 // FPS)
    indexed[0].convert("RGB").save(directory / f"{mode}.png")
    path = directory / f"{mode}.gif"
    indexed[0].save(path, save_all=True, append_images=indexed[1:], duration=durations,
                    loop=0, optimize=True, disposal=1)
    print(f"{path.name}  {sum(durations) / 1000:g}s  {path.stat().st_size / 1024:.0f} KiB", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=MEDIA, help="GIF and still directory")
    parser.add_argument("--movie", type=Path, help="also write a shareable MP4 with ffmpeg")
    args = parser.parse_args()
    if args.movie and args.movie.exists():
        parser.error(f"{args.movie} already exists. Choose a new movie path.")
    args.out.mkdir(parents=True, exist_ok=True)
    if not args.movie:
        for mode in DURATION:
            slide(mode, args.out, None)
        return

    command = ["ffmpeg", "-v", "error", "-n", "-framerate", str(FPS), "-f", "image2pipe",
               "-i", "-", "-an", "-c:v", "libx264", "-crf", "16", "-pix_fmt", "yuv420p",
               "-movflags", "+faststart", str(args.movie)]
    with subprocess.Popen(command, stdin=subprocess.PIPE) as encoder:
        for mode in DURATION:
            slide(mode, args.out, encoder.stdin)
    if encoder.returncode:
        raise SystemExit(f"ffmpeg exited with status {encoder.returncode}")


if __name__ == "__main__":
    main()
