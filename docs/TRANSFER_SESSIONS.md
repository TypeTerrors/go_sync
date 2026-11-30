# Temporary folder transfer sessions

Transfer sessions copy a watched folder to selected computers without creating
another daemon or changing a permanent synchronization profile. The source folder
can be empty when the session starts. Files already present and later creations,
growing downloads, edits, subfolders, and renames belong to the session.

The sender is authoritative. Receiver edits are preserved and reported as an
attention item; they do not become changes on the sender. Source files remain in
place. This mode is a one-way copy, not a move or a bidirectional shared folder.

## Desktop and terminal workflow

The existing tray and native Settings remain available. **Open Transfer Manager**
opens the Bubble Tea interface connected to the existing daemon. **New Transfer**
opens its folder-selection workflow. The terminal window is another controller,
not another synchronization engine.

1. Select the source **directory**, including an empty directory where a download
   will arrive. The session includes its existing contents and future changes.
2. Select the receiving devices. Session-capable peers are discovered separately
   from permanent-folder groups; no IP address or pairing code is required for
   normal discovery.
3. On each receiver, review the incoming offer and choose its local destination.
   The sender cannot name an unrestricted absolute path on another computer.
4. Accept the offer. An unopened receiver interface leaves the offer pending;
   discovery alone does not authorize a write.
5. Download or write normally into the source folder. The receiver publishes
   verified snapshots while the file is still growing.
6. When the producing application has finished, choose **Finish and Verify**.
   GoSync verifies the final manifest on the selected receivers before reporting
   completion.

The first implementation requires a new or empty receiver directory. It rejects
an occupied destination instead of silently overwriting unrelated files. A
receiver's directory may have a different name and location; paths inside the
session remain relative to that directory. Per-file naming rules are separate
from this folder-based workflow.

Closing the transfer manager, its terminal, or the tray detaches that interface.
Transfers continue in the daemon. **Cancel session** is a separate action that
stops that session's work while preserving user files and resumable state.
When the sender cancels, accepted receivers show `interrupted` and await its
resume. A cancellation requested locally on a receiver stays `canceled` until
that receiver explicitly resumes it.
Stopping the daemon itself interrupts all of its jobs. OS service lifetime at
logout remains governed by systemd/launchd and the user's existing preferences.

## Command-line control

Open the interactive manager:

```sh
gosync tui
gosync tui --new
gosync tui --session SESSION_ID
```

The scripting interface uses the same local controller. `--state-dir` identifies
the existing daemon's state; it does not start a second engine.
The local controller and transfer manager currently support macOS and Linux;
Windows retains the existing headless synchronization commands.

```sh
gosync session list --state-dir /path/to/state --json
gosync session peers --state-dir /path/to/state --json

gosync session create --state-dir /path/to/state \
  --source /path/to/download-folder --peer PEER_ID --json

# Run locally on the receiving computer:
gosync session accept SESSION_ID --state-dir /path/to/receiver-state \
  --destination /path/to/empty-receiver-folder --json

# Run locally on the source computer:
gosync session finish SESSION_ID --state-dir /path/to/state
gosync session cancel SESSION_ID --state-dir /path/to/state
gosync session resume SESSION_ID --state-dir /path/to/state

# Control only the permanent folder's job; temporary sessions keep running:
gosync session permanent-stop --state-dir /path/to/state
gosync session permanent-start --state-dir /path/to/state
```

Repeat `--peer PEER_ID` when selecting multiple receivers. For explicit-address
or isolated test environments, `gosync session add-peer HOST:PORT --state-dir
/path/to/state --json` discovers a peer through its session protocol. This is not
required for ordinary mDNS discovery.

A daemon can receive and manage sessions without a permanent folder:

```sh
gosync --sessions-only --state-dir /private/gosync-state --port 50051 \
  --tls-ca /private/identity/ca.pem \
  --tls-cert /private/identity/peer.pem \
  --tls-key /private/identity/peer-key.pem
```

Existing configured daemon startup continues to work. Explicit state directories
and existing identities/history are retained. A transfer cannot claim an
overlapping permanent root or another active session's root. Use a separate
download folder rather than creating another state directory for the same files.

## Completion, interruption, and progress

A quiet folder, a final-looking filename, or an empty transfer queue does not
prove that an external downloader has finished. **Finish and Verify** is an
explicit declaration by the source user. It creates a finalization attempt with
a sealed manifest; acknowledgments identify that exact session, manifest, and
attempt. A selected receiver that is offline remains required rather than being
silently omitted.

If GoSync observes source changes during finalization, it invalidates that
attempt. Finish after the producer has stopped writing. Completion means that
the declared manifest was verified, not that a folder will remain equal forever
after the session ends.

Active downloads have no stable final size. Payload counters and measured rates
describe transfer work, including retries; they are not completion percentages.
Final verification can report progress against the fixed manifest. An idle
session remains available for new source files until explicitly finished or
canceled.

Interrupted sessions retain their private state for restart/resume. Staging is
revalidated before reuse. Receiver edits and changed destination contents require
attention; restarting does not authorize overwriting those edits. Completed
sessions retain their result instead of becoming active again automatically.

## Process, protocol, and security boundaries

