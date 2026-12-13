# Four GoSync workflows under test

**12–13 December 2026** · [Latest candidate and hardware status](OVERNIGHT.md) · [Baseline measurements](current-scenarios.json) · [Earlier measurements](four-scenarios.json) · [Repeat the tests](../LAN_TESTING.md) · [Peer roles and rollback](PEER_ROLES.md)

All four workflows passed on Linux using disposable machines, generated files and isolated networks. Native macOS qualification remains open. The two longer reconnect trials ended early. Neither established an eight-hour or next-day result.

| Workflow | What the trial established | What remains |
| --- | --- | --- |
| [Download here](../walkthroughs/startup.md#a32) | A single terminal resolved a magnet, resumed a partial job and left 30 correct files on disk. | Native Mac startup, privacy prompts and interruptions. Public index availability varies. |
| [Keep a copy elsewhere](../walkthroughs/startup.md#a33) | The receiver verified bytes before the origin finished. Plex saw only complete files. Deleting a laptop copy left the server copy intact. | Repeat on a physical Mac and Ubuntu LAN with an isolated library. |
| [Develop on both computers](../PROJECTS.md) | Changes and intentional deletions moved both ways. A conflicting edit could be recovered. | Repeat on APFS and Ubuntu. |
| [Recover independently](../RECOVERY.md) | A protected encrypted copy restored a tested project without the original peers or database. A fresh second replica passed the same checks. | Validate production capacity, offsite storage, retention and notification delivery against an approved policy. |

## Linux baseline · `22c1306`

The [baseline measurements](current-scenarios.json) identify the application as `22c13065807f3eae959a5bd94eb5647fa58db0c1`. All four Linux workflows passed again after the inbox and discovery fixes. The tests used fresh invitation groups or Named LANs with random phrases. The development binaries remain unpublished.

1. **Download locally.** Search, the optional tour, an interrupted magnet, reopening and a real three-minute metadata timeout followed by retry all passed. The original job resumed and 30 files matched the generated source.
2. **Send a copy.** An ARM64 terminal and an emulated x86-64 Ubuntu receiver discovered each other in either startup order on separate Linux kernels. The receiver used the shipped Compose file and four directory binds. With 3 MiB verified on each side, Plex saw no partial movie. After the receiver was killed and restarted, Plex indexed one finished movie. An episode went to the other library. Both SHA-256 digests still matched and neither deleted local copy returned on the next reconnect. The internal Docker network test also passed. These were immediate reconnects.
3. **Continue a project.** Eight checks passed with mDNS and the same eight passed with explicit addresses. They included offline edits, a deletion, recovery of the conflicting version and compilation of both projects on case-sensitive and case-insensitive ext4.
4. **Restore a backup.** Four guests exercised loss of both original replicas. The encrypted backup held ten files, including a 256 MiB payload. The first clean guest passed at 10.431 seconds and both passed at 40.427 seconds. A wrong key and an interrupted extraction left the final path available. A missed backup, missing medium and damaged archive each returned exit status 1.

### Regressions checked in this build

- An origin blocked on a revoked folder could save `/tmp` and `/private/tmp` as different destinations and fail to restart. `e4cace7` records the validated inbox path and keeps the directory identity. It accepts the older spelling only for an unpublished, unpinned default on the originating device. The [storage checks](../LAN_TESTING.md#storage-and-blocked-downloads) confirmed zero requests before correction and one request for two correct copies afterwards. Replacement directories, arbitrary symlinks, traversal and changed records were rejected.
- A Linux filesystem with real `/tmp` and `/var` aliases and a test-only Go overlay selecting Darwin path handling reproduced both failures on `bf4fbda`. Six runs passed on the corrected code. Darwin test binaries also compiled for both CPU architectures. A subsequent native Mac run checked the alias fix. Project handoff on APFS remains open.
- `1d4f132` requires explicit storage test profiles, checks the invitation identities and refuses unexpected services. The five storage guard tests also passed with Python assertions disabled. `896ff47` prepares the Plex receiver on loopback and sends the disposable phrase through standard input. The 16 storage and source checks passed. An early test sometimes moved the cursor while the peer tree was still changing. `96265ad` waits for both connections and checks each selected peer against its folder. Four consecutive runs passed. The [storage script](../../integration/check-storage.sh) at `473efca` repeated the checks on Linux with the packaged CLI.
- Discovery listed an endpoint at the exact instant TLS allowed its pin to be renewed. `22c1306` aligns both checks. Twenty race-detector runs covered the two-minute address expiry, 24-hour reservation, 30-day service retention and archive age limits with controlled clocks. The archive checks passed exactly at the limit and failed one nanosecond later.
- All six CLI ZIPs, both Ubuntu desktop packages and the offline guide matched repeat builds byte for byte. Both Linux architectures passed 15 GTK dashboard tests each. The x86-64 package upgraded from `e386395`. Its installed CLI and tray both reported the full build ID. The earlier test package with missing revision information was discarded.

**Mac evidence.** A separate report for `99e33ac` confirmed the live menu-bar tray and private transfers between a Mac and Linux. Packaged `bb551c2` later passed the [four AppKit actions and window-close check](../../scripts/test-macos-windows.m), tray and blocked restart across the two inbox spellings. Private hardware discovery and transfer used a test-only interface overlay. See the [latest release checks](OVERNIGHT.md#packaging-and-coverage-limits) for the scope and remaining native work.

## Earlier qualification · `e386395`

The four sections below describe the [earlier measurements](four-scenarios.json) for `e38639543fc1729063a37f3933f414b93632cef5`. The separate `f9f2b7f` reconnect is identified where it appears. The longer recovery drill, full qualification counts and walkthrough replays apply to this earlier round.

### 1. Download a torrent with no receiver

The [solo procedure](../LAN_TESTING.md#solo-torrent-on-a-native-terminal) ran from a new profile on Linux, including an ext4 volume with case-insensitive lookup. Search had focus, the save location was visible and **F1** opened the optional tour. A title search returned a generated catalog entry and made one request for the selected file.

The test killed the terminal after the magnet had verified a prefix. Reopening showed one paused job. Resuming it preserved the hash and all 30 files matched the private seeder after exit. A separate bare hash timed out after three minutes with no metadata. **Retry** completed that same job after the seeder started answering. The temporary host stopped. All torrent content, catalog results and hardware names in this trial were fixtures. No public swarm or live search provider was needed.

### 2. Download once and send copies as chunks arrive

A native Linux origin and an Ubuntu Docker receiver discovered each other over mDNS in both startup orders. The receiver used [the supplied Compose configuration](../../deploy/compose.plex.yaml) with host networking and four host-directory binds. An unclaimed Plex Media Server had read-only binds for the test libraries and only a loopback network. The ARM64 origin worked with ARM64 and emulated x86-64 Linux servers.

The origin chose **Movies** using **Ctrl+P**. Each machine had verified at least 1 MiB before the transfer was paused. A full Plex scan found no partial item. The receiver survived a hard stop, resumed under the same identity and signed a delivery receipt. The Plex filesystem watcher picked up exactly one completed item. The laptop and server hashes matched the generated source. The next download used **TV Shows** and passed the same scan and integrity checks.

The two reconnect checks ended early. The origin stayed closed for **5 h 00 min 53 s** on the two Ubuntu guests (`e386395`) and **5 h 52 min 34 s** on the internal Docker network (`f9f2b7f`). **Neither trial reached eight hours or crossed local midnight.** The receivers and scanners stayed up during the wait. Immediately before returning, each disposable receiver restarted once to switch to a private Named LAN. This checks reconnection to the same identity after a restart. It does not establish uninterrupted service across the original interval.

Both origins rediscovered their receivers and delivered a new episode. An immediate status assertion on exit ran too early. On a further private reconnect, the bounded shutdown check passed, both server SHA-256 digests matched, and neither local file came back. The first test controller had also been interrupted during the wait. Container identities and retained bytes were rechecked before continuing.

Additional failures and recovery paths were checked separately.

- An unauthorized origin could not select a library. A missing bind, a different volume under the same path and a conflicting filename preserved existing data. On Ubuntu the user selected a removable destination in the UI, then unmounted it. **Needs folder** retained 24 MiB in the inbox. After the same drive returned, **r** published the file and cleared staging with only one upstream request.
- On two installed Ubuntu desktops, quitting both trays and terminals at 8 MiB left the services running. Both reached 16 MiB before reopening. In the reverse trial one link went down at 8 MiB while the origin reached 16 MiB. On reconnect both finished with the same 24 MiB and SHA-256. The same checks passed across an upgrade from `f9f2b7f`. A full service restart preserved both jobs, device identities and files.
- In three ten-process tests, invitations, Open LAN and Named LAN each produced 20 correct copies from two upstream requests despite losing a relay. The relay caught up after restart. **Open LAN admits new devices on that network.** Choose a strong shared phrase or [invitation-only access](../DOWNLOADS.md#invitation-only-groups) where membership matters.

### 3. Hand off active development

[The project trial](../LAN_TESTING.md#private-project-handoff) used two separately booted machines, individual certificates, one case-sensitive volume and one case-insensitive volume. Both discovery and explicit-address runs passed. The peers compiled and tested the same Go and TypeScript fixtures after handoffs. The compilers and Node runtime were used to test example projects only.

A Go edit made while the other machine was down caught up after restart. The TypeScript change and deletion went back the other way. Atomic saves, the executable bit, exclusions for local secrets, dependencies and build output, recovery of a deleted file and conflicting offline changes all passed. Two spellings of the same filename raised a visible collision. Both originals survived and distinct names allowed synchronization to resume.

### 4. Recover after losing the group

The [operating example](../RECOVERY.md#plan-for-an-outage) proposes a four-hour data loss limit, two hours to recover, hourly protection and an overdue warning after 75 minutes. These are example targets. The following measurements apply to this lab and this dataset.

Each run used ten files including a 256 MiB payload. The archive was encrypted to a public age recipient. The original group stopped. Recovery checked the separately held digest, then tested every file hash and mode and ran both application test suites. The new group used a fresh authority, machine identities and folder ID.

| Starting point | Recovery point age | First passing machine | Both passing |
| --- | ---: | ---: | ---: |
| Two prebooted, empty guests | 10.371 s | 10.207 s | 39.656 s |
| Unbooted replacement guests, separate key and secondary archive | 4521.429 s | 61.757 s | 90.404 s |

In the first run a deletion had already reached both originals. Missing storage, a damaged archive and a simulated overdue point each produced exit status 1. The wrong key failed. Killing recovery during extraction left the final name free for retry. A separate ARM64 archive was read successfully on x86-64, including all paths, file modes and hashes.

In the second run the primary archive drive was unmounted and both previous machines were powered off. At 4467.438 seconds the 75-minute check passed. At 4521.429 seconds, still without another backup, it returned 1. The secondary copy still met the example four-hour limit. Its SHA-256 matched the separately recorded receipt. The timer included checking that fallback, first boot of two new guests from staged Ubuntu images, provisioning, moving the encrypted data, mounting and unmounting the offline key, restoration and testing. The guests were ready for provisioning after 48.669 seconds. The key used for restoration was removed from temporary memory-backed storage. Both replicas passed a final stopped-state check.

The same read-only backup remained available for two more checks. Its independently computed SHA-256 still matched at each check. After two hours the 75-minute and two-hour checks returned 1, while the four-hour check still passed. At 4 hours and 22.377 seconds the four-hour check also returned 1. All three age checks now failed even with an intact file. The age came from the original receipt throughout. No clock changes were needed. Passing a hash check alone cannot establish that a backup is recent enough.

**Work continued after recovery.** With the first replacement offline, the second changed Go and TypeScript files and the handoff note, then deleted one file. On reconnect both passed their tests. The busy replica refused backup. Once stopped, it encrypted a new generation to a different key and then rejoined. With all four project machines off, the x86-64 recovery guest restored both generations using the matching keys. Every path, mode and hash matched its receipt. Each attempt with the other key returned 1 and left no output. The deleted file appeared only in the older restore.

The read-only volumes, unmounted key drive and separate virtual networks were local simulations of independent storage. They share a physical host. `backup check` supplies a one-shot signal. Production scheduling, immutable offsite retention and external alerts were outside this trial.

### Failures found and corrected

| Failure | Correction and repeat check |
| --- | --- |
| A case alias or bind of a subdirectory could expose private state through a shared tree. | `8fec443` checks filesystem identities, existing parents and nested mounts. Setup and startup rejected the aliases. Independent library binds still worked. |
| A nearly full key drive could show an incomplete pair. | `75d7941` stages and flushes the private directory before publication. With 4 KiB available, no final pair appeared. Expanding the volume allowed a retry. Reusing that path failed safely. |
| Status could report a stopped host between socket closure and the last checkpoint. | `e386395` waits for the state lock on read-only checks. Thirty held-lock checks and twenty service stops passed. Stale sockets still allowed startup. |
| The Ubuntu archive included the time of packaging. | The commit epoch produced identical archive hashes in two clean builds. `df8103a` sets this default. Installed files and modes were unchanged. |
| A clean x86-64 build omitted 42 third-party notices that were present on ARM64. Other notices used a different spelling or capitalization. | The collector in `cd0016a` uses selected modules with source checksums, extracts them through Go and includes alternate names. All six ZIPs and both Ubuntu packages now carry the same 169 notices, including the Go license and patent notice. The executable bytes were unchanged. |

### Environment and regression coverage

- Ubuntu 24.04.4 ARM64, kernel `6.17.0-1029-nvidia`, Go 1.25.5. Guests ran Ubuntu 24.04.5 and kernel `6.8.0-147-generic`. QEMU 8.2.2 used KVM for ARM64 and CPU emulation for x86-64. Docker Engine 29.2.1, Compose 5.0.2, Plex 1.43.6.11212-fa660d0cd, TypeScript 5.9.3 and Node 22.20.0.
- `make qualification` reported 183 passes. `make check-peer` reported 64 with the extracted CLI. The race detector, desktop vet, module verification, installer and version checks passed on Linux. The macOS-only installer check was skipped.
- All six CLI ZIPs and the offline guide matched a second clean build. Both Ubuntu desktop packages matched repeat builds, installed cleanly and included the corresponding CLI byte for byte. ARM64 also upgraded from the previous package. The x86-64 guest ran the installed tray on a private display. Both Linux service architectures ran. Mac and Windows CLI archives were cross-built. No native Mac or Windows runtime or signed release is claimed.
- The guide covers 475 actions in 283 topics with 276 GIFs, stills and text steps. All 221 shared walkthroughs and 55 Ubuntu desktop walkthroughs passed on the packaged executables. An independent comparison found only generated IDs and ports in 34 command sequences, plus the two receivers exchanging roles in relay example C31. All instructions and outcomes matched after accounting for those values. The full and text-only guides passed WebKitGTK checks. All 15 GTK dashboard checks passed on ARM64 and emulated x86-64. [Sixty Mac recordings](../demo/MACOS.md) still need native capture and review, including tray attachment and detachment.
