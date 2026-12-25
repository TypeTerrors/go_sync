# Recording GoSync

[Current walkthroughs](../walkthroughs/README.md) · [Topics](topics.csv) · [Ubuntu capture](UBUNTU.md) · [macOS capture](MACOS.md)

Each guide covers one action. The [manifest](walkthroughs.json) stores the exact build, platform, steps, commands, result, dimensions, timing and digests. Shared clips come from a real terminal. Native clips use the installed desktop. Each still links to a GIF so motion is optional.

## README illustrations

The [Solo, Cascade and Folder Sync animations](../../readme.md#solo) use original
[vector illustrations](modes/art.svg) and a [scripted sequence](modes/scenes.py).
They explain how files move. The seven computers illustrate one possible relay
layout. The timings are for reading the captions. Keep these illustrations
separate from the recorded walkthroughs and their manifest.

To regenerate on macOS, use Python 3.10+, [Pillow](requirements.txt),
`rsvg-convert` from librsvg and the Avenir Next system font. From the repository root,
run the following in the Python environment described below.

```sh
python3 docs/demo/modes/render.py
make check-guides
```

Each GIF opens with its [matching still](../media/modes). Inspect the first frame
at phone width and watch the pieces move through the group. In Folder Sync, check
that the green line appears on the desktop first, then on both laptops.
To export all three in a single silent presentation, add `--movie /tmp/GoSync.mp4`
with FFmpeg and libx264 available. Use `--out DIR` to preview GIFs and stills outside
the checkout.

## Recording environment

Use a disposable Linux environment with Go 1.25.1+, Python 3.10+, Bash, jq, OpenSSL, coreutils, iproute2, util-linux and unprivileged user namespaces. Install JetBrains Mono and DejaVu Sans Mono. Set `JETBRAINS_MONO` to the directory containing `JetBrainsMono-Regular.ttf` and `JetBrainsMono-Bold.ttf`, and `DEJAVU_MONO` to the fallback TTF if they are outside their usual Linux locations. Use an isolated desktop guest for native settings or login changes.

From the repository root, create a private environment. Checking an existing recording set needs Go and the Python dependencies only.

```sh
work=$(mktemp -d)
python3 -m venv "$work/env"
. "$work/env/bin/activate"
python3 -m pip install -r docs/demo/session-requirements.txt
make check-guides
```

This matches current CLI flags, menu labels and actions to [topics](topics.csv) via [controls.json](controls.json), checks [reviewed source files](review.json), decodes every GIF, checks the still against an actual frame, verifies pacing and hashes, and checks local links and generated pages. The default check reports remaining Mac variants. `python3 docs/demo/controls.py --strict-native` requires every variant. A new action needs a topic and a reviewed recording.

On Linux, run `make check-peer` to exercise [temporary senders, persistent services and both two-day trials](../results/PEER_ROLES.md), [automatic discovery and address changes](../results/AUTOMATIC_LAN.md), both versions of the relay, folder permissions, interrupted moves, a full disk and rollback. See [test results and prerequisites](../results/UNIFIED_PEER.md#repeat-on-linux).

## Check setup and delivery on Linux

Run these from the repository root with the recording environment above. The default target builds a temporary CLI. To check a package, point it at the extracted executable. The two optional compatibility fixtures need different builds. Use a pre-lock YOLO release for `HOST_PREVIOUS_BINARY` and a receiver from before remote settings (for example `12b0503`) for `SETUP_PREVIOUS_BINARY`.

```sh
make check-setup
PEER_BINARY="$PWD/current/usr/bin/gosync" \
  HOST_PREVIOUS_BINARY="$PWD/previous/usr/bin/gosync" \
  SETUP_PREVIOUS_BINARY="$PWD/pre-settings/usr/bin/gosync" make check-setup
```

The ten fixtures drive the terminal, local commands and services in temporary homes. Each has its own Linux network and PID namespaces and a 150-second limit. The shipping binary handles concurrent launches, crash recovery, profile switches, the two-stack [YOLO transfer](../LAN_TESTING.md#yolo-receiving-controls) and Solo torrent recovery. The remaining loopback fixtures build a separate `gosynclab` executable. Each disposable home represents a computer with its own host lock. No shipping build accepts a runtime override. `make check-peer` also uses the shipping CLI for its three independent network stacks. The torrent seeder and bootstrap run inside the test network.

Check for two different receiver folders, independent signed confirmations, interruptions, revocation, an offline edit and recovery of a multi-file torrent. See the [acceptance checklist and evidence](../SETUP_PLAN.md).

## Capture the terminal

Start from a clean committed build. The commands below replace recordings with the specified topic IDs. Use a fresh working copy. The test peers use disposable homes, an isolated Linux network and a local catalog. The eight torrent examples use a private bootstrap and local seeder inside the namespace. No public swarm is needed.

```sh
go build -tags=gosynclab -ldflags "-X github.com/TypeTerrors/go_sync/internal/version.Commit=$(git rev-parse HEAD)" \
  -o "$work/gosync" ./cmd/server
go build -ldflags "-X github.com/TypeTerrors/go_sync/internal/version.Commit=$(git rev-parse HEAD)" \
  -o "$work/stock" ./cmd/server
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/gosync" A01 A23 A24 C06 C23 C26 D07 D16 D23
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/gosync" B03 B09 B10 B11 B12 B14 B23 C24 F14
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/gosync" A25 A26 A27 A28 A29 A30 A31 C27 C28 C29 C30 C31 C32 C33 D39 D40 D41 D42
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/gosync" F94 F95 F96 F97
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/gosync" A34
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/gosync" A08 A09 A10 A11 A22 A36 A37 A38 A39 A40 A41 A42 A43
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/stock" A44 A46 A47
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/gosync" A45 D52 D53
docs/demo/isolated.sh python3 docs/demo/walkthroughs.py "$work/gosync" D43 D44 D45 D46 D47 D48 D49 D50 D51
docs/demo/swarm.sh python3 docs/demo/walkthroughs.py "$work/gosync" A32 A33 A35 B15 B16 B21 B24 C07
```

The setup clips use temporary homes. A22 and A36 review Open LAN and cancel without applying. A40 uses a masked shared password. A41 and A42 start on Solo and verify discovery of Studio on a private Named LAN. A43 opens a second Solo profile once. A08–A10 exercise the separate, optional invitation workflow with generated identities. D43 and D44 verify the files and two independent receipts before publishing the clips. D45–D51 exercise receiver grants and verify effects on the receiver, including recovery from a concurrent local edit. The CLI examples use full synthetic IDs.

A44 creates a YOLO service and A45 joins one through the hidden password prompt. A46 starts a send-only laptop and A47 checks a confirmed switch from a running service. The fixtures check the terminal output for the generated password before publishing. D52 selects a parent with a populated child, cancels a review and verifies the previous file after applying. D53 verifies a new inbox using the terminal command issued by Activity. Check the native double-click separately on each platform.

To refresh all other terminal workflows, replace the IDs on the `isolated.sh` line with the output from the following command. The eight seeder topics always use `swarm.sh`.

```sh
awk -F, '$3=="shared" && $1!~/^(A32|A33|A35|B15|B16|B21|B24|C07)$/ {print $1}' docs/demo/topics.csv
```

The harness waits for each expected screen and checks the host, files or setting. Most screens use 96 × 28 cells on a 904 × 664 canvas. The two resize examples keep the same cell size at 80 × 24 and 68 × 18. The smaller one demonstrates the abbreviated exit warning below the 72 × 20 minimum. The title and keys stay outside the grid. Reading time is independent of network speed. Give selections about two seconds and results at least three. Split recordings longer than 25 seconds. Keep each GIF below 1 MiB.

## Review and regenerate

Follow [Ubuntu](UBUNTU.md) and [Mac](MACOS.md) separately for native variants. For every changed screen, compare the recording with the running build at full width and 820 px. Inspect the glyphs, focus, result, privacy of every frame and copyable commands. Rerecord changed controls before accepting updated fingerprints.

```sh
python3 docs/demo/guides.py --write
python3 docs/demo/controls.py
# Only after reviewing the affected clips, if the source fingerprints changed
python3 docs/demo/controls.py --accept-views
make check-guides
```

If the project has an external progress tracker, add `--tracker ../walkthroughs/progress.csv` to the guide update. A native topic stays partially recorded until every required variant is present. Keep raw native captures, invitation directories, logs and temporary accounts private. Use the platform-specific import commands to add only finished GIFs, stills and results.

## Export an offline guide

Use `make guide` with the Python environment active to run the audit and build `dist/gosync-walkthroughs.zip`. Unzip the entire directory and open `GoSync/index.html` in a browser. All media is local. A plain browser without scripts shows the full list of instructions and links. Desktop builds include a smaller `Walkthroughs.html` with the same instructions and search. Packaging the desktop needs only the Python standard library for this part.

To test the local files on Linux, use a disposable display with WebKitGTK 4.1, GTK 3, PyGObject and Xvfb. The test opens an ephemeral WebKit context and checks navigation, playback, keyboard controls, request URLs and both desktop and narrow layouts.

```sh
unzip dist/gosync-walkthroughs.zip -d "$work"
python3 docs/demo/offline.py --desktop "$work/package"
xvfb-run -a -s '-screen 0 1440x1080x24' /usr/bin/python3 scripts/test-offline-guide.py "$work/GoSync/index.html"
xvfb-run -a -s '-screen 0 1440x1080x24' /usr/bin/python3 scripts/test-offline-guide.py "$work/package/Walkthroughs.html"
```

On macOS, run the native WebKit check from the repository root with Xcode command line tools. It compares both guides to the manifest, searches for Activity, verifies keyboard navigation at desktop and phone widths, and plays each Mac recording from the local archive. The app's text edition has no media.

```sh
work=$(mktemp -d)
ditto -x -k dist/gosync-walkthroughs.zip "$work"
swift scripts/test-macos-guide.swift "$work/GoSync/index.html" "$APP/Contents/Resources/Walkthroughs.html"
```

## Original README demo

[← Back to GoSync](../../readme.md)

The animations visualize **real file observations from three GoSync containers**.
Atlas, Orbit, and Vault are presentation names for those containers. They discover
each other over mDNS and exchange data using separately issued mutual TLS
identities on an isolated Docker bridge.

The original demo follows the headless service. Its three-panel display is artwork for the README,
not a dashboard shipped with the application. It makes all three folders readable
at once without recording tiny terminals. All names, contents, hashes, byte counts,
and writer states come from the recorded run. Connector pulses are decorative;
they do not show measured packets or the actual relay path.

## Capture a new run

Requires Go 1.25.1+, Python 3, Docker, and Docker Compose. Run from the repository root:

```sh
python3 docs/demo/capture.py
```

The script builds the current Go code and starts three disposable peers, using
fresh roots, state, and certificates in a private temporary directory. It asserts:

1. All three peers discover one another with mDNS.
2. A create from Atlas, an edit from Orbit, a rename from Vault, and a delete from
   Atlas each converge to exactly the expected file names and bytes.
3. Both receivers grow more than once while the source's 16 MiB binary writer is
   still open.
4. All three final binary SHA-256 hashes match the expected content.

It saves portable observations to [trace.json](trace.json), then removes its
containers and network in a `finally` block. The image/build cache and private
temporary fixtures/logs remain for debugging; their location is printed. Test
private keys are never copied into the repository. No production folders are used,
no host ports are exposed, and the demo never installs a background service.

Use `--out /tmp/gosync-demo-check.json` to validate without replacing the committed
trace. Run one capture at a time because the build binary and Docker image tag are
shared. To inspect a failure, use the printed temporary directory's container log.

## Render the artwork

Rendering uses Pillow and Ubuntu fonts; no browser, VHS, or video encoder is
required. On Ubuntu, install the `fonts-ubuntu` package if these fonts are missing.
The renderer expects `Ubuntu-R.ttf`, `Ubuntu-B.ttf`, and `UbuntuMono-R.ttf` in
`/usr/share/fonts/truetype/ubuntu`; use `--font-dir PATH` on other systems.

```sh
python3 -m venv /tmp/gosync-demo-venv
/tmp/gosync-demo-venv/bin/pip install -r docs/demo/requirements.txt
/tmp/gosync-demo-venv/bin/python docs/demo/render.py
```

This generates the hero, topology illustration, two GIFs, and two static posters
in [docs/media](../media). The source artwork lives in [render.py](render.py).
Fonts are used for rasterization and are not bundled in the repository.

The file-operation animation holds recorded state changes long enough to read;
the download animation shows every recorded size sample with slower playback.
**Playback durations are not benchmarks.** The planned 16 MiB total is a property
of this demo, not a claim that GoSync can infer when any arbitrary writer is done.
The final equality checks happen after the writer closes. See the operating guide
for [producer completion markers](../GUIDE.md#transfer-and-recovery-behavior).

The GIFs use a shared palette and changed-region encoding to stay small. The README
uses relative Markdown image links so GitHub applies its normal animated-image
handling. Keep these outside `picture` elements, which GitHub wraps as themed
pictures instead. Explicit still-image links are provided for readers who prefer
no animation. Image descriptions and the surrounding prose also explain each demo.

## Review after changing the demo

- Run the capture and require every assertion to pass before committing a new trace.
- Render from that trace; inspect all four operations, a mid-download frame, and
  the final matching-hash frame for clipping and accuracy.
- Check GIF frame counts/durations and README relative links. Keep the display
  readable at GitHub's content width and avoid adding network-speed claims from
  an isolated-container run.

These assets demonstrate the happy path. The separate [qualification reports](../results/README.md)
cover offline changes, conflicts, resource faults, relay failures, and ten-peer runs.

## Installation walkthrough

`quick-install.gif` is an illustrated copy/paste guide, not a screen recording.
Its installer output comes from [install-trace.json](install-trace.json), recorded
by [integration/install.py](../../integration/install.py) during a real Ubuntu
24.04 ARM64 package installation. The test downloaded a published release through
authenticated GitHub access, mounted those assets into an isolated container,
and ran the installer with `--no-launch` and an exact tag. It verified apt
installation, GTK dependencies, CLI startup, and absence of configuration/service
activation. The GIF abbreviates that output and illustrates the public command;
it does not show a live anonymous download, a Mac install or GUI onboarding.

After [rerunning that validation](../RELEASING.md#desktop-installer), copy its
`trace.json` to `docs/demo/install-trace.json`, then use the same Pillow environment:

```sh
python3 docs/demo/install.py
```

This produces the animated walkthrough and its still-image alternative. Playback
is paced for reading, not an installation-time measurement. The real copyable
command lives in the README code block, so no text needs to be copied from an image.

## Temporary transfer sessions: real terminal recordings

The three new transfer-session GIFs show **the actual Bubble Tea application**,
not a mock dashboard. [sessions.py](sessions.py) drives the real terminal program
on pseudo-terminals, feeds its escape sequences to the `pyte` VT emulator, and
renders those terminal cells with Pillow. Captured text, selection, status,
payload counters, and rates come from the running application. Editorial
headings and explanatory captions sit **outside** the terminal frame.

- `session-setup.gif`: choose an empty download folder, select two discovered
  peers, review the copy, and start entirely from the sender. Both receivers
  allocate their own session folders automatically, without opening either UI.
- `session-growing.gif`: an 8 MiB simulated download reaches two receivers while
  growing; completion rename, nested files, edits, deletions, and explicit Finish
  end with matching SHA-256 hashes and receipts from both selected receivers.
- `session-controls.gif`: close the sender's terminal and transfer another file;
  cancel/resume the session; stop/start permanent synchronization independently
  while the temporary session continues. Original daemon PIDs are checked.

The capture reuses the native integration harness's process ownership, mutual-TLS
identities, private state, port reservations, and cleanup. Atlas, Orbit, and Vault
are friendly names for three disposable native daemons on one host. They discover
one another through actual mDNS. After discovery, the sender uses real
`localhost:port` aliases for these same verified device identities so personal
LAN addresses do not appear in the peer picker. Every terminal gets a disposable
HOME and an explicit private `GoSync Incoming` inbox; no personal directory
listing, installed service, or user history is used. The receiver monitor shown
in later clips is optional and opens only after automatic setup has finished.

The smaller progress text beneath the growing-file recording is **an external
observation**, not an application widget. It reads actual files and validates
their bytes against the known deterministic source; logical file size alone is
not treated as proof of receipt. Payload shown inside the terminal includes
attempts/retries and is not a completion percentage. This is a controlled,
rate-limited **simulated download**, not an Internet or physical-LAN benchmark.
Recorded frame intervals are retained; scripted pauses allow the actions to be
read. Switching between sender and receiver shows the real respective terminal.

Reproduce on Linux with working mDNS and a Go toolchain. Ubuntu/DejaVu fonts are
used for the terminal frame; no screenshot or private desktop content is needed:

```sh
python3 -m venv /tmp/gosync-session-demo-venv
/tmp/gosync-session-demo-venv/bin/pip install -r docs/demo/session-requirements.txt
/tmp/gosync-session-demo-venv/bin/python docs/demo/sessions.py
# Or use the already-built native package's CLI:
/tmp/gosync-session-demo-venv/bin/python docs/demo/sessions.py \
  --binary dist/desktop/linux-arm64/bin/gosync
```

The command writes the GIFs to `docs/media/` and sanitized per-action assertions
to [transfer-session-trace.json](transfer-session-trace.json). `--out DIRECTORY`
selects another GIF output directory. Raw terminal escape sequences, daemon logs,
test identities, and genuine first/middle/final preview frames remain in the
printed private temporary directory. All test-owned processes stop in `finally`.
The capture deliberately fails on mismatched bytes or lifecycle behavior instead
of rendering a successful-looking result.