- There is one managed daemon and one peer listening port. Session creation does
  not install another systemd service, LaunchAgent, or per-session process.
- The tray and terminal manager are separate UI clients. They use private local
  control, and do not open the daemon's database for status.
- Permanent synchronization retains `FileSyncService`. Temporary transfers use a
  separate `TransferSessionService`, with session-specific authorization and
  lifecycle while sharing verified transfer primitives.
- mDNS advertises capability and reachability. It does not authenticate a device
  or authorize a destination folder. Existing mutual-TLS settings are preserved.
- The existing `--insecure` LAN mode remains unauthenticated and unencrypted;
  use it only with its existing trusted-LAN assumptions. Device names in that
  mode are not authenticated identities. No fake pairing or silent security
  downgrade is introduced by the terminal menu.
- Application limits and explicit session bounds prevent creating unlimited
  transfer workers. Finishing a session releases its active resources without
  stopping permanent synchronization.

The current bounds are **8 active sessions per daemon**, **32 selected receivers
per session**, **32 pending incoming offers per daemon**, and **1,024 retained
session records per daemon** (including completed and canceled sessions).
Exceeding a bound rejects the new operation rather than discarding existing
files or history. Temporary and permanent jobs share the daemon's configured
transfer concurrency and upload budget.

## Qualification and current scope

The [native qualification report](results/transfer-sessions.md) records the
validated scenarios and their limits, with sanitized per-check evidence.

Run the native functional harness with:

```sh
python3 integration/sessions.py
# Or test an already-built native binary:
python3 integration/sessions.py --binary /absolute/path/to/gosync

# Optional native multicast discovery check (requires working mDNS):
python3 integration/sessions.py --discovery-only

# Exercise the real terminal wizard in a pseudo-terminal:
python3 integration/tui.py
# Both harnesses also accept --binary /absolute/path/to/gosync.

# On a logged-in Mac, open actual Terminal windows with the platform launcher:
python3 integration/macos_terminal.py
# To exercise the CLI bundled in a newly built app:
python3 integration/macos_terminal.py \
  --binary dist/desktop/darwin-arm64/GoSync.app/Contents/MacOS/gosync

# On a logged-in Ubuntu GNOME desktop, activate the real tray menu and terminal:
/usr/bin/python3 integration/linux_terminal.py \
  --bundle dist/desktop/linux-arm64/bin
# Use linux-amd64 for an Intel/AMD desktop. Requires python3-gi, GNOME Terminal,
# GNOME's accessibility bus, and the session's DISPLAY/DBUS_SESSION_BUS_ADDRESS.
```

It provisions three disposable mutual-TLS loopback peers. Two also run permanent
synchronization; the third runs sessions only. Test folders, state, identities,
ports, and processes are isolated from installed applications and user services.
The harness records each check and retains private logs/evidence while stopping
all test-owned processes in `finally`.

Its checks cover empty-folder growth, late receiver acceptance, existing
destination rejection, renames and nested files, one-way authority, independent
session cancellation, resume, an offline receiver and source changes during
finalization, daemon restart during a partial transfer, exact final hashes,
duplicate-state locking through a symlink, and daemon PID continuity.
It also stops and starts the permanent synchronization job while a temporary
session continues, verifying that these controls act independently.
The default scenario uses explicit addresses to isolate transport/lifecycle
testing from mDNS. The separate discovery mode starts two fresh sessions-only
daemons without explicit addresses, discovers both IDs through mDNS, and verifies
an actual mutual-TLS transfer. This checks native multicast on one host, not
physical-LAN discovery across different computers.

The terminal harness exercises the actual Bubble Tea program in a
pseudo-terminal: folder picking, receiver selection, review, accepting an offer,
file verification, finish, cancellation of the picker, and detaching/reopening
without replacing the daemon. It also repeatedly sends SIGINT/SIGTERM to both
terminal screens, then checks that another file transfers with the same daemon
PIDs. It is not a screenshot or a native terminal/tray
launcher smoke test; those require the relevant desktop environment.

The optional Mac harness opens the real Transfer Manager and New Transfer screens
in Terminal using the production launcher. It starts disposable mutual-TLS peers,
checks connected content in only its own new windows, closes its UI processes,
then verifies that another file still transfers and the session can finish.
macOS may request ordinary Automation consent for Terminal. The harness does not
change privacy permissions or touch installed services, applications, or saved
profiles. It does not click the tray or certify the app bundle's TCC prompt.

The optional Ubuntu harness activates only its own tray's D-Bus menu, identifies
the resulting GNOME Terminal clients by exact executable/state arguments, and
checks live connections, accessible screen text, Escape/q, and Quit Tray. A
subsequent transfer and final receipts verify that synchronization outlives the
interfaces. It uses private XDG preferences and disposable mutual-TLS state,
leaves the installed service unchanged, and does not claim mouse or pixel checks.

The first transport slice sends directly to each selected receiver. Session
cascading, remembered automatic acceptance policies, and advanced filename
mapping are subsequent work; permanent synchronization's existing relay behavior
does not by itself establish those capabilities for sessions. Native runtime
qualification must be distinguished from cross-compilation, simulated networks,
or a visual preview. No physical-LAN throughput claim follows from this harness.
