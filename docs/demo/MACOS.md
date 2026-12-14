# Verify and record the Mac desktop

See the [Apple Silicon results and repeatable local checks](../results/MACOS_SETUP.md) for the tested packages, remaining login and permission checks, and instructions for verifying the offline editions in WebKit.

Use a logged-in test account on macOS 12+ and an isolated [Ubuntu desktop](UBUNTU.md) on the same private multicast LAN. Keep personal files, accounts, notifications and live groups out of both sessions. Reserve a blank removable drive for storage tests. Record OS, architecture, display scale, network arrangement and build ID for each machine. Keep private logs and invitations outside the checkout.

Use a separate test account without a running service on the laptop for [the solo torrent check](../LAN_TESTING.md#solo-torrent-on-a-native-terminal), [a native origin with Ubuntu and Plex](../LAN_TESTING.md#native-origin-and-ubuntu-receiver) and the [two-day handoff check](ROLE_LAB.md). Keep the desktop checks below separate from the remote terminal run.

## Check setup on one Mac

Set `CLI` to the absolute path of the CLI inside the test app. Use the [terminal test dependencies](session-requirements.txt).

For a visual check, use a 96 × 28 terminal and run `"$CLI" --setup` in a disposable home. Press **1**, **2** and **3** in turn. Give each example about 11 seconds. In Solo only this computer gets `Guide.pdf`. In Cascade the laptop and desktop begin receiving it before this computer reaches 100%. In Folder Sync, watch the other computer edit `Notes.txt` and the local line count catch up. After the rename and deletion both folders should be empty. Press **m** for a still example. Resize to 72 × 20, check the arrows and labels, then press **q** to cancel.

Run the automated setup and delivery checks separately.

```sh
python3 -m unittest discover -s integration -p test_setup_wizard.py
python3 integration/setup_wizard.py "$CLI" --loopback
python3 integration/peer_yolo.py "$CLI"
python3 integration/peer_settings.py "$CLI"
python3 integration/selected_receivers.py "$CLI" --loopback
python3 integration/peer_routes.py "$CLI" --loopback
```

These checks drive the wizard in pseudo-terminals with temporary homes. Review the automatic Open LAN choices and cancel without applying. Check Solo and reopen a separate saved profile. Save two private Cascade profiles with the same masked password and different roles. Verify that neither service starts during this step.

The standalone test also opens a second Solo profile once, makes it the default from **p Saved profiles**, checks precedence over a legacy workspace and verifies that a manual stop requires a separate restart confirmation. On an isolated LAN, use [the switch walkthrough](../walkthroughs/startup.md#a41) to repeat the in-app Solo to Cascade transition and confirm **Automatic · mDNS** in Connection details after relaunch.

The invited loopback pair tests **Ask before receiving**. The receiver must wait with zero verified bytes until approval. The peers must then verify both copies from one HTTP request and report the receiver’s signed receipt. Folder Sync must reject a populated join folder, accept an empty one and propagate edits, a rename and deletion.

The Mac YOLO check saves a **second** profile at 72 × 20 and 98 × 28. Confirm the password stays masked, **Esc** keeps the old default, and neither draft starts a service. Applying a first profile starts a service immediately. Use only the [isolated group procedure](../LAN_TESTING.md#yolo-receiving-controls) for that test. The settings check exercises individual grants on a private loopback pair.

Run `sh scripts/test-macos-windows.sh` to check the native receiver action. During an isolated hardware trial, double-click a live YOLO receiver in **Activity → Peers**. Check the selected device ID in Terminal and repeat [the inbox walkthrough](../walkthroughs/receiving.md#d52). A historical or offline row must never launch a settings editor.

The Solo check interrupts a local HTTP download at 3 MiB with **Ctrl+C → Quit and resume later**. On reopening GoSync, it checks the paused job, resumes in Transfers and checks the requested offset and final SHA-256 after exit.

The two routing checks start a temporary sender from the terminal. Select **Mini → Movies** and **Studio → Series** for the same job, interrupt Studio, and require both receipts after it returns. The late peer must receive nothing. The second check also covers saving a default before the first download, cancellation, batch routing and blocked choices. The peer called Plex is an ordinary test process with an empty directory.

The harness supplies explicit loopback peers with mDNS and DHT disabled. It leaves the networks and login items alone. Run the multicast checks separately on an isolated LAN.

To refresh the shared legacy upgrade walkthrough, run `python3 docs/demo/walkthroughs.py "$CLI" A13` with the recording fonts, Bash and jq. The fixture reads a synthetic legacy file offline. It starts only a new mutual TLS workspace with mDNS and DHT disabled. In Settings, press **↑** twice to reach Connection details from Receiving.

## Check a terminal attached to a private service

Run this separately from the menu-bar and AppKit checks. Use a disposable account on an isolated LAN with the [terminal test dependencies](session-requirements.txt). The packaged CLI is enough. Leave login items and installed services alone. Run from the source checkout with `CLI` set to the absolute path of the matching executable. Replace `en0` with the interface listed for the test LAN.

```sh
"$CLI" --version
"$CLI" peer interfaces
python3 integration/named_session.py "$CLI" --interface en0 --isolated-lan
```

The check creates a temporary home and a private service with a random phrase, then rejects an incorrect phrase. It runs the CLI with no arguments twice in a pseudo-terminal. In **F2 → Settings → Connection details**, it compares the visible process ID, device ID, interface and address with the background service. Both a normal exit and a terminal hangup must leave the service running with the same identity. A deliberate service restart must retain the device and interface. The test stops its own peer before removing the temporary home.

Record the macOS version, CLI revision and both results. Keep identifiers and addresses private. This covers one local terminal and service. Record the [two-machine trial](../LAN_TESTING.md#native-origin-and-ubuntu-receiver) and the graphical tray separately.

## Prepare the app

Install Xcode command line tools, Go and the [recording dependencies](README.md#recording-environment). Start with a clean checkout. The mesh and fault tests require Docker. Record any unavailable prerequisites separately.

```sh
git status --short
git rev-parse HEAD
make qualification
CGO_ENABLED=1 go test -race -tags desktop ./internal/desktop/... ./cmd/tray
go vet -tags desktop ./...
python3 integration/tui.py
sh scripts/test-macos-windows.sh
make desktop
```

For A02, check the archive digest, unzip in Finder, move **GoSync.app** into the test account’s Applications folder and open it. Follow the [Mac installation notes](../DESKTOP.md#macos). Leave Gatekeeper and normal privacy controls in place.

```sh
APP="$HOME/Applications/GoSync.app"
export PATH="$APP/Contents/MacOS:$PATH"
codesign --verify --deep --strict "$APP"
gosync --version
gosync-desktop --version
python3 integration/macos_terminal.py --binary "$APP/Contents/MacOS/gosync"
```

Require both versions to identify the tested commit. The Terminal test opens disposable windows and checks that an active folder transfer outlives them. Also try **Search & Download…**, **Transfer Manager…** and **Send a Folder…** from the installed app. Check local network and Terminal permissions there. If permission is declined, check error recovery and that the current peer survives.

## Repeat the first download in both directions

Repeat the following steps with fresh test profiles for each mode. First launch the app on both devices and require **Open LAN** without a setup prompt. Then use `gosync --tray --network -` with the same test phrase for **Named LAN**. Confirm that a third device with a different phrase receives no metadata or file. For the invitation-only run, use `gosync --tray --setup` and [create a group and join it](../DOWNLOADS.md#invitation-only-groups). Stop both peers between runs.

1. Start without permanent folders and with separate test identities. Leave both on **Automatic**. Wait for mutual discovery in Activity. Save the two device IDs and PIDs privately with `gosync peer status --json`. Opening the tray and terminal in either order should keep one host per profile.
2. In a separate shell on the source run `python3 integration/peer_demo.py`. Paste its loopback URL into GoSync on that machine and press **Enter**. Keep the fixture shell open. Only the source can reach that server.
3. At the 8 MiB hold, see verified incoming bytes in **Activity → Transfers** on the receiver while the 24 MiB job is incomplete. Compare job IDs from `gosync downloads list --json`. Double-click the live row. The same job should open in the terminal.
4. Close the GoSync terminals and choose **Quit Tray · keep peer running** on both machines. Press **Enter** once in the fixture to reach 16 MiB. Before reopening anything, run `gosync peer status --json` on both machines. Require the same PIDs and identities. Check both download lists for increased verified bytes and the same job ID. Compare with the reopened views.
5. Release the final 8 MiB. Find each local path in the job's file view. Set `FILE` to the actual file on each machine. Run `shasum -a 256 "$FILE"` on macOS and `sha256sum "$FILE"` on Ubuntu. Require both digests to match the fixture. Press **Enter** again and require one upstream request.
6. Repeat with the other machine as source and then with an isolated local-only profile. In the solo run, check the single local copy. Use a new fixture name each time.

Repeat on the test LAN with the receiver disconnected between holds. Let the source progress and reconnect the same device. Check that verified data resumes and both digests match. For a separate drive test, register an empty removable folder, allow the source and choose it with **m** on a receiving row. Eject normally while the job is held and the inbox remains available. Release the transfer. Check **Needs folder**, the absence of a misdirected publication, and unaffected copies. Reconnect the same drive and retry. Check the final hash, history path and staging cleanup. Never force-eject a busy drive.

## Test login, logout and windows

Use the two **Launch at Login** switches for a standalone profile, then for a secure permanent workspace. Sign out completely with window restoration off between rows. From another test account confirm the previous processes have ended. After login, check the menu bar and `gosync peer status --json` **before starting anything**. For peer-on cases require a new PID with the original identity and history. Refresh an older tray entry by toggling tray login off and on.

| Peer | Tray | Expected after a fresh login |
| --- | --- | --- |
| Off | Off | No host or menu bar item |
| Off | On | Tray visible and host stopped (E53) |
| On | Off | One background peer and no tray (E54) |
| On | On | One background peer and tray attached to it (A21) |

Inspect the test user's LaunchAgents privately. An absent job is expected for an uninstalled component. Exercise **Stop GoSync**, **Start GoSync**, disabling login and **Remove Service…** separately. Removal must preserve files, settings and history.

```sh
launchctl print "gui/$(id -u)/com.typeterrors.gosync"
launchctl print "gui/$(id -u)/com.typeterrors.gosync.tray"
launchctl print-disabled "gui/$(id -u)"
```

Exercise each macOS entry in the [topic list](topics.csv). Include the AppKit-only tasks below.

| Task | Expected action and result |
| --- | --- |
| E48 | Select a harmless Activity detail, use **Edit → Copy** and paste into a blank local document to check the value. |
| E49 | In the folder dialog use **⌘⇧G**, paste a test path with **Edit → Paste** and check the resolved folder. |
| E50 | Focus the Activity detail and use **Edit → Select All**. The text should be visibly selected. |
| E51 | **Window → Close Window** leaves the tray and host alive. Reopen with **⌘1**. |
| E52 | **Window → Minimize** and restore Activity. Confirm the selected job is unchanged. |

## Record each action

Use an English desktop at a readable scale. Allow screen capture for the test terminal through normal macOS settings. Exclude prompts, user names, private paths, addresses, keys and invitation data. Crop one complete window or menu around the pointer. The helper calls `screencapture` after five seconds. Focus the real control during the delay. Use `x,y,width,height` on the main display. Inspect each PNG before continuing. Adjust these example bounds and descriptions to the actual panel and observed result.

```sh
export GOSYNC_DISPOSABLE_MAC=1
OUT=$(mktemp -d -t gosync-mac)
record_mac() {
  python3 docs/demo/mac_capture.py --binary "$APP/Contents/MacOS/gosync" --out "$OUT" "$@"
}
record_mac E03 begin 'Read Activity' 'Start a test download and leave the peer running.'
record_mac E03 frame 960,0,430,590 'Menu' 'Open the GoSync menu bar item.'
record_mac E03 frame 960,0,430,590 'Activity' 'Select Activity to check the running peer.'
record_mac E03 frame 190,130,860,610 'Status' 'Compare the graph and the transfer rates.'
record_mac E03 frame 190,130,860,610 'Transfers' 'Locate the active download and its verified bytes.'
record_mac E03 finish 'The live transfer count agreed with the selected peer.' --poster 3
```

To capture a test window, use its current WindowServer ID in place of the rectangle, as in `record_mac E03 frame window:1234 'Status' 'Check the transfer graph.'`. Recheck the ID after reopening the window. The capture excludes the pointer and shadow, but macOS can include attached panels and submenus. Inspect the entire result. For a file picker or Terminal window with unrelated paths or account information, capture only a verified, unobstructed content rectangle.

Use `--delay 8` for slow menus or `--ms 3200` for warnings. The helper checks the installed revision and original PNG hashes, preserves aspect ratio and applies the terminal guide's pacing. Use a fresh output directory for a retake. Review every frame at 820 px and full width for accurate selection, readability and privacy. Only the `guide` subtree contains deliverables.

```sh
python3 docs/demo/guides.py --write --import-captures "$OUT/guide"
make check-guides
python3 docs/demo/controls.py --strict-native
```

The last command lists outstanding variants until all are present. If using an external tracker, add `--tracker ../walkthroughs/progress.csv` to the import. Attach sanitized test results under `docs/results` with the revision, platform, per-device observations, hash comparisons, GET counts and login results. Leave failed or untested tasks open. Restore the test images when done.
