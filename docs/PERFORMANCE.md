# Transfer cost measurements

Command: `make benchmark` (one measured operation per workload). Linux arm64,
local gRPC transport, 2 MiB initial file, default 64 KiB blocks. These figures
are an initial development-machine sample, not LAN throughput claims. Read/write
counts are logical application file I/O across source and destination; OS caching
means they are not physical storage traffic. Latency varies with host load.

## Before scan/staging optimizations (Epic 1.1)

| Operation | Payload bytes | Reused bytes | Read bytes | Written bytes | Convergence ms |
|---|---:|---:|---:|---:|---:|
| Append 1 KiB | 1,024 | 2,097,152 | 14,684,160 | 2,098,176 | 19.56 |
| Overwrite one byte | 65,536 | 2,031,616 | 16,777,216 | 4,259,840 | 25.11 |
| Truncate to 1 MiB | 0 | 1,048,576 | 9,437,184 | 3,145,728 | 19.86 |

The small network payload hides significant scanning, basis copying, verification
and backup I/O. The next stories target repeated scans and destination copying
while preserving the final integrity check and local-edit protection.

## Metadata cache (Epic 1.2)

The same workloads now read 12,585,984 / 14,680,064 / 8,388,608 bytes respectively.
Payload and writes are unchanged. An unchanged scan performs zero content reads;
periodic full verification, event invalidation and an uncached destination commit
check are covered by regression tests. Timing samples were 18.43 / 24.75 / 19.36 ms.

## Staging/verification (Epic 1.3)

Append/overwrite/truncate now read 10,488,832 / 12,582,912 / 8,388,608 bytes.
Prefix preservation shares the verification pass. Writes are unchanged on this
ext filesystem, which does not support reflinks. Linux reflink support is attempted
and falls back automatically; successful clones are separately counted in
`reflink_bytes`. The clone-isolation test is skipped when the filesystem rejects
the ioctl, and no copy-on-write performance claim is made for this machine.

## Ten-peer baseline (before cascading)

`python3 integration/mesh.py` ran ten isolated Docker peers with an 8 MiB file,
500 ms reconciliation, plaintext test transport and the existing full mesh.
One run converged in 0.577 s. The origin sent 48 MiB; relays sent another 24 MiB,
for the minimum 72 MiB total payload needed by nine new replicas. This already
shows opportunistic reuse of relays, but source choice has no fanout limit.
These are application payload counters on one machine, not LAN throughput.
Logs: `/tmp/gosync-mesh-1ynzvf7o`. The harness records per-peer bytes and cleans
up containers/networks while retaining its report and logs.

With `--fanout 2`, the same ten-peer/8 MiB workload converged in 1.023 s. The
origin sent 16 MiB (two copies), a 66.7% reduction from the observed 48 MiB
baseline; aggregate payload stayed at 72 MiB. Each relay sent at most two copies.
This single-host run demonstrates the upload/latency tradeoff, not a universal
speedup. Logs: `/tmp/gosync-mesh-5hl3fg4y`.

Stopping a preferred relay in a ten-peer fanout-two tree left the other nine
peers able to converge in 3.604 s via fallback holders. The stopped peer caught
up after restart. Logs: `/tmp/gosync-mesh-fnzrmauz`.

## Docker fault qualification (Epic 6)

`python3 integration/faults.py` runs three isolated peers. Network impairment is
applied inside a test container's network namespace, never to the host/LAN.
The test helper needs Docker `NET_ADMIN` and kernel netem support. One initial run
on Linux arm64 (20 logical CPUs) produced:

| Scenario | Result |
|---|---|
| Unimpaired 16 MiB transfer, including resumable quantum yields | 0.838 s |
| 4 MiB with 40 ± 10 ms delay, 0.5% loss, 20 Mbit/s egress cap | 3.940 s; qdisc recorded dropped packets |
| Network disconnect, offline edit/delete, reconnect | Converged |
| SIGKILL receiver during 8 MiB transfer | Reused 512 KiB; received 7.5 MiB after restart |
| Receiver limited to 0.25 CPU and 256 MiB | 2 MiB converged in 0.906 s |
| Unwritable destination then restored permissions | Error visible; automatic retry succeeded |
| 60 rotating-origin overwrites | Median 0.201 s; max 0.302 s |
| Explicit history pruning | Removed 40 backups per peer; compact deletion context retained |

