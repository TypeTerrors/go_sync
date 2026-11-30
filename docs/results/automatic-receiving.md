# Automatic receiving qualification

This run exercised the automatic incoming-session workflow with real native
Linux ARM64 daemons, disposable mutual-TLS identities, isolated state and inboxes,
and real Bubble Tea clients on pseudoterminals. **All 103 integration checks
passed.** The separate README recording passed another **27 assertions**.

The binary was built from the `feature/automatic-transfer-receiving` working tree.
Its SHA-256, base commit, environment, durations, individual checks, and cleanup
results are recorded in [automatic-receiving.json](automatic-receiving.json).
These are functional checks on one host, not a physical-LAN, Internet-download,
throughput, native macOS, or desktop-pixel qualification.

| Scenario | Passed checks | What was exercised |
|:---|---:|:---|
| Automatic receiving | 32 | Sender-only creation, two unattended receivers, growing data, distinct inbox destinations, restart, cancellation, capacity retry, final hashes |
| Manual compatibility | 51 | Earlier approval workflow, destination protection, edits/renames/deletions, independent permanent synchronization, offline finalization, interrupted transfer recovery |
| Native mDNS | 7 | Two sessions-only peers discover without explicit addresses, receive automatically, and verify identical contents |
| Real terminal workflow | 13 | Source picker, peer selection, review/start, unattended receiving, optional receiver monitor, Finish, detach/reopen, 24 repeated SIGINT/SIGTERM exits |

## What the automatic checks establish

The third daemon omitted `--receive-mode` to exercise the application's actual
automatic default. Every daemon still received an explicit **test-owned** inbox,
so the test never touched the user's `~/GoSync Incoming` folder.

A sender started with an empty source folder and selected two peers. Each
receiver allocated a separate child of its own inbox without opening a receiver
interface or issuing `session accept`. Existing unrelated inbox contents stayed
unchanged. Repeated offers kept one destination and one session record.

Both receivers published exact prefixes of a controlled growing binary before
the writer finished. After the download rename, explicit Finish completed on all
three peers with identical SHA-256 hashes. A later session using the same source
folder name received a different destination and left the earlier result intact.

A locally canceled receiver stayed canceled across repeated offers. Explicit
Resume reused its destination and caught up. A receiver crash/restart retained
its device identity, destination, history, and completed earlier session; new
content transferred without another acceptance step.

Eight active receiver jobs exhausted the receive-slot limit. A ninth offer from
another source was rejected or queued without allocating another folder. After
a receiver slot was freed, the sender's retry started that transfer automatically
and completed with exact contents. The locally canceled job stayed canceled.

## Terminal and recording evidence

The PTY test created the session and delivered the first file before opening any
receiver UI. It then opened an optional monitor, detached the sender, verified
another transfer, repeatedly interrupted terminal clients with signals, and
verified more data and final completion. Daemon PIDs remained unchanged.

The three README GIFs were recaptured from actual terminal output using
[docs/demo/sessions.py](../demo/sessions.py). They show sender-only setup,
automatic inbox destinations, two growing receivers, explicit verification,
detach, cancel/resume, and independent permanent-job controls. The receiver
monitor appears only after automatic setup has already finished.

[The recording trace](../demo/transfer-session-trace.json) preserves the 27
assertions, observed content progress, final source hash, binary hash, frame
timings, and cleanup result. Headings and captions are outside the terminal.
Terminal cells come from captured PTY escape sequences; they are not mocked or
retouched. The growing-file example is an **8 MiB simulated download**. Its
payload counters include attempts and do not represent completion percentages.
First, middle, and last frames were visually inspected, and raw terminal output
was checked for personal paths, LAN addresses, and private-key text.

## Reproduce

```sh
go build -trimpath -o /tmp/gosync-test ./cmd/server
python3 integration/sessions.py --binary /tmp/gosync-test
python3 integration/sessions.py --discovery-only --binary /tmp/gosync-test
python3 integration/tui.py --binary /tmp/gosync-test
```

The default functional command runs automatic and manual scenarios in separate
fresh fixtures. Use `--automatic-only` or `--manual-only` to run one independently.
The mDNS scenario requires working multicast on the host. See the
[recording instructions](../demo/README.md#temporary-transfer-sessions-real-terminal-recordings)
for regenerating the GIFs.

Each harness retains private logs and identity fixtures outside the repository
and prints their location. All test-owned processes stopped successfully. No
installed application, user service, production folder, login setting, or user
history was modified. Native Settings controls, platform privacy prompts, and
Mac-to-Spark behavior require their separate desktop/LAN checks; these results
do not substitute for them.

## Capacity-fixture follow-up

The initial results above preserve the original run. A later hosted CI run
exposed a timing dependency in the harness: after a session reports verified
completion, its worker still needs to close its engine and release its active
slot. Immediately creating eight new source jobs could therefore hit the source
limit before the intended receiver-capacity test began.

The capacity phase now uses fresh daemon/state fixtures and first asserts that
all three session lists are empty. It then checks exactly eight active source
and receiver records before testing a ninth offer from another source. The
production limit is unchanged; the test adds no sleep or blind Create retry.

After this change, the full native `--automatic-only` command passed **36 checks**
(25 receiving/lifecycle checks and 11 isolated capacity checks). Two additional
capacity runs passed all 11 checks each, including automatic retry after a slot
was freed and final verified contents. All test-owned processes stopped cleanly.
The additional checks reflect fresh-fixture startup and isolation assertions.

```sh
python3 integration/sessions.py --automatic-only --binary /path/to/gosync
python3 integration/sessions.py --capacity-only --binary /path/to/gosync
```

The default command also runs these automatic phases in separate fresh fixtures
before the manual-compatibility phase. The linked JSON retains the original
qualification evidence rather than replacing it with the follow-up run.
