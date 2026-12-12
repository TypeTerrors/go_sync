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
