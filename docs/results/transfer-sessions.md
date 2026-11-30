# Native transfer-session qualification

The temporary-folder workflow was exercised on **Ubuntu 24.04.4 LTS, Linux
ARM64**, using native Go 1.26.4 binaries. These are functional checks on one
computer; their elapsed times are not throughput benchmarks.

The initial recorded qualification passed **69 native checks**: 51 lifecycle,
7 mDNS, and 11 terminal checks. Later desktop and shutdown checks are recorded
separately below. The original three runs used the same packaged CLI from `make desktop`;
its SHA-256 and build settings are recorded in the evidence.

The [sanitized evidence](transfer-sessions-native.json) records each assertion,
build identity, execution scope, and process cleanup. Original daemon logs,
disposable identities, and unsanitized fixture data remain outside the repository.
The implementation was tested from the `feature/transfer-sessions` working tree,
based on `6a84647eb6364c06374c6c64dddf44c5b80874f4`; these results do not describe
that unchanged base commit.

## Functional lifecycle

`python3 integration/sessions.py` passed **51 checks** with three native daemon
processes and disposable mutual-TLS identities. Two daemons also synchronized
permanent folders; the third ran sessions only.

The checks verified:

- No duplicate daemon against the same state through a symlink; no session root
  overlapping permanent folders, private state, or another live session.
- Empty source startup, an already populated source, explicit receiver
  acceptance, nonempty destination rejection, and a receiver accepting late.
- Exact verified prefixes arriving while a simulated download was still growing,
  followed by renames, subdirectories, edits, and removal of unchanged received
  files.
- Independent permanent-job Stop/Start and session Cancel/Resume, with unchanged
  daemon PIDs. A temporary transfer continued while permanent synchronization
  was stopped; queued permanent edits caught up when it restarted.
- An offline selected receiver preventing completion; source changes invalidating
  an unfinished manifest and earlier receipts; all receivers verifying the new
  final manifest with matching file hashes.
- `SIGKILL` during a partial transfer, retained identity and acceptance after
  restart, successful content recovery, and fewer than a full file's payload
  bytes received after restart, demonstrating staging reuse.
- A receiver edit with both original size and modification time preserved
  remaining untouched and becoming an attention item when the source changed.
  The receiver's edit never became authoritative source content.

The sender's upload limit was explicitly set to 1 MiB/s to make interruption
observable. The normal scan interval was retained. Tests did not open the
daemon's database for UI status or infer received content from allocated size.

## Native discovery and terminal control

`python3 integration/sessions.py --discovery-only` passed **7 checks** using two
fresh sessions-only daemons. They discovered each other's device IDs through
native mDNS with no explicit peer addresses, delivered an offer through the
discovered endpoint, transferred data using mutual TLS, and completed with
matching SHA-256 hashes. The original daemon PIDs remained unchanged.

`python3 integration/tui.py --binary dist/desktop/linux-arm64/bin/gosync` passed
**11 checks** against the packaged CLI's actual Bubble Tea program on
pseudo-terminals. Its assertions
cover source folder selection, device selection and review, receiver destination
acceptance, real file transfer, quitting/reopening the UI, transferring another
file after UI exit, Finish and verification, Ctrl+C detachment, and canceling the
folder picker without creating a session. The exact final result is included in
the sanitized evidence.

All test-owned daemon processes were stopped and reaped. Fixtures used fresh
folders, private state, unique identities, and unused ports; installed user
services, preferences, and synchronization histories were not modified.

## Ubuntu tray and terminal qualification

The later [native Ubuntu desktop evidence](transfer-sessions-linux-desktop.json)
records **24 passing checks** against the actual tray and GNOME Terminal. The
test activated the owned tray's D-Bus menu and verified the exact bundled CLI,
selected disposable state, real terminal PTYs, live controller connections, and
accessible connected-screen text for both **Transfer Manager** and **New
Transfer**. Ordinary Escape/q closed the interfaces. **Quit Tray** preserved the
same two daemon PIDs; another file then transferred with matching hashes and the
session finished with verified receipts. Private XDG preferences isolated the
test from installed profiles, and the installed service's state was unchanged.
This is native menu-action and accessibility verification, not a mouse/pixel
capture or a physical-LAN benchmark.

