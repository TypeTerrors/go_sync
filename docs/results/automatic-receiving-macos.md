# Automatic receiving: native macOS and physical LAN verification

The final run passed **27 checks across Mac → Spark and Spark → Mac**, plus
**8 checks using real macOS Terminal windows**. Receivers needed no transfer
approval or open Transfer Manager. Both physical peers used isolated, clean
builds of `405acbc0443d315b2f46a3cf50abaedaef1ac28d`.

The [sanitized JSON evidence](automatic-receiving-macos.json) contains individual
checks, binary hashes, build identity, and limitations. The separate
[local integration report](automatic-receiving.md) covers three peers, policy
compatibility, capacity, and the recorded demonstration GIFs.

## Successful physical test

Two actual ARM64 computers—macOS 26.6.2 and Ubuntu on Spark—discovered each other
through mDNS and authenticated with disposable mutual-TLS identities. The Mac
used Wi-Fi. No explicit peer addresses were used in this successful run.

In each direction, the sender created a session and appended a 5 MiB file in
64 KiB blocks with 100 ms delays. This simulated a growing download. Existing
payload counters and published replica contents showed reception before writing
finished; final SHA-256 hashes matched. The test then verified:

- Repeated offers reuse the original automatic destination.
- Receiver restart preserves device identity and destination.
- Final filename changes and source edits propagate exactly.
- Finish obtains verified completion receipts on both peers.
- A second transfer with the same label gets its own incoming subfolder.
- Canceling that second transfer leaves the completed download intact.

Both receivers used explicit disposable incoming roots, avoiding the user's
default inbox and existing profiles. A test-owned Terminal window launched the
Mac daemon. Its Transfer Manager remained closed; no receiver `accept` command
was issued. The Terminal window was only a daemon launch context, not a transfer
approval step.

## Native desktop checks

The following commands passed on the Mac:

```sh
CGO_ENABLED=1 go test -race -tags desktop ./internal/desktop/... ./cmd/tray ./internal/sessions ./internal/tui ./cmd/server
CGO_ENABLED=1 go vet -tags desktop ./internal/desktop/... ./cmd/tray ./internal/sessions ./internal/tui ./cmd/server
sh scripts/test-macos-windows.sh
sh scripts/build-tray.sh
python3 integration/macos_terminal.py --binary /path/to/GoSync.app/Contents/MacOS/gosync
```

The native headless-daemon fixture includes a subsequent test-only correction:
canonicalize its temporary parent before computing a control-socket address.
This handles macOS's `/var` and `/private/var` aliases before the daemon creates
its state directory. Application binaries remained clean builds of the recorded
commit. The corrected race suite includes a real no-home daemon, permanent
watcher activity, and graceful shutdown.

AppKit fixtures exercised incoming-folder controls, automatic/manual/off policy
text, unavailable/null data, active-service restrictions, light/dark rendering,
and independent window closure. The real Terminal test opened the production
Transfer Manager and New Transfer screens, closed only those windows, verified
unchanged daemon PIDs, and transferred another file afterward. Reception had
already started automatically before either Terminal window opened.

The packaged app passed strict deep ad-hoc signature verification. This does
not establish Developer ID signing, notarization, or Gatekeeper acceptance.

## Routing limitation and cleanup

An earlier attempt used a uniquely named test app in the normal Applications
location and a matching test LaunchAgent with `AssociatedBundleIdentifiers`.
Both daemons started, but mDNS did not produce authenticated peer records.
Explicit-address diagnosis then showed the Mac GoSync process reporting
**“no route to host”** when connecting to Spark, although SSH remained available
and Wi-Fi was active. The same candidate worked through Terminal. The cause of
that launch-context difference was not established; no privacy settings were
changed. Current LaunchAgent-origin physical traffic remains unverified.

An intermediate Terminal diagnostic also exposed an incorrect test assertion:
remote sender cancellation is reported as `interrupted` at the receiver. The
harness was corrected before the final clean run; that diagnostic is not counted
among the 27 successful checks.

All owned daemons, test apps, LaunchAgents, registrations, and Terminal windows
were stopped or removed. The installed Mac app's binary hashes, existing user
LaunchAgent files, and the running user tray process were unchanged. Raw
inventories, credentials, personal paths, and logs remain private. These are
functional checks, not performance measurements or a replacement test of the
user's installed tray.
