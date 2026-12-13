# Back up and recover a project

[GoSync](../readme.md) · [Private project setup](PROJECTS.md) · [Watch an encrypted backup](walkthroughs/maintenance-cli.md#f98) · [Check and recover a copy](walkthroughs/maintenance-cli.md#f99)

**A deletion can reach every live replica.** To recover after that happens, keep an independently protected copy from before the incident.

| What happened? | Where to start |
| --- | --- |
| One device failed and a healthy peer still has the project | [Join a replacement](PROJECTS.md#recover-after-an-incident) with a new identity and empty folder. |
| One file changed or disappeared | Check [retained history](walkthroughs/folders.md#f95) on a peer that received the change. The originating device may have no retained copy. |
| No trustworthy replica remains | Isolate the group. [Recover an archive](#recover-on-a-clean-computer) without connecting to the old peers. |

## Set up encryption once

On a **separate recovery computer**, choose private, protected storage outside sync and confirm the expected drive is mounted. Generate a new key pair. Choose a new directory so existing keys remain intact.

```sh
umask 077
gosync backup keygen --out /mnt/offline/atlas-keys
```

Wait for a successful exit before copying either file. Both appear together under `atlas-keys`. If the drive fills, free space and retry. A power loss can leave a hidden `.gosync-local-keys-*` directory. Treat it as private key material. Never distribute a recipient from an unfinished directory.

- Keep **`identity.key`** offline. Anyone who has it and the archive can read your data. Make a second protected copy and test it. Losing all matching keys makes the archive unrecoverable.
- Copy **only `recipient.txt`** to the backup replica, for example to `~/.gosync-atlas/recipient.txt`. Verify the public file through a trusted channel. A substituted public key could make future backups readable by someone else.
- These are age hybrid ML-KEM-768 + X25519 keys, separate from peer certificates. The GoSync binary includes key generation, encryption and recovery. For multiple recovery custodians, combine their public recipients, one per line. **Any one** matching identity can decrypt the archive. Keep previous keys until their last protected generation expires.

## Make a backup

Use a current replica. If you just ran `gosync init`, **start sync first** and let the first scan finish. Follow the [handoff check](PROJECTS.md#hand-off-work), including comparing the expected files and hashes with the working computer. An offline replica can agree with its own saved state and still be behind.

Pause writers on this replica, stop its sync service and suspend automatic restarts. Other computers can keep working. Confirm the correct backup storage is mounted. The output directory must already exist outside the project and its private state, allow private files and support hard links. These examples use the project guide's paths.

```sh
root="$HOME/Projects/atlas"
ws="$HOME/.gosync-atlas"
gosync verify --sync-folder "$root" --state-dir "$ws/state"
```

Continue only after verification succeeds with `[]`. Record the time the replica was current. The example assumes it just caught up. If the last verified project state was earlier, use that time instead.

```sh
point=$(date -u +%Y-%m-%dT%H:%M:%SZ)
archive="/mnt/backups/atlas-$(date -u +%Y%m%dT%H%M%SZ).tar.age"
digest=$(gosync backup --sync-folder "$root" --state-dir "$ws/state" \
  --age-recipients "$ws/recipient.txt" --out "$archive") &&
  printf '%s  %s  %s\n' "$point" "$digest" "$archive"
```

Save that line in a **separate trusted record** with the project, key identifier and storage version. Confirm the protected copy can be read, then resume the replica. A failed command needs investigation. Never advance the last successful recovery point on failure.

GoSync checks tracked file contents against stored hashes and encrypts the tar stream directly. The printed SHA-256 covers the encrypted bytes. An existing output is never overwritten. For a [plain tar on separately protected storage](walkthroughs/maintenance-cli.md#f96), omit `--age-recipients` and use a `.tar` name. **Plain tar is unencrypted.** GoSync refuses to write plaintext under a `.age` name.

**Coverage.** Each archive contains the current tracked project, including empty directories, regular files, file permissions and timestamps, `.gosyncignore` and tracked conflict artifacts. It excludes ignored files, deletions, retained history and private state outside the tree. Keep secrets and credentials outside the project. Handle Git history, dependencies, database snapshots, ownership, ACLs, extended attributes, links and system images separately as needed.

## Check the protected copy

Use the stored archive and the **original** digest and UTC recovery point from the trusted record. Checking the latest protected copy requires no decryption key. This example allows 75 minutes between recovery points.

```sh
gosync backup check --archive "$archive" --sha256 "$digest" \
  --captured-at "$point" --max-age 75m
```

GoSync checks the age at the start and again after reading the whole archive once. A recovery point exactly at the limit passes. If the check finishes past the limit, the command reports an overdue backup. The path must still refer to the same file with the same size and modification time when verification finishes.

Success requires a current recovery point and matching SHA-256. Missing or unreadable storage, a changed archive, a missed deadline and invalid or future times produce an error on standard error and exit code 1. The command runs once and sends no notifications. Record failures locally and keep the last trusted receipt. A fresh file modification time can hide an old backup. Run a full recovery drill to verify keys and usability.

## Recover on a clean computer

1. Isolate the old group and disable automatic restarts. Choose a known-good generation from before the incident. Retrieve the archive, the separately saved SHA-256 and the matching offline identity. An older healthy generation can be the right choice even if its freshness check fails.
2. On the recovery computer, confirm the storage paths and set `digest` from the trusted record. Choose a **new directory outside every synced folder**.

   ```sh
   archive="/mnt/backups/atlas-20261212T120000Z.tar.age"
   digest="replace-with-the-64-hex-digits-from-your-record"
   gosync recover --archive "$archive" --sha256 "$digest" \
     --age-identity /mnt/offline/atlas-keys/identity.key \
     --out "$HOME/atlas-recovered"
   ```

   For a [plain tar archive](walkthroughs/maintenance-cli.md#f97), select the `.tar` file and omit `--age-identity`. Never recompute the expected digest from an untrusted copy.

3. Return the private key to offline storage. Compare paths, hashes and executable bits with the independent inventory. Inspect the project, restore required dependencies and run application tests before trusting the result.
4. [Seed a new group](PROJECTS.md#recover-after-an-incident) with a fresh authority, identities, folder ID and state. Join empty replicas. Compare each copy and rerun the tests before resuming edits. Keep old peers disconnected so their deletion records cannot propagate again.

The final folder appears only after verification. GoSync checks the digest before extraction and again while reading. It rejects unsafe paths, links, duplicate names and existing targets. A power loss may leave a private `.gosync-local-recover-*` staging directory beside the target. Keep it private. After confirming the process has stopped, inspect the target and retry with a free name. Remove only abandoned staging data that you have identified.

## Plan for an outage

This is an **example operating policy** for a project team. Adjust it to the value and size of your data, the available bandwidth and the time to provision recovery hosts. GoSync does not install schedules or send alerts.

| Decision | Example |
| --- | --- |
| Acceptable data loss (RPO) | At most 4 hours of work. Record the time of the last verified, protected project state. Escalate at 2 hours so there is time to recover before the limit. |
| Acceptable outage (RTO) | Within 2 hours of declaring an incident, verify the application on one clean machine and a second fresh replica. Include provisioning, retrieval, decryption, tests and handoff. |
| Capture | Every hour on the hour in UTC, verify a dedicated replica has caught up. Pause it for a full backup, protect the generation and restart the replica. Prevent overlapping jobs. |
| Protection | Keep the live tree, an encrypted independent backup and a second encrypted copy offsite. Use versioned storage with locked retention and a separate administrative account. Deny sync hosts the ability to delete earlier generations or change trusted records. |
| Retention | Keep hourly copies for 48 hours, one daily for 35 days, one weekly for 13 weeks and one monthly for 12 months. Apply retention to the protected versions and keep the matching receipts and recovery keys as long as needed. |
| Notifications | Have the existing supervisor page the operator on a failed backup, failed storage write or failed restart. Independently check the latest protected receipt every 15 minutes with `--max-age 75m`. Alert on a missing receipt, nonzero check, or missing monitor heartbeat. Use a second contact if unacknowledged. |
| Rehearsal | Every quarter and after key, storage or deployment changes, disconnect the old replicas. Restore on clean hosts and record the data age, total elapsed time, file hashes, tests and alert outcomes. Test an unavailable archive and a missed run. |

[Repeat the four-host drill](LAN_TESTING.md#protected-recovery) with generated data before using this process for a real incident.
