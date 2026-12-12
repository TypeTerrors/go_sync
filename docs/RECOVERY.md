# Back up and recover a project

[GoSync](../readme.md) · [Private project setup](PROJECTS.md) · [Watch a backup drill](walkthroughs/maintenance-cli.md#f96) · [Recover on a clean computer](walkthroughs/maintenance-cli.md#f97)

**A live replica can lose a file at the same time as the original.** When a deletion or bad edit spreads to every computer, use an independently protected copy from before the incident.

| What happened? | Where to start |
| --- | --- |
| One device failed and a healthy peer still has the project | [Join a replacement](PROJECTS.md#recover-after-an-incident) with a new identity and empty folder. |
| One file was overwritten or deleted | Check [retained history](walkthroughs/folders.md#f95) on a peer that received the change. A local deletion on the originating device may leave no retained copy there. |
| No trustworthy replica remains | Isolate the group. [Recover an archive](#recover-on-a-clean-computer) without connecting to the old peers. |

## Make a backup

Choose a peer whose copy has caught up. A dedicated replica can go offline for backup while other computers keep working. Stop writers on this replica, stop its sync service and suspend automatic restarts. Check the actual folder and state paths in its configuration. Confirm that the backup drive is mounted.

These examples use the [project guide](PROJECTS.md) paths and a protected directory on separate storage. Change the paths to suit your installation. The output directory must already exist, allow private files and support hard links.

```sh
root="$HOME/Projects/atlas"
state="$HOME/.gosync-atlas/state"
archive="/mnt/backups/atlas-$(date -u +%Y%m%dT%H%M%SZ).tar"
gosync verify --sync-folder "$root" --state-dir "$state"
```

An empty list (`[]`) means that this replica matches its recorded revisions. Check the specific changes you expect to see before continuing. An offline peer may be behind the rest of the group.

```sh
digest=$(gosync backup --sync-folder "$root" --state-dir "$state" --out "$archive") &&
  printf '%s  %s\n' "$digest" "$archive"
```

Save the printed SHA-256 in a separate trusted record with the archive name, time and project. GoSync verifies the workspace again and checks the bytes of each regular file against its recorded hash while writing. It refuses to publish over an existing archive. If the command fails, investigate the error before recording a successful backup. Resume the service when the backup is complete.

**What is included?** The archive is a full, unencrypted tar file of the current tracked tree. This includes empty directories, regular file contents, file permission bits, file timestamps, `.gosyncignore` and tracked conflict artifacts. It excludes ignored files, deleted entries, private state, retained versions and identity material held outside the tree. Directory ownership, ACLs, extended attributes, links and system images are outside its scope. Protect any secrets present in tracked files.

## Recover on a clean computer

Use a new, private directory **outside every synced folder**. Keep the old peers disconnected. Supply the archive and the **previously saved** digest from a trusted record. Recalculating the expected digest from a damaged or untrusted archive defeats the check.

```sh
archive="/mnt/backups/atlas-20261212T120000Z.tar"
digest="replace-with-the-64-hex-characters-from-your-record"
gosync recover --archive "$archive" --sha256 "$digest" --out "$HOME/atlas-recovered"
```

Recovery checks the archive before extraction and rechecks the stream during extraction. It refuses an existing target, unsafe paths, links, duplicate entries and a digest mismatch. An interrupted recovery may leave an incomplete directory. Use a new location for a retry.

1. Inspect the files and check expected sizes and hashes. On a trusted project, run its normal tests and confirm the last known good changes. Reinstall any dependencies excluded from sync.
2. If the whole group was lost or compromised, [seed a new group](PROJECTS.md#recover-after-an-incident) with fresh state and identities. Start one reviewed copy, then join empty replicas. Old peers can carry deletion records.
3. Compare restored files across machines before allowing new edits. Record the recovery point and elapsed recovery time.

## Plan for an outage

Decide how much work you can lose and how long a restore may take. Schedule backups with your existing supervisor, alert on missed or failed jobs, and keep multiple dated generations. Put at least one encrypted copy offsite or offline where a compromised sync peer cannot change it. Keep digest records and encryption keys accessible during an outage. Rehearse a clean recovery and measure it against those targets.

GoSync supplies the backup and recovery commands. Your deployment controls scheduling, retention, encryption, immutability, access and alerting. A matching digest checks the bytes against a trusted record. It cannot establish that the selected backup was current or unaffected by an earlier incident.
