# Setup, routing and peer settings

Work from `feature/cascade-downloads` at `50da724` in a separate local branch. Keep the quick launch and existing identities intact. Run the steps in order. A checked item needs evidence from the indicated behavior. Leave physical checks open until exercised.

## 1. Make setup optional and transactional

- [x] Connect `gosync --setup` and the terminal setup entry to a real Bubble Tea wizard. Keep bare launch, automatic service attachment and legacy profile selection working. Treat existing profiles as distinct from new ones. Never rewrite one while trying a preset.
- [x] Offer **Solo**, **Cascade** and **Folder Sync**. Place choices and plain language on the left, an animated example on the right. Include visible Previous, Next, keyboard controls, a static option and a readable fallback for smaller terminals.
- [x] Show a summary and require explicit Apply. Moving, editing, going back and cancelling must leave files, listeners and autostart unchanged. Reject bad inputs without starting a different mode. Test fresh and existing homes through a real terminal.
- [x] Solo keeps downloads on this device. Cascade uses a private group, an origin chosen by starting each download, one or more receiving services, verified relays and independent copies. Show at least two labeled destinations. Folder Sync uses trusted identities and a seed or empty join folder. Explain that creates, edits, renames and deletions continue to propagate. A project is one example. Use the existing engines and never silently enable Open LAN from the wizard.

## 2. Route a single job to multiple receivers

- [x] Trace target IDs, saved options, destination reservations, signed manifests, receipts and restart behavior. Keep automatic routing and deliberate targeting distinct. Show receiver → destination rows at review, including the default inbox, offline, unavailable and approval states. A folder choice cannot silently widen or change the recipient set.
- [x] Keep the receiver's existing authorized, versioned labels and opaque IDs. Enforce one choice per selected receiver. Reject another receiver's selection, stale or revoked access, and explicit choices that cannot be honored. Preserve intentional defaults and late arrivals without silently rerouting.
- [x] Drive one origin and at least two isolated receivers on the same job. Check different folders, duplicate labels across peers, an excluded or late peer, loss of permission, a blocked destination and restart. Verify final-only publication, SHA-256 on each peer, individual signed confirmations and retention after deleting the standalone origin copy.

## 3. Delegate a bounded set of receiving settings

The first slice covers a running standalone receiving service. A private, direct sender or service can be its administrator. The local owner grants a full certificate fingerprint read access to the receiving mode. Editing that mode, selecting specific inbox aliases, renaming specific labels and changing individual destination/sender pairs each require separate grants. The owner can replace or revoke the grant on the receiver. The receiver alone registers and pins inbox directories. A destination that limits senders cannot become an inbox. Service-managed folders, self-granted sending rights, paths, network configuration, credentials, trust membership, process control, Folder Sync configuration and further delegation are outside this protocol.

One edit per review. Recheck the grant, revision and affected resource under the receiving-policy lock. Invalidate open drafts on restart. A disconnected client must read current state before trying an uncertain edit again. Test grants and ordinary sending in both directions so neither one implicitly authorizes the other.

- [x] Require a direct authenticated peer and an explicit receiver-issued administrator grant. Bind grants to identity and capability, independently of sending permissions. Deny by default, including Open LAN. Store grants on the receiver. Provide local inspection, revocation and recovery even after a restart.
- [x] Support **Peers → select peer → Settings**, a draft, review and explicit Apply. Keep network, trust, process execution, identities and secrets outside the protocol. Permit receiving mode and only locally authorized inbox or label choices. Constrain any editable sender grants to explicit receiver limits. Document exactly which operations stay local and why.
- [x] Validate on the receiver and compare a revision inside the same update as the write. Handle offline, unsupported, refused, stale and uncertain outcomes separately from a verified acknowledgement. Exercise read/write, unauthorized access, revocation, invalid edits, concurrent changes, restart persistence and local recovery through isolated processes.

## 4. Document, qualify and hand off

- [ ] Lead with the three presets and a receiver → folder example. Include a screenshot or short walkthrough of the actual wizard using fictional data. Explain local deletion, group trust, the safe administration boundary and rollback.
- [ ] Exercise the native CLI and terminal on Linux ARM64 with private synthetic fixtures, run relevant Go, race, integration and guide checks, and perform bounded packaging and compatibility checks. Verify generated files and inspect outgoing changes.
- [ ] Record evidence, failures corrected, limitations and outstanding Mac or physical tests. Keep commits local. No deployment, production data, Open LAN tests, system service changes, push, merge, pull request or release.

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
- The resize regression first submitted a hidden review. The fix retained it at 68 × 18 with zero requests and restored it at 96 × 28. Status refreshes keep reviewed choices fixed. Unit tests distinguish identical short IDs and wide labels on the 72 × 20 review and show the complete values before changing settings.

### Delegated settings

- `integration/peer_settings.py` exercised the real local owner CLI, mTLS service and 72 × 20 terminal with three private identities. A sender without a grant was refused. Read-only, cancel, stale edit, mode recovery from off, a pinned inbox, a renamed label, one delegated sender pair, offline handling, revocation during review, restart and local recovery passed. An actual file arrived in the chosen inbox and matched its SHA-256 digest.
- A refresh immediately after reconnection originally trusted a stale offline UI snapshot. It now asks the host for the current authenticated link. The repeated test passed. `integration/setup_wizard.py` also exercised an authorized temporary sender using a private Named LAN phrase. The phrase alone granted no authority.
- The previous packaged Linux ARM64 receiver at `50da724` reported the operation as unsupported. A folder-specific delivery and receipt still worked. Upgrade kept the identity and file with zero admin grants. This used the optional `--previous` argument to the private settings fixture.
- Targeted race tests passed three runs. They exercise simultaneous conflicting writes, replaced directories, service-owned destinations, missing and wrong identities, ambiguous acknowledgements, hidden review, late replies, duplicate Apply and revocation. Tests of untrusted policies use inert values without starting a public service.
