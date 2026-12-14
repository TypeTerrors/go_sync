# Setup, routing and peer settings

Work from `feature/cascade-downloads` at `50da724` in a separate local branch. Keep the quick launch and existing identities intact. Run the steps in order. A checked item needs evidence from the indicated behavior. Leave physical checks open until exercised.

## 1. Make setup optional and transactional

- [x] Connect `gosync --setup` and the terminal setup entry to a real Bubble Tea wizard. Keep bare launch, automatic service attachment and legacy profile selection working. Treat existing profiles as distinct from new ones. Never rewrite one while trying a preset.
- [x] Offer **Solo**, **Cascade** and **Folder Sync**. Place choices and plain language on the left, an animated example on the right. Include visible Previous, Next, keyboard controls, a static option and a readable fallback for smaller terminals.
- [x] Show a summary and require explicit Apply. Moving, editing, going back and cancelling must leave files, listeners and autostart unchanged. Reject bad inputs without starting a different mode. Test fresh and existing homes through a real terminal.
- [x] Solo keeps downloads on this device. Cascade offers automatic LAN participation, a shared password or individual invitations. Choose the receiving role independently. Each download has one origin, verified relays and independent copies. Show at least two labeled destinations. Folder Sync uses trusted identities and a seed or empty join folder. Explain that creates, edits, renames and deletions continue to propagate. A project is one example. Use the existing engines and never silently enable Open LAN from the wizard.

## 2. Route a single job to multiple receivers

- [x] Trace target IDs, saved options, destination reservations, signed manifests, receipts and restart behavior. Keep automatic routing and deliberate targeting distinct. Show receiver → destination rows at review, including the default inbox, offline, unavailable and approval states. A folder choice cannot silently widen or change the recipient set.
- [x] Keep the receiver's existing authorized, versioned labels and opaque IDs. Enforce one choice per selected receiver. Reject another receiver's selection, stale or revoked access, and explicit choices that cannot be honored. Preserve intentional defaults and late arrivals without silently rerouting.
- [x] Drive one origin and at least two isolated receivers on the same job. Check different folders, duplicate labels across peers, an excluded or late peer, loss of permission, a blocked destination and restart. Verify final-only publication, SHA-256 on each peer, individual signed confirmations and retention after deleting the standalone origin copy.

## 3. Delegate a bounded set of receiving settings

