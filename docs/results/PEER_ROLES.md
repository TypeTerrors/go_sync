# Interactive and persistent peer checks

## Starting point · 6b206f4 · 12 December 2026

Measured on Linux ARM64 with Go 1.25.5. Tests used separate temporary homes, an isolated multicast network and an HTTP fixture. No user library was involved. The MacBook, NAS and Plex names in these tests denote independent GoSync processes.

| Scenario | Observed on the original revision |
| --- | --- |
| Fresh terminal | Bare startup required a saved workspace. Starting with `--mode=terminal` enabled automatic intake. |
| Job started on another host | The terminal peer fetched the file. The process remained alive after the last window closed. |
| Completed file removed on the source | The other copy retained its SHA-256. The source still reported Complete across restart. |
| Open LAN service offline for the entire job | After 16 seconds, the known service missed that file but received a subsequent test job. Named LAN late arrival already worked. |
| Two attached terminals in succession | On an existing peer the same PID and job survived detach and continued receiving verified chunks, with one HTTP GET per file. |
| Permanent sync regression | All 14 Docker startup checks passed, including bare saved workspace launch, bidirectional changes, deletion and offline catch-up. |

The reference build and disposable profile were captured before changes. For comparison, run the following from a separate checkout of the starting revision.

```sh
go build -o /tmp/gosync-before ./cmd/server
docs/demo/isolated.sh python3 integration/peer_lifetime.py /tmp/gosync-before
docs/demo/isolated.sh python3 integration/peer_automatic.py /tmp/gosync-before
python3 integration/startup.py
```

## Launch and lifetime

Passed `go test ./cmd/server ./internal/{peerprofile,control,configfile}` and race checks for peerprofile and control. Ran the startup, roles, automatic and lifetime suites with the new CLI via `docs/demo/isolated.sh`. Three terminal entry points used one host. Killing a window, hanging up another, closing the last, recovering a stale socket and explicitly stopping the peer exercised separate paths. An explicit service launch preserved the busy host PID and identity and the fixture counted one GET. A foreground supervisor retained ownership through attach, refused competing writers and stopped cleanly on SIGTERM.

## Outgoing terminal traffic

The isolated roles suite now covers two services sending and receiving concurrently, a restricted upload, a saved half-received job and switching the same profile between roles. The temporary terminal admitted no foreign jobs or destinations, reported the receiver's progress, left saved partial records and proofs unchanged and retained its manual or disabled policy when promoted. Killing the only window preserved the solo download's verified offset for an explicit HTTP range resume. Tests passed under the race detector for the server, downloads and sessions packages. The temporary folder-session test also passed three successive race runs for new offers, saved sessions and promotion.

## Service catch-up

Ran the two-day scenario in `integration/peer_roles.py` on separate private Open LAN and named networks. The test uses the actual 15-second discovery window and restarts with saved state. Fanout one selects the first service by key. The test checks parent identity and verified bytes before EOF, pauses the downstream copy, removes the source and its file, restarts the holder and verifies that both an unfinished relay and a service offline for the entire job recover. A first-time Open LAN peer saw only the new job. Reopening the original terminal fetched no old files. Four jobs used four HTTP requests.

Roster expiry, opt-out, identity rotation, bounded membership and archive relay tests passed three times under the race detector. The full downloads race suite, automatic discovery checks, real older relay in both directions and isolated ten-host tests for invitation, Open LAN and named LAN passed.

```sh
docs/demo/isolated.sh python3 integration/peer_roles.py /path/to/gosync
docs/demo/isolated.sh env GOSYNC_TEST_MDNS=1 go test ./cmd/server -run '^TestDownloads(Automatic)?LAN$' -count=1 -timeout=6m
```

## Delivery confirmation

Both two-day trials now require a fresh direct NAS confirmation with Plex paused and another confirmation for the second Mac download. The controller check returned one delivered job, then one unconfirmed job immediately after changing the NAS copy. The fixture for a 12 MiB filesystem also requires zero confirmed holders when a move fails and a positive answer only after publication at the requested destination. Cross-volume interruption and restart passed.

