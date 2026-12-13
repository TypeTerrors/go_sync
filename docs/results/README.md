# Local qualification reports

See [native Mac setup and routing](MACOS_SETUP.md) for the PR #6 desktop build, private setup and delivery checks, recording coverage and remaining physical trials.

Start with [the latest release checks](OVERNIGHT.md) for standalone torrents, verified transfers to a Docker receiver, project handoff and encrypted recovery. The [four-workflow baseline](FOUR_SCENARIOS.md) includes the earlier interruption tests and longer measurements.

See [temporary senders and persistent receivers](PEER_ROLES.md) for the earlier two-day test, role changes, clean and abrupt terminal exits, service catch-up, authenticated handoff, mixed versions, rollback and Linux Docker coverage.

The [menu walkthrough](../walkthroughs/transfers.md#c26) shows a real download started with the arrow keys and Enter. The terminal checks at `95dfb6d` cover receiving, destinations, sources, connection details, keeping a draft, starting a download, pause and resume at 72 × 20. They also cover 80 × 24 and 96 × 28 with a second device. Repeat on Linux with [the test environment](../demo/README.md#recording-environment) and `make check-peer`. The [Settings tests](../../internal/cascade/menu_test.go) check that a changed selection cannot trigger the wrong action.

See [automatic LAN qualification](AUTOMATIC_LAN.md) for the current default, optional shared phrase, relay recovery and access checks.

The earlier [One peer for downloads, mirroring and desktop controls](UNIFIED_PEER.md) report covers the two installed Ubuntu desktops, source-selected moves, rollback tests,
walkthrough coverage and outstanding Mac checks.

The [Downloads report](DOWNLOADS.md) covers magnet metadata lookup, the
terminal views, interrupted transfers and the ten-host mDNS relay test.

The [temporary transfer session report](transfer-sessions.md) records native
three-peer lifecycle, mDNS, and real terminal interactions for the new folder
transfer manager. Its [sanitized evidence](transfer-sessions-native.json) excludes
test identities and private paths; platform limitations are explicit.
The later [Ubuntu tray/terminal evidence](transfer-sessions-linux-desktop.json)
adds actual native menu actions, connected screen text, keyboard detachment,
and a verified transfer after Quit Tray.
The [Mac evidence](transfer-sessions-macos.json) adds native lifecycle, AppKit,
Terminal, and signal-detachment checks. [Physical Mac/Spark results](transfer-sessions-lan.json)
separate successful Terminal and normally installed LaunchAgent runs from failed
launch-context attempts; they are functional tests, not throughput benchmarks.

Collected on 2026-11-21 using disposable Docker networks on Linux arm64.
Reports are preserved here so the evidence does not depend on temporary logs.
They are measurements on one machine, not physical-LAN benchmarks.

- `summary.json`: final validation matrix, versions and explicit deferred tests.
- `files.json`: 43 mDNS, file/project, conflict and recovery checks.
- `operations.json`: 13 provisioned TLS, namespace, CLI and lifecycle checks.
- `faults-before-tuning.json`: original database allocation/cache defaults.
- `faults.json`: all 14 network/process/resource/storage/history checks after tuning.
- `ten-peer-growing.json`: every origin, shared edits, growing files and relay failure.
- `ten-peer-static.json`: static revisions published atomically for payload accounting.

The pre-fix ten-peer runs occasionally retried a stream after gRPC 1.66.0
miscalculated its flow-control window. Logs identified the error; the upstream
1.66.3 patch fixes it. Final reports were regenerated after upgrading. Static
measurement inputs are published atomically; deliberate growing-file tests
still write directly. Counters include retries and abandoned attempts, so
sent/received counters can differ.

Run `make qualification` to reproduce the suites. Full temporary logs are printed
by each harness. Generated test private keys are intentionally not archived here
or uploaded by the extended CI workflow. See ../PERFORMANCE.md for scope and limits.

The later `native-lan-two-peer.json` records the real Linux ARM64/AMD64 LAN run; it is
separate from the original Docker qualification and omits private host addresses.
Host aliases in that report are anonymized as `arm64-peer` and `amd64-peer`.

`native-macos-desktop.json` records the 2026-11-22 Apple Silicon Mac run:
native race tests and packaging, real LaunchAgent/controller operations, and
two disposable mutual-TLS loopback peers. It distinguishes native service
checks from interactive UI observations and lists the remaining validation.

`native-ubuntu-dashboard.json` records the later native GTK dashboard smoke test,
using two private loopback peers on Spark and preserving explicit platform gaps.

`shifted-block-benchmark.json` records the 2026-11-30 UTC local comparison of
rolling and fixed-offset transfer paths. It contains three samples per workload,
file-data payload, logical I/O, allocation counts, and explicit timing limitations.
Reproduce with `make benchmark-shifted`; see [the interpretation](../PERFORMANCE.md#matching-after-insertions).

`shifted-block-validation.json` records that feature's race tests, compatibility
checks, six platform builds, 89 Docker file/startup/operation/fault checks, and
ten-peer static/growing/relay-recovery qualification. Native Mac/Windows runtime,
physical-LAN performance, and successful reflinks remain explicitly unverified
for this change.

`growing-file-benchmark.json` records the 2026-11-30 UTC comparison of the append
fast path and rolling fallback: three samples per path/workload, eight serialized
growth steps per sample, and a rewrite-plus-growth control. It preserves payload,
logical I/O, process CPU, allocated heap, and timing scope. Reproduce with
`make benchmark-growing`; see [the interpretation](../PERFORMANCE.md#cheaper-growing-file-replication).

`growing-file-validation.json` records race tests, protocol and recovery coverage,
six CLI build targets, 99 Docker file/startup/operation/fault checks, and ten-peer
static/growing/relay-recovery qualification. Native Mac/Windows execution,
physical-LAN performance, and successful reflinks were not verified for this change.
