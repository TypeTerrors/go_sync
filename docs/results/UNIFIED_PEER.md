# One peer for downloads, mirroring and desktop controls

On 12 December 2026 two independent Ubuntu desktops started a download, closed
both interfaces and kept mirroring. Each device had the same job when its
terminal reopened. The source made **one HTTP request**. Both devices
verified the same 24 MiB file. Reversing the roles and interrupting the
receiver’s network link gave the same result.

These are development checks on Linux ARM64 with Go 1.25.5. The Ubuntu
desktops were **virtual machines**. Mac desktop and physical LAN checks are
still open. Use the build ID and checksums beside the development archives
to identify the exact binaries tested.

[Try it](../DOWNLOADS.md#start-here) · [See the steps](../walkthroughs/startup.md#a01) · [Choose a final location](../DOWNLOADS.md#receiving-and-final-locations)

## Installed Ubuntu desktops

Two Ubuntu 24.04 KVM guests ran separate installed packages, GTK, a real
indicator menu, GNOME Terminal and independent user service managers.
An isolated virtual Ethernet segment carried discovery and peer traffic.
The HTTP fixture listened on the source’s loopback interface. Neither
device needed a permanent sync folder or a manually entered peer address.

| Test | Observed result |
| --- | --- |
| Reopen a live job, both directions | At 8 MiB both peers had verified chunks. After closing both terminals and trays each advanced to 16 MiB. Activity reopened the same job with the original device IDs and PIDs. Both published at 24 MiB. |
| Disconnect the receiver at 8 MiB | The link lost carrier and the peer went offline. The source advanced to 16 MiB while the receiver stayed at 8 MiB. Reconnecting let it catch up without a new download. |
| Automatic filing | The source selected an approved location during receipt and saved the choice. A later job reached that folder without another selection. The sender could see the destination label, never the receiver’s directory tree. |
| Virtual USB drive removed | After 8 MiB the test unmounted and disconnected the final volume. The 24 MiB copy remained in private inbox storage with **Needs folder**. Reconnecting the original volume and retrying published the correct digest with one upstream request. |
| Installed upgrade | On each guest, stopping the host and updating to `214402b` preserved seven earlier copies, their hashes, policy, pairing and history. The source’s saved location remained effective. |
| History and folder sessions | With several jobs, selecting the receiving device showed **Pause**, **Request move** and **Jobs**. Both **Transfer Manager** and **Send a Folder** opened the intended terminal and profile. Another file arrived after Quit Tray. The existing user service state was unchanged. |

In a separate Ubuntu guest, ending the entire test login stopped its user
manager. Starting a new session with only **Show GoSync in the tray at login**
did not wake the stopped downloads peer. With only **Start peer at login**
the peer ran without the tray. Removing the service kept the identity and
preferences. See [Ubuntu reproduction steps](../demo/UBUNTU.md) and
[what stays running](../INSTALLING.md#what-stays-running).

## Automated checks

| Environment | What passed |
| --- | --- |
| Go and terminal tests | Race tests, vet, 12 competing launches with one host, stopped and conflicting selections, one profile across interfaces, and clean signal exits. Typed queries survived incoming transfers at 96 × 28 and 80 × 24. The selected copy retained its actions at 72 through 120 columns. |
| Isolated peer processes | Automatic, Manual and Off, Bubbles folder picker, sender permissions, scoped destination choices, correction before the first GET, receiver overrides, and confirmation before a completed local move. A pre-destination relay forwarded chunks in both directions before the source finished. |
| Storage faults | Killing a cross-volume move and restarting recovered the file and served a late joiner. With 9 MiB occupied on a 12 MiB filesystem an 8 MiB job stayed recoverable in the inbox. A local retry published the correct bytes. |
| Stopped copies of `bed6d1c` profiles | Upgrading and separately restoring the old build each resumed a paused 8 MiB download at byte 4,194,304. Two authenticated permanent workspaces retained their history and synchronized another edit after rollback. Copies created under the new build were preserved separately. |
| Private multicast network | Ten processes discovered each other. Two simultaneous origins produced twenty verified copies from two upstream GETs. Every device verified at least three chunks before EOF. Nine finished with one relay stopped and it caught up after restart. |
| Docker networks | Smoke, startup, managed operations, a ten-node mesh with every origin, relay recovery and 14 fault checks including 60 rotating writes. Integration tests also checked the folder-session lifecycle. Test images have unique project tags. |
| Private Ubuntu display | Desktop race tests and vet, 15 GTK tests, native folder approval and the [terminal and tray lifetime exercise](PEER_LIFETIME.md) in both directions and solo. |
| Local search and magnet fixtures | All seven built-in source switches, a local search feed, pasted magnet and bare hash, metadata retrieval and mirroring. This does not establish availability of any public index or swarm. |

## Walkthrough coverage

The [guide](../walkthroughs/README.md) has **247 recordings**, each with
a matching still, keyboard or menu steps, build information and an observed
result. There are 192 shared terminal or shell recordings and 55 native
Ubuntu recordings. Of 254 task topics, 194 have every required variant,
53 have an Ubuntu recording awaiting its Mac counterpart and seven are
Mac-only. The 60 outstanding Mac variants are listed by
`python3 docs/demo/controls.py --strict-native`. That gate remains open.

The guide audit checks 428 inputs, flags, labels and actions, plus the
recording manifest, actual GIF frames, timing, stills, links and guide
generation. The [offline guide](../INSTALLING.md#read-the-guide-offline)
was opened in WebKitGTK at desktop and phone widths. The text copy in the
desktop package works without downloading the separate animations.

## Repeat on Linux

Start with the [recording environment](../demo/README.md#recording-environment)
and a full checkout. The peer tests use Linux user, mount and network
namespaces with iproute2. The wider qualification suite requires Docker
Compose and the desktop build needs the [native dependencies](../DESKTOP_DEPENDENCIES.md).

```sh
make check-peer
make check-guides
make qualification
CGO_ENABLED=1 go test -race -tags desktop ./internal/desktop/... ./cmd/tray
go vet -tags desktop ./...
python3 integration/tui.py
docs/demo/isolated.sh env GOSYNC_TEST_MDNS=1 go test ./cmd/server \
    -run '^TestDownloadsLAN$' -count=1 -v -timeout=5m
make dist
make desktop
make guide
```

`make check-peer` builds the current CLI and extracts the old source from
Git into a temporary directory. To test an extracted package instead, set
`PEER_BINARY` to its CLI. In a shallow checkout also set `BASELINE_BINARY`
to a local CLI built from `bed6d1c`. Set `GUIDE_PYTHON` to the environment’s
Python interpreter if it is not active. Run the installed tests only on
[disposable Ubuntu accounts](../demo/UBUNTU.md#repeat-the-first-download-on-two-installed-desktops).
The test for native folder transfers requires a logged-in user service manager.

```sh
python3 integration/linux_terminal.py --bundle /usr/lib/gosync
```

## Outstanding native checks

Follow the [Mac procedure](../demo/MACOS.md) for the AppKit build, signed
app handling, Terminal launch, permissions, login, logout, pairing and actual
Mac menu recordings. Repeat the two-way transfer with a physical Mac and
Ubuntu machine, a physical LAN interruption and a removable drive.
Cross-compiled CLI binaries provide no evidence of desktop interaction.
This run measured correctness, without a physical throughput benchmark.
