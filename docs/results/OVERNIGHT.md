# GoSync release checks · 13 December 2026

**Linux passed the four private workflows below.** The next hardware check needs a Mac and a Linux receiver on an isolated LAN, both using stock binaries. Start with [interface selection](../DOWNLOADS.md#keep-a-private-group-on-one-interface) and [terminal attachment](../demo/MACOS.md#check-a-terminal-attached-to-a-private-service). Then run the [native origin and Docker receiver trial](../LAN_TESTING.md#native-origin-and-ubuntu-receiver).

The candidate is `2a91d910387ef525d2900da1da4470dde9d859b4` on `feature/cascade-downloads`. Later test and documentation commits use the same application code. The [measurements and SHA-256 values](overnight.json) identify the 11 local development packages. The trials used synthetic projects, a private torrent fixture, temporary profiles and unclaimed Plex with read-only test libraries. No external index, production media server, backup account or notification service was required. The [earlier report](FOUR_SCENARIOS.md) covers the baseline.

## 1. Download a torrent here

A local-only terminal initially showed the wrong sharing status. Pasting a paused job's magnet again could show a queue entry and the paused transfer at once. `ed058d0` loads the host policy on startup and focuses the existing transfer. The user still chooses when to resume.

The [packaged recovery check](../LAN_TESTING.md#solo-torrent-on-a-native-terminal) at `ed058d0` canceled setup without creating a group, chose local-only, rejected a malformed magnet and interrupted a valid torrent. The test damaged a staged piece and cached metadata, reopened the terminal with no arguments and pasted the same hash. One paused job remained. Explicit resume retrieved fresh metadata and all 30 files matched after exit. See the [resume walkthrough](../walkthroughs/startup.md#a35).

## 2. Send copies during a download

### Private interface selection

On a machine with multiple interfaces, changing multicast group membership alone still allowed a discovery reply on an excluded link when a second listener joined it. `b8f5e5b` adds `gosync peer interfaces` and the optional `--lan-interface NAME` for Named LAN. It binds multicast, listening and outbound peer connections to the chosen interface. The default remains unchanged. A fresh private profile takes a shared phrase with `--network -`. The phrase and certificate checks still apply.

The [Linux trial](../LAN_TESTING.md#private-interface-check-on-linux) gave the origin 14 eligible interfaces. A peer with the right phrase on another link and one with the wrong phrase on the selected link stayed disconnected. The test probed both the discovery replies and the TCP listener. Each successful run required a signed completion and two matching 8,388,925-byte files.

| Receiver at first restart | Elapsed to rediscovery, including service launch |
| --- | ---: |
| Candidate on private IPv4 | 1.138 s |
| Candidate on private IPv6 | 1.133 s |
| Earlier `22c1306` on IPv4 | 1.120 s |

These are individual lab observations. The earlier receiver then upgraded with its private identity and file intact. Loss of carrier and loss of just the selected address stopped the service. Restart refused the unusable interface even with 13 alternatives. After a new address was assigned on the selected link, restart and a new transfer with its own receipt passed.

On Linux the [terminal attachment check](../../integration/named_session.py) compared the UI's PID, device ID, address and interface with the running service. A plain launch attached twice. Normal exit and hangup left the same service running. A wrong phrase failed. A deliberate restart retained the device.

### Docker and library visibility

The [Docker trial](../LAN_TESTING.md#plex-delivery) passed on ARM64 at the candidate revision, including an upgrade from `22c1306`. The final upgrade run interrupted the older container after it verified at least 2 MiB. The candidate started in a different container with the same private identity, bind mounts, checkpoint and selected destination.

An ARM64 Ubuntu origin also sent both files to an emulated x86-64 Ubuntu Docker receiver on a separate guest. The first attempt at `b8f5e5b` exposed a timing problem with the private seeder. Starting the fixture before submission corrected the issue. The two-guest trial passed at that revision and again with both packaged endpoints at `2a91d91`. The final receiver retained at least 3 MiB on restart. The two environments generated different FFmpeg outputs. Each trial compared the bytes on both ends to its own original.

- With the origin first and then the receiver first, the devices discovered each other automatically. The receiver verified data before the origin finished.
- Plex indexed no partial items. Each video entered its library in one rename. SHA-256 and the signed receipt matched for both files.
- Removing each verified origin copy left both remote files intact. Neither file returned on reconnect. A same-name test preserved the original inode and contents and produced a verified numbered copy.
- Missing and replaced binds, grant revocation, a blocked download across restart and a full destination disk were exercised separately. A failed move left the verified inbox copy available for retry.

## 3. Continue a project on another machine

The [project handoff](../LAN_TESTING.md#private-project-handoff) at `ed058d0` passed all 11 checks twice, once with multicast discovery and once with explicit peer addresses. Two Ubuntu guests used case-sensitive and case-folded ext4. Both services were stopped for independent atomic Go and TypeScript saves that preserved length and modification time. Both applications built and passed their tests after reconnect.

Ignored files stayed local. A root-only exclusion allowed a nested source file. A malformed ignore rule blocked publication until corrected. Deletion, version restore and a filename case collision preserved the expected data. A second reconnect kept both conflicting edits with the same conflict ID. Restoring the alternate version made it available on both machines.

## 4. Restore independently

The old health check could report success if the recovery point expired or the archive disappeared or was replaced during hashing. `2a91d91` checks age again at completion and verifies that the path still refers to the same file generation. All three reproductions now exit with code 1. Controlled clocks covered the exact deadline, one nanosecond overdue and a backward clock change. Invalid offsets such as `+00:60` fail.

The [four-guest recovery drill](../LAN_TESTING.md#protected-recovery) used ten files including a 256 MiB payload. Both original services were stopped after a deletion propagated. The encrypted copy held 268,524,667 bytes. Recovery on a fresh pair with new credentials matched the manifest, permissions and application tests.

| Measurement | Observed |
| --- | ---: |
| Capture and copy to test storage | 2.503 s |
| First guest ready from restore start | 9.858 s |
| Both guests ready from restore start | 40.286 s |

The guests were already booted. Overdue, future-dated, missing and damaged copies produced four local failures, each with exit code 1. Missing and wrong keys failed. Flipping or truncating the final authentication tag prevented publication even when a new checksum was supplied. Killing extraction left a private staging directory. Retrying restored the full payload, and another attempt refused to replace it. No real scheduling, retention lock or alert delivery was tested.

## Packaging and coverage limits

- **Linux** ran the Go race suite across 19 packages with the automatic LAN matrix excluded. A separate Named LAN run verified 20 copies across ten hosts after a relay interruption. The boundary tests ran 20 times. Desktop vet and six desktop race packages passed. Both isolated GTK dashboards passed 15 tests each. The installer fixture passed 14 tests and skipped native macOS automation. All 16 simulated release tests passed.
- **Builds** used Go 1.25.5 for CLI and desktop and Go 1.25.14 for the Docker builder. All six CLI archives, the offline guide and ARM64 Debian package matched an independent rebuild from a Git bundle with empty caches. The x86-64 Debian package matched a second build in the emulated guest.
- **Docker** initially reproduced both archives only with cached layers. A clean rebuild revealed older timestamps on three parent directories of the CA file in the cached image. The two files inside the image matched byte for byte. Two independent [builds with the layer cache disabled](../RELEASING.md#rebuild-the-linux-receiver-archives) produced identical compressed archives for each architecture. The final images passed identity and invalid interface checks with networking disabled.
- **Upgrades** passed on ARM64 and emulated x86-64. Each [temporary dpkg database](../RELEASING.md#rehearse-an-ubuntu-upgrade) preserved the earlier invitation. Dependency installation and system triggers were excluded. In separate paired tests, upgrade and rollback each resumed at 4 MiB of 8 MiB. Authenticated project history and post-rollback edits passed.
- **Guides** include 278 checked GIFs and stills. WebKit exercised navigation and search in both the full and text-only guides. Sixty native macOS variants remain outstanding.
- **Mac** results were reported separately on packaged `bb551c2`. AppKit, the menu-bar tray and blocked download restart across `/tmp` and `/private/tmp` passed. A Mac and Linux workstation discovered each other in 1.264 s and again in 1.193 s after restart, with a signed receipt and matching 8,388,925 bytes. That discovery run used a test-only interface overlay. Stock hardware discovery, Mac-to-Plex, native solo recovery, attachment, the macOS installer check and APFS project handoff still need native verification. Windows CLI builds were cross-compiled only.
- **Elapsed time** remains bounded by the [earlier measurements](FOUR_SCENARIOS.md). The protected backup still matched its independent digest at four hours and 22.377 seconds and correctly failed the four-hour age limit. The earlier reconnects ran about five hours and five hours 52 minutes. **Eight hours and overnight reconnection remain unverified.**

### Follow-up on the Mac runner

The Apple Silicon build at `1da62e8` exposed nine tests that compared a published path against the spelling supplied by the test. For example, a completed move to `/private/var/folders/…` timed out waiting for `/var/folders/…`. The tests now supply the original path and derive the expected physical directory separately. The application still validates the folder and its stored directory identity. A host without a second volume can now report the same-volume collision check separately.

An isolated Linux filesystem reproduced all nine failures using the Darwin spelling rules and real `/var` and `/tmp` aliases inside the test root. After the correction, 16 checks passed with each of the two aliases and the physical directory. These checks include replacement directories, symlinks, denied reservations and a cross-volume move. The Linux simulation is separate from the native macOS workflow and the two-machine hardware trial.
