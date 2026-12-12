# Shell commands for downloading and mirroring

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

These examples use Bash in disposable Linux home directories. Replace the sample IDs, paths and URLs with your own. Confirm the active profile and the full ID before changing a job. Examples with `jq` use it to select fields from GoSync’s JSON output.

- [Search selected providers in the shell](#f14)
- [Add a link with a folder and receiver](#f15)
- [Read job IDs and pause a download](#f16)
- [Pause one download from the shell](#f23)
- [Resume a paused job from the shell](#f24)
- [Retry a restored download destination](#f25)
- [Cancel one local copy by ID](#f26)
- [Forget a completed job by ID](#f27)
- [Accept a manual download in the inbox](#f28)
- [Accept a download in a local folder](#f29)
- [Move an active local download](#f30)
- [Confirm a finished move from the shell](#f31)
- [Redirect an active receiver by ID](#f32)
- [Set a destination when adding a download](#f33)
- [Choose fields from JSON output](#f34)
- [Open a specific device’s copy by ID](#f35)

<a id="f14"></a>

## Search selected providers in the shell

[Play 12 s GIF](../media/walkthroughs/f14.gif) · [Full-size still](../media/walkthroughs/f14.png)

This example enables a local Studio Archive feed. The command reads the same choices saved in Sources.

[![Search selected providers in the shell](../media/walkthroughs/f14.png)](../media/walkthroughs/f14.gif)

1. **Run** · Search the enabled providers. Compare size and source.

   ```sh
   gosync downloads search coast
   ```

2. **Run** · Use quotes to narrow a multiword search.

   ```sh
   gosync downloads search "spring tide"
   ```

3. **Run** · The table omits the download URL.

   ```sh
   gosync downloads search "coastline after"
   ```


The selected feed answered all three searches without printing a private link.

<a id="f15"></a>

## Add a link with a folder and receiver

[Play 16 s GIF](../media/walkthroughs/f15.gif) · [Full-size still](../media/walkthroughs/f15.png)

Use a trusted file URL and a paired receiver. The example address exists only in this local lab.

[![Add a link with a folder and receiver](../media/walkthroughs/f15.png)](../media/walkthroughs/f15.gif)

1. **Run** · Find Studio’s device ID in the peer list.

   ```sh
   gosync downloads list
   ```

2. **ID** · Copy the entire ID of the intended receiver.

   ```sh
   peer=6fc64c38475810022dc171a6634d58cb
   ```

3. **Run** · Prepare a local folder for Atlas.

   ```sh
   mkdir ~/Exports
   ```

4. **URL** · Use the URL of a file you can download.

   ```sh
   url=http://127.0.0.1:44067/Coastline.bin
   ```

5. **Run** · Queue the file and save the returned job ID.

   ```sh
   gosync downloads add "$url" --folder ~/Exports --peer "$peer"
   ```

6. **Run** · Check the source’s Save to line.

   ```sh
   gosync downloads list
   ```

7. **Run** · Atlas used Exports. Studio kept its own inbox.

   ```sh
   gosync downloads list
   ```


The source saved this file in Exports and mirrored it only to the selected device.

<a id="f16"></a>

## Read job IDs and pause a download

[Play 12 s GIF](../media/walkthroughs/f16.gif) · [Full-size still](../media/walkthroughs/f16.png)

Start with Coastline downloading on Atlas and Studio receiving a copy.

[![Read job IDs and pause a download](../media/walkthroughs/f16.png)](../media/walkthroughs/f16.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Copy the complete ID of the download you want to inspect.

   ```sh
   job=5e241b31dd192680b8475f3be8fc762f
   ```

3. **Run** · Pause only this local job.

   ```sh
   gosync downloads pause "$job"
   ```

4. **Run** · Check the new state beside the original name.

   ```sh
   gosync downloads list
   ```


The listed download paused with its verified bytes intact.

<a id="f23"></a>

## Pause one download from the shell

[Play 12 s GIF](../media/walkthroughs/f23.gif) · [Full-size still](../media/walkthroughs/f23.png)

Use a running GoSync peer with this download in the list.

[![Pause one download from the shell](../media/walkthroughs/f23.png)](../media/walkthroughs/f23.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use the full ID shown below Coastline.

   ```sh
   job=7281d663aee99c252238238432e4b3ba
   ```

3. **Run** · Pause the selected copy only.

   ```sh
   gosync downloads pause "$job"
   ```

4. **Run** · River finished while Coastline stayed paused.

   ```sh
   gosync downloads list
   ```


Only Coastline paused. The second job finished on both devices.

<a id="f24"></a>

## Resume a paused job from the shell

[Play 12 s GIF](../media/walkthroughs/f24.gif) · [Full-size still](../media/walkthroughs/f24.png)

Use a running GoSync peer with this download in the list.

[![Resume a paused job from the shell](../media/walkthroughs/f24.png)](../media/walkthroughs/f24.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use the full ID shown below Coastline.

   ```sh
   job=ac0ce6b74c747524057234df569107c6
   ```

3. **Run** · Continue the paused job with its saved data.

   ```sh
   gosync downloads resume "$job"
   ```

4. **Run** · Check the same ID and its published path.

   ```sh
   gosync downloads list
   ```


The job finished on both peers and the verified local file is in GoSync.

<a id="f25"></a>

## Retry a restored download destination

[Play 12 s GIF](../media/walkthroughs/f25.gif) · [Full-size still](../media/walkthroughs/f25.png)

The same Archive directory will be reconnected before retrying.

[![Retry a restored download destination](../media/walkthroughs/f25.png)](../media/walkthroughs/f25.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use the full ID shown below Coastline.

   ```sh
   job=0a6fa168bf64bbe20634859de384f8f4
   ```

3. **Run** · Reconnect the same storage and check the path.

   ```sh
   ls -d ~/Archive
   ```

4. **Run** · Retry after the original destination is available again.

   ```sh
   gosync downloads retry "$job"
   ```

5. **Run** · Check the same ID and its published path.

   ```sh
   gosync downloads list
   ```


The job finished on both peers and the verified local file is in Archive.

<a id="f26"></a>

## Cancel one local copy by ID

[Play 12 s GIF](../media/walkthroughs/f26.gif) · [Full-size still](../media/walkthroughs/f26.png)

On Studio only, cancel a disposable incoming copy. This command removes its partial data immediately.

[![Cancel one local copy by ID](../media/walkthroughs/f26.png)](../media/walkthroughs/f26.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use the full ID shown below Coastline.

   ```sh
   job=6ddd8cab84399c960298d349b386e5ed
   ```

3. **Run** · Cancel this partial copy. The sender keeps its own file.

   ```sh
   gosync downloads cancel "$job"
   ```

4. **Run** · Check the canceled state on this device.

   ```sh
   gosync downloads list
   ```


The sender completed its file. Studio published no partial content.

<a id="f27"></a>

## Forget a completed job by ID

[Play 12 s GIF](../media/walkthroughs/f27.gif) · [Full-size still](../media/walkthroughs/f27.png)

Forgetting a finished job immediately stops sharing it here. Keep the file’s path for comparison.

[![Forget a completed job by ID](../media/walkthroughs/f27.png)](../media/walkthroughs/f27.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use the full ID shown below Coastline.

   ```sh
   job=0229b37860c24842b29f6e8b7de6fb5f
   ```

3. **Run** · Remove this history entry and stop serving this file.

   ```sh
   gosync downloads forget "$job"
   ```

4. **Run** · The local entry is gone.

   ```sh
   gosync downloads list
   ```

5. **Run** · The finished file is still in the inbox.

   ```sh
   ls -lh ~/Downloads/GoSync/Coastline.bin
   ```


The local job is no longer shared. Its file remains available on disk.

<a id="f28"></a>

## Accept a manual download in the inbox

[Play 12 s GIF](../media/walkthroughs/f28.gif) · [Full-size still](../media/walkthroughs/f28.png)

The receiving peer is set to Manual.

[![Accept a manual download in the inbox](../media/walkthroughs/f28.png)](../media/walkthroughs/f28.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use the full ID shown below Coastline.

   ```sh
   job=70fc4928cea856658d14176f30733fc9
   ```

3. **Run** · Accept this specific offer on Studio.

   ```sh
   gosync downloads accept "$job"
   ```

4. **Run** · Check the same ID and its published path.

   ```sh
   gosync downloads list
   ```


The job finished on both peers and the verified local file is in GoSync.

<a id="f29"></a>

## Accept a download in a local folder

[Play 12 s GIF](../media/walkthroughs/f29.gif) · [Full-size still](../media/walkthroughs/f29.png)

The receiving peer is set to Manual. Use a folder you own on this device.

[![Accept a download in a local folder](../media/walkthroughs/f29.png)](../media/walkthroughs/f29.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use the full ID shown below Coastline.

   ```sh
   job=58ec66fc2255edb0d11ef88f07a3bff0
   ```

3. **Run** · Create a local destination for this incoming file.

   ```sh
   mkdir ~/Archive
   ```

4. **Run** · Accept this specific offer on Studio.

   ```sh
   gosync downloads accept "$job" --folder ~/Archive
   ```

5. **Run** · Check the same ID and its published path.

   ```sh
   gosync downloads list
   ```


The job finished on both peers and the verified local file is in Archive.

<a id="f30"></a>

## Move an active local download

[Play 14 s GIF](../media/walkthroughs/f30.gif) · [Full-size still](../media/walkthroughs/f30.png)

Run these commands on Studio, which owns the copy you want to move.

[![Move an active local download](../media/walkthroughs/f30.png)](../media/walkthroughs/f30.gif)

1. **Run** · Check the receiver ID and any active jobs on this peer.

   ```sh
   gosync downloads list
   ```

2. **ID** · Copy the job ID from Coastline.bin.

   ```sh
   job=0e78bd515666ef6df0e281473e525f9e
   ```

3. **Run** · Prepare an empty directory.

   ```sh
   mkdir ~/Archive
   ```

4. **Run** · Select the final folder before verification.

   ```sh
   gosync downloads move "$job" --folder ~/Archive
   ```

5. **Run** · The pending location appears beside Save to.

   ```sh
   gosync downloads list
   ```

6. **Run** · Check the published file in Archive.

   ```sh
   gosync downloads list
   ```


The receiver moved its own verified file into Archive. The source stayed unchanged.

<a id="f31"></a>

## Confirm a finished move from the shell

[Play 15 s GIF](../media/walkthroughs/f31.gif) · [Full-size still](../media/walkthroughs/f31.png)

Run these commands on Studio, which owns the copy you want to move.

[![Confirm a finished move from the shell](../media/walkthroughs/f31.png)](../media/walkthroughs/f31.gif)

1. **Run** · Check the receiver ID and any active jobs on this peer.

   ```sh
   gosync downloads list
   ```

2. **ID** · Copy the job ID from Coastline.bin.

   ```sh
   job=adcb5f0b9aaaf8c5edb9aa43667e83ac
   ```

3. **Run** · Prepare an empty directory.

   ```sh
   mkdir ~/Archive
   ```

4. **Run** · A published copy requires confirmation on this computer.

   ```sh
   gosync downloads move "$job" --folder ~/Archive
   ```

5. **Run** · After checking the paths, confirm this move.

   ```sh
   gosync downloads move "$job" --folder ~/Archive --confirm
   ```

6. **Run** · Check the published file in Archive.

   ```sh
   gosync downloads list
   ```


The receiver moved its own verified file into Archive. The source stayed unchanged.

<a id="f32"></a>

## Redirect an active receiver by ID

[Play 16 s GIF](../media/walkthroughs/f32.gif) · [Full-size still](../media/walkthroughs/f32.png)

Studio has shared Media with Atlas. Supply your own trusted URL when adding a job.

[![Redirect an active receiver by ID](../media/walkthroughs/f32.png)](../media/walkthroughs/f32.gif)

1. **Run** · Check the receiver ID and any active jobs on this peer.

   ```sh
   gosync downloads list
   ```

2. **ID** · Copy the job ID from Coastline.bin.

   ```sh
   job=920eb16355e1221959ddaa90718af10c
   ```

3. **ID** · Use Studio’s device ID from the peer list.

   ```sh
   peer=af64f4361c743e0ef2da29381bfcee4c
   ```

4. **Run** · Read the approved labels and current revision.

   ```sh
   gosync destinations list --peer "$peer"
   ```

5. **ID** · Combine Media’s destination ID and revision as ID@REVISION.

   ```sh
   ref=2418e2e2fe14359cd50176153ef22672@1
   ```

6. **Run** · Ask Studio to use Media for this active copy.

   ```sh
   gosync downloads move "$job" --destination "$peer=$ref"
   ```

7. **Run** · Check the final path locally on Studio.

   ```sh
   gosync downloads list
   ```


The receiver published a verified file in its private Archive directory, which it calls Media.

<a id="f33"></a>

## Set a destination when adding a download

[Play 16 s GIF](../media/walkthroughs/f33.gif) · [Full-size still](../media/walkthroughs/f33.png)

Studio has shared Media with Atlas. Supply your own trusted URL when adding a job.

[![Set a destination when adding a download](../media/walkthroughs/f33.png)](../media/walkthroughs/f33.gif)

1. **Run** · Check the receiver ID and any active jobs on this peer.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use Studio’s device ID from the peer list.

   ```sh
   peer=31a7665e8006abd3ad80a02c11260a81
   ```

3. **Run** · Read the approved labels and current revision.

   ```sh
   gosync destinations list --peer "$peer"
   ```

4. **ID** · Combine Media’s destination ID and revision as ID@REVISION.

   ```sh
   ref=7f7efbe2c328ba908b75dfaacd4b1963@1
   ```

5. **URL** · For this example, set the URL of the lab download.

   ```sh
   url=http://127.0.0.1:36289/Coastline.bin
   ```

6. **Run** · Reserve Media for Studio before starting the file.

   ```sh
   gosync downloads add "$url" --destination "$peer=$ref"
   ```

7. **Run** · Check the final path locally on Studio.

   ```sh
   gosync downloads list
   ```


The receiver published a verified file in its private Archive directory, which it calls Media.

<a id="f34"></a>

## Choose fields from JSON output

[Play 12 s GIF](../media/walkthroughs/f34.gif) · [Full-size still](../media/walkthroughs/f34.png)

Start with Coastline downloading on Atlas and Studio receiving a copy.

[![Choose fields from JSON output](../media/walkthroughs/f34.png)](../media/walkthroughs/f34.gif)

1. **Run** · Check the host using only three fields.

   ```sh
   gosync peer status --json | jq '{pid,owner,running}'
   ```

2. **Run** · A pipe automatically selects JSON.

   ```sh
   gosync downloads list | jq '.jobs[] | {name,state}'
   ```

3. **Run** · Add the final size in bytes.

   ```sh
   gosync downloads list --json | jq '.jobs[] | {name,state,total}'
   ```


The script read live host and download states without exposing file URLs.

<a id="f35"></a>

## Open a specific device’s copy by ID

[Play 16 s GIF](../media/walkthroughs/f35.gif) · [Full-size still](../media/walkthroughs/f35.png)

Start with Coastline downloading on Atlas and Studio receiving a copy.

[![Open a specific device’s copy by ID](../media/walkthroughs/f35.png)](../media/walkthroughs/f35.gif)

1. **Run** · Match the filename to its full job ID.

   ```sh
   gosync downloads list
   ```

2. **ID** · Copy the complete ID of the download you want to inspect.

   ```sh
   job=0143b9c3414a18abc14d0fbb12a93b0f
   ```

3. **ID** · Copy the device ID of the receiving peer.

   ```sh
   peer=112d075abaab04edb2985ac34466e553
   ```

4. **Type** · Select a job and a specific device together.

   ```sh
   gosync downloads --job "$job" --device "$peer"
   ```

5. **Enter** · Open the exact receiver in Transfers.
6. **Enter** · Inspect the selected copy’s verified chunk range.
7. **Ready** · The viewed copy has finished verification.

The terminal opened Studio’s progress directly for the chosen job.
