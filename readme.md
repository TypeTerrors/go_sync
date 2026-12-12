<h1 align="center">GoSync</h1>
<p align="center">
  <b>Still downloading. Already arriving.</b><br>
  Send a download folder to your other computers as it fills up.<br>
  Keep shared folders in sync when you want them there all the time.
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-66edc1?style=flat-square&labelColor=111c2d" alt="Apache License 2.0"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.25.1%2B-66edc1?style=flat-square&labelColor=111c2d" alt="Go 1.25.1 or newer"></a>
  <a href="docs/GUIDE.md#trusted-lan-setup"><img src="https://img.shields.io/badge/Optional-mutual_TLS_1.3-bba0ff?style=flat-square&labelColor=111c2d" alt="Optional mutual TLS 1.3"></a>
  <a href="docs/results/README.md"><img src="https://img.shields.io/badge/Docker-10_peers_tested-ffc477?style=flat-square&labelColor=111c2d" alt="Ten peers tested in Docker"></a>
</p>

## Install in one command

**Mac or Ubuntu? Copy this line into Terminal and press Enter.**

```sh
curl -fsSL https://raw.githubusercontent.com/TypeTerrors/go_sync/main/install.sh | bash
```

Install and start GoSync on each computer. Already running it? Open the tray and
choose **New Transfer…** to send a download folder. GoSync finds available peers
on your LAN. Selected peers receive automatically in a separate session folder
inside **`~/GoSync Incoming`**; there is no receiver window to visit or approve.

macOS 12+ · Ubuntu 24.04+ · Apple Silicon / ARM64 · Intel / AMD 64-bit

Ubuntu asks for your administrator password during installation. Mac builds are
currently ad-hoc signed: macOS may require **Privacy & Security → Open Anyway**.
[Installation, updates & alternatives](docs/INSTALLING.md)

Find your version in the tray/dashboard footer or the terminal interface's
bottom-right corner. `gosync --version` and `gosync --help` show the same build
tag. Release binaries embed their exact GitHub tag; local builds are marked `dev`.

<p align="center">
  <a href="#search-download-and-mirror">Downloads</a> ·
  <a href="#send-a-download-while-it-grows">Send a download</a> ·
  <a href="#choose-a-folder-choose-your-peers">Choose your peers</a> ·
  <a href="#close-the-menu-keep-transferring">Keep transferring</a> ·
  <a href="#always-on-folders-and-nas-replicas">Always-on sync</a> ·
  <a href="#get-started">Get started</a> ·
  <a href="#go-deeper">Documentation</a>
</p>

## Search, download and mirror

Run the new terminal interface from this checkout on a Mac or Linux computer
with Go 1.25.1 or newer. The installer above follows the published release.

```sh
go run ./cmd/server downloads
```

Paste a magnet link, an info hash or a URL and press **Enter**. You can also
search the seven built-in sources. Press **f** for the file list or **3** for
the transfer tree. Closing the terminal leaves the download running.

