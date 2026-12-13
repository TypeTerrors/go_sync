# Automatic download peers

Tested on Linux ARM64 on 12 December 2026 with the application at `f354ba0` and late-arrival tests at `13af6ba`. See [how to start](../DOWNLOADS.md#connect-your-computers), [automatic discovery](../walkthroughs/startup.md#a23) and [the shared phrase](../walkthroughs/startup.md#a24).

## What passed

| Scenario | Observation |
| --- | --- |
| Ten peers per run | Open LAN, Named LAN and an invitation group each started two concurrent downloads. Every host verified three chunks of each file before the source finished. A relay stopped, the other nine finished, then the restarted relay caught up. All 60 files matched their source digests across the three runs. Six upstream requests in total. |
| Compatible versions | Five hosts in each automatic run used a different release label built from the same protocol implementation. Separately, an actual `bed6d1c` invitation-group relay forwarded a download in each direction. This older binary needs its original group. |
| Real mDNS across two isolated links | Three Linux network namespaces had different IP addresses and hostnames. Only the middle host could reach both ends. The last receiver started offline, joined, lost its link during receipt and resumed with a new IP in 1.7 seconds on the recorded run. Both directions used a single upstream GET each. Each of the six copies matched. |
| Startup and controls | Fresh profiles went straight to Search. The Linux tray started the peer with no dialog. Activity and the terminal saw the same download and process. Closing both interfaces left the transfer running. Concurrent launches converged on one host. Explicit stop persisted. |
| Isolation | Identical hostnames had distinct device keys. A different phrase, an invitation group, a local-only host and a host without discovery received no unrelated jobs. Manual waited for approval. Off received nothing. Open history stayed private when the device changed to Named LAN. |
| Invalid identities and settings | Tests rejected mismatched keys, wrong protocol and mode, off-link candidates, reflected proofs and incorrect phrases. A conflicting startup could not overwrite saved membership. A damaged key file stopped launch. Hidden input stayed out of the terminal capture, detached process arguments, status and logs. |
| Peers arriving later | Each source downloaded successfully while alone. After the discovery window expired, a new Open LAN peer received only the next download. A Named LAN peer with the matching phrase caught up on the completed job. |
| Magnets and hashes | On a private test swarm, the terminal resolved a magnet and bare hash. A separate job timed out after three minutes without metadata, then completed after retry. All 30 files matched the fixture on both devices in each run. DHT was disabled on the receiver. |
| Storage and recovery | Interrupted moves resumed. A full destination left a verified file in the inbox for retry. A stale destination was rejected before fetching. Upgrade and rollback each resumed an interrupted download at 4 MiB of 8 MiB. |
| Existing folder workflows | The Docker suite passed 58 smoke, 14 startup, 87 session, 13 operations and 11 fault checks. All ten origins in the folder mesh propagated growing data before completion. A stopped relay rejoined. All 22 terminal checks passed. |

**Limits.** Open LAN verifies possession of the advertised device key. It allows a new device to join without owner approval. Use Named LAN with a strong secret or provision individual invitations when membership matters. These tests used isolated Linux networks, local fixture files, a virtual display and a private D-Bus session. The retry time is one observation. [Native macOS and physical Mac–Ubuntu tests](../demo/MACOS.md) remain open for this change.

## Repeat on Linux

Use a full checkout and the [recording environment](../demo/README.md#recording-environment). Run from the repository root. The scripts use disposable profiles and Linux user, mount and network namespaces. Run the multicast tests through the isolation wrapper to prevent discovery on a shared LAN.

```sh
go test -count=1 -race ./...
CGO_ENABLED=1 go test -count=1 -race -tags desktop ./internal/desktop/... ./cmd/tray
go vet ./...
go vet -tags desktop ./...
docs/demo/isolated.sh env GOSYNC_TEST_MDNS=1 go test ./cmd/server \
  -run '^TestDownloads(Automatic)?LAN$' -count=1 -v -timeout 6m
make check-peer
make check-guides
```

For the wider folder suite, run `make qualification` with Docker Compose installed and `python3 integration/tui.py` for the terminal. For the private swarm and retry checks, use the [recording commands](../demo/README.md#capture-the-terminal) in a disposable checkout. They update the walkthrough files.

For the GTK check use a disposable Linux desktop with [native dependencies](../DESKTOP_DEPENDENCIES.md), Xvfb, xauth, xwininfo, dbus-run-session and a Python environment with PyGObject and pyte. This exercises a real tray and Activity window in a virtual display.

```sh
work=$(mktemp -d)
go build -o "$work/gosync" ./cmd/server
go build -tags desktop -o "$work/gosync-desktop" ./cmd/tray
docs/demo/isolated.sh xvfb-run -a dbus-run-session -- \
  python3 integration/peer_lifetime.py "$work/gosync" --fresh-tray
```
