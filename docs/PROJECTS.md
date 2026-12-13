# Work on one project from two computers

Use **permanent folder sync** when you want to edit on A, continue on B, then pick up the changes on A. Both machines can change **and delete** files. They must overlap online to exchange changes, unless another trusted replica bridges the gap.

For independent copies you can remove from your laptop, use [downloads](DOWNLOADS.md) or a [one-time transfer](TRANSFER_SESSIONS.md). For a lost machine or damaged project, go to [recovery](#recover-after-an-incident).

## Set up once

For a guided setup, run [`gosync --setup` and choose **Folder Sync**](SETUP.md#folder-sync). Start with an existing dedicated folder on A and an empty folder on B. Use **Create a group** on A and **Join a group** on B. A first workspace becomes your default. Skip the manual configuration below if you used the wizard.

[Install GoSync](INSTALLING.md) on both machines. These examples use macOS or Linux shells. A has the reviewed project at `~/Projects/atlas`. B starts empty. Back up A before connecting. The explicit configuration below leaves your usual `gosync` startup unchanged.

### 1. Give each machine its own identity

On a trusted provisioning computer, create a certificate authority (CA) dedicated to this project and issue two identities for mutual TLS.

```sh
umask 077
issuer="$HOME/.atlas-issuer"
gosync trust init --out "$issuer/ca"
gosync trust issue --authority "$issuer/ca" --name atlas-a --out "$issuer/a"
gosync trust issue --authority "$issuer/ca" --name atlas-b --out "$issuer/b"
```

Keep the CA signing key offline. Through an authenticated, encrypted channel, deliver the contents of `a` to A and `b` to B, each as `~/.gosync-atlas/identity/`. Never share a peer key between machines. Everyone with an identity from this CA can potentially write to the project. The folder ID groups peers and is public.

On **each machine**, set these paths and verify the bundle. Repeat the first two lines in any new terminal. Keep keys, configuration and state outside the project.

```sh
ws="$HOME/.gosync-atlas"
root="$HOME/Projects/atlas"
chmod 700 "$ws" "$ws/identity"
chmod 600 "$ws/identity/peer-key.pem"
openssl x509 -in "$ws/identity/ca.pem" -outform DER | shasum -a 256
```

Compare the hash with the CA SHA-256 printed by `trust init` over a separate trusted channel. Stop if it differs. [Renew certificates](GUIDE.md#provision-trusted-peers) before expiry (default one year). GoSync has no revocation list. Replace the CA and reissue trusted identities if a key leaks.

### 2. Publish from A

Review the files first. Keep secrets outside the tree. Put [project exclusions](GUIDE.md#project-exclusions) in `~/Projects/atlas/.gosyncignore` **before** publishing. For example, to keep Git metadata, local settings and builds on each machine, use these lines.

```text
.git
.env
.env.*
node_modules/
/dist/
```

The rules travel with the project and collaborators can change them. Adding rules later leaves existing copies in place. Excluding `.git` gives B working files without A’s Git history or index. Keep Git for commits and branches. Treat a checkout or reset inside a synced tree as a change on **both** machines.

On **A only**, seed the existing files once.

```sh
test -d "$root" && gosync init --config "$ws/peer.json" \
  --sync-folder "$root" --state-dir "$ws/state" --identity "$ws/identity" \
  --folder-id atlas --bootstrap seed --receive-mode off
```

### 3. Join on B

On **B only**, create a fresh folder. This command stops if it already exists. Preserve any existing work separately first. Pointing `join` at a populated folder moves its contents to a local `.gosync-local-prejoin-*` archive during initialization.

```sh
mkdir -p "$HOME/Projects" && mkdir "$root" &&
  gosync init --config "$ws/peer.json" \
    --sync-folder "$root" --state-dir "$ws/state" --identity "$ws/identity" \
    --folder-id atlas --bootstrap join --receive-mode off
```

### 4. Start both machines

After successful initialization run this on **both** machines, including after a restart.

```sh
gosync --config "$HOME/.gosync-atlas/peer.json"
```

Leave it running or [use a supervisor](GUIDE.md#run-in-the-background). `--receive-mode off` disables incoming one-time transfers in this workspace. Project sync stays active. Keep each peer’s private state intact. Never share it between devices or repeat bootstrap on restart.

Discovery uses mDNS. Restrict access to the trusted LAN or VPN. If multicast is unavailable, append `--no-mdns --peers 10.0.0.22:50051` on A, substituting B’s address, and use A’s address on B. Permit TCP 50051 between them. Keep mutual TLS enabled.

## Hand off work

Save and pause writers on A. Wait for the service to report that it’s running. In a second terminal on A, then on B after the changes arrive, set `ws` and `root` as above and run the following. Substitute a file you just changed.

```sh
gosync rescan --state-dir "$ws/state"
gosync status --state-dir "$ws/state"
shasum -a 256 "$root/src/main.go"
```

Look for a recent peer success, no scan errors or pending transfers, and matching hashes. A rescan rehashes locally. A healthy status alone cannot certify delivery. Compare the full expected file set for a multi-file change before switching editors. Each file publishes atomically, but the tree can be mid-update. Reverse the steps to switch back.

## Undo a change or resolve a conflict

Stop writers and sync on both machines (Ctrl+C in a foreground process). Suspend automatic restarts. Preserve the current files and state separately before repairing **one** peer. Use the paths above on the machine that received the unwanted change.

```sh
gosync verify --sync-folder "$root" --state-dir "$ws/state"
gosync history --sync-folder "$root" --state-dir "$ws/state" --path src/main.go
```

A failing verification means you should investigate before resuming. A clean verification can still describe unwanted edits. For a previous version, replace the example value with the full `id` from history.

```sh
version='PASTE_VERSION_ID'
gosync restore --sync-folder "$root" --state-dir "$ws/state" \
  --path src/main.go --version "$version"
```

Concurrent edits to the same file choose a deterministic winner. Inspect `.gosync-conflicts/<id>/details.json` and compare the saved `data` with the winning file. Merge by hand, or to restore the saved bytes instead, use the conflict directory name.

```sh
conflict='PASTE_CONFLICT_ID'
gosync restore --sync-folder "$root" --state-dir "$ws/state" --conflict "$conflict"
```

Deletion and directory notices need a manual decision. A restore creates a fresh edit that propagates on restart. Check the result, including executable bits (historical files restore as `0644`). Resume both peers and repeat the handoff check.

**Filenames that differ only by case.** If A adds `ReadMe.md` and B adds `README.md` while disconnected, GoSync reports a case-fold collision. Stop both peers and save each version outside sync. Give **both** local files distinct names such as `guide-first.md` and `guide-second.md`. Restart and verify that each computer has both files with the expected hashes. Compare and merge them if needed. Use a fresh name that cannot collide with either old spelling.

[Local history](GUIDE.md#transfer-and-recovery-behavior) normally preserves bytes replaced or deleted **by a remote update**. Local edits, local deletes and some append-only updates can leave no retained copy. Check the other peer too. Monitor free space. Versions remain local until [pruned](GUIDE.md#retiring-old-history).

## Recover after an incident

**Sync propagates damage too.** Define how much data loss and downtime the business can tolerate. Schedule [verified backups and recovery drills](RECOVERY.md) accordingly. Keep immutable, encrypted off-site copies and trusted digests under separate credentials. Test restoration in isolation and measure the time to reopen the project. Include source control, secrets and [unsupported filesystem metadata](GUIDE.md#filesystem-semantics) in the wider backup plan.

**One machine lost, other copy verified healthy.** Isolate the old machine. Issue a fresh identity and repeat the empty-folder join on its replacement. Use the existing folder ID. If an old key might be exposed, rotate trust first.

**Corruption, ransomware or all replicas lost.** Isolate all old peers and pause writers. Preserve evidence. On a clean, isolated machine, retrieve a known-good `gosync backup` archive and its separately recorded SHA-256. Supply the trusted digest below and choose a directory that does not exist.

```sh
digest='PASTE_TRUSTED_SHA256'
gosync recover --archive "$HOME/atlas.tar" --sha256 "$digest" --out "$HOME/atlas-recovered"
```

For an [encrypted archive](RECOVERY.md#recover-on-a-clean-computer), also supply `--age-identity` and the offline key file. The recovery key is separate from your peer identity.

**Return to service.** Check the recovered files independently, review exclusions, restore dependencies and permissions, and run application tests. Repeat setup with a new CA, folder ID, workspace and empty state. On A set `root="$HOME/atlas-recovered"` before seeding. Join clean empty replicas. Compare expected files and hashes before allowing writes. Keep old peers and their deletion histories isolated. Never roll back a live group by replacing its database.

See [offline repair commands](GUIDE.md#inspect-verify-and-recover) and the [maintenance walkthrough](walkthroughs/maintenance-cli.md).
