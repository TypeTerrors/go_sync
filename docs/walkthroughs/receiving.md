# Receive files and choose destinations

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

Desktop clips identify their operating system. See the [desktop guide](../DESKTOP.md) for platform differences.

- [Let another device join a download](#d01)
- [Limit one download to selected receivers](#d02)
- [Return to all eligible receivers](#d03)
- [Receive automatically in your chosen inbox](#d04)
- [Choose a folder when accepting an offer](#d05)
- [Decline an incoming download](#d06)
- [Turn off receiving and keep downloading](#d07)
- [Add a destination with the folder picker](#d08)
- [Add a private location in Ubuntu Settings](#d09-ubuntu) · Ubuntu
- [Manage destinations from the shell](#d10)
- [Rename a destination](#d11)
- [Allow a sender and show a folder hint](#d12)
- [Revoke a sender’s folder access](#d13)
- [Choose where one receiver will save a copy](#d14)
- [Review two destinations across a batch](#d15)
- [Redirect a mirror while it is downloading](#d16)
- [Publish a mirror on a second volume](#d17)
- [Move a finished copy on its own device](#d18)
- [Recover after a drive disconnects](#d19)
- [Keep both files when names collide](#d20)
- [Use automatic routing while a peer is offline](#d21)
- [Recognize a duplicate download](#d22)
- [Remember where Studio should save downloads](#d23)
- [Use Studio’s inbox for one download](#d24)
- [Clear a remembered destination](#d25)
- [Keep a local choice on the receiver](#d26)
- [Remove a destination without deleting files](#d27)
- [Correct a blocked download destination](#d28)
- [Review new downloads before receiving](#d29)
- [Go back to unattended receiving](#d30)
- [Accept an offer into the default inbox](#d31)
- [Hide a folder hint from a trusted sender](#d32)
- [Refresh a reconnected destination](#d33)
- [Move an older download from Jobs](#d34)
- [Send an active copy back to the inbox](#d35)
- [Discard an unsaved receiver change](#d36)
- [Back out of a batch before it starts](#d37)
- [Use the current directory as the inbox](#d38)
- [Catch up after a service returns](#d39)
- [Add a new receiver on Open LAN](#d40)
- [Choose a Plex folder from the origin](#d41)
- [Return a receiver to its inbox](#d42)

<a id="d01"></a>

## Let another device join a download

[Play 14 s GIF](../media/walkthroughs/d01.gif) · [Full-size still](../media/walkthroughs/d01.png)

Studio is already paired and receives automatically. It starts offline.

[![Let another device join a download](../media/walkthroughs/d01.png)](../media/walkthroughs/d01.gif)

1. **Atlas** · No peers are online yet. Choose a result as usual.
2. **d** · Start the download. No receiver menu is needed.
3. **3** · The download is running locally.
4. **Online** · Studio connects and starts catching up automatically.
5. **↓** · Its copy goes to the receiver’s default inbox.
6. **Ready** · Studio now has the same file. No one chose a folder.

The late receiver saved a verified copy in its own inbox without prompting.

<a id="d02"></a>

## Limit one download to selected receivers

[Play 18 s GIF](../media/walkthroughs/d02.gif) · [Full-size still](../media/walkthroughs/d02.png)

Mini and Studio are online. This choice applies to the next submission only.

[![Limit one download to selected receivers](../media/walkthroughs/d02.png)](../media/walkthroughs/d02.gif)

1. **Atlas** · Choose one search result on the source.
2. **u** · All eligible devices are included by default.
3. **↓** · Highlight Mini without changing the routing yet.
4. **Space** · Include Mini alone. Check that Studio is unchecked.
5. **Enter** · Apply the subset to the next download.
6. **d** · Start the file with this receiver list.
7. **3** · Check the tree. Only Mini receives a copy.
8. **Ready** · Both selected copies are verified.

Studio stayed online but had no job or file. Mini’s copy matched the source.

<a id="d03"></a>

## Return to all eligible receivers

[Play 16 s GIF](../media/walkthroughs/d03.gif) · [Full-size still](../media/walkthroughs/d03.png)

A subset was selected with **u** for the next download. The job has not started.

[![Return to all eligible receivers](../media/walkthroughs/d03.png)](../media/walkthroughs/d03.gif)

1. **Start** · The receiver choice is still editable.
2. **u** · Open Receivers and look for the unchecked top row.
3. **Space** · Restore All eligible devices, including future peers.
4. **Enter** · Apply this change.
5. **d** · Start the selected download.
6. **3** · Both paired receivers appear in the transfer tree.
7. **Ready** · Check that both receivers finished.

The download had no receiver restriction. All three files matched.

<a id="d04"></a>

## Receive automatically in your chosen inbox

[Play 20 s GIF](../media/walkthroughs/d04.gif) · [Full-size still](../media/walkthroughs/d04.png)

On the receiver, open **F2 → Settings**. Both devices are connected.

[![Receive automatically in your chosen inbox](../media/walkthroughs/d04.png)](../media/walkthroughs/d04.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **↓** · Highlight Destinations.
3. **Enter** · Open the list of places to save files.
4. **d** · Choose a default inbox for future downloads.
5. **Enter** · Use the highlighted Cinema folder.
6. **Reopen** · Studio received chunks while its terminal was closed.
7. **Ready** · Wait for verification on both devices.
8. **Esc** · Leave the search field to use shortcuts.
9. **f** · Read the finished file path under Save to.

Studio received the file without a prompt. Both SHA-256 checks match.

<a id="d05"></a>

## Choose a folder when accepting an offer

[Play 18 s GIF](../media/walkthroughs/d05.gif) · [Full-size still](../media/walkthroughs/d05.png)

Studio has set Receiving to Manual. Atlas starts a download.

[![Choose a folder when accepting an offer](../media/walkthroughs/d05.png)](../media/walkthroughs/d05.gif)

1. **Atlas** · The source sees Studio waiting for approval at zero percent.
2. **Studio** · Open Transfers on the receiver. Check the pending filename.
3. **m** · Choose where to save this one incoming copy.
4. **Enter** · Review the highlighted Archive path.
5. **a** · Accept the offer using Archive.
6. **Studio** · Studio is receiving verified chunks.
7. **f** · Read the finished path below the file list.
8. **Atlas** · The source sees both copies ready.

Studio accepted a verified copy in Archive. Its general policy remains Manual.

<a id="d06"></a>

## Decline an incoming download

[Play 14 s GIF](../media/walkthroughs/d06.gif) · [Full-size still](../media/walkthroughs/d06.png)

Studio has set Receiving to Manual. Atlas starts a download.

[![Decline an incoming download](../media/walkthroughs/d06.png)](../media/walkthroughs/d06.gif)

1. **Atlas** · The source sees Studio waiting for approval at zero percent.
2. **Studio** · Open Transfers on the receiver. Check the pending filename.
3. **c** · Check which incoming offer you are declining.
4. **y** · Decline the offer on Studio.
5. **Atlas** · The receiver row reports canceled. Atlas can continue.
6. **Ready** · Only the source published a file.

Studio received no file content. Its decision appeared on Atlas.

<a id="d07"></a>

## Turn off receiving and keep downloading

[Play 18 s GIF](../media/walkthroughs/d07.gif) · [Full-size still](../media/walkthroughs/d07.png)

On the receiver, open **F2 → Settings**. Both devices are connected.

[![Turn off receiving and keep downloading](../media/walkthroughs/d07.png)](../media/walkthroughs/d07.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **Enter** · Open Receiving to choose what to do with new downloads.
3. **↑** · Highlight Off.
4. **Enter** · Save Off and return to Settings.
5. **Reopen** · Atlas started a job. Studio has no new copy.
6. **Paste** · Paste a different URL on Studio.
7. **Enter** · Start a local download while receiving is off.
8. **Ready** · Studio can still send its own download to Atlas.

Studio skipped the incoming job and completed its own. Atlas received Studio’s copy.

<a id="d08"></a>

## Add a destination with the folder picker

[Play 14 s GIF](../media/walkthroughs/d08.gif) · [Full-size still](../media/walkthroughs/d08.png)

On the receiver, open **F2 → Settings**. Both devices are connected.

[![Add a destination with the folder picker](../media/walkthroughs/d08.png)](../media/walkthroughs/d08.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open Destinations for incoming downloads.
3. **a** · Start adding a named location.
4. **Enter** · Choose the highlighted directory.
5. **Type** · Give it a short name for senders to recognize.
6. **Enter** · Save the location. It starts out private.

Studio now has a private Media entry. Select it and press Enter to allow a sender.

<a id="d09-ubuntu"></a>

## Add a private location in Ubuntu Settings

Ubuntu · [Play 16 s GIF](../media/walkthroughs/d09-ubuntu.gif) · [Full-size still](../media/walkthroughs/d09-ubuntu.png)

Start with the peer running. Open Settings from the tray.

[![Add a private location in Ubuntu Settings](../media/walkthroughs/d09-ubuntu.png)](../media/walkthroughs/d09-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Add a destination.
3. **Enter** · Browse to an existing folder on this computer.
4. **Ctrl+L** · You can also paste the full local folder path here.
5. **Enter** · The folder stays private until you grant access.
6. **Type** · Use a label the sender can recognize. Confirm with Enter.
7. **Saved** · Check Media and its count of allowed senders.

Media is saved locally. No sender has access yet.

<a id="d10"></a>

## Manage destinations from the shell

[Play 14 s GIF](../media/walkthroughs/d10.gif) · [Full-size still](../media/walkthroughs/d10.png)

Start a background peer. Use an empty directory owned by the receiver. This example uses Bash on Linux.

[![Manage destinations from the shell](../media/walkthroughs/d10.png)](../media/walkthroughs/d10.gif)

1. **Run** · Check the current inbox and policy.

   ```sh
   gosync destinations list
   ```

2. **Run** · Prepare a private directory.

   ```sh
   mkdir ~/Media
   ```

3. **Run** · Register the folder. Keep it private for now.

   ```sh
   gosync destinations add Media ~/Media
   ```

4. **Run** · Find the full ID and revision under Media.

   ```sh
   gosync destinations list
   ```

5. **Run** · Remove by ID. Existing files stay where they are.

   ```sh
   gosync destinations remove c33595a414b38bbafab7d7ad870c4f15
   ```

6. **Run** · Verify that the default inbox remains.

   ```sh
   gosync destinations list
   ```


The named location is gone. The folder still exists and the inbox is unchanged.

<a id="d11"></a>

## Rename a destination

[Play 16 s GIF](../media/walkthroughs/d11.gif) · [Full-size still](../media/walkthroughs/d11.png)

On the receiver, open **F2 → Settings**. Both devices are connected.

[![Rename a destination](../media/walkthroughs/d11.png)](../media/walkthroughs/d11.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open Destinations for incoming downloads.
3. **↓** · Select Media.
4. **n** · Edit the label for the selected location.
5. **Ctrl+U** · Clear the old label.
6. **Type** · Enter the new label.
7. **Enter** · Save the name and check the path below.

The name changed to Films. The folder and its ID are unchanged.

<a id="d12"></a>

## Allow a sender and show a folder hint

[Play 16 s GIF](../media/walkthroughs/d12.gif) · [Full-size still](../media/walkthroughs/d12.png)

On the receiver, open **F2 → Settings**. Both devices are connected.

[![Allow a sender and show a folder hint](../media/walkthroughs/d12.png)](../media/walkthroughs/d12.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open Destinations for incoming downloads.
3. **↓** · Select Media.
4. **Enter** · Review trusted senders by name and device ID.
5. **Space** · Allow Atlas to request this destination.
6. **Esc** · Return to Media. Its path is still private.
7. **p** · Optionally share a short folder hint with allowed senders.

Only Atlas has permission. Press p again to hide the hint.

<a id="d13"></a>

## Revoke a sender’s folder access

[Play 18 s GIF](../media/walkthroughs/d13.gif) · [Full-size still](../media/walkthroughs/d13.png)

Atlas is reviewing a request for Media. On Studio open **F2 → 4 Settings**.

[![Revoke a sender’s folder access](../media/walkthroughs/d13.png)](../media/walkthroughs/d13.gif)

1. **Studio** · Check that you are on the receiving device.
2. **d** · Open Receiving.
3. **↓** · Highlight the shared location.
4. **Enter** · Check the identity of the trusted sender.
5. **Space** · Remove the grant from Atlas.
6. **Esc** · Media is now private.
7. **Atlas** · The sender was still reviewing the earlier choice.
8. **Enter** · The old choice is blocked before downloading anything.

The grant is gone. Atlas needs a fresh destination before the first request.

<a id="d14"></a>

## Choose where one receiver will save a copy

[Play 22 s GIF](../media/walkthroughs/d14.gif) · [Full-size still](../media/walkthroughs/d14.png)

Studio has shared Media with Atlas. The other devices keep their own defaults.

[![Choose where one receiver will save a copy](../media/walkthroughs/d14.png)](../media/walkthroughs/d14.gif)

1. **Select** · Highlight a title in the search results.
2. **u** · Open Receivers. Leave All eligible devices checked.
3. **↓** · Highlight Studio without changing who receives a copy.
4. **→** · See the locations Studio has approved for Atlas.
5. **↓** · Highlight Media. No remote filesystem is exposed.
6. **Enter** · Use this choice for the selected receiver.
7. **Enter** · Keep the receiver list and return to results.
8. **d** · Review the destination before starting.
9. **Enter** · Start the job after Studio confirms the location.
10. **Ready** · Both devices have finished checking their files.

Studio staged the file in its inbox, then moved the verified copy to Media.

<a id="d15"></a>

## Review two destinations across a batch

[Play 19 s GIF](../media/walkthroughs/d15.gif) · [Full-size still](../media/walkthroughs/d15.png)

With **u**, a highlighted peer and **Right**, select Projects on Mini and Media on Studio. Keep both receivers enabled.

[![Review two destinations across a batch](../media/walkthroughs/d15.png)](../media/walkthroughs/d15.gif)

1. **Start** · Check both assigned folders in the receiver list.
2. **Enter** · Return to the two matching results.
3. **Space** · Mark Coastline.
4. **↓** · Highlight the next title.
5. **Space** · Mark the second title too.
6. **d** · Review the batch. Each receiver has its own destination.
7. **Enter** · Start both jobs with the reviewed locations.
8. **j** · Both jobs are now in history.

Two downloads produced six verified copies. Both remote folders matched the review.

<a id="d16"></a>

## Redirect a mirror while it is downloading

[Play 18 s GIF](../media/walkthroughs/d16.gif) · [Full-size still](../media/walkthroughs/d16.png)

Start a normal download on Atlas. Studio is receiving automatically and has already shared Media.

[![Redirect a mirror while it is downloading](../media/walkthroughs/d16.png)](../media/walkthroughs/d16.gif)

1. **Start** · Studio is already receiving data into its inbox.
2. **↓** · Select the receiver on Atlas, the source.
3. **m** · Request a move once the file passes verification.
4. **↓** · Highlight the approved folder on Studio.
5. **Enter** · Send the change for this job. No receiver prompt is needed.
6. **Studio** · Studio shows where the verified file will go.
7. **Ready** · The finished file is in Media. The inbox is clear.
8. **Atlas** · The source now sees this copy marked Published.

Studio staged data privately in the inbox and published one verified file in Media.

<a id="d17"></a>

## Publish a mirror on a second volume

[Play 15 s GIF](../media/walkthroughs/d17.gif) · [Full-size still](../media/walkthroughs/d17.png)

Atlas requested Vault during receipt. This Linux example mounts a private second filesystem at ~/Vault. The inbox is on the original disk.

[![Publish a mirror on a second volume](../media/walkthroughs/d17.png)](../media/walkthroughs/d17.gif)

1. **Studio** · Check the planned location under After verification.
2. **Run** · Different device numbers identify two separate filesystems.

   ```sh
   stat -c '%d %n' ~/Downloads/GoSync ~/Vault
   ```

3. **Run** · Compare KiB in use. The inbox retains the full copy as Vault fills.

   ```sh
   du -sk ~/Downloads/GoSync ~/Vault
   ```

4. **Ready** · The receiver has verified and published the file on Vault.
5. **Run** · Only the finished file is now visible in Vault.

   ```sh
   ls -lh ~/Vault
   ```

6. **Run** · The temporary inbox copy has now been removed.

   ```sh
   du -sh ~/Downloads/GoSync ~/Vault
   ```


The original stayed in the inbox until publication succeeded. Both devices have matching files from one request.

<a id="d18"></a>

## Move a finished copy on its own device

[Play 18 s GIF](../media/walkthroughs/d18.gif) · [Full-size still](../media/walkthroughs/d18.png)

Use the terminal on Studio, where this download is already complete. Create Archive in the home directory first.

[![Move a finished copy on its own device](../media/walkthroughs/d18.png)](../media/walkthroughs/d18.gif)

1. **Start** · Highlight Studio’s own row. Check the completed path.
2. **m** · Choose a different local folder.
3. **Enter** · Review the filename and the new location.
4. **Esc** · Keep the old location without moving the copy.
5. **m** · Open the folder picker again.
6. **Enter** · Verify the proposed folder once more.
7. **y** · Allow this local move.
8. **Ready** · Read the updated local path in Transfers.

Studio moved only Coastline after confirmation. Its contents still match the source.

<a id="d19"></a>

## Recover after a drive disconnects

[Play 21 s GIF](../media/walkthroughs/d19.gif) · [Full-size still](../media/walkthroughs/d19.png)

Atlas requested Vault during receipt. This Linux example mounts a private second filesystem at ~/Vault. The inbox is on the original disk.

[![Recover after a drive disconnects](../media/walkthroughs/d19.png)](../media/walkthroughs/d19.gif)

1. **Studio** · Check the planned location under After verification.
2. **Run** · Different device numbers identify two separate filesystems.

   ```sh
   stat -c '%d %n' ~/Downloads/GoSync ~/Vault
   ```

3. **Offline** · Vault disconnects. Studio waits for the original volume.
4. **Run** · The data stays in the inbox. The mount point has no files.

   ```sh
   du -sh ~/Downloads/GoSync ~/Vault
   ```

5. **Reconnect** · Reconnect the same drive before retrying.
6. **r** · Retry publication without downloading again.
7. **Ready** · The receiver has verified and published the file on Vault.
8. **Run** · Only the finished file is now visible in Vault.

   ```sh
   ls -lh ~/Vault
   ```

9. **Run** · The temporary inbox copy has now been removed.

   ```sh
   du -sh ~/Downloads/GoSync ~/Vault
   ```


The original stayed in the inbox until publication succeeded. Both devices have matching files from one request.

<a id="d20"></a>

## Keep both files when names collide

[Play 14 s GIF](../media/walkthroughs/d20.gif) · [Full-size still](../media/walkthroughs/d20.png)

Studio has a small file with the same name as an incoming download.

[![Keep both files when names collide](../media/walkthroughs/d20.png)](../media/walkthroughs/d20.gif)

1. **Run** · Open the receiver’s default inbox.

   ```sh
   cd ~/Downloads/GoSync
   ```

2. **Run** · Check the existing filename and size.

   ```sh
   ls -lh Coastline.bin
   ```

3. **Studio** · The incoming download has the same name.
4. **Ready** · The new copy receives a number in its final path.
5. **Run** · Compare the two final sizes.

   ```sh
   ls -lh Coastline*
   ```

6. **Run** · The original small text file is unchanged.

   ```sh
   cat Coastline.bin
   ```


The new file was published as Coastline (1).bin. The original contents are unchanged.

<a id="d21"></a>

## Use automatic routing while a peer is offline

[Play 20 s GIF](../media/walkthroughs/d21.gif) · [Full-size still](../media/walkthroughs/d21.png)

Studio has disconnected. Older receivers also use their own inbox until they support approved destinations.

[![Use automatic routing while a peer is offline](../media/walkthroughs/d21.png)](../media/walkthroughs/d21.gif)

1. **Start** · A paired peer is currently unavailable.
2. **u** · Find Studio marked offline.
3. **↓** · Check the explanation below the device list.
4. **→** · Only the default is available while Studio is offline.
5. **Esc** · Leave the destination unchanged.
6. **Enter** · Keep all eligible devices, including late joiners.
7. **d** · Start the download without waiting for Studio.
8. **3** · When Studio reconnects, it receives a copy.
9. **Ready** · Studio finished in its own default inbox.

An offline peer could join later. No remote folder was requested.

<a id="d22"></a>

## Recognize a duplicate download

[Play 23 s GIF](../media/walkthroughs/d22.gif) · [Full-size still](../media/walkthroughs/d22.png)

Coastline is active with the default inbox. This example tries the same link with a different destination.

[![Recognize a duplicate download](../media/walkthroughs/d22.png)](../media/walkthroughs/d22.gif)

1. **Start** · Coastline already has an active transfer below the results.
2. **u** · Check the receiver for the next submission.
3. **↓** · Highlight Studio.
4. **→** · Choose a new destination for the duplicate request.
5. **↓** · Highlight Media.
6. **Enter** · Apply this choice to Studio.
7. **Enter** · Return to the same result.
8. **d** · Review the proposed destination.
9. **Enter** · The existing job opens with its destinations unchanged.
10. **↓** · Check Studio’s actual destination in the existing job.

The active job kept its inbox. No second request was sent. Use **m** to request a move during receipt.

<a id="d23"></a>

## Remember where Studio should save downloads

[Play 22 s GIF](../media/walkthroughs/d23.gif) · [Full-size still](../media/walkthroughs/d23.png)

Studio shared Media with Atlas. On Atlas press **u** in results and highlight Studio.

[![Remember where Studio should save downloads](../media/walkthroughs/d23.png)](../media/walkthroughs/d23.gif)

1. **Start** · Leave automatic routing on. Only Studio needs a preference.
2. **→** · Open the list supplied by Studio.
3. **↓** · Choose Media as the usual destination.
4. **s** · Save this preference on Atlas for future downloads.
5. **Enter** · Use it for the first job as well.
6. **Enter** · Return to results.
7. **d** · Start the first title.
8. **↓** · Choose a second title. Leave Receivers closed.
9. **d** · Start it directly. The saved location applies automatically.
10. **Studio** · Check the published path for the second title.

Both titles arrived in Media. The second job needed no additional choices.

<a id="d24"></a>

## Use Studio’s inbox for one download

[Play 18 s GIF](../media/walkthroughs/d24.gif) · [Full-size still](../media/walkthroughs/d24.png)

Atlas already remembers Media. Open **u**, highlight Studio and press **→**.

[![Use Studio’s inbox for one download](../media/walkthroughs/d24.png)](../media/walkthroughs/d24.gif)

1. **Start** · Look for Remembered near the bottom of the menu.
2. **↑** · Highlight Default inbox.
3. **Enter** · Use the default inbox for this title.
4. **Enter** · Return to the results.
5. **d** · Review the one-time location before starting.
6. **Enter** · Start this job with Studio’s own inbox.
7. **u** · Open Receivers for your next download.
8. **↓** · Check Studio’s destination for the next file.

This file arrived in the inbox. The next one will use Media again.

<a id="d25"></a>

## Clear a remembered destination

[Play 18 s GIF](../media/walkthroughs/d25.gif) · [Full-size still](../media/walkthroughs/d25.png)

Atlas already remembers Media. Open **u**, highlight Studio and press **→**.

[![Clear a remembered destination](../media/walkthroughs/d25.png)](../media/walkthroughs/d25.gif)

1. **Start** · Look for Remembered near the bottom of the menu.
2. **↑** · Highlight Default inbox.
3. **s** · Clear the saved choice for Studio.
4. **Enter** · Use the default inbox for this title.
5. **Enter** · Return to the results.
6. **d** · Start this title using the receiver’s own default.
7. **u** · Open Receivers for your next download.
8. **↓** · Check Studio’s destination for the next file.

The saved preference is gone. Studio’s own inbox applies to future downloads.

<a id="d26"></a>

## Keep a local choice on the receiver

[Play 20 s GIF](../media/walkthroughs/d26.gif) · [Full-size still](../media/walkthroughs/d26.png)

Atlas asked Studio to save this download in Media. On Studio, select the local row in Transfers.

[![Keep a local choice on the receiver](../media/walkthroughs/d26.png)](../media/walkthroughs/d26.gif)

1. **Studio** · The pending destination is Media.
2. **m** · Choose another local location while receiving.
3. **Enter** · Use Archive instead. Studio controls this copy.
4. **Check** · The pending local path now ends in Archive.
5. **Atlas** · On the source, Studio is still receiving the same job.
6. **m** · Inspect the options for another request.
7. **↑** · Highlight Default inbox.
8. **Enter** · GoSync protects Studio’s local choice.
9. **Studio** · The verified file appears in Archive.

The receiver kept its local override. Atlas did not learn the private path.

<a id="d27"></a>

## Remove a destination without deleting files

[Play 18 s GIF](../media/walkthroughs/d27.gif) · [Full-size still](../media/walkthroughs/d27.png)

Open **F2 → 4 Settings** on the receiver. This example already has a shared location called Media.

[![Remove a destination without deleting files](../media/walkthroughs/d27.png)](../media/walkthroughs/d27.gif)

1. **Settings** · Make sure Studio is the selected device.
2. **d** · Open the receiving controls.
3. **↓** · Highlight Media and check the folder path below.
4. **x** · Read the removal warning for Media.
5. **Esc** · Keep the entry for now.
6. **x** · Check the name again before removing it.
7. **y** · Remove the location from the list. Keep its files.
8. **Run** · The file in the old folder is still available.

   ```sh
   ls ~/Cinema
   ```


The location disappeared from the available choices. Notes.txt is unchanged.

<a id="d28"></a>

## Correct a blocked download destination

[Play 20 s GIF](../media/walkthroughs/d28.gif) · [Full-size still](../media/walkthroughs/d28.png)

The receiver revoked a previous selection before a download started.

[![Correct a blocked download destination](../media/walkthroughs/d28.png)](../media/walkthroughs/d28.gif)

1. **Start** · Look for Check destination beside the blocked download.
2. **3** · Focus the affected job in Transfers.
3. **u** · Edit the blocked job’s receiver choices.
4. **↓** · Highlight the receiver that needs a new choice.
5. **→** · Read the warning and the current available choices.
6. **Enter** · Select Default inbox for this receiver.
7. **Enter** · Review the replacement before any data is fetched.
8. **Enter** · Submit once with the corrected destination.
9. **Ready** · Both devices verified the corrected download.

GoSync verified the new destination before making a single upstream request.

<a id="d29"></a>

## Review new downloads before receiving

[Play 18 s GIF](../media/walkthroughs/d29.gif) · [Full-size still](../media/walkthroughs/d29.png)

Open **F2 → 4 Settings** on the receiver.

[![Review new downloads before receiving](../media/walkthroughs/d29.png)](../media/walkthroughs/d29.gif)

1. **Settings** · Make sure Studio is the selected device.
2. **d** · Open the receiving controls.
3. **m** · Open the policy for new download offers.
4. **↓** · Highlight Manual.
5. **Enter** · Use this policy for future incoming downloads.
6. **Esc** · Go back to Settings and check the Receiving row.
7. **Esc** · Return to Downloads before another device starts a job.
8. **Watch** · Studio now waits for approval before receiving any data.

The new download waited at zero bytes for a decision on Studio.

<a id="d30"></a>

## Go back to unattended receiving

[Play 20 s GIF](../media/walkthroughs/d30.gif) · [Full-size still](../media/walkthroughs/d30.png)

Open **F2 → 4 Settings** on the receiver.

[![Go back to unattended receiving](../media/walkthroughs/d30.png)](../media/walkthroughs/d30.gif)

1. **Settings** · Make sure Studio is the selected device.
2. **d** · Open the receiving controls.
3. **m** · Open the policy for new download offers.
4. **↑** · Highlight Automatic.
5. **Enter** · Use this policy for future incoming downloads.
6. **Esc** · Go back to Settings and check the Receiving row.
7. **Esc** · Return to Downloads before another device starts a job.
8. **Watch** · New chunks arrive without an approval prompt.
9. **Ready** · Both devices completed the download.

Studio accepted a new download automatically with its existing inbox.

<a id="d31"></a>

## Accept an offer into the default inbox

[Play 14 s GIF](../media/walkthroughs/d31.gif) · [Full-size still](../media/walkthroughs/d31.png)

Studio has set Receiving to Manual. Atlas starts a download.

[![Accept an offer into the default inbox](../media/walkthroughs/d31.png)](../media/walkthroughs/d31.gif)

1. **Atlas** · The source sees Studio waiting for approval at zero percent.
2. **Studio** · Open Transfers on the receiver. Check the pending filename.
3. **a** · Accept the offer using Studio’s default inbox.
4. **Studio** · Studio is receiving verified chunks.
5. **f** · Read the finished path below the file list.
6. **Atlas** · The source sees both copies ready.

Studio accepted a verified copy in GoSync. Its general policy remains Manual.

<a id="d32"></a>

## Hide a folder hint from a trusted sender

[Play 16 s GIF](../media/walkthroughs/d32.gif) · [Full-size still](../media/walkthroughs/d32.png)

Open **F2 → 4 Settings** on the receiver. This example already has a shared location called Media.

[![Hide a folder hint from a trusted sender](../media/walkthroughs/d32.png)](../media/walkthroughs/d32.gif)

1. **Settings** · Make sure Studio is the selected device.
2. **d** · Open the receiving controls.
3. **↓** · Highlight Media and check the folder path below.
4. **Check** · A folder hint is currently shared with one sender.
5. **p** · Hide the path while keeping the grant for Atlas.
6. **Enter** · Verify that Atlas is still checked.
7. **Esc** · The authorized sender now sees the label alone.

A fresh request from Atlas returned Media without a folder path.

<a id="d33"></a>

## Refresh a reconnected destination

[Play 12 s GIF](../media/walkthroughs/d33.gif) · [Full-size still](../media/walkthroughs/d33.png)

Open **F2 → 4 Settings** on the receiver. This example already has a shared location called Media.

[![Refresh a reconnected destination](../media/walkthroughs/d33.png)](../media/walkthroughs/d33.gif)

1. **Settings** · Make sure Studio is the selected device.
2. **d** · Open the receiving controls.
3. **↓** · Highlight Media and check the folder path below.
4. **r** · Refresh after the folder disconnects. Read its status.
5. **r** · After reconnecting the same folder, refresh again.

GoSync recognized the original folder with its existing permissions.

<a id="d34"></a>

## Move an older download from Jobs

[Play 16 s GIF](../media/walkthroughs/d34.gif) · [Full-size still](../media/walkthroughs/d34.png)

Use the terminal on Studio, where this download is already complete. Create Archive in the home directory first.

[![Move an older download from Jobs](../media/walkthroughs/d34.png)](../media/walkthroughs/d34.gif)

1. **Start** · A more recent download is currently selected.
2. **j** · Open Jobs to find an older copy.
3. **↓** · Select Coastline. Its current path is shown below.
4. **m** · Choose a different local folder.
5. **Enter** · Review the filename and the new location.
6. **y** · Allow this local move.
7. **Ready** · Read the updated local path in Transfers.

Studio moved only Coastline after confirmation. Its contents still match the source.

<a id="d35"></a>

## Send an active copy back to the inbox

[Play 14 s GIF](../media/walkthroughs/d35.gif) · [Full-size still](../media/walkthroughs/d35.png)

Atlas requested Media for this job, which is still in progress. No saved preference is changed.

[![Send an active copy back to the inbox](../media/walkthroughs/d35.png)](../media/walkthroughs/d35.gif)

1. **Start** · The selected peer is currently scheduled to use Media.
2. **m** · Open the available locations for this active job.
3. **↑** · Highlight Default inbox.
4. **Enter** · Withdraw the request for Media.
5. **Studio** · Check that the receiver is using its original inbox.
6. **Ready** · The verified file stays in Studio’s inbox.

The source changed this active job back to the default. Media stayed empty.

<a id="d36"></a>

## Discard an unsaved receiver change

[Play 20 s GIF](../media/walkthroughs/d36.gif) · [Full-size still](../media/walkthroughs/d36.png)

Mini and Studio are online. Start in the search results.

[![Discard an unsaved receiver change](../media/walkthroughs/d36.png)](../media/walkthroughs/d36.gif)

1. **Start** · Choose a result without starting a job.
2. **u** · Review the default selection.
3. **↓** · Highlight Mini.
4. **Space** · Try a smaller receiver set. Studio is now unchecked.
5. **Esc** · Leave without applying the draft.
6. **u** · Reopen Receivers to check the original selection.
7. **Esc** · Keep both receivers and return to the search results.
8. **d** · Start the file with automatic mirroring.
9. **3** · Check that both paired devices received a copy.

The discarded subset did not limit this download. Both receivers verified their copies.

<a id="d37"></a>

## Back out of a batch before it starts

[Play 20 s GIF](../media/walkthroughs/d37.gif) · [Full-size still](../media/walkthroughs/d37.png)

Start in the results for coast with two receivers online.

[![Back out of a batch before it starts](../media/walkthroughs/d37.png)](../media/walkthroughs/d37.gif)

1. **Start** · Review the two results.
2. **Space** · Mark the first title.
3. **↓** · Highlight the next title.
4. **Space** · Include it in the proposed batch.
5. **d** · Review titles and the proposed recipients.
6. **↓** · Inspect the next receiver’s destination.
7. **↑** · Compare with the first location.
8. **Esc** · Cancel the review and return to the selected results.
9. **j** · No jobs were submitted.

No payload was requested or mirrored. Return to the results to adjust the selection.

<a id="d38"></a>

## Use the current directory as the inbox

[Play 20 s GIF](../media/walkthroughs/d38.gif) · [Full-size still](../media/walkthroughs/d38.png)

On the receiver, open **F2 → Settings**. Both devices are connected.

[![Use the current directory as the inbox](../media/walkthroughs/d38.png)](../media/walkthroughs/d38.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open Destinations for incoming downloads.
3. **Enter** · Browse from the default inbox row.
4. **→** · Open Cinema. The highlighted entry is a subfolder.
5. **Ctrl+D** · Select Cinema itself as the inbox.
6. **Esc** · Return to Settings after the automatic transfer.
7. **Esc** · Inspect the incoming download.
8. **Esc** · Leave the search field to use transfer shortcuts.
9. **f** · Check the final path on Studio.

Studio stored the verified file in Cinema. The Rushes subfolder remained empty.

<a id="d39"></a>

## Catch up after a service returns

[Play 14 s GIF](../media/walkthroughs/d39.gif) · [Full-size still](../media/walkthroughs/d39.png)

Atlas was a known automatic receiver before it went offline. Studio sent Tide to Mini in the meantime. Only Mini remains online.

[![Catch up after a service returns](../media/walkthroughs/d39.png)](../media/walkthroughs/d39.gif)

1. **Run** · Atlas was stopped during the download.

   ```sh
   gosync --status
   ```

2. **Type** · Start the same service with its saved identity.

   ```sh
   gosync --service
   ```

3. **Enter** · Check Automatic and the service role.
4. **Run** · Open the service. Tide arrived from Mini.

   ```sh
   gosync
   ```

5. **Esc** · Leave Search and keep the restored transfer selected.
6. **3** · Inspect the copy on Atlas and its supplier.

A known service received a missed download from another service. The original sender stayed offline.

<a id="d40"></a>

## Add a new receiver on Open LAN

[Play 14 s GIF](../media/walkthroughs/d40.gif) · [Full-size still](../media/walkthroughs/d40.png)

Studio and Mini finished Tide before the new computer joined. Both are online on a private Open LAN.

[![Add a new receiver on Open LAN](../media/walkthroughs/d40.png)](../media/walkthroughs/d40.gif)

1. **Run** · Start a new receiving service on Atlas.

   ```sh
   gosync --service
   ```

2. **Run** · Open the interface. Both services are visible.

   ```sh
   gosync
   ```

3. **F2** · Open the menu to inspect the network.
4. **3** · Find Studio and Mini on this LAN.
5. **Esc** · A new Studio download arrives at once.
6. **Ready** · Atlas now has Morning. The old download is absent.

Open LAN accepts new downloads automatically. A brand-new service cannot fetch the old archive after the discovery window.

<a id="d41"></a>

## Choose a Plex folder from the origin

[Play 23 s GIF](../media/walkthroughs/d41.gif) · [Full-size still](../media/walkthroughs/d41.png)

The Plex service offers Movies and TV Shows to Atlas. Open `gosync` on Atlas.

[![Choose a Plex folder from the origin](../media/walkthroughs/d41.png)](../media/walkthroughs/d41.gif)

1. **Atlas** · Check that Plex is online. You can choose a folder before downloading.
2. **Ctrl+P** · Highlight Plex in Peers.
3. **→** · Open the folders this service offers.
4. **↓** · Highlight Movies. Leave the inbox for unsorted downloads.
5. **Enter** · Save Movies for future downloads to Plex.
6. **Esc** · Return to Search.
7. **Type** · Type a title.
8. **Enter** · Check the highlighted result.
9. **d** · Start the download. Plex will move its finished copy.
10. **Ready** · Both copies are complete. Plex saved its copy in Movies.

Plex placed the verified file in Movies. Choose TV Shows the same way before the next download.

<a id="d42"></a>

## Return a receiver to its inbox

[Play 16 s GIF](../media/walkthroughs/d42.gif) · [Full-size still](../media/walkthroughs/d42.png)

The Plex service offers Movies and TV Shows to Atlas. Open `gosync` on Atlas. Atlas already sends downloads to Movies.

[![Return a receiver to its inbox](../media/walkthroughs/d42.png)](../media/walkthroughs/d42.gif)

1. **Atlas** · This download already has a copy in Movies.
2. **Ctrl+P** · Open Peers and select Plex.
3. **→** · Open the folder list even when a transfer is selected.
4. **↑** · Select Default inbox.
5. **Enter** · Reset the preference for future downloads.
6. **u** · Check the next download’s receivers. All remain eligible.
7. **Esc** · Leave the receiver selection unchanged.

New copies can stay in the receiver’s inbox. The completed file remains in Movies.