The RPC authenticates the origin and signs a fresh challenge with the holder's device key. Dedicated race tests cover stale and relayed progress, older clients, wrong challenges, jobs, generations, digests and devices, modified contents with restored mtime, replacement, removal, different directory identity, bad proofs, missing state, incomplete jobs and pending moves. Run `go test -race ./internal/downloads -run 'TestConfirmation|TestForwardedLegacy' -count=3`. These checks ran on disposable data. An authenticated peer attests to its local state at the instant of the check. Later loss of a drive or a dishonest peer remains possible.

## Exit and recovery in the terminal

The role suite uses real terminals and private peer processes. On 72 × 20 and 96 × 28 screens it exercised send-only settings, mixed completed and running jobs, a removed NAS copy immediately before quit, the default **Keep running** choice, Escape, deliberate exit and explicit resume. A second run accepted a pending manual offer after the source closed. **Retry delivery** served the original restricted file from disk with exactly one upstream GET across both sessions. A moved local file showed **Removed locally** without changing the NAS copy.

The complete isolated peer suite passed through both two-day tests, bidirectional legacy relay, new IPs, move recovery, rollback and storage faults. UI race tests also covered 80 × 24 and 140 × 40, stale quit responses, failure to contact the host, last-window confirmation, service detach, long names and batch safety. Replacing a move target with a different inode before cleanup now preserves the source even with identical bytes.

```sh
go test -race ./internal/cascade ./internal/downloads
make check-peer
```

## Linux containers

The real [Dockerfile](../../Dockerfile) built on Linux ARM64 with Docker Engine. The image ran under Ubuntu 24.04 ARM64 KVM with Docker Compose 2.40.3. The test VM used a private link, no LAN bridge and no user profiles. The examples used their actual host networking, UID/GID 1000 and distinct bind mounts. A separate container started with no network. Build with Compose in the repository root. When transferring to a guest, use `docker save "$GOSYNC_IMAGE"` on the builder and `docker load` there. The guest needs the Compose files, the integration scripts, Python 3 with pyte and an unprivileged Docker account.

```sh
export GOSYNC_IMAGE=gosync-roles-lab:phase6
work=$(mktemp -d)
mkdir -m 700 "$work/state" "$work/media"
GOSYNC_PROFILE="$work/state" GOSYNC_DOWNLOADS="$work/media" \
  docker compose -f deploy/compose.downloads.yaml build
# Only inside the disposable guest, with the image tag exported there
GOSYNC_DISPOSABLE_GUEST=1 GOSYNC_IMAGE=gosync-roles-lab:phase6 python3 -u integration/compose.py
```

The suite exercised missing bind directories, a read-only profile, offline bootstrap, saved identity, HTTPS roots, real mDNS, PID 1 foreground ownership and a 12 MiB transfer stalled at 4 MiB. After SIGTERM and SIGKILL on different hosts, the HTTP source resumed at a nonzero verified offset. Both copies matched SHA-256, a service proved delivery and a second restart retained the files. A non-writable inbox blocked confirmation until repair and retry. A phrase read from stdin survived a normal service restart. An invitation pair worked over the address override with multicast disabled. The original permanent configuration also synchronized a file and returned a later edit over mutual TLS after a restart. No Plex installation is needed for these checks.

## Installed Ubuntu desktop

The clean `425871e` checkout produced an ARM64 desktop package with Go 1.25.5. Its SHA-256 matched before and after transfer. A fresh Ubuntu 24.04.5 KVM guest installed it through APT. Two disposable accounts ran the [Ubuntu display and login procedure](../demo/UBUNTU.md). This exercises systemd user services, logind, XDG autostart, GTK, StatusNotifier, an Xfce indicator and GNOME Terminal on X11.