The first desktop run exposed competing signal handlers in the CLI and Bubble
Tea: a SIGTERM could leave the UI waiting forever during shutdown. The CLI now
owns signal cancellation. The PTY regression repeats SIGINT/SIGTERM 24 times
across both screens and verifies a later file transfer; the pre-fix binary
reproduced the failure and the corrected Ubuntu binary passed. The ordinary
keyboard exits were tested independently in GNOME Terminal.

## macOS and physical-LAN qualification

The [Mac evidence](transfer-sessions-macos.json) records **72 passing integration
checks** on an Apple Silicon Mac: 51 lifecycle, 13 PTY checks (including 24
SIGINT/SIGTERM trials), and 8 real Terminal-launch checks. Repository-wide and
desktop race tests/vet, native AppKit action/rendering tests, and `.app`
packaging also passed. The Terminal test uses the production launcher, verifies
both connected screens, closes only its own windows, and verifies another file
and final receipts afterward. It does not click the installed tray menu or
certify a first-run Automation prompt. The report identifies the exact binary
commit and the later PTY diagnostic-capture harness separately.

The [physical-LAN evidence](transfer-sessions-lan.json) records two successful
**17-check** runs between the Mac and Spark, using disposable mutual-TLS
identities and state. One used a Mac Terminal-launched daemon; the other used a
separately named, ad-hoc-signed test app in the user's Applications directory and
a uniquely labeled agent in the user's LaunchAgents directory. Both runs covered
automatic mDNS discovery, receiver acceptance, verified content arriving before
a **5 MiB simulated download** finished, matching final SHA-256 hashes, renames,
edits, final receipts, and unchanged daemon PIDs in both directions. These are
functional checks, not a 2 GiB or network-throughput benchmark.

Earlier SSH-detached and nonstandard-location agent launches failed discovery or
outbound connections with `no route to host`. A Terminal-only pass was not used
to qualify background operation. The app now declares both Bonjour service
types and generated agents identify their associated app, as required by
[Apple's local-network privacy guidance](https://developer.apple.com/documentation/technotes/tn3179-understanding-local-network-privacy).
The normal-location agent test passed with ad-hoc signing; no development
certificate, privacy-setting change, or TCC database edit was used. The failed
attempts remain in the evidence; the observations do not prove a single cause
for all launch-context differences or guarantee permission behavior on every Mac.

All owned agents, processes, app registrations, test apps, and agent definitions
were cleaned up. The installed Mac tray retained its original PID, and existing
services, configuration, identities, history, and login settings were preserved.

## Additional regression coverage and limits

A focused race test also forces the permanent job's initial status publication
to fail. It verifies that workers are joined, the daemon retains its state lock,
the host remains alive, and a later Start can succeed after the fault is removed:

```sh
CGO_ENABLED=1 go test -race ./cmd/server -run TestPermanentJob -count=1
```

The repository-wide race tests and `go vet` passed. CLI builds also succeeded for
Linux, macOS, and Windows on both AMD64 and ARM64, including a build with the
module's Go 1.25.1 minimum toolchain. Cross-compilation does not establish native
desktop behavior on those other platforms.

Existing Docker regressions passed without replacing their earlier published
evidence: 58 smoke checks, 14 startup checks, and 13 maintenance/operations checks.
All 14 fault-injection checks also passed, covering network impairment and
partition/rejoin, abrupt restart with payload reuse, resource constraints,
recoverable storage failure, repeated overwrites, and history reclamation.
The ten-peer permanent-folder mesh passed static and growing-file workloads from
all ten origins, shared edits, relay failure, and rejoining. These validate the
existing synchronization mode; they do not imply temporary-session cascading.

Earlier development runs caught premature retirement of an acknowledging
receiver and failure to start from a populated source. Both were corrected
before the passing lifecycle run; their scenarios remain in the harness.

The later platform runs above establish their stated native and LAN behavior;
they do not measure internet download performance, validate Windows runtime, or
certify Gatekeeper/notarization. A pseudo-terminal is not a graphical desktop
capture. The initial
session transport uses direct fanout; session cascading, automatic acceptance
policies, and per-file naming rules remain outside this implementation.

See the [transfer-session guide](../TRANSFER_SESSIONS.md) for the workflow,
security model, explicit completion semantics, and reproducible commands.
