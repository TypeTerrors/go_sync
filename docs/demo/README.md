# Recording GoSync

Use the [walkthroughs](../walkthroughs/README.md) for the current terminal. Each animation in that set comes from the running program. The capture waits for the intended state in a 96 × 28 terminal, saves the presentation timing separately and checks the result against the host or the saved setting. The [manifest](walkthroughs.json) records steps, results, exact builds, hashes and durations.

From the repository root, use Go 1.25+, a Python environment with `session-requirements.txt`, JetBrains Mono and DejaVu Sans Mono. Set `JETBRAINS_MONO` to the folder containing both regular and bold TTFs if needed. Use a clean committed application revision.

```sh
go build -ldflags "-X github.com/TypeTerrors/go_sync/internal/version.Commit=$(git rev-parse HEAD)" -o /tmp/gosync ./cmd/server
python3 docs/demo/walkthroughs.py /tmp/gosync B09 B10 B11 C16 C18
python3 docs/demo/guides.py --write
python3 docs/demo/guides.py
```

Only the last command is needed to check an existing set. Use `--tracker PATH` with the guide generator to update a project coverage CSV. Review new frames at guide width before committing.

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
