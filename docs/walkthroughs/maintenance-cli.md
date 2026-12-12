# Shell commands for setup, checks and recovery

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

These examples use Bash in disposable Linux home directories. Replace the sample IDs, paths and URLs with your own. Confirm the active profile and the full ID before changing a job. Examples with `jq` use it to select fields from GoSync’s JSON output.

- [Create a private signing authority](#f69)
- [Issue a separate device identity](#f70)
- [Set up a permanent shared folder](#f71)
- [Check a workspace before starting it](#f72)
- [Distinguish fresh status from a stale report](#f73)
- [Ask the running folder service for a rescan](#f74)
- [Read a stopped workspace’s manifest](#f75)
- [Check the disk against saved revisions](#f76)
- [Find a file’s retained versions](#f77)
- [Recover a retained version](#f78)
- [Recover a conflicting edit](#f79)
- [Retire expired history on a stopped peer](#f80)
- [Mark a finished external download](#f81)
- [Check the file against its completion marker](#f82)
- [Publish existing files on the first peer](#f92)
- [Archive local files before joining](#f93)
- [Back up a project and test recovery](#f96)
- [Recover on a clean computer](#f97)
- [Create an encrypted backup](#f98)
- [Check and recover an encrypted backup](#f99)

<a id="f69"></a>

## Create a private signing authority

[Play 12 s GIF](../media/walkthroughs/f69.gif) · [Full-size still](../media/walkthroughs/f69.png)

Use a trusted computer and a new private directory outside shared folders. This advanced setup is for a permanent workspace.

[![Create a private signing authority](../media/walkthroughs/f69.png)](../media/walkthroughs/f69.gif)

1. **Run** · Limit new files in this shell to this account.

   ```sh
   umask 077
   ```

2. **Run** · Create the group and note its public CA fingerprint.

   ```sh
   gosync trust init --out Issuer
   ```

3. **Run** · Check the directory permissions. Keep the authority private.

   ```sh
   ls -ld Issuer
   ```


The private authority stayed on the issuing computer. Transfer only the separate identity issued to a device.

<a id="f70"></a>

## Issue a separate device identity

[Play 12 s GIF](../media/walkthroughs/f70.gif) · [Full-size still](../media/walkthroughs/f70.png)

On the issuing computer, use the private authority from the previous step. Generate a unique directory for each device.

[![Issue a separate device identity](../media/walkthroughs/f70.png)](../media/walkthroughs/f70.gif)

1. **Run** · Check that the private authority is available.

   ```sh
   ls -ld Issuer
   ```

2. **Run** · Issue a one-year identity for this device in a new directory.

   ```sh
   gosync trust issue --authority Issuer --name Atlas --out Identity --days 365
   ```

3. **Run** · Move only Identity through a secure private channel.

   ```sh
   ls -ld Identity
   ```


The device directory contains the public CA certificate and a unique device certificate and key. It excludes the authority key.

<a id="f71"></a>

## Set up a permanent shared folder

[Play 12 s GIF](../media/walkthroughs/f71.gif) · [Full-size still](../media/walkthroughs/f71.png)

Use the identity issued for this computer. Shared will be empty. Put the private state and identity outside it.

[![Set up a permanent shared folder](../media/walkthroughs/f71.png)](../media/walkthroughs/f71.gif)

1. **Run** · Create an empty folder for the shared files.

   ```sh
   mkdir Shared
   ```

2. **Run** · Set a common folder ID, separate state and this peer’s identity.

   ```sh
   gosync init --config Sync.json --sync-folder Shared --folder-id Studio --state-dir State --identity Identity
   ```

3. **Run** · Check the shared folder and separate private state.

   ```sh
   gosync config --config Sync.json | jq '{folder_id,folder,state_dir}'
   ```

4. **Run** · Check transport security and the temporary transfer inbox.

   ```sh
   gosync config --config Sync.json | jq '{insecure,receive_mode,receive_folder}'
   ```


Sync.json resolves to the expected folders with mutual TLS enabled. The state database has not been opened.

<a id="f72"></a>

## Check a workspace before starting it

[Play 12 s GIF](../media/walkthroughs/f72.gif) · [Full-size still](../media/walkthroughs/f72.png)

Use your own configuration. This workspace has never been started.

[![Check a workspace before starting it](../media/walkthroughs/f72.png)](../media/walkthroughs/f72.gif)

1. **Run** · Check the shared folder and separate private state.

   ```sh
   gosync config --config Sync.json | jq '{folder_id,folder,state_dir}'
   ```

2. **Run** · Check transport security and the temporary transfer inbox.

   ```sh
   gosync config --config Sync.json | jq '{insecure,receive_mode,receive_folder}'
   ```


Sync.json resolves to the expected folders with mutual TLS enabled. The state database has not been opened.

<a id="f73"></a>

## Distinguish fresh status from a stale report

[Play 12 s GIF](../media/walkthroughs/f73.gif) · [Full-size still](../media/walkthroughs/f73.png)

This example briefly suspends a disposable folder service to show a stale report. Read your own status without interrupting the service.

[![Distinguish fresh status from a stale report](../media/walkthroughs/f73.png)](../media/walkthroughs/f73.gif)

1. **Run** · Read the snapshot time. The running service is reporting.

   ```sh
   gosync status --state-dir State | jq '{running,stale,updated,files}'
   ```

2. **Run** · After five seconds without updates, check stale as well as running.

   ```sh
   gosync status --state-dir State | jq '{running,stale,updated,files}'
   ```

3. **Run** · The timestamp advances as reporting resumes.

   ```sh
   gosync status --state-dir State | jq '{running,stale,updated,files}'
   ```


The same peer resumed reporting. A stale snapshot by itself cannot confirm the current state.

<a id="f74"></a>

## Ask the running folder service for a rescan

[Play 12 s GIF](../media/walkthroughs/f74.gif) · [Full-size still](../media/walkthroughs/f74.png)

The permanent workspace must be running and reporting fresh status.

[![Ask the running folder service for a rescan](../media/walkthroughs/f74.png)](../media/walkthroughs/f74.gif)

1. **Run** · Confirm that the folder service is running.

   ```sh
   gosync status --state-dir State | jq '{running,stale,last_scan,files}'
   ```

2. **Run** · Wait for the service to acknowledge the scan.

   ```sh
   gosync rescan --state-dir State --wait 30s
   ```

3. **Run** · Review the last scan and the file count.

   ```sh
   gosync status --state-dir State | jq '{running,stale,last_scan,files}'
   ```


The running peer completed the scan and acknowledged the request.

<a id="f75"></a>

## Read a stopped workspace’s manifest

[Play 12 s GIF](../media/walkthroughs/f75.gif) · [Full-size still](../media/walkthroughs/f75.png)

Stop the workspace’s service and confirm the paths first. These examples use a disposable folder and private state. Inspect reads the stored revision even if the file has changed since the last sync.

[![Read a stopped workspace’s manifest](../media/walkthroughs/f75.png)](../media/walkthroughs/f75.gif)

1. **Run** · Confirm the selected workspace is stopped.

   ```sh
   gosync peer status --config Sync.json
   ```

2. **Run** · Check the stored path, byte count and revision.

   ```sh
   gosync inspect --sync-folder Shared --state-dir State | jq '.files[] | {file_name,file_size,revision}'
   ```

3. **Run** · Read the digest of the recorded contents.

   ```sh
   gosync inspect --sync-folder Shared --state-dir State | jq -r '.files[].hash'
   ```


The stored size and digest matched the original Notes.txt.

<a id="f76"></a>

## Check the disk against saved revisions

[Play 12 s GIF](../media/walkthroughs/f76.gif) · [Full-size still](../media/walkthroughs/f76.png)

Stop the workspace’s service and confirm the paths first. These examples use a disposable folder and private state. The sample file changes after the first check. Investigate unexpected differences before restarting.

[![Check the disk against saved revisions](../media/walkthroughs/f76.png)](../media/walkthroughs/f76.gif)

1. **Run** · Confirm the selected workspace is stopped.

   ```sh
   gosync peer status --config Sync.json
   ```

2. **Run** · An empty list means the disk matches saved revisions.

   ```sh
   gosync verify --sync-folder Shared --state-dir State
   ```

3. **Run** · An offline edit now appears as a difference.

   ```sh
   gosync verify --sync-folder Shared --state-dir State
   ```

4. **Run** · Review the change before restarting the host.

   ```sh
   cat Shared/Notes.txt
   ```


The second verification returned a nonzero exit code. It left both the edit and saved revision intact.

<a id="f77"></a>

## Find a file’s retained versions

[Play 12 s GIF](../media/walkthroughs/f77.gif) · [Full-size still](../media/walkthroughs/f77.png)

Stop the workspace’s service and confirm the paths first. These examples use a disposable folder and private state. Studio replaced Notes.txt. Atlas retained the previous contents.

[![Find a file’s retained versions](../media/walkthroughs/f77.png)](../media/walkthroughs/f77.gif)

1. **Run** · Confirm the selected workspace is stopped.

   ```sh
   gosync peer status --config Sync.json
   ```

2. **Run** · Read the current copy in this text example.

   ```sh
   cat Shared/Notes.txt
   ```

3. **Run** · Use the original relative path to look up older copies.

   ```sh
   gosync history --sync-folder Shared --state-dir State --path Notes.txt | jq '.[] | {bytes,retained}'
   ```

4. **Run** · Keep the full ID for the version you want.

   ```sh
   gosync history --sync-folder Shared --state-dir State --path Notes.txt | jq -r '.[].id'
   ```


The earlier copy appeared with its retention time, size and full version ID. The current file was unchanged.

<a id="f78"></a>

## Recover a retained version

[Play 14 s GIF](../media/walkthroughs/f78.gif) · [Full-size still](../media/walkthroughs/f78.png)

Stop the workspace’s service and confirm the paths first. These examples use a disposable folder and private state. Back up the workspace before restoring. There is just one retained version in this example. With several, review each ID and select the intended entry.

[![Recover a retained version](../media/walkthroughs/f78.png)](../media/walkthroughs/f78.gif)

1. **Run** · Confirm the selected workspace is stopped.

   ```sh
   gosync peer status --config Sync.json
   ```

2. **Run** · Review the full version ID and retention time.

   ```sh
   gosync history --sync-folder Shared --state-dir State --path Notes.txt | jq '.[] | {id,retained}'
   ```

3. **Run** · This example has one version. Select that reviewed entry.

   ```sh
   version=$(gosync history --sync-folder Shared --state-dir State --path Notes.txt | jq -er '.[0].id')
   ```

4. **Run** · Compare the stored ID before proceeding.

   ```sh
   echo "$version"
   ```

5. **Run** · Restore the selected bytes as a new edit.

   ```sh
   gosync restore --sync-folder Shared --state-dir State --path Notes.txt --version "$version"
   ```

6. **Run** · Read the recovered contents.

   ```sh
   cat Shared/Notes.txt
   ```


Atlas retained the replaced contents. After restarting, the restored version synchronized to Studio.

<a id="f79"></a>

## Recover a conflicting edit

[Play 16 s GIF](../media/walkthroughs/f79.gif) · [Full-size still](../media/walkthroughs/f79.png)

Stop the workspace’s service and confirm the paths first. These examples use a disposable folder and private state. The two peers edited Notes.txt while offline. Here both versions contain text. Restore only a reviewed file conflict. Back up first.

[![Recover a conflicting edit](../media/walkthroughs/f79.png)](../media/walkthroughs/f79.gif)

1. **Run** · Confirm the selected workspace is stopped.

   ```sh
   gosync peer status --config Sync.json
   ```

2. **Run** · Identify the conflict directory by its full ID.

   ```sh
   ls Shared/.gosync-conflicts
   ```

3. **ID** · Use the ID of the conflict you plan to inspect.

   ```sh
   id=1872476461c26db363fd94a1ad2beddf
   ```

4. **Run** · Check the original path and confirm a file edit.

   ```sh
   jq '{path,deleted,directory}' Shared/.gosync-conflicts/"$id"/details.json
   ```

5. **Run** · Compare the current text with the preserved edit below it.

   ```sh
   cat Shared/Notes.txt Shared/.gosync-conflicts/"$id"/data
   ```

6. **Run** · Restore the reviewed file at its original path.

   ```sh
   gosync restore --sync-folder Shared --state-dir State --conflict "$id"
   ```

7. **Run** · Confirm that the preserved edit is now the active copy.

   ```sh
   cat Shared/Notes.txt
   ```


The restored edit synchronized after restart. The conflict record remained available.

<a id="f80"></a>

## Retire expired history on a stopped peer

[Play 12 s GIF](../media/walkthroughs/f80.gif) · [Full-size still](../media/walkthroughs/f80.png)

Stop the workspace’s service and confirm the paths first. These examples use a disposable folder and private state. Pruning is irreversible. Back up and review history before choosing an age. The single test backup has a simulated age of 31 days.

[![Retire expired history on a stopped peer](../media/walkthroughs/f80.png)](../media/walkthroughs/f80.gif)

1. **Run** · Confirm the selected workspace is stopped.

   ```sh
   gosync peer status --config Sync.json
   ```

2. **Run** · Review the recorded retention time.

   ```sh
   gosync history --sync-folder Shared --state-dir State --path Notes.txt | jq '.[].retained'
   ```

3. **Run** · Retire history older than 30 days. Check the counts.

   ```sh
   gosync prune --sync-folder Shared --state-dir State --older-than 720h | jq .
   ```

4. **Run** · Check the retained history again.

   ```sh
   gosync history --sync-folder Shared --state-dir State --path Notes.txt
   ```

5. **Run** · Verify that the current file still matches.

   ```sh
   gosync verify --sync-folder Shared --state-dir State
   ```


One expired backup was removed. The current Notes.txt passed verification.

<a id="f81"></a>

## Mark a finished external download

[Play 12 s GIF](../media/walkthroughs/f81.gif) · [Full-size still](../media/walkthroughs/f81.png)

Use with a separate writer in a synchronized folder. Close the writer before marking completion. A marker can arrive before the file.

[![Mark a finished external download](../media/walkthroughs/f81.png)](../media/walkthroughs/f81.gif)

1. **Run** · Check the file after the writer has closed it.

   ```sh
   ls -l Notes.txt
   ```

2. **Run** · Create a sidecar beside the finished file.

   ```sh
   gosync complete --file Notes.txt
   ```

3. **Run** · Check the name, size and SHA-256 in the sidecar.

   ```sh
   cat Notes.txt.gosync-complete.json
   ```


The marker describes the closed file. Verify the bytes on each receiver before using them.

<a id="f82"></a>

## Check the file against its completion marker

[Play 12 s GIF](../media/walkthroughs/f82.gif) · [Full-size still](../media/walkthroughs/f82.png)

Use with a separate writer in a synchronized folder. Close the writer before marking completion. A marker can arrive before the file.

[![Check the file against its completion marker](../media/walkthroughs/f82.png)](../media/walkthroughs/f82.gif)

1. **Run** · Wait for both the data file and its sidecar.

   ```sh
   ls Notes.txt*
   ```

2. **Run** · Check the actual local file against the marker.

   ```sh
   gosync verify-complete --file Notes.txt
   ```

3. **Run** · A later edit fails even though the size is unchanged.

   ```sh
   gosync verify-complete --file Notes.txt
   ```


The first check passed. After a same-size edit the old marker failed verification. Wait for the completed version and verify again.

<a id="f92"></a>

## Publish existing files on the first peer

[Play 13 s GIF](../media/walkthroughs/f92.gif) · [Full-size still](../media/walkthroughs/f92.png)

Back up first. This is a new workspace with existing local files and no sync history. Each peer has its own identity and uses the same folder ID. Seed publishes the current files to the group when sync starts.

[![Publish existing files on the first peer](../media/walkthroughs/f92.png)](../media/walkthroughs/f92.gif)

1. **Run** · Inspect the existing local file before initialization.

   ```sh
   cat Shared/Notes.txt
   ```

2. **Type** · Review the path and the one-time seed policy.

   ```sh
   gosync init --config Sync.json --identity Identity --sync-folder Shared --folder-id Studio --state-dir State --bootstrap seed
   ```

3. **Enter** · Initialize the new history using the existing device identity.
4. **Run** · The original file stays in the published folder.

   ```sh
   ls Shared
   ```

5. **Run** · Once both services start, check the file on Studio.

   ```sh
   cat Shared/Notes.txt
   ```


Studio received the file from Atlas. The seed decision applies only during initialization.

<a id="f93"></a>

## Archive local files before joining

[Play 15 s GIF](../media/walkthroughs/f93.gif) · [Full-size still](../media/walkthroughs/f93.png)

Back up first. This is a new workspace with existing local files and no sync history. Each peer has its own identity and uses the same folder ID. Join moves existing local files into a private archive before receiving the shared copy.

[![Archive local files before joining](../media/walkthroughs/f93.png)](../media/walkthroughs/f93.gif)

1. **Run** · Inspect the existing local file before initialization.

   ```sh
   cat Shared/Notes.txt
   ```

2. **Type** · Review the path and the one-time join policy.

   ```sh
   gosync init --config Sync.json --identity Identity --sync-folder Shared --folder-id Studio --state-dir State --bootstrap join
   ```

3. **Enter** · Initialize the new history using the existing device identity.
4. **Run** · Locate the private archive before allowing shared edits.

   ```sh
   ls -A Shared
   ```

5. **Run** · Check the original file inside the private archive.

   ```sh
   cat Shared/.gosync-local-prejoin-*/Notes.txt
   ```

6. **Run** · After both services start, check the shared version.

   ```sh
   cat Shared/Notes.txt
   ```


The group’s copy arrived at Notes.txt. The pre-join copy stayed private on Atlas.

<a id="f96"></a>

## Back up a project and test recovery

[Play 14 s GIF](../media/walkthroughs/f96.gif) · [Full-size still](../media/walkthroughs/f96.png)

Stop a current replica. Use a private backup location outside all synced folders. This drill uses disposable files.

[![Back up a project and test recovery](../media/walkthroughs/f96.png)](../media/walkthroughs/f96.gif)

1. **Run** · Check for offline changes. An empty list means none.

   ```sh
   gosync verify --sync-folder Shared --state-dir State
   ```

2. **Run** · Save a new archive and capture its SHA-256.

   ```sh
   digest=$(gosync backup --sync-folder Shared --state-dir State --out copy.tar)
   ```

3. **Run** · Keep this checksum in a separate trusted record.

   ```sh
   echo "$digest"
   ```

4. **Run** · Restore into a new directory without touching the replica.

   ```sh
   gosync recover --archive copy.tar --sha256 "$digest" --out Restored
   ```

5. **Run** · Compare the recovered file with the original.

   ```sh
   cmp Shared/price.go Restored/price.go && echo Verified
   ```


The files match. Protect a separate copy of the archive offsite and repeat the drill periodically.

<a id="f97"></a>

## Recover on a clean computer

[Play 13 s GIF](../media/walkthroughs/f97.gif) · [Full-size still](../media/walkthroughs/f97.png)

Copy the archive to a private directory. Set digest to the trusted SHA-256 from your backup record. No peer or database is required.

[![Recover on a clean computer](../media/walkthroughs/f97.png)](../media/walkthroughs/f97.gif)

1. **Run** · Start with only the archive in this working directory.

   ```sh
   ls
   ```

2. **Run** · Check the saved digest before restoring.

   ```sh
   echo "$digest"
   ```

3. **Run** · Recover into a fresh directory outside any shared folder.

   ```sh
   gosync recover --archive copy.tar --sha256 "$digest" --out Restored
   ```

4. **Run** · Open the file and check the recovered project.

   ```sh
   cat Restored/price.go
   ```

5. **Run** · A second attempt refuses to overwrite this directory.

   ```sh
   gosync recover --archive copy.tar --sha256 "$digest" --out Restored
   ```


The file is available without the old machines. Test the full project before seeding a new group.

<a id="f98"></a>

## Create an encrypted backup

[Play 21 s GIF](../media/walkthroughs/f98.gif) · [Full-size still](../media/walkthroughs/f98.png)

Start on an offline recovery computer. Studio is a separate, stopped replica that already has the latest project.

[![Create an encrypted backup](../media/walkthroughs/f98.png)](../media/walkthroughs/f98.gif)

1. **Run** · On Rescue, create the recovery key outside every synced folder.

   ```sh
   gosync backup keygen --out Keys
   ```

2. **Run** · Keep identity.key offline. Send only recipient.txt to Studio.

   ```sh
   ls Keys
   ```

3. **Run** · Switch to Studio. Confirm the public file arrived.

   ```sh
   ls recipient.txt
   ```

4. **Run** · Check the stopped replica. An empty list means no differences.

   ```sh
   gosync verify --sync-folder Shared --state-dir State
   ```

5. **Run** · Record the verified recovery point in UTC.

   ```sh
   point=$(date -u +%Y-%m-%dT%H:%M:%SZ) && echo "$point"
   ```

6. **Run** · Encrypt to the public key. Keep the printed SHA-256 separately.

   ```sh
   gosync backup --sync-folder Shared --state-dir State --out copy.tar.age --age-recipients recipient.txt
   ```


Store the encrypted copy offsite. Save its name, time and checksum in a separate trusted record.

<a id="f99"></a>

## Check and recover an encrypted backup

[Play 22 s GIF](../media/walkthroughs/f99.gif) · [Full-size still](../media/walkthroughs/f99.png)

On a clean recovery computer, set digest and point from a trusted record. The example also sets old to two hours ago to test a missed hourly backup.

[![Check and recover an encrypted backup](../media/walkthroughs/f99.png)](../media/walkthroughs/f99.gif)

1. **Run** · Use the saved capture time and digest from the trusted record.

   ```sh
   echo "$point  $digest"
   ```

2. **Run** · Simulate a missed hourly backup. The check fails after 75 minutes.

   ```sh
   gosync backup check --archive copy.tar.age --sha256 "$digest" --max-age 75m --captured-at "$old"
   ```

3. **Run** · Check the real recovery point and stored bytes without using a key.

   ```sh
   gosync backup check --archive copy.tar.age --sha256 "$digest" --max-age 75m --captured-at "$point"
   ```

4. **Run** · The encrypted archive needs its offline key.

   ```sh
   gosync recover --archive copy.tar.age --sha256 "$digest" --out Restored
   ```

5. **Run** · Use the key on Rescue. Restore into a new directory.

   ```sh
   gosync recover --archive copy.tar.age --sha256 "$digest" --out Restored --age-identity Keys/identity.key
   ```

6. **Run** · Check the result and run the project tests before sharing.

   ```sh
   cat Restored/price.go
   ```


Take the recovery key offline again. Seed a new group from the verified result.