Initial report: `/tmp/gosync-faults-hs1kfs8w`. The sustained segment lasted about
13.5 seconds; it is a repeated-workload regression, not a days-long soak or proof
of a memory plateau. Container memory increased by about 21–24 MiB over that
segment. State files showed about 2.28 GB of apparent size while running because
Badger preallocates/memory-maps large files; this is not a measurement of physical
disk use. The harness now records allocated and apparent bytes separately.

The final small-operation sample retained the same logical I/O/payload costs as
Epic 1.3; append/overwrite/truncate latencies were 22.65/31.95/26.09 ms. Timing
samples vary and are not regression thresholds.

## Final defaults and limits

Badger now uses 8 MiB memtables (two), 16 MiB value-log files, a 16 MiB block
cache and an 8 MiB index cache. In the repeated fault suite, running state files
had about 51.4 MB apparent size before history accumulated, versus 2.28 GB with
the original defaults. Actual allocated state storage was only 37–45 KiB before
that workload and about 1.64–1.71 MB after its retained backups. These filesystem
allocation figures exclude page cache and the mirrored data itself.

The second run passed every fault/recovery check. Median/max overwrite latency
remained 0.201/0.302 s. Observed post-workload container memory was 27–40 MiB
versus 41–140 MiB in the initial run; these are short-run snapshots affected by
GC and mmap residency, not guaranteed memory ceilings. Logs:
`/tmp/gosync-faults-uuwcbbjj`.

Keep the measured defaults of 64 KiB chunks, fanout two, two simultaneous transfers
per direction, 8 MiB delta quanta and one-minute full repair scans. Upload-rate
limits remain opt-in because appropriate bandwidth depends on the deployment.
Fallback after three seconds favors recovery over strict fanout; on a slow link
it can increase origin uploads while a relay is still downloading. Metadata
announcements remain a full mesh, block caches scale with tracked file sizes,
and compact deletion histories remain indefinitely. No unbounded-peer-count or
constant-memory claim is made.

Not covered by the Docker qualification: physical LAN/Wi-Fi throughput, native Windows/macOS filesystem and
watcher behavior, true disk-full/slow-device faults, power-loss durability, or a
multi-day soak. The storage fault test covers write permissions; the abrupt-crash
test covers process death with the kernel/filesystem still running. Successful
reflinks are untested here because the workspace filesystem rejects them.