- Tray first, terminal first, simultaneous launch and background first each had exactly one listening host. Promoting the running send-only terminal to a service preserved the process and device ID. Three transfers continued after tray and terminal detach, both directions and solo. Their hashes matched with one upstream GET each.
- Turning on both login switches produced a new service PID and the same device, group and version after a full logout. Each of six session boundaries was checked from the other account. The user manager was inactive with no remaining processes. With only the tray enabled, the indicator appeared and status stayed stopped. With only the peer enabled, the user service ran without an indicator.
- Explicit stop, restart, settings, destination access, unavailable launcher, foreground supervision, permanent-folder pause and service removal were exercised. The native captures include both success and recovery workflows. The [55 Ubuntu walkthroughs](../walkthroughs/README.md) each use the installed build and real desktop windows.
- The fresh tray Open LAN test ran in a separate network and hostname namespace in the guest. It verified discovery, bytes before EOF, Activity, the same terminal host and completion after both interfaces closed. The GTK destination test also passed.

```sh
CGO_ENABLED=1 go test -race -tags desktop ./internal/desktop/... ./cmd/tray
make desktop
# Inside the isolated desktop with the installed build
python3 integration/peer_lifetime.py /usr/lib/gosync/gosync --ubuntu
python3 integration/linux_desktop.py /usr/lib/gosync/gosync
# In a private multicast namespace with the fixture hostname Atlas
python3 integration/peer_lifetime.py /usr/lib/gosync/gosync --fresh-tray
```

Physical Ubuntu and Mac handoff, macOS tray and LaunchAgent checks, and the Mac walkthrough variants remain open. These guest runs do not establish native macOS or physical hardware behavior.

## Upgrade and rollback

The pre-role build `6b206f4` accepted new Open LAN data and served a current terminal without changing owners. Its completed copy did not authorize an unconfirmed exit. After the receiving host upgraded, retrying from disk obtained a valid proof using the same device identity and no second GET.

Both `6b206f4` and `bed6d1c` fixtures passed stopped-profile upgrade, history, permissions and rollback. Both restored binaries resumed a paused 8 MiB file at 4 MiB. An initial restore into an entirely new directory correctly produced **Needs folder** on the version with drive checks. The test now backs up every newer file before restoring the stopped data in place and compares hashes throughout. It also checks that a status probe preserves existing host options and creates no new ones. An existing permanent pair synchronized a later edit after rollback in each trial.