Use it on one computer, or [join your other devices once](docs/DOWNLOADS.md#connect-your-computers).
GoSync discovers enrolled devices over mDNS and relays verified chunks as
they arrive. Any computer in the group can start the next download.

![Split view with live download progress and a receiver relaying chunks to another device](docs/media/downloads/split.png)

[Keyboard shortcuts, setup and screenshots](docs/DOWNLOADS.md) ·
[Verification record](docs/results/DOWNLOADS.md)

## Send a download while it grows

Start a download on one computer. Let the others receive verified snapshots
while it is still writing. When the downloader finishes, choose **Finish and
Verify** to check the final copy on every selected receiver.

![Real GoSync transfer sessions: a download grows on Atlas and arrives on Orbit and Vault before the source finishes, then all selected peers verify the final manifest.](docs/media/session-growing.gif)

*Recorded from the running terminal interface with three disposable peers and
mutual TLS. The download is simulated locally; this is a functional demonstration,
not a network-speed benchmark. [Recording details](docs/demo/README.md)*

## Choose a folder. Choose your peers.

The file does not have to exist yet. Pick the folder your download will land in,
then select one or more computers and start. Each selected computer creates its
own session folder inside **`~/GoSync Incoming`** and receives unattended.
Existing source files are included too.

![Actual Bubble Tea workflow: choose an empty source folder, select two discovered peers, and start from the sender. Both receivers create their own inbox folders automatically.](docs/media/session-setup.gif)

1. **Send:** tray → **New Transfer…** → choose the source folder and receivers.
2. **Download:** write into the source folder normally. New files, growing files,
   edits, subfolders, renames, and deletions follow the source.
3. **Finish:** once the downloader is done, choose **Finish and Verify**.

The Bubble Tea menu runs in your terminal and controls the existing daemon.
There is no extra service to start for each transfer, and no pairing code.
You can also open it directly with `gosync tui`.

Temporary sessions are **one-way copies**. Originals remain on the sending
computer. Receiver edits are preserved and require attention; they never become
changes on the sender. Separate session subfolders keep same-named downloads
apart, while filenames inside each session stay the same. Receivers can configure
a different inbox, require manual approval, or disable new incoming sessions.

**Use automatic receiving only with peers you trust.** In simple LAN mode,
any reachable peer can offer files into your inbox without a prompt; that mode
is unauthenticated and unencrypted. Existing mutual-TLS configurations remain
secured. [Receiving policies and security](docs/TRANSFER_SESSIONS.md#receiving-policies)

## Close the menu. Keep transferring.

Close the terminal or quit the tray and your transfers keep running. Reopen
Transfer Manager to check progress, cancel a session, resume interrupted work,
or verify completion. Each session has its own state and destination.

![Real GoSync controls: a file transfers after the terminal closes, a canceled session resumes, and a temporary transfer continues while permanent synchronization is stopped.](docs/media/session-controls.gif)

**Cancel session** stops that session and preserves its files and recovery state.
**Stop GoSync** in the tray stops the whole daemon and interrupts all its jobs.
The terminal menu can start or stop permanent folder synchronization independently
while temporary sessions continue.

An idle session is still watching for new files. It does not mean a download has
finished. Payload counters include transfer work and retries; they are not
completion percentages. **Finish and Verify** requires every selected receiver,
including one that is temporarily offline.

[Session controls, recovery & CLI commands](docs/TRANSFER_SESSIONS.md)

## Two ways to use GoSync

| | Temporary transfer sessions | Always-on synchronization |
|:---|:---|:---|
| **Best for** | Sending a download or a folder for a particular job | Shared projects, always-on peers, and replicated NAS folders |
| **Direction** | One sender → selected receivers | Changes can originate on any peer |
| **Destination** | Automatic per-session folder in each receiver's inbox | A configured shared folder on each peer |
| **Lifetime** | Watches until you finish or cancel | Runs with your configured background service |
| **Distribution** | Direct transfers to each selected receiver | Existing cascading relay tree with fallback |

Both modes can run in the same daemon. This release supports one permanent folder
per daemon plus multiple temporary sessions. Session cascading and custom
per-file names are future work.

## Always-on folders and NAS replicas

For computers that stay on, configure a shared folder once. Create a file on
Atlas, edit it on Orbit, rename it on Vault: changes follow you between peers.
Offline peers catch up when they reconnect; concurrent versions are preserved
for conflict resolution.

![Three real Docker peers: Atlas creates a file, Orbit edits it, Vault renames it, and Atlas deletes it; every operation reaches all three folders.](docs/media/three-peers.gif)

*This older animation visualizes recorded file observations from three containers;
it is an explanatory display, not an application window. The terminal GIFs above
show the actual new interface. [Reproduce the demos](docs/demo/README.md)*

**Replicated storage behind a NAS.** Serve a folder through your existing SMB or
NFS service and use GoSync to keep copies on other storage machines. Those
machines can also be computers you work on. GoSync supplies file replication;
pooled capacity, a single shared mount, and automatic NAS failover require
separate services.

Deletions propagate too. Replicas and retained history are useful recovery tools;
keep independent backups for data you cannot replace.

## Desktop controls on Mac and Ubuntu

The macOS menu-bar app and Ubuntu tray provide native Settings and live Activity
windows. Choose or import a configuration, open your folder, rescan, see peer
and transfer activity, and manage startup. **Transfer Manager…** opens the
terminal menu; **New Transfer…** goes straight to its folder picker.

Quitting the UI leaves the daemon running. Your operating system's service
lifecycle governs what happens at logout. Existing mutual-TLS configurations
remain secured; simple LAN setup uses unencrypted, unauthenticated connections
and is intended for a LAN you trust.

[Mac and Ubuntu desktop guide](docs/DESKTOP.md) · [Platform dependencies](docs/DESKTOP_DEPENDENCIES.md)

## What comes with it

| Feature | What it does |
|:---|:---|
| **Folder transfer sessions** | Select a folder and peers on the sender; receivers use separate inbox folders automatically. |
| **LAN discovery** | Finds session-capable peers with mDNS. Explicit addresses work where multicast is unavailable. |
| **Verified completion** | Seals a final manifest and collects verified receipts from every selected receiver. |
| **Interruption recovery** | Revalidates retained staging and resumes without discarding destinations or session history. |
| **Incremental updates** | Reuses unchanged blocks after insertions, deletions, and moved ranges. |
| **Cheaper growing files** | Append transfers read the source suffix; receivers verify snapshots before publication. |
| **Always-on cascading** | A preferred relay tree spreads permanent-sync upload work; fallback handles missing relays. |
| **Conflict recovery** | Permanent sync preserves concurrent versions, remembers deletions, and supports history and restore. |
| **Project-friendly folders** | Shared `.gosyncignore` rules, nested directories, dotfiles, and executable permissions. |
| **Shared limits** | Permanent sync and temporary sessions share the daemon's transfer and upload limits. |

## Get started

**Desktop:** [install in one command](#install-in-one-command), configure and start
GoSync on each peer, then choose **New Transfer…**. Update every participating peer
to a version that supports automatic receiving. Earlier session-capable versions
still need manual acceptance; versions without sessions can use permanent
synchronization only.

**Build from source:** install **Go 1.25.1+**, then:

```sh
git clone https://github.com/TypeTerrors/go_sync.git
cd go_sync
make build
```

Choose your permanent shared folder once on each computer:

```sh
./gosync init --sync-folder "$HOME/Shared"
./gosync
```

Local folder paths can differ. GoSync saves YAML configuration and private state,
then discovers peers in the default LAN group. Existing files are included. On
later starts, run `gosync` or `./gosync` again. Open `gosync tui` from another
terminal to manage temporary sessions in that daemon.

Automatic LAN mode is unencrypted and unauthenticated. Optional mutual TLS is
available below. A sessions-only daemon can run without a permanent shared
folder; see the [session guide](docs/TRANSFER_SESSIONS.md#command-line-control).
Native Settings currently manages permanent-folder profiles.

<details>
<summary><b>See the one-command installation walkthrough</b></summary>

![Illustrated copy/paste installation guide with real installer output recorded in an Ubuntu container.](docs/media/quick-install.gif)

The animation illustrates the copy/paste step and recorded installer output.
[How it was made](docs/demo/README.md#installation-walkthrough).

</details>

<details>
<summary><b>Optional: authenticated, encrypted peers with mutual TLS</b></summary>

On a provisioning machine, create a private authority and a separate identity
bundle for each peer. Keep these outside your repository:

```sh
./gosync trust init --out "$HOME/gosync-setup/authority"
./gosync trust issue --authority "$HOME/gosync-setup/authority" \
  --name atlas --out "$HOME/gosync-setup/atlas-identity"
./gosync trust issue --authority "$HOME/gosync-setup/authority" \
  --name orbit --out "$HOME/gosync-setup/orbit-identity"
```

Transfer each peer's own identity bundle to that machine through a trusted
channel. Keep the authority's signing key private. On Atlas, create a configuration
for a fresh, empty shared folder:

```sh
./gosync init --config "$HOME/gosync-setup/gosync.json" \
  --sync-folder "$HOME/Shared" --state-dir "$HOME/gosync-state" \
  --identity "$HOME/gosync-setup/atlas-identity" --folder-id studio
./gosync --config "$HOME/gosync-setup/gosync.json"
```

Repeat on Orbit with `orbit-identity` and the **same folder ID**. Add more peers the
same way. Each peer needs its own persistent state directory outside the shared
folder. mDNS finds peers; their certificates authorize access.

Starting with existing files? Choose the appropriate [bootstrap policy](docs/GUIDE.md#run).
See the [operating guide](docs/GUIDE.md) for explicit addresses, certificate handling,
Docker deployment, and background services.

</details>

## Tested, with evidence

The [automatic-receiving qualification report](docs/results/automatic-receiving.md)
records sender-only creation, unattended receivers, duplicate-offer handling,
distinct session destinations, restart, and exact final hashes.
The [Mac-to-Spark report](docs/results/automatic-receiving-macos.md) adds real
bidirectional mDNS transfers and native Mac checks, including the unsuccessful
LaunchAgent launch context and the successful Terminal launch context.
The earlier [transfer-session qualification report](docs/results/transfer-sessions.md)
records the original manual-receiving workflow, growing downloads,
rename/edit/delete behavior, cancel/resume, crash recovery, offline completion,
and transfers continuing after the terminal closes. It distinguishes native
runtime tests from builds and desktop automation.

Existing [regression reports](docs/results/README.md) cover permanent
synchronization, mDNS, conflicts, secure operations, network and storage faults,
and ten-peer static/growing transfers with relay recovery.

GoSync provides eventual consistency. Wait for the required verification before
using a completed download or switching machines when you need the latest files.
Symlinks, special files, ACLs, and extended attributes are outside the current
mirrored file model. [Measurements and limits](docs/PERFORMANCE.md)

## Go deeper

| | |
|:---|:---|
| [**Temporary transfers**](docs/TRANSFER_SESSIONS.md) | Sender-only workflow, receiving policies, completion, recovery, and scripting |
| [**Desktop guide**](docs/DESKTOP.md) | Menu-bar/tray controls, Settings, Activity, installation, and service lifecycle |
| [**Operating guide**](docs/GUIDE.md) | Configuration, trust, file semantics, conflicts, and deployment |
| [**Releases**](docs/RELEASING.md) | Downloadable builds, checksums, tags, and release automation |
| [**Performance & scaling**](docs/PERFORMANCE.md) | Transfer costs, relay measurements, and validation boundaries |
| [**Qualification reports**](docs/results/README.md) | Saved functional, Docker, and native results |
| [**Demo source**](docs/demo/README.md) | Reproducible recordings and their provenance |
| [**LAN testing**](docs/LAN_TESTING.md) | Repeatable two- and three-machine validation |

For development: `make test` runs race checks, `make integration` runs the
regression suites, and `make qualification` runs the extended Docker matrix.
See the [build and test guide](docs/GUIDE.md#build-and-test) for prerequisites.

Licensed under the [Apache License 2.0](LICENSE).
