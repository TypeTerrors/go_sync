# Native LAN validation

`integration/lan.py` runs two or three native GoSync processes on real hosts.
It creates fresh private directories under each user's
`~/.local/state/gosync-lan/<run-id>/<peer>/`, provisions a unique folder identity
and mutual-TLS certificates, and stops its processes when the run ends. Test
files, state and logs remain available for inspection. Authentication uses your
existing SSH configuration/agent or a per-peer SSH control socket; passwords are
never accepted or stored by the harness. Python 3.8+ is required on each host,
and Go 1.25.1+ on the controller to build the Linux/macOS binaries.

Copy `integration/lan.inventory.example.json` outside the repository and replace
the documentation addresses with your actual LAN addresses. The entry without
`ssh` runs locally. A remote entry can optionally set `control` to that target's
already-authenticated SSH control socket. Do not reuse one target's socket for
another target. SSH host-key checking stays enabled.

```sh
python3 integration/lan.py --inventory /private/path/lan.json
```

The default test uses mDNS discovery, mutual TLS and TCP port 54171. The hosts
need multicast discovery and that TCP port reachable on the LAN. Choose another
unused port with `--port`. For a network without multicast, repeat with
`--explicit-peers`; that result is reported separately from mDNS validation.
The runner does not modify firewalls or install a background service.

The workload includes edits from every host, a 64 MiB binary transfer (adjustable
with `--size-mib`), an in-place binary patch, a 32 MiB growing file from every
host, completion verification, a project-directory move, offline deletion and
restart, simultaneous offline edits, conflict resolution and final whole-tree
hash/mode equality. Transfer timings include native file generation, SSH control
polling and hash verification, so they are end-to-end observations, not raw link
throughput. Logs and the full report are saved in the printed private controller
directory, together with the temporary test credentials. Archive only the report
and logs when sharing evidence, not its private keys.

## Two-host Linux LAN result

On 2026-11-21, an ARM64 DGX Spark and an x86-64 Linux host passed all 20
checks over their directly connected wired LAN. Both used native processes,
mDNS and mutual TLS. The 64 MiB static transfer sent exactly 64 MiB of application
payload and converged in 4.244 seconds including the controller's validation.
Each host's 32 MiB growing transfer reached its peer while its writer was active.
All test processes stopped afterward. A sanitized report is retained in
`results/native-lan-two-peer.json`; host addresses and home paths are omitted.

This establishes a two-machine Linux LAN result. Mac-to-Linux and three-machine
LAN behavior are not yet validated. The separate
[native Mac desktop checks](results/native-macos-desktop.json) use two loopback
mutual-TLS peers with explicit addresses, so they do not establish physical-LAN or
mDNS behavior. To add a Mac, add an inventory entry with its
LAN address and SSH target, or run this controller locally on the Mac and make
the two Linux entries remote. Use Python 3 and working SSH access on each
host. The runner builds the appropriate Darwin ARM64/amd64 binary automatically.

## Plex delivery

Use an unprivileged test account with Docker Engine and Compose on Linux, FFmpeg, Go and the [terminal test dependencies](demo/session-requirements.txt). Use a static Linux CLI and matching local receiver image. Load the Ubuntu and official Plex base images ahead of time and choose a trusted digest for Plex. The tests never pull images. Run from a checkout of the same revision.

```sh
cli=/path/to/GoSync/gosync
image=gosync-downloads:local
plex=plexinc/pms-docker@sha256:REPLACE_WITH_DIGEST
python3 integration/compose_plex.py "$image" --reader ubuntu:24.04
python3 integration/plex_delivery.py "$cli" "$image" "$plex"
```

The first check uses container loopback. It exercises an absent bind source, a different directory under the same name, grants, collision handling, recovery and a read-only library reader. The second uses an internal Docker network for a laptop and receiver. It runs an unclaimed Plex server on loopback alone, with read-only binds to empty test libraries. It creates a private torrent with generated video and checks the following.

- Start the laptop first and discover the new service by mDNS. Select Movies and interrupt the receiver after both ends verify chunks.
- Force a full Plex scan during each partial transfer. Require zero items, then wait for the Plex filesystem watcher to index the finished file automatically. Rescan and compare the exact paths and SHA-256 hashes.
- Remove only the laptop’s copy. Leave the receiver online. Reopen the laptop, select TV Shows and repeat. The old movie must remain on the server and absent on the laptop.

For a longer return test, append `--off-seconds 28800` to the second command. The foreground test keeps the disposable containers and private test folders until it finishes. It does not change the system clock. Run the [physical LAN checks](#native-lan-validation) separately. Docker multicast and local Plex indexing do not prove that your router passes mDNS, that external metadata is available or that a TV client can play a file.

## Private project handoff

On two **disposable** Mac or Linux accounts with separate LAN addresses, use the [same SSH inventory](#native-lan-validation). Install Go 1.25.1+, TypeScript 5.9 and Node 22 on both test machines. Make `go`, `tsc` and `node` available to non-interactive SSH sessions through `PATH` or `~/bin`. These tools run the sample projects only. GoSync itself needs none of them. The controller uses Python 3.10+ and each peer needs Python 3.8+.

```sh
python3 integration/project_lan.py --inventory /private/path/pair.json
```

The default builds fresh CLIs. To check release artifacts instead, add `--packages /path/to/trusted-build` with the matching CLI zip and `.zip.sha256` for each platform, including the controller. Use `--explicit-peers` to test direct addresses instead of mDNS. Choose an unused TCP port with `--port` (default 54261).

The test provisions a private CA, distinct identities and a fresh group under `~/.local/state/gosync-project-lan/`. Exercise a case-sensitive and a case-insensitive volume if possible. The controller reports the observed behavior of each volume. It checks both directions of atomic saves, executable permissions, exclusions, offline changes, restored versions, deletion, conflicts and filenames that differ only by case. It builds only verified fixture bytes in temporary directories outside sync with module downloads disabled. Stop on any failure and inspect the private test directories. Delete them and the controller’s printed temporary directory when finished. They contain test credentials.

## Protected recovery

Use four disposable machines, two per [project inventory](#private-project-handoff), plus a private Linux or macOS controller with Python 3.11+. Use separate test networks for the two pairs. Each host needs a unique address and SSH alias. Keep the controller and its storage inaccessible to both groups. Allow space for several full copies of the test file and the compilers’ caches.

```sh
python3 integration/recovery_lan.py \
  --inventory /private/path/live.json \
  --recovery-inventory /private/path/clean.json \
  --packages /path/to/trusted-build
```

Omit `--packages` to build from the current checkout. The drill creates only test credentials and data. It starts with the sample project and a 64 MiB file. The controller retains an encrypted copy in a read-only directory, separately records hashes and the recovery point, then allows a deletion to propagate to both original replicas and stops them. The negative tests use a two-hour-old test timestamp, an absent archive, a modified copy and an unrelated key. A killed extraction must leave the final name free for retry.

The second pair starts with fresh identities and no sync history. The first clean machine gets a temporary test identity for decryption and removes it before starting sync. The timer covers group provisioning on already booted hosts, archive transfer, recovery, validation, joining the second machine and application tests. The controller reports elapsed times and exit codes. Keep the report private until reviewed. Remove the private test folders and credentials after the run.

Read-only permissions in the lab protect against accidental writes by the test account. They do not simulate a provider’s retention lock or an offsite failure. Rehearse those controls and real alert delivery separately with your operators. See the [recovery guide](RECOVERY.md#plan-for-an-outage).