The individual grants below apply to regular private groups. [YOLO](PEER_SETTINGS.md#yolo) is a separate, explicitly selected password group for reciprocal receiving controls.

The first slice covers a running standalone receiving service. A private, direct sender or service can be its administrator. The local owner grants a full certificate fingerprint read access to the receiving mode. Editing that mode, selecting specific inbox aliases, renaming specific labels and changing individual destination/sender pairs each require separate grants. The owner can replace or revoke the grant on the receiver. The receiver alone registers and pins inbox directories. A destination that limits senders cannot become an inbox. Service-managed folders, self-granted sending rights, paths, network configuration, credentials, trust membership, process control, Folder Sync configuration and further delegation are outside this protocol.

One edit per review. Recheck the grant, revision and affected resource under the receiving-policy lock. Invalidate open drafts on restart. A disconnected client must read current state before trying an uncertain edit again. Test grants and ordinary sending in both directions so neither one implicitly authorizes the other.

- [x] Require a direct authenticated peer and an explicit receiver-issued administrator grant. Bind grants to identity and capability, independently of sending permissions. Deny by default, including Open LAN. Store grants on the receiver. Provide local inspection, revocation and recovery even after a restart.
- [x] Support **Peers → select peer → Settings**, a draft, review and explicit Apply. Keep network, trust, process execution, identities and secrets outside the protocol. Permit receiving mode and only locally authorized inbox or label choices. Constrain any editable sender grants to explicit receiver limits. Document exactly which operations stay local and why.
- [x] Validate on the receiver and compare a revision inside the same update as the write. Handle offline, unsupported, refused, stale and uncertain outcomes separately from a verified acknowledgement. Exercise read/write, unauthorized access, revocation, invalid edits, concurrent changes, restart persistence and local recovery through isolated processes.

## 4. Document, qualify and hand off

- [x] Lead with the three presets and a receiver → folder example. Include a screenshot or short walkthrough of the actual wizard using fictional data. Explain local deletion, group trust, the safe administration boundary and rollback.
- [x] Exercise the native CLI and terminal on Linux ARM64 with private synthetic fixtures, run relevant Go, race, integration and guide checks, and perform bounded packaging and compatibility checks. Verify generated files and inspect outgoing changes.
- [x] Record evidence, failures corrected, limitations and outstanding Mac or physical tests before publication. Keep the initial qualification local. Exclude production data, live Open LAN tests and changes to installed services.

## Evidence

### Setup

- Linux ARM64, isolated private test networks. `integration/setup_wizard.py` drove the real binary in a PTY. Preview, cancel and Back left the profile absent with no sockets. Applied Solo survived a bare restart. In-app setup preserved the selected peer. Two Named LAN peers discovered each other and verified delivery. Two invited Folder Sync peers exchanged creates, edits, renames and deletion after rejecting a nonempty join.
- Losing the `group` directory after writing preferences could make the next launch create a fresh Open LAN identity. A regression test exercises startup preparation without opening sockets. In the private fixture both the launcher and foreground host refused an incomplete profile and kept its policy untouched. Restoring the original group brought back the same Named LAN ID.
- The private synthetic torrent recovery test in `integration/peer_sources.py --solo-recovery` repaired an interrupted Solo download and matched all 30 files. Native service attachment, terminal hangup and 72 × 20 menu navigation passed.
- Wizard and profile tests ran twice with the Go race detector. The tests cover concurrent Apply, a redirected profile slot, missing volumes, unsafe folders, invalid identities, masked input, reduced motion and a hidden review on a small screen. The wizard never installs a login item. A separate profile is created when an existing profile is present.
- Saved commands use a quoted home-relative path when available. The PTY fixture reopened the second profile with the displayed arguments, confirmed a different identity, closed it and returned to the original with a bare launch.

### Routing

- In an isolated network, `integration/selected_receivers.py` drove a single pasted link through the native terminal. Mini and Studio both advertised Movies and Series. The origin chose Mini → Movies and Studio → Series. Both had verified prefixes while the source was blocked at 3 MiB. Neither destination contained a partial file.
- `integration/routed_magnet.py` drove a private magnet from the actual wizard and terminal to the same two labels. The seeder saw no queries before confirmation. Each receiver retained the exact 30-file tree and a separate receipt. Taking one nested track offline on Studio blocked disconnect despite a complete copy on Mini. Restoring it renewed the proofs.
- One proof out of two produced an exit warning. Restarting the interrupted receiver completed the second copy and earned its own receipt. Both SHA-256 digests matched after removing the synthetic original and restarting the receivers. A late non-target got nothing. A late selected inbox kept an existing file under its original name.
- Duplicate choices, cross-peer IDs, an excluded peer, a remembered folder on an offline target and revoked access all failed before fetching. Revocation **after** admission initially allowed the final rename. The new policy check blocked it and the owner recovered locally after restart without another fetch. `integration/peer_routes.py` also passed default selection, batch review and correction after restart.
- The server, download engine and terminal passed race tests in a private namespace with the live Open LAN test excluded. Deliberately targeting devices requires each one's proof. An automatic, untargeted job without named routes keeps its existing one-service handoff.
- Recording the offline walkthrough exposed a missing reconnect hint. Review also found that toggling the last individual receiver could restore delivery to everyone. The receiver list now preserves that target until the user selects **All eligible devices** or adds another target. The terminal and race tests covered repeated Space, a replacement receiver and an explicit return to automatic delivery. The wizard now explains the lifetime of the selected role.
- A separate packaged run of `integration/peer_roles.py` called only `two_days(binary, named=True)` in a private namespace. The downstream device verified chunks through a relay before the origin finished. After origin exit and holder restart, the offline service caught up. Reopening the send-only terminal did not restore the removed file or import the group’s other files. The next download cascaded successfully. The test used a short restart interval, with no overnight wait.
- The resize regression first submitted a hidden review. The fix retained it at 68 × 18 with zero requests and restored it at 96 × 28. Status refreshes keep reviewed choices fixed. Unit tests distinguish identical short IDs and wide labels on the 72 × 20 review and show the complete values before changing settings.

### Delegated settings

- `integration/peer_settings.py` exercised the real local owner CLI, mTLS service and 72 × 20 terminal with three private identities. A sender without a grant was refused. Read-only, cancel, stale edit, mode recovery from off, a pinned inbox, a renamed label, one delegated sender pair, offline handling, revocation during review, restart and local recovery passed. An actual file arrived in the chosen inbox and matched its SHA-256 digest.
- A refresh immediately after reconnection originally trusted a stale offline UI snapshot. It now asks the host for the current authenticated link. The repeated test passed. `integration/setup_wizard.py` also exercised an authorized temporary sender using a private Named LAN phrase. The phrase alone granted no authority.
- The previous packaged Linux ARM64 receiver at `50da724` reported the operation as unsupported. A folder-specific delivery and receipt still worked. Upgrade kept the identity and file with zero admin grants. This used the optional `--previous` argument to the private settings fixture.
- Targeted race tests passed three runs. They exercise simultaneous conflicting writes, replaced directories, service-owned destinations, missing and wrong identities, ambiguous acknowledgements, hidden review, late replies, duplicate Apply and revocation. Tests of untrusted policies use inert values without starting a public service.

### Linux ARM64 verification on 13 December 2026

The initial package was built from `03ba11b6ceb80a53899dff99fc835295db763813` on `feature/cascade-setup-and-routing`. The evidence commit `830228d` changed only this checklist. See the [wizard](SETUP.md), [receiver settings](PEER_SETTINGS.md) and [isolated test instructions](demo/README.md#check-setup-and-delivery-on-linux).

| Check | Result |
| --- | --- |
| Native terminal and previous receiver | `make check-setup` passed all eight fixtures with the extracted CLI and the previous `50da724` Linux ARM64 package. These included terminal navigation at 72 × 20, 80 × 24 and 96 × 28, discovery in both startup orders, private delivery and damaged torrent recovery. |
| Go 1.25.5 | `go vet ./...` and `go test -race -count=1 -timeout=180s -skip '^TestDownloadsAutomaticLAN$' ./...` passed in an isolated namespace. 18 packages ran tests. Another 22 focused tests passed twice on the disposable private interface, including publication on a second filesystem. |
| Desktop and compatibility | Desktop-tagged vet and race tests passed on six packages. 15 GTK dashboard checks passed on a virtual display. The CLI and tray identified the same commit. A temporary dpkg root upgraded from `50da724` and accepted the old private invitation. |
| Build checks | `go mod verify` passed. `make generate_proto` left no differences. All 14 Python integration helper tests, seven build tests and 14 installer tests passed. The macOS installer script test requires native JXA. Linux AMD64 and Darwin ARM64/AMD64 CLIs cross-compiled and passed build metadata checks only. |
| Guides | 14 new and 23 refreshed recordings. `make check-guides` checked 520 controls, 292 GIFs and stills, 2,130 links at the tested revision (2,133 with this report) and eight guide tests. WebKitGTK opened both offline editions, searched and navigated the guide at desktop and phone widths, and played the wizard, routing and settings clips from the media archive. |

Two clean local checkouts produced identical development artifacts with `make desktop` and `python3 docs/demo/offline.py --zip dist/gosync-walkthroughs.zip`. These hashes refer to the tested source above.

| File | SHA-256 |
| --- | --- |
| `gosync-desktop-linux-arm64.deb` | `6ada820637c6f21934ca87797eb74e1e3667d12ba8980040b9903ea852019be4` |
| `gosync-walkthroughs.zip` | `e2569d8335718283583ccfddb1d234c853032d4aa64daa1393aff346b1c89270` |

### Local changes

| Commits | Main paths and changes |
| --- | --- |
| `4525ba4` | This ordered checklist, before implementation |
| `ce7dd21`, `3e6b23c` | `cmd/server/peer_setup.go`, `internal/cascade/wizard*.go`, `internal/peerprofile` and host startup, including interrupted setup |
| `12b0503`, `e0b1ec1`, `453338d` | `internal/cascade` review and targeting, `internal/downloads` reservations, publication and delivery proofs, saved commands, resize and label handling |
| `3f30fc6` | `cmd/server/peer_admin.go`, `internal/control`, `internal/downloadmodel`, `internal/downloads`, `internal/cascade/peer_settings*.go` and `proto/download*` |
| `b6b73e8` | `Makefile` and `integration/`, including the private multi-file magnet test |
| `03ba11b` | `readme.md`, `docs/`, recordings and `scripts/test-offline-guide.py` |

### Follow-up checks for [PR #6](https://github.com/TypeTerrors/go_sync/pull/6)

- The first GitHub run exposed a race in the session handler. Cleanup could replace a successful RPC, a normal transfer yield or an actual checksum failure with a cancellation. The focused test reproduced all three outcomes. With `c75271a` it passed 100 runs. Eight additional runs covered yielding transfers and cancellation of stalled streams. The CLI session checks passed with three temporary peers.
- Both Mac architectures exposed a test that expected the user-supplied spelling of the temporary inbox. `719c397` compares the stored folder with its physical path and checks that the entire directory pin survives a restart. The path protections are unchanged.
- On Linux ARM64, vet and the private race suite passed at `719c397`. Two clean builds produced identical packages. The isolated upgrade from `50da724` retained the old invitation.
- A repeated routing test queried the temporary sender during socket teardown. The fixture now waits for the observed socket to disappear and independently checks that the sender is stopped before deleting the test copy. Four consecutive runs passed with both receiver digests intact.

### Mac qualification on 13 December 2026

See [builds, failures, per-device results, digests and reproduction steps](results/MACOS_SETUP.md). Stock refers to `22618d0fb18e8b85af3ff7822a04db84a147a78d`. Corrections were tested in local packages on Apple Silicon.

- [x] Build and verify the native app. Exercise the wizard, extra profile, Solo interruption and resume, Cascade, private Folder Sync and small terminal layouts. Reproduce the stock first-open timeout through the Saved command and verify the fix.
- [x] Exercise the menu bar, Activity, Settings, Terminal from the CLI-launched tray, live service attachment, deliberate restart, receiving grants, private storage and APFS aliases.
- [x] Route one job to two independent folders over loopback. Interrupt one receiver and require both signed receipts, both hashes, an empty excluded peer and one upstream request. Preserve copies after deleting the test origin.
- [x] Start with E03 Activity, record 52 of 60 native Mac variants and refresh shared A13. `make check-guides` and native WebKit checks passed in both offline editions.
- [x] Check stock hardware archives and routes read-only. Require both hardware interfaces in the native Plex test before preflight.
- [x] Compare two clean builds after restoring the local Git bundle. Verify identical desktop and walkthrough ZIPs at `d332436`, Archive Utility extraction and the upgraded receiver’s authorization after an observed disconnect.

### Cascade setup follow-up on 13 December 2026

The [terminal wizard](SETUP.md#cascade) separates participation from receiving in `4c397bd`, based on the PR #6 merge `ac17808`. The enlarged diagrams and ten updated shared walkthroughs use application commit `098b28eeb229879fb748abe37704bcade48aff7a`. Launch shortcuts, saved defaults and the separate native tray dialog keep their existing behavior.

- [x] On Apple Silicon, macOS 26.6.2, preview both automatic choices at 72 × 20 and 96 × 28. Check the Open LAN warning and cancel. Run `go test -race ./internal/cascade ./cmd/server -run Wizard` to check Apply with an inert callback and inspect disposable policy files without starting a host. No live Open LAN trial was run.
- [x] Inspect the three examples at 72 × 20, 80 × 24, 88 × 22, 96 × 28 and 118 × 34. Run `go test ./internal/cascade -run 'Wizard(Diagram|CascadeProgress|FolderChanges)'`. Solo ends at this computer. Both Cascade receivers start during the download and finish at 100%. The Folder Sync example shows an edit coming back, a rename and a deletion on both computers. The [Mac preview steps](demo/MACOS.md#check-setup-on-one-mac) cover motion and stills without starting a peer.
- [x] Follow the [Mac loopback steps](demo/MACOS.md#check-setup-on-one-mac). Solo resumed from 3 MiB. Two stopped Named LAN profiles saved matching derived keys and different roles. An invited receiver verified zero bytes before approval, then returned a signed receipt. Both digests matched with one upstream request. Folder Sync propagated edits, rename and deletion. The two-receiver routing and restart checks passed.
- [x] In an ARM64 Linux guest with no external network adapter, run `docs/demo/isolated.sh python3 integration/setup_wizard.py "$CLI"`. A status request initially raced the temporary sender closing its socket. The fixture now waits for that socket to disappear and checks stopped status independently (`3020952`). Three consecutive runs passed, including password-based discovery, service attachment and handoff. The private `integration/routed_magnet.py` fixture also delivered 30 verified files per receiver with independent receipts. Use [the isolated setup procedure](demo/README.md#check-setup-and-delivery-on-linux) to repeat.
- [x] Record A08–A11, A22 and A36–A40 using the stock terminal in isolated Linux test homes. [A36](walkthroughs/startup.md#a36) shows both questions. [A22](walkthroughs/startup.md#a22) previews manual approval without applying. [A40](walkthroughs/startup.md#a40) starts a password-protected receiver. `make check-guides` passed for 344 GIFs, 299 topics and 523 controls. The eight outstanding native login recordings remain separate.
- [x] Illustrate [Solo, Cascade and Folder Sync](../readme.md#solo) before the terminal walkthroughs. The [renderer](demo/README.md#readme-illustrations) produced three looping GIFs and matching stills. Two renders on the Mac matched byte for byte. The local README preview loaded in WebKit at widths from 320 to 1100 pixels. Run `make check-guides` to check the illustrations and the recordings separately.

### Password groups with shared controls, 13–14 December 2026

The local `feature/yolo-inbox` branch starts at `38f0175`. `c338008` adds [YOLO](PEER_SETTINGS.md#yolo) and `efdd2a9` improves guidance, checks protected folder names throughout the picker and extends the qualification. Tests use disposable profiles and synthetic data.

- [x] **Enrollment and isolation.** In an ARM64 Linux guest with no external adapter, join two services and a fresh terminal using a generated password. All three discover one another. A different YOLO password and a regular Named LAN using the same password remain separate. Switching from Solo, reopening the default, detaching and reattaching preserve identity. An old desktop action cannot start a stopped service.
- [x] **Reciprocal changes.** Choose an existing inbox, create a new one in the other direction and rename a destination from the third computer. Sender permissions and storage stay unchanged on rename. Turn receiving off, restart, then turn it back on from a different member. Individual grant lists remain empty. Two origins deliver verified parts before completion. Both receivers return signed receipts for each job. All three SHA-256 values match for each file. Repeat with [the isolated fixture](LAN_TESTING.md#yolo-receiving-controls).
- [x] **Mac and desktop.** On Apple Silicon macOS 26.6.2 (25G83), Go 1.26.1, `make test`, `go vet ./...`, desktop-tagged race tests and vet, and `sh scripts/test-macos-windows.sh` passed. The AppKit fixture verifies the selected receiver action, historical rows and window closure. All 16 GTK widget checks passed in an isolated ARM64 Linux guest. [Repeat the Mac terminal checks](demo/MACOS.md#check-setup-on-one-mac). The packaged CLI passed local setup, routing, individual grants, storage recovery and session tests. Ending the disposable local-only tray left its original service running. No login item was installed.
- [x] **Test correction.** Applying the first Mac wizard profile started a private YOLO service with a one-time random password for a few seconds. No peer or transfer appeared. The service and profile were removed. The Mac fixture now saves a second profile without starting it. First-profile enrollment and multi-peer discovery run in the isolated guest.
- [x] **Recordings.** Capture [A44](walkthroughs/startup.md#a44), [A45](walkthroughs/startup.md#a45), [D52](walkthroughs/receiving.md#d52) and [D53](walkthroughs/receiving.md#d53) and refresh A08, A10, A22, A36 and A40 on the clean `efdd2a9` executable. `make check-guides` checks 351 recordings, 306 topics and 555 controls. The [offline guide check](demo/README.md#export-an-offline-guide) covers search, history, 52 Mac variants and 77 playback checks across two widths.

### Remaining physical checks

- [ ] On disposable machines, repeat [YOLO discovery and changes in both directions](LAN_TESTING.md#yolo-receiving-controls) and open the live receiver from Activity through Terminal. Use a fresh group and keep personal home directories and attached storage out of the trial.

- [ ] Repeat Search & Download, Transfer Manager and Send a Folder from the LaunchServices-opened app with normal Terminal permission. The separately staged app opened, but its Terminal request timed out.
- [ ] `python3 docs/demo/controls.py --strict-native` exits 1 for A21, E21, E22, E24, E40, E41, E53 and E54. Use an authorized [disposable login session](demo/MACOS.md#test-login-logout-and-windows) for login items, logout and service removal. Refresh Ubuntu A15, E02, E23 and E25 separately with two Up presses.
- [ ] On an isolated LAN, verify [Mac-to-Spark mDNS discovery and reconnect](LAN_TESTING.md#private-mac-to-spark-discovery) and the [disposable Plex receiver](LAN_TESTING.md#native-origin-and-ubuntu-receiver). Confirm final publication in both synthetic libraries. Repeat the isolated torrent and removable-storage trials separately.

The initial local qualification used synthetic data, private test identities and disposable networks. No public discovery test, live library, installed service or physical network change was part of that run.