Run `make check-peer` from a full checkout. To reuse actual matching builds, set `PEER_BINARY` to the new CLI, `PREVIOUS_BINARY` to the CLI from `6b206f4` and `BASELINE_BINARY` to the CLI from `bed6d1c`. The [restore notes](../INSTALLING.md#updating-an-existing-installation) cover the drive identity requirement.

## Source fixtures

`docs/demo/swarm.sh python3 -u integration/peer_sources.py /path/to/gosync` starts an isolated LAN with a loopback DHT and original fixture data. The send-only terminal resolved a private catalog result, selected a local file in the picker, pasted a magnet without a display name and pasted the bare 40-digit hash separately. A nonexistent path created no job. Each successful case required a holder proof and a clean terminal exit. The HTTP fixture was fetched once. Tests for direct URLs also run in both two-day trials.

The receiver had DHT disabled, received 30 nested tracks through GoSync on each swarm trial and matched the fixture byte for byte. With one track removed, the album became **Removed locally** and the exit check rejected it until the same track returned. A separate race test exercised truncation, same-name replacement, a missing 75th file and full checks before re-offering a retained directory. Idle scans advance through at most 64 files per healthy job each cycle. Confirmation checks every member.

## Simultaneous closes

Two temporary terminals with one stalled download could previously close together and skip the final warning. On build `e6bf0ef` both windows exited when sent Ctrl+C together. With the fix, all twelve simultaneous trials (six pairs and six trios) retained exactly one terminal with **Keep running** selected. The remaining terminal could dismiss the warning, finish the job and exit normally. Each connection has a private lease. When deciding which exit requires a check, the host excludes leases that have already requested a detach.

The repeatable three-terminal test is in `integration/peer_roles.py`. The race suite `go test -race ./internal/peerprofile ./internal/control ./internal/downloads ./cmd/server` passed, including competing leases, promotion, duplicate release and unknown lease IDs.

## Guide and deployment checks

The production Compose and fixed-address examples both accept `GOSYNC_FANOUT`. The eight Compose scenarios passed again on Ubuntu ARM64 with a single preferred child. The default stays at two. The [physical test procedure](../demo/ROLE_LAB.md) covers the laptop, NAS, Plex, a returning desktop and a new service.

The guide has 209 shared and 55 Linux recordings from 96 × 28 terminals and a separate Ubuntu ARM64 desktop guest. Each recording has a still. The recordings use build `3b2aa32` except [the final terminal check](../walkthroughs/startup.md#a27), recorded again with `72d0572` to show read-only listing after exit. This includes new send-only, service promotion, handoff, exit, local removal and resumed delivery sequences. The terminal GIFs measure 904 × 664. The inventory has 271 topics. 211 are verified, 53 have their Ubuntu variant and seven require only a Mac. All 60 macOS variants remain open.

`make guide` checked the 264 recordings, step sequences, local links, eight generator tests and 443 controls across 68 files. The media ZIP and desktop text export each passed `scripts/test-offline-guide.py` under WebKitGTK 4.1 on Ubuntu. The checks cover search, keyboard navigation, history, wide and narrow layouts, local requests and media playback where included. Reviewed screenshots at 1260 × 970 and 390 × 820.

## Read-only inspection after exit

An extra step in the five-guest run exposed a regression on `3b2aa32`. Looking up a completed file with `gosync downloads list` after the final terminal closed brought up an automatic receiver. This laptop accepted the NAS's next file. The fresh-profile regression test also failed on this revision.

Both list commands now require a live peer. Tested a fresh profile, explicit profile, live terminal, polling through shutdown, deliberate stop and attached service in `integration/peer_startup.py`. Both variants of `integration/peer_roles.py` now run both inspections after closing the terminal and verify that the source remains offline. The startup, role and server race tests passed. Scripts relying on the old side effect can explicitly start a receiver with `gosync --service`.

## Five Ubuntu machines · 72d0572

Repeated the [hardware procedure](../demo/ROLE_LAB.md) in five separate Ubuntu ARM64 KVM guests. The laptop here was a Linux PTY, the receiver volume was a temporary mount and the network was a private virtual Ethernet segment. The two days were simulated by actual process exits, restarts and a wait past the discovery window. This does not cover physical NICs, real disk removal, overnight sleep or macOS.

Installed the matching .deb on all five guests and used the production Compose service on Plex. The package and the image reported the same commit. Built the image from the clean commit with `docker compose -f deploy/compose.downloads.yaml build --build-arg GOSYNC_COMMIT="$(git rev-parse HEAD)"`, exported it with `docker image save` and loaded it into the offline Plex guest. Ran `docker compose -f deploy/compose.downloads.yaml up -d --no-build` with a fresh project and disjoint bind mounts for each trial. The test switch blocked all direct laptop ↔ Plex frames. Verified the link to NAS from each side. Used mDNS, a preferred fanout of one and separate test profiles.

| Check | Open LAN | Named LAN |
| --- | --- | --- |
| First hold, out of 24 MiB | NAS 8 MiB and Plex 8 MiB via NAS | NAS 8 MiB and Plex 7 MiB via NAS |
| Pause Plex, finish on NAS | 1 verified, 1 pending | 1 verified, 1 pending |
| Unmount and restore NAS volume | Unavailable, warning, new proof | Unavailable, warning, new proof |
| Exit, list jobs and destinations, move only laptop file | Remained stopped | Remained stopped |
| Restart NAS with same ID and resume Plex | Both complete | Both complete |
| Late service with original identity | Recovered both missed files | Recovered both missed files |
| Extra service | No archive, both subsequent files | Wrong phrase, no files |
| Reopen laptop and start a job on Desktop | No intake or restored file | No intake or restored file |
| Start another job on laptop, drop Plex link at 8 MiB | Others reached 16 MiB, Plex caught up | Others reached 16 MiB, Plex caught up |

Both trials finished with four GETs for four distinct jobs. Every expected publication had the matching job ID, filename, 25,165,824 bytes and fixture SHA-256 `206320acc7e9ae70b2e614a2a98ef92a9aa6b3b21cb0aa378c5c16c1a4b0e993`. The last terminal stopped without a deliberate stop marker.