Final ten-peer repetitions exposed intermittent gRPC 1.66.0 flow-control window
underflow errors (`received 4294967292-bytes data exceeding ...`). Recovery worked,
but abandoned streams added payload. Upstream gRPC 1.66.3 explicitly fixes this
issue ([release notes](https://github.com/grpc/grpc-go/releases/tag/v1.66.3), #7667).
The dependency is upgraded to that patch release, preserving Go 1.25 compatibility;
the extended harness now fails on unexpected Internal transport errors. Static
measurement inputs are atomically published so deliberate growing snapshots are
measured separately. All qualification suites are rerun after the patch.


The final post-patch `make qualification` run passed. Across all ten static origins,
8 MiB revisions converged in 0.841–1.516 s, with exactly 16 MiB sent by each origin
and 72 MiB total payload per workload. Every growing origin reached all nine
replicas before its writer finished. Preferred-relay failure recovered in 3.612 s.
No Internal transport errors appeared. Final reports are retained in `results/`,
including the complete network/resource suite and a machine-readable summary.

A subsequent native Linux ARM64/AMD64 two-host wired-LAN run passed all 20 checks.
Its 64 MiB transfer sent 64 MiB of application payload and converged in 4.244 s
including validation. See [LAN testing](LAN_TESTING.md) for the distinct native
result; three-host LAN, Wi-Fi, Mac-to-Linux LAN, and native Windows remain unvalidated.
Apple Silicon macOS subsequently passed native LaunchAgent/controller and two-peer
mutual-TLS loopback checks, including a 12 MiB binary hash and growing-file arrival
before source completion. This was functional desktop validation, not a physical
LAN throughput measurement; see [the Mac report](results/native-macos-desktop.json).

## Matching after insertions

Run `make benchmark-shifted` to compare rolling matching with a peer that exposes
only the original fixed-offset RPC. The new `ReadRollingDelta` RPC finds complete
basis blocks at different target offsets after insertions, deletions, and moved
ranges. Both endpoints still verify content, and publication remains atomic.

The 2026-11-30 UTC sample used Linux ARM64, Go 1.26.4, local in-memory gRPC
transport, a reproducible non-repeating 2 MiB basis, and default 64 KiB blocks.
Each workload was measured three times with initial synchronization excluded;
all final files were checked byte-for-byte. Inserts/appends add 54 bytes. The
middle insertion is 17 bytes past the midpoint, deliberately inside a block.
The overwrite changes one byte; the rewrite replaces all bytes with a different
seeded sequence. [Individual samples and counters](results/shifted-block-benchmark.json)
are retained for review.

| Workload | Fixed payload bytes | Rolling payload bytes | Fixed median ms (range) | Rolling median ms (range) |
|---|---:|---:|---:|---:|
| Prefix insertion | 2,097,206 | 54 | 30.27 (28.62–31.27) | 29.98 (29.56–32.29) |
| Middle insertion | 1,048,630 | 65,590 | 29.71 (27.71–30.02) | 30.95 (28.73–32.05) |
| One-byte overwrite | 65,536 | 65,536 | 28.70 (27.71–28.73) | 30.49 (29.76–32.72) |
| Aligned append | 54 | 54 | 22.77 (21.59–23.17) | 25.91 (25.77–26.06) |
| Unrelated rewrite | 2,097,152 | 2,097,152 | 29.79 (27.70–30.61) | 74.30 (70.69–94.30) |

The prefix and middle insertions reduce file-data payload by 99.997% and 93.745%,
respectively. Signatures, copy references, and protocol framing are additional
traffic; these percentages are not total wire-byte reductions. The sender's and
receiver's payload counters agree in every measured operation.

This is a bandwidth improvement, with a measurable processing tradeoff. Rolling
matching added 2,097,152 logical read bytes for the prefix insertion and 983,040
for the middle insertion, because shifted copies read local data. Logical writes
were unchanged from fixed-offset matching: both paths seed staging and write the
changed ranges, but rolling writes can obtain those bytes locally. These counters
include both engines' scan, verification, staging, and retention work; they do
not measure physical disk traffic. Reflinks are unsupported on this workspace.

There was no consistent local latency improvement. In particular, searching a
completely unrelated replacement cost about 2.5 times the fixed-path median here,
with no payload savings. Matching also adds signature-index memory and checksum
work. The bounded collision budget can choose literals over additional searching;
repetitive content and deliberate weak-checksum collisions have correctness and
payload regression tests. No claim is made that all unchanged bytes are always
found.

Timing covers the source edit/write and scan, reconciliation, transfer, final
integrity verification, and publication. Fixed-fallback includes negotiation of
an unsupported rolling RPC. Rolling workloads run before fixed-fallback workloads;
ordering, filesystem caches, and host load can affect timings. Three samples are
reported as median and range, not a p95 or confidence interval. There is no LAN,
Wi-Fi, 2 GiB download, or native Mac/Windows runtime measurement in this comparison.

The rolling index accepts up to 262,144 basis blocks, plus a clipped target-tail
signature: 16 GiB of basis at default block size. Larger bases, empty/tiny targets,
and cold transfers keep the existing fixed-offset path. Resumed rolling transfers
freeze the private stage before reading shifted data, potentially adding a full
basis copy on filesystems without reflinks. The benchmark above does not measure
that interrupted-transfer storage cost. Fault/restart tests cover correctness.

## Cheaper growing-file replication

Run the serialized growing-snapshot comparison with:

```sh
go test ./internal/servers -run '^$' -bench '^BenchmarkGrowingSnapshots$' -benchtime=1x -count=3
```

The 2026-11-30 UTC sample used Linux ARM64, Go 1.26.4, local gRPC `bufconn`,
and a reproducible non-repeating **2 MiB + 123-byte** basis. One measured operation
adds eight **256 KiB** tails, producing a **4 MiB + 123-byte** final file. Each
step closes its unbuffered writer, explicitly scans, and reconciles before the
next append. The control also changes one earlier byte at every step, so growth
alone cannot be treated as proof that the existing prefix is unchanged.

The production path is compared with a peer exposing rolling/fixed/full transfers
but no append RPC. Initial synchronization and final byte comparisons are outside
timing. All twelve trials ended with the source and replica exactly matching the
expected bytes. [Individual raw metric samples and measurement details](results/growing-file-benchmark.json)
are retained for review.

| Eight-snapshot workload | Path | Median timed ms (range) | Median process CPU ms (range) |
|---|---|---:|---:|
| Append | Production | 181.79 (169.40–184.80) | 107.50 (94.52–111.00) |
| Append | Rolling fallback | 323.65 (300.99–330.46) | 263.80 (244.90–266.10) |
| Overwrite and grow | Production | 389.12 (387.69–410.72) | 305.40 (301.50–327.50) |
| Overwrite and grow | Rolling fallback | 357.65 (346.55–358.29) | 270.20 (259.10–276.70) |

Timed milliseconds above are calculated from the raw Go benchmark `ns/op` values;
the JSON also preserves the separately rounded `converge-ms/op` output. Process
CPU is user plus system time from `RUSAGE_SELF`, covering both engines and their
background goroutines during the measurement window. It excludes other host
processes, although their load can still affect elapsed time. This is not a
system-wide CPU utilization or memory measurement.

For pure appends, the observed median timed duration decreased by **43.8%** and
process CPU by **59.2%** relative to the rolling fallback. The benefit comes from
reading only the requested suffix at the sender and avoiding rolling signatures
for that attempt. It does not eliminate repeated local copying and verification:

| Engine counters across eight pure appends | Production bytes | Rolling-fallback bytes |
|---|---:|---:|
| Payload sent and received | 2,097,152 | 2,097,152 |
| Sender source reads | 2,097,152 | 26,215,384 |
| Receiver basis reads | 24,118,232 | 24,118,232 |
| Scans and local commit checks | 50,333,616 | 50,333,616 |
| Receiver final verification reads | 26,215,384 | 26,215,384 |
| Total logical reads | 102,764,384 | 126,882,616 |
| Staging writes / total logical writes | 26,215,384 | 26,215,384 |

Source reads fall by **92.0%** and total logical reads by **19.0%**. Payload, scans,
basis reads, verification reads, and writes remain unchanged. The implementation
retains full final SHA-256/length verification, atomic publication, and uncached
local-edit checking before commit. Production scan intervals and other defaults
are unchanged; this harness explicitly requests a scan instead of measuring the
watcher's or periodic scanner's scheduling. Fixture transfer quanta are disabled,
but each incremental payload is smaller than the unchanged default 8 MiB quantum.

The optimistic append attempt has a real cost when an earlier byte changes.
In the overwrite-and-grow control, every step first fails append verification
and then succeeds through rolling fallback. No incorrect snapshot is published,
but work from both attempts is counted:

| Engine counters across eight overwrite-and-grow steps | Production bytes | Rolling-fallback bytes | Increase |
|---|---:|---:|---:|
| Payload sent and received | 4,718,592 | 2,621,440 | 80.0% |
| Total logical reads | 203,431,616 | 151,000,848 | 34.7% |
| Total logical writes, including retained history | 77,073,288 | 50,857,904 | 51.5% |

This control's median timed duration increased by **8.8%** and process CPU by
**13.0%**. The optimization benefits append-only growth; it is not a universal
improvement for files that repeatedly rewrite their existing prefix while growing.
The unchanged-payload result above applies to successful append-only attempts,
not to rejected attempts followed by fallback.

Counters measure logical engine file I/O across both peers. They exclude producer
writes, database activity, and physical device traffic; filesystem caching can
make actual storage traffic differ substantially. All measured reflink counters
were zero, so these samples used ordinary copying. The writer does not request
`fsync`; the engines' staging synchronization and publication remain timed. Go
`B/op` and `allocs/op` record allocated heap, not peak RSS, total system memory,
or allocated disk usage. Peak temporary-storage cost was not measured here.

Production workloads run before rolling-fallback workloads, so ordering, caches,
and host load can affect timings. The fallback also pays unsupported append-RPC
negotiation and is not a timing of the previous release binary in isolation.
Three samples provide a median and range, not a reliable p95 or confidence
interval. These are serialized local snapshots, not a rate-limited Internet
download, physical-LAN benchmark, or 2 GiB experiment; no Mac or Windows runtime
performance result is established by this sample.
