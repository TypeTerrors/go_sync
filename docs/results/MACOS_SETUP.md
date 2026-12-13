# Native Mac setup and routing, 13 December 2026

[PR #6](https://github.com/TypeTerrors/go_sync/pull/6) · [Progress](../SETUP_PLAN.md#mac-qualification-on-13-december-2026) · [Activity walkthrough](../media/walkthroughs/e03-macos.gif)

The Mac passed local setup, delivery, restart, desktop and offline guide checks after fixes. Eight walkthroughs require changes to startup or installed services. The separately launched app’s Terminal permission and physical discovery are still open.

## Builds

This run used a local Apple M4 Max, macOS 26.6.2 (25G83), native arm64, 1800 × 1169 points at 2×, Go 1.26.1, Xcode 26.6 and Python 3.14.7. Tests used private temporary homes and synthetic files. The existing tray stayed up. No startup entry, installed service, network setting or production library changed.

The remote `feature/cascade-setup-and-routing` head was `22618d0fb18e8b85af3ff7822a04db84a147a78d`. Its push runs for regression tests, native desktop builds and the desktop installer passed. The first local `make desktop` failed because Homebrew moved Go’s license outside `libexec`. A temporary GOROOT view exposed that keg’s own license to the **unchanged** build. Both executables reported `dev-22618d` and the full commit. The extracted stock files had these local hashes.

| Stock artifact | SHA-256 |
| --- | --- |
| ARM64 desktop ZIP | `f8b4abe15b0c5fbdd6c2dbefddfffac0cda91f297443477066a92d20501d7fda` |
| Bundled `gosync` | `03ca7fd1d13bcb8f9a177e0a93726c39d3e660e6e1887df101ea5d6e8761cd3c` |
| Bundled `gosync-desktop` | `a56f62adbbf66e124d6541b55b87690e12ab5ec9293f3efc681772f23d043eb1` |

The corrected package at `35562cfa16e723a5c8ee700371555432ac59f6a6` built normally in a clean clone. Both binaries reported `dev-35562c`, that full revision and `vcs.modified=false`. At `4510aea` the extracted app passed the repeated wizard, transfer, menu and window checks, including Activity and Settings when opened through LaunchServices. The intervening packages below identify where each change was tested. These are local development packages. Signature verification does not establish notarization or a first download through Gatekeeper.

Two clean builds of `4510aea`, one restored from a local Git bundle, produced identical executables and offline guide ZIPs. The desktop ZIP differed even though all 394 entries matched. `ditto` timestamped its generated `__MACOSX` directories independently. The packaging fix normalizes ZIP headers after collecting the native metadata, using the commit time or `SOURCE_DATE_EPOCH`. Applying it to both archives produced identical ZIPs with unchanged entries and modes. Both extracted apps passed strict signature verification. To repeat, build twice from clean copies of the same commit with the same toolchain and umask, compare the two ZIPs with `cmp` and verify the extracted bundle below.

At `d33243662135460a10452620a278e5a3383fe152` two clean builds produced the same ARM64 desktop ZIP (`e2db919e5f2231b6c45a5388c7c41489f1249d3014f413da15653701f7da8e8a`) and media ZIP (`3ea41012445be3d5c0615d51d509ca45b9042f32140900dc5cc13e08e338ea2c`). Archive Utility extracted both executables intact. LaunchServices opened the staged app and the detached 24 MiB transfer, stop, restart and tray quit passed. Finder wrote a late `.DS_Store` after the host exited. It was the sole remaining file in the disposable directory and was removed with that directory.

## Reproduced and corrected

| Original observation | Retest |
| --- | --- |
| A second Solo profile under `/tmp` timed out with “unable to reach the downloads host” on first open. The launcher hashed a different path from the daemon after it created the directory. | `e76684c` resolves existing ancestors before choosing the socket. The long path, socket-length boundary, Saved command, new device and bare return to the first profile passed. The same scenario still failed against stock. |
| Activity cleared selected detail text during updates. Named LAN appeared as a configuration fault in Settings. | `0faa681` and `ecc3e76` passed the native refresh, reordered rows, copy, mode labels and independent incoming settings checks. The Named LAN labels used fixture data. |
| Leaving the destination editor open for 132 seconds reported a changed peer despite an unchanged device. Existing configuration selection after 122 seconds hit a deadline. | `26b019e` and `c7f214a` give each command a fresh timeout. Both real dialogs succeeded after waits of 132 and 124 seconds. Closing the tray still cancels pending work. |
| Canceling explicit desktop setup could turn Start into default attachment. A new `--local-only` profile also saved an automatic LAN policy. | The first failure used a fake command runner and the second used startup preparation without listening. With `1f9a486` and `c7f214a`, Cancel → Start returned to **This device**. Solo reopened with discovery off, the same device and no `lan.json`. No Open LAN trial ran. |
| A captured `--tray` launcher kept stderr open beyond 35 seconds. A separate Automation timeout reported only “signal: killed”. | `390b16e` returned in 0.01 seconds with the tray running. `f34ca87` covers actionable timeout guidance in a Darwin test. The cancellation test now synchronizes with the child and passed 100 repetitions. |
| Packaging assumed the upstream Go layout. A receiving test also depended on the caller’s umask. | `3cfc36c` verifies the Homebrew license fallback. `74b117f` sets the test file mode explicitly. Private and ordinary umasks passed. |

## Observed behavior

| Scope | Result |
| --- | --- |
| Setup and Solo | At 72 × 20, preview and cancel created no profile, network socket or login item. F1 returned to the draft. Bare, `downloads` and `--mode=terminal` shared a host. A local catalog returned a synthetic title. **Quit and resume later** stopped at 3,145,728 bytes. The same paused job resumed with a new process and HTTP offsets `[0, 3145728]`. The corrected wizard test passed three consecutive repeats. |
| Cascade routing | On **both** stock and corrected packages, Mini → Movies and Studio → Series each verified a prefix during a 3 MiB hold. Neither final directory exposed a partial. With Studio stopped, one receipt blocked safe exit. Its restart restored both signed confirmations. Spare received no job. Both copies survived deletion of the origin and receiver restarts. One GET. Batch review, cancellation, revocation, missing grants, collision preservation and deliberate correction passed. |
| Desktop | Menu bar → Activity and Settings, simultaneous windows, close, reopen, minimize and copy passed. On stock, a 24 MiB job moved from 8 to 16 MiB with both UIs closed. Reattachment preserved the PID, identity and job. One GET. An explicit stop and restart changed the PID and preserved the completed file. A supervised host disabled Stop and rejected a competing owner. |
| Terminal and temporary folders | The CLI-launched tray opened Search, Transfer Manager and Send a Folder in Terminal. A live row reopened the same session. A 42-byte change arrived with the terminal closed and matching manifest and receipt. A reverse offer reached the selected inbox. The separate live Terminal fixture passed 8 checks. The PTY fixture passed 22, including 24 signal detachments and sizes down to 48 × 20. The session suite passed 87. |
| Folder Sync | The wizard rejected a populated join, accepted an empty one and propagated edits both ways, rename and deletion. A private pair also exercised Finder, Rescan, Pause and Resume. The staged change remained absent for 26 seconds while paused, then arrived on the same running peers. |
| Receiving and storage | Manual approval, Off, Automatic, inbox selection, label grants, hints, rename, revocation and removal passed. A sender could not read private paths. Stale drafts failed after restart. A `50da724` receiver still delivered and retained identity and files after upgrade with no inherited grants. APFS `/tmp` and `/private/tmp` aliases, directory replacement, blocked restart and one-GET correction passed. |
| Desktop invitations | For E43/E44 the test processes had additional restrictions denying UDP and outbound IP traffic. Issuance and joining created separate identities under one authority. Discovery was unavailable. With the same identities relaunched on explicit loopback peers, the receiver verified 2 MiB before completion, then all 8 MiB with one GET and a signed receipt. |

One mixed-version run after the receiver restart showed **offline** instead of the expected **access refused**. The old test passed eight immediate repeats, but a separate probe showed the stopped receiver still listed online for 5.01 seconds. The upgrade test now waits for Atlas to observe Mini offline before starting the new process. It still requires the same identity, the original file, zero grants and an explicit refusal. Four consecutive upgrade runs and the complete settings fixture passed.

Independent file reads produced these SHA-256 values.

| Synthetic file or trial | SHA-256 |
| --- | --- |
| Solo, 8,388,925 bytes | `d63f8baa6c50ce733c075b91ca65fadcce2f7663405d0e31a005401d7c2a8eaa` |
| Two selected receivers, 8,388,927 bytes | `9427ea894c45f74ed3713579fed0f0eb5c1320518f3776e564f9b9c5ee568bc0` |
| Detached desktop, 24 MiB | `206320acc7e9ae70b2e614a2a98ef92a9aa6b3b21cb0aa378c5c16c1a4b0e993` |
| `Clouds.txt` | `b799a602ebac08d2fca5122ceb5a64ded4f5a09b49b42fd43e86c3d08ee4c39b` |
| Folder Sync after Resume | `f82cb254f5a322ff1fec1017c1c209240201c10a1e6f19e823ef34ba807865e3` |
| `Harbor.bin` | `7d212b9c884f5c77896de960ae17cc341cda43b14d6a971f34ca29ebd4badf7f` |

## Reproduce on one Mac

Use a clean checkout with Go, Xcode, [terminal and recording dependencies](../demo/README.md#recording-environment) and an empty output directory. Run in a graphical test session. Keep ordinary homes, other services and live networks out of these tests. The helpers provision disposable local profiles. The package path below is for Apple Silicon.

```sh
make desktop
out=$(mktemp -d) || exit 1
ditto -x -k dist/gosync-desktop-darwin-arm64.zip "$out"
app="$out/GoSync.app"
CLI="$app/Contents/MacOS/gosync"
codesign --verify --deep --strict "$app"
"$CLI" --version
"$app/Contents/MacOS/gosync-desktop" --version
sh scripts/test-macos-windows.sh
python3 integration/setup_wizard.py "$CLI" --loopback
python3 integration/selected_receivers.py "$CLI" --loopback
python3 integration/peer_routes.py "$CLI" --loopback
python3 integration/peer_navigation.py "$CLI"
python3 integration/peer_settings.py "$CLI"
bash integration/check-storage.sh "$CLI"
python3 integration/tui.py --binary "$CLI"
python3 integration/sessions.py --binary "$CLI"
```

For compatibility add `--previous /path/to/previous/gosync` to `peer_settings.py`. Run `python3 integration/macos_terminal.py --binary "$CLI"` separately with normal Terminal consent. Remove the test-only session directories printed by these helpers after reviewing them. They contain private identities.

For a manual trial, use a fresh test home and `"$CLI" --tray --setup`. Cancel the first sheet, choose **Start GoSync → Use this computer only**, then open Activity and Settings. Paste the URL from `python3 integration/peer_demo.py` into **Search & Download**. Check the two holds, reattachment and digest as described in the [Mac procedure](../demo/MACOS.md). Use only Solo or explicitly provisioned invitation profiles for local checks. Keep the [login matrix](../demo/MACOS.md#test-login-logout-and-windows) separate.

The local Go checks covered module verification, vet, 18 packages under the race detector and three desktop race runs on six packages. The exclusions below keep the live LAN and DHT tests out of this run. Nine build tests and 15 installer tests passed, including native JXA. The Python integration suite passed 19 checks and skipped Linux inotify. The eight storage guard tests also passed under `python3 -O`.

```sh
go mod verify
go vet ./...
go vet -tags desktop ./...
CGO_ENABLED=1 go test -race -count=1 -timeout=6m \
  -skip '^Test(BareHashDiscoversMetadata|DownloadsLAN|DownloadsAutomaticLAN)$' ./...
CGO_ENABLED=1 go test -race -tags desktop -count=3 ./internal/desktop/... ./cmd/tray
python3 scripts/test-build-version.py
python3 scripts/test-installer.py
python3 -m unittest discover -s integration -p 'test_*.py'
```

## Recordings and offline guide

E03 Activity was the pilot, 15.05 seconds at 930 × 978. Window and menu captures, cropped terminal contents, fictional names and deliberate holds were reviewed for readability and privacy. The [manifest](../demo/walkthroughs.json) retains each clip’s actual build. The 52 Mac variants contain 201 frames. Eight use `22618d0`, eight `ecc3e76`, 21 `26b019e`, ten `1f9a486` and five `c7f214a`. The separate shared A13 refresh uses `f34ca87`, a synthetic legacy file and a dry run followed by a new private workspace.

```sh
make check-guides
python3 docs/demo/offline.py --zip "$out/gosync-walkthroughs.zip"
ditto -x -k "$out/gosync-walkthroughs.zip" "$out/guide"
swift scripts/test-macos-guide.swift "$out/guide/GoSync/index.html" \
  "$app/Contents/Resources/Walkthroughs.html"
python3 docs/demo/controls.py --strict-native
```

`make check-guides` passed for 299 topics, 520 controls, 76 reviewed files, 344 GIFs with stills and steps, documentation links and nine guide tests. Native WebKit opened both editions at 1260 × 970 and 390 × 820. Search, history and 60 GIF start/stop checks passed, covering every Mac clip. **Strict native exited 1.** A21, E21, E22, E24, E40, E41, E53 and E54 require a disposable login session and permission to change startup or remove a service. No substitutes were recorded. Ubuntu A15, E02, E23 and E25 still show the old one-Up shortcut.

## Open checks

- **LaunchServices and Terminal.** Archive Utility extracted the verified ZIP. A Finder Automation request remained pending, so the move into the disposable Applications directory was completed by a filesystem rename. LaunchServices opened the staged app with the saved Solo profile. **Search & Download** timed out after 120 seconds with no new test terminal. The peer survived and Activity reopened. No GoSync-to-Terminal consent decision was observed. Repeat all three Terminal commands from the staged app after normal macOS consent. The successful CLI-launched tray and Terminal fixture do not cover this path.
- **[Mac and Spark](../LAN_TESTING.md#private-mac-to-spark-discovery).** Clean stock Mac ARM64 and Linux ARM64/AMD64 developer CLI ZIPs passed checksum, extraction and embedded-revision checks. The Mac CLI rejected empty input and an interface without saved membership, creating no group or state. Read-only preflight saw a direct private route on `en0` and `enP7s7`, but the machines were not isolated from everyday networks. Recheck links in the lab before discovery, restart and delivery. No physical transfer or multicast result is claimed for this revision.
- **[Mac and disposable Plex](../LAN_TESTING.md#native-origin-and-ubuntu-receiver).** The native seeder was cross-checked by checksum. The Spark had Docker but lacked FFmpeg and a local pinned Plex image. The Mac had no active Docker engine. Use an isolated Ubuntu receiver with local images, a matching stock GoSync receiver, two empty test libraries, test-only SSH back to the Mac and loopback-only bootstrap DNS. Require the two named interfaces, no partial items, exactly one final rename, automatic indexing and matching hashes and receipts. Indexing and playback are separate checks.
- **Other hardware.** The private torrent, damaged-piece recovery and removable-drive tests need isolated lab DNS or disposable storage. HTTP interruption, APFS alias and directory-replacement checks above do not cover these cases.
