# Downloads verification

This record covers the [Downloads interface](../DOWNLOADS.md) and its peer
protocol. Tests ran on Linux ARM64 with temporary profiles and data.
Independent devices in this report are local processes, including the
processes using multicast discovery. Physical Mac-to-Linux throughput and
native macOS interaction still need separate validation.

## Repeat the checks

From the repository root with Go 1.25.1 or newer, run the first two commands
for the offline suite. The magnet tests use locally generated files, a
loopback seeder and a private DHT fixture. No public torrent is needed.

```sh
go test -race ./...
go vet ./...
```

To exercise actual multicast discovery, run this command on a network where
you can advertise ten temporary GoSync devices. The test builds the CLI,
creates a disposable trust group, starts separate host processes and removes
its profiles afterward.

```sh
GOSYNC_TEST_MDNS=1 go test ./cmd/server -run '^TestDownloadsLAN$' -count=1 -v -timeout=5m
```

For the wider GoSync suite, `make qualification` also needs Docker and
Python. `make dist` cross-builds GoSync and verifies binary provenance.

## Observed results

| Check | Result |
| --- | --- |
| Hash without a name or tracker | The local DHT received the lookup. The origin discovered a seeder, fetched metadata and verified an album with nested paths and an empty file. Passed 100 repetitions under the race detector. |
| Pasted magnet in a terminal | An eight-file fixture supplied no display name. The UI populated metadata and showed verified chunks during the transfer. Pause, host restart and resume preserved the job. The 32 individual file checksums on four hosts matched the fixture. |
| Forced relay | Only A ↔ B ↔ C could communicate. A saw C verify two full chunks through B before the HTTP server released the rest. Repeated with the other end as origin and an unknown content length. One upstream fetch per job, with identical bytes on every host. |
| Ten processes | mDNS found all peers. Two concurrent origins sent distinct files with Unicode names. All ten hosts reported the same verified prefixes before EOF. Stopped an intermediate relay, let nine hosts finish and restarted the relay. All 20 files matched, with two upstream HTTP requests. |
| Local operation | Six simultaneous initial launches shared a single host. A custom feed search started a real HTTP transfer. Detaching, reopening and resizing the terminal left the PID and job intact. A container with no network interface could run local downloads. |
| Recovery | Tested interrupted copies, damaged staged bytes, changed resources, verified HTTP range resumption, a modified published holder and a full filesystem. On disk exhaustion, the incomplete copy remained unpublished and retry succeeded after freeing space. |
| Trust and ownership | Tested automatic, manual and off policies, invitation isolation, foreign certificates, receiver restrictions at the source and relay, cancel, forget and reconnect. Private upstream query parameters stayed on the origin. |
| Search | Recorded responses cover all seven providers, custom feeds, duplicate hashes, unknown counts, disabled providers, timeouts and late results. Live browsing returned results across six services. BitTorrented returned HTTP 401. Authenticated access was not exercised. |
| Terminal | Checked keyboard input, marked batches, peer selection, sorting, job history, metadata, chunk inspection, full color and monochrome. Width and height checks include 72 × 20, 80 × 24, 92 × 24, 92 × 27 and 140 × 40. |
| Integration | Go race suite, vet, legacy terminal checks, desktop-tagged tests, Linux desktop package and the Docker qualification suite passed. The CLI cross-built for macOS, Linux and Windows on amd64 and arm64. The Downloads local controller supports macOS and Linux only. |

## What the screenshots show

The [Split](../media/downloads/split.png), [Search](../media/downloads/search.png),
[Transfers](../media/downloads/transfers.png), [sidebar](../media/downloads/peers.png),
[sources](../media/downloads/sources.png), [chunk inspector](../media/downloads/inspect.png)
and [file details](../media/downloads/files.png) images render captured terminal
cells and colors from the running application at 92 × 27 with a presentation
frame. The device names, sample feed and field recording titles belong to
the test fixture. Rates describe this local run only.

## Compatibility and implementation references

[The reference Torlink registry](https://github.com/baairon/torlink/blob/40c8c7e0503907b0bde8fbbdcd949e3e1ff4482d/src/sources/registry.ts)
and its [search behavior](https://github.com/baairon/torlink/blob/40c8c7e0503907b0bde8fbbdcd949e3e1ff4482d/src/ui/hooks/useConcurrentSearch.ts)
informed the independent Go provider implementations. Search, browse, batch
selection, destination choice, history, retry, direct magnets and hashes
are supported. The engine has no torrent-file import or export workflow,
magnet export command or public seeding mode. Peer mirroring uses GoSync's
[download service](../../proto/download.proto) and the existing GoSync
mutual TLS trust group.

The Go module [github.com/anacrolix/torrent v1.61.0](https://github.com/anacrolix/torrent/tree/v1.61.0)
is used unmodified under the [Mozilla Public License 2.0](https://github.com/anacrolix/torrent/blob/v1.61.0/LICENSE).
The linked upstream version provides its source. Module versions and checksums
are recorded in [go.mod](../../go.mod) and [go.sum](../../go.sum).
