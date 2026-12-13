# Shell commands for selecting and running peers

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

These examples use Bash in disposable Linux home directories. Replace the sample IDs, paths and URLs with your own. Confirm the active profile and the full ID before changing a job. Examples with `jq` use it to select fields from GoSync’s JSON output.

- [Attach to the existing peer from the shell](#f60)
- [Select a downloads profile](#f61)
- [Select a permanent workspace](#f62)
- [Start a standalone downloads host](#f63)
- [Stop an idle standalone host](#f64)
- [Import a private invitation from the shell](#f65)
- [Start a local-only peer from the shell](#f66)
- [Create a group in the background](#f67)
- [Check the installed build and find peer help](#f68)
- [Run a configured folder peer in the foreground](#f84)
- [Attach through the peer’s private state path](#f85)
- [Find commands for folders and trust](#f86)
- [Run a secure host without permanent sync](#f87)
- [Set a relay fanout and follow the next hop](#f88)
- [Limit work on a folder service](#f89)
- [Set reconciliation and repair intervals](#f90)
- [Keep temporary folders apart from downloads](#f91)

<a id="f60"></a>

## Attach to the existing peer from the shell

[Play 12 s GIF](../media/walkthroughs/f60.gif) · [Full-size still](../media/walkthroughs/f60.png)

An existing host is running. `peer attach` can also start a stopped host. Use `peer status` for a read-only check.

[![Attach to the existing peer from the shell](../media/walkthroughs/f60.png)](../media/walkthroughs/f60.gif)

1. **Run** · Note the owner and process ID on the first line.

   ```sh
   gosync peer status
   ```

2. **Run** · Check that the same host answered.

   ```sh
   gosync peer attach
   ```

3. **Run** · A script can read the same fields in JSON.

   ```sh
   gosync peer status --json | jq '{pid,owner,running}'
   ```


Attach returned the original PID. No second peer was started.

<a id="f61"></a>

## Select a downloads profile

[Play 12 s GIF](../media/walkthroughs/f61.gif) · [Full-size still](../media/walkthroughs/f61.png)

Use a profile that is already initialized. The example shows the default Linux profile.

[![Select a downloads profile](../media/walkthroughs/f61.png)](../media/walkthroughs/f61.gif)

1. **Run** · Select the directory containing the existing identity.

   ```sh
   gosync peer select --profile ~/.config/gosync/cascade
   ```

2. **Run** · The profile is selected even while stopped.

   ```sh
   gosync peer status
   ```

3. **Run** · Attach starts the selected peer. Check the profile path.

   ```sh
   gosync peer attach
   ```


The profile stayed selected across commands. Attach started that peer.

<a id="f62"></a>

## Select a permanent workspace

[Play 12 s GIF](../media/walkthroughs/f62.gif) · [Full-size still](../media/walkthroughs/f62.png)

The folder service in this example is already running with Sync.json. Use a configuration you initialized on this device.

[![Select a permanent workspace](../media/walkthroughs/f62.png)](../media/walkthroughs/f62.gif)

1. **Run** · Check the workspace and state paths before selecting it.

   ```sh
   gosync config --config Sync.json | jq '{folder,folder_id,state_dir}'
   ```

2. **Run** · Remember this configuration on this account.

   ```sh
   gosync peer select --config Sync.json
   ```

3. **Run** · Check the file, PID and permanent sync state.

   ```sh
   gosync peer status
   ```


The selected peer points to the existing workspace. Later commands can omit the configuration path.

<a id="f63"></a>

## Start a standalone downloads host

[Play 12 s GIF](../media/walkthroughs/f63.gif) · [Full-size still](../media/walkthroughs/f63.png)

The downloads profile has already been paired on this account.

[![Start a standalone downloads host](../media/walkthroughs/f63.png)](../media/walkthroughs/f63.gif)

1. **Run** · Confirm the selected host is stopped.

   ```sh
   gosync peer status
   ```

2. **Run** · Start the host and check the inbox.

   ```sh
   gosync downloads start --name Atlas
   ```

3. **Run** · Check the device, process owner and receiving policy.

   ```sh
   gosync peer status
   ```


The detached downloads host is running without an open terminal interface.

<a id="f64"></a>

## Stop an idle standalone host

[Play 12 s GIF](../media/walkthroughs/f64.gif) · [Full-size still](../media/walkthroughs/f64.png)

Use this command for the standalone host only. Wait for pending transfers to finish before stopping it.

[![Stop an idle standalone host](../media/walkthroughs/f64.png)](../media/walkthroughs/f64.gif)

1. **Run** · Check the owner, active jobs and pending folder offers.

   ```sh
   gosync peer status
   ```

2. **Run** · Stop the idle standalone host.

   ```sh
   gosync downloads stop
   ```

3. **Run** · Confirm the selected peer is stopped.

   ```sh
   gosync peer status
   ```


The standalone peer stopped. Its saved profile is still available.

<a id="f65"></a>

## Import a private invitation from the shell

[Play 12 s GIF](../media/walkthroughs/f65.gif) · [Full-size still](../media/walkthroughs/f65.png)

On a new device, receive a unique Invitation directory over a private channel. Confirm the issuing group independently. Never display, reuse or post the key.

[![Import a private invitation from the shell](../media/walkthroughs/f65.png)](../media/walkthroughs/f65.gif)

1. **Run** · Import only this device’s private invitation.

   ```sh
   gosync downloads join --identity ./Invitation
   ```

2. **Run** · Start the newly enrolled device.

   ```sh
   gosync peer start --name Studio
   ```

3. **Run** · Compare the group ID with Atlas over a trusted channel.

   ```sh
   gosync peer status --json | jq '{group,discovery}'
   ```

4. **Run** · Confirm that Atlas is online.

   ```sh
   gosync downloads list
   ```


Studio joined the original group with its own identity. Remove extra transport copies of the invitation.

<a id="f66"></a>

## Start a local-only peer from the shell

[Play 12 s GIF](../media/walkthroughs/f66.gif) · [Full-size still](../media/walkthroughs/f66.png)

Use a fresh profile for this example. Local-only mode keeps this peer off the mirroring network.

[![Start a local-only peer from the shell](../media/walkthroughs/f66.png)](../media/walkthroughs/f66.gif)

1. **Run** · Begin with a fresh, stopped profile.

   ```sh
   gosync peer status
   ```

2. **Run** · Check Network and Receiving on the new peer.

   ```sh
   gosync --mode=background --name Atlas --local-only
   ```

3. **Run** · Local only is on. Discovery and incoming transfers are off.

   ```sh
   gosync peer status --json | jq '{local_only,discovery,transfer_mode}'
   ```


This device can download independently. It does not advertise or accept mirrors.

<a id="f67"></a>

## Create a group in the background

[Play 12 s GIF](../media/walkthroughs/f67.gif) · [Full-size still](../media/walkthroughs/f67.png)

Use a fresh profile on the first device. Additional devices should join this group with individual invitations.

[![Create a group in the background](../media/walkthroughs/f67.png)](../media/walkthroughs/f67.gif)

1. **Run** · Begin with a fresh, stopped profile.

   ```sh
   gosync peer status
   ```

2. **Run** · Check Network and Receiving on the new peer.

   ```sh
   gosync --mode=background --name Atlas --invite-only
   ```

3. **Run** · Find the group ID to compare with invited devices.

   ```sh
   gosync peer status --json | jq '{group,discovery}'
   ```


Atlas created a new trust group. Use downloads invite on this device to add another peer.

<a id="f68"></a>

## Check the installed build and find peer help

[Play 12 s GIF](../media/walkthroughs/f68.gif) · [Full-size still](../media/walkthroughs/f68.png)

Run the installed CLI. The revision varies with the build.

[![Check the installed build and find peer help](../media/walkthroughs/f68.png)](../media/walkthroughs/f68.gif)

1. **Run** · Read the build ID and full Git revision.

   ```sh
   gosync --version
   ```

2. **Run** · Find launch modes, status and peer selection.

   ```sh
   gosync peer --help
   ```


Both commands returned without starting a peer.

<a id="f84"></a>

## Run a configured folder peer in the foreground

[Play 14 s GIF](../media/walkthroughs/f84.gif) · [Full-size still](../media/walkthroughs/f84.png)

Start with a stopped, initialized workspace. Use a second shell in the same directory for inspection. The first shell owns the foreground process.

[![Run a configured folder peer in the foreground](../media/walkthroughs/f84.png)](../media/walkthroughs/f84.gif)

1. **Run** · Check that this workspace is stopped.

   ```sh
   gosync peer status --config Sync.json
   ```

2. **Type** · Run the service in the current shell.

   ```sh
   gosync --config Sync.json
   ```

3. **Enter** · Wait for the listening port and folder name.
4. **Run** · In another shell, check the PID and permanent sync state.

   ```sh
   gosync peer status --config Sync.json
   ```

5. **Ctrl+C** · When done, stop this foreground service in its original shell.
6. **Run** · Check that this workspace stopped cleanly.

   ```sh
   gosync peer status --config Sync.json
   ```


The command ran the selected workspace until interrupted. Its saved configuration and history remain.

<a id="f85"></a>

## Attach through the peer’s private state path

[Play 18 s GIF](../media/walkthroughs/f85.gif) · [Full-size still](../media/walkthroughs/f85.png)

Use the existing state directory of a running peer on your own account. Avoid sharing state between separate services.

[![Attach through the peer’s private state path](../media/walkthroughs/f85.png)](../media/walkthroughs/f85.gif)

1. **Run** · Identify the original process by its configuration.

   ```sh
   gosync peer status --config Sync.json
   ```

2. **Run** · Point to its state directory and compare the process ID.

   ```sh
   gosync peer attach --state-dir State
   ```

3. **Type** · Open the terminal on that same peer.

   ```sh
   gosync --mode=terminal --state-dir State
   ```

4. **Enter** · The running peer supplies its live transfer view.
5. **F2** · Open the menu to find Settings.
6. **4** · Open Settings on the attached peer.
7. **↑ × 2** · Highlight Connection details.
8. **Enter** · Confirm the same process ID in Connection details.

All three entry points reached the same peer and the same permanent sync service.

<a id="f86"></a>

## Find commands for folders and trust

[Play 12 s GIF](../media/walkthroughs/f86.gif) · [Full-size still](../media/walkthroughs/f86.png)

[![Find commands for folders and trust](../media/walkthroughs/f86.png)](../media/walkthroughs/f86.gif)

1. **Run** · Read what each command expects before choosing an ID.

   ```sh
   gosync session --help
   ```

2. **Run** · Review the two trust operations. Keep credentials private.

   ```sh
   gosync trust --help
   ```

3. **Run** · Check that reading help left the host stopped.

   ```sh
   gosync peer status
   ```


Both commands displayed help without creating an identity, starting a peer or changing files.

<a id="f87"></a>

## Run a secure host without permanent sync

[Play 15 s GIF](../media/walkthroughs/f87.gif) · [Full-size still](../media/walkthroughs/f87.png)

Use a private identity issued to this device and a distinct state directory. The example uses explicit addresses. The private key always stays on this host.

[![Run a secure host without permanent sync](../media/walkthroughs/f87.png)](../media/walkthroughs/f87.gif)

1. **Run** · Check the private identity directory without opening keys.

   ```sh
   ls -d Identity
   ```

2. **Type** · Review the options before starting this foreground host.

   ```sh
   gosync --sessions-only --state-dir State --device-name Atlas --receive-folder ~/Incoming --port 0 --no-mdns --tls-ca Identity/ca.pem --tls-cert Identity/peer.pem --tls-key Identity/peer-key.pem
   ```

3. **Enter** · Start the process and wait for its listening port.
4. **Run** · Inspect the host from a second shell.

   ```sh
   gosync peer status --state-dir State
   ```

5. **Run** · Read the temporary transfer identity.

   ```sh
   gosync session list --state-dir State --timeout 5s | jq '.device.name'
   ```

6. **Ctrl+C** · After checking, stop the host in the original shell.

The host answered both commands without configuring permanent sync. The original shell stopped it.

<a id="f88"></a>

## Set a relay fanout and follow the next hop

[Play 18 s GIF](../media/walkthroughs/f88.gif) · [Full-size still](../media/walkthroughs/f88.png)

Start on a stopped, paired downloads profile. In this lab Mini connects through Studio. A fanout of one prefers a single child per relay. The default is two.

[![Set a relay fanout and follow the next hop](../media/walkthroughs/f88.png)](../media/walkthroughs/f88.gif)

1. **Run** · Prefer one child and use explicit addresses for this example.

   ```sh
   gosync peer start --name Atlas --fanout 1 --no-mdns --no-dht
   ```

2. **Run** · Check the preference and the local listener.

   ```sh
   gosync peer status --json | jq '{fanout,discovery,port}'
   ```

3. **Run** · Check that Studio is connected to Atlas.

   ```sh
   gosync downloads list
   ```

4. **Type** · Open the live view during a download.

   ```sh
   gosync --mode=terminal
   ```

5. **Enter** · Studio relays verified chunks to Mini.
6. **Esc** · Leave text entry.
7. **3** · Follow the two hops under Atlas.
8. **Ready** · All three peers finished using one upstream request.

Mini received verified bytes from Studio before Atlas finished. Each full file matched the source.

<a id="f89"></a>

## Limit work on a folder service

[Play 15 s GIF](../media/walkthroughs/f89.gif) · [Full-size still](../media/walkthroughs/f89.png)

Use two shells. The example limits folder uploads to 256 KiB per second of payload, one transfer per direction, 128 KiB before yielding and 64 KiB chunks. It does not set a limit on the upstream download client.

[![Limit work on a folder service](../media/walkthroughs/f89.png)](../media/walkthroughs/f89.gif)

1. **Run** · Check units and default limits in help.

   ```sh
   gosync --help 2>&1 | grep -A1 -E '^  -(transfers|upload-limit|transfer-quantum) '
   ```

2. **Type** · Review the options before starting this foreground host.

   ```sh
   gosync --config Sync.json --transfers 1 --upload-limit 262144 --transfer-quantum 131072 --chunk-size 64
   ```

3. **Enter** · Start the process and wait for its listening port.
4. **Run** · Check that permanent sync is running in a second shell.

   ```sh
   gosync peer status --config Sync.json
   ```

5. **Run** · Read the delivered byte count on Studio.

   ```sh
   wc -c Shared/Samples.bin
   ```

6. **Ctrl+C** · After checking, stop the host in the original shell.

The service accepted the explicit limits. Studio received the complete file with matching contents.

<a id="f90"></a>

## Set reconciliation and repair intervals

[Play 15 s GIF](../media/walkthroughs/f90.gif) · [Full-size still](../media/walkthroughs/f90.png)

Use two shells. Here reconciliation runs every two seconds, with periodic full verification after 30 seconds. Watchers can trigger earlier scans. Keep debug output private and omit --debug in daily use.

[![Set reconciliation and repair intervals](../media/walkthroughs/f90.png)](../media/walkthroughs/f90.gif)

1. **Run** · Check the effective reconciliation period in seconds.

   ```sh
   gosync config --config Sync.json --sync-interval 2s | jq '.sync_interval / 1e9'
   ```

2. **Type** · Review the options before starting this foreground host.

   ```sh
   gosync --config Sync.json --sync-interval 2s --repair-interval 30s --debug
   ```

3. **Enter** · Start the process and wait for its listening port.
4. **Run** · Read the latest completed scan in a second shell.

   ```sh
   gosync status --state-dir State | jq '{running,last_scan}'
   ```

5. **Run** · Confirm that the scan timestamp advances.

   ```sh
   gosync status --state-dir State | jq '{running,last_scan}'
   ```

6. **Ctrl+C** · After checking, stop the host in the original shell.

The scan timestamp advanced on the same configured service. Command-line overrides left Sync.json unchanged.

<a id="f91"></a>

## Keep temporary folders apart from downloads

[Play 12 s GIF](../media/walkthroughs/f91.gif) · [Full-size still](../media/walkthroughs/f91.png)

Start on a stopped, paired downloads profile. Films will receive downloads and Takes will receive one subfolder per temporary transfer. Use distinct private paths.

[![Keep temporary folders apart from downloads](../media/walkthroughs/f91.png)](../media/walkthroughs/f91.gif)

1. **Run** · Prepare independent folders on this receiving computer.

   ```sh
   mkdir Films Takes
   ```

2. **Run** · Choose separate inboxes and accept transfers automatically.

   ```sh
   gosync peer start --name Atlas --folder ~/Films --incoming-folder ~/Takes --receive-mode automatic
   ```

3. **Run** · Read both saved paths before starting a transfer.

   ```sh
   gosync peer status --json | jq '{downloads:.downloads.folder,transfer_folder}'
   ```

4. **Run** · Studio’s download arrives in Films.

   ```sh
   ls Films
   ```

5. **Run** · The temporary session gets a separate directory in Takes.

   ```sh
   find Takes -name Notes.txt
   ```


Both transfers arrived automatically. The verified download and the folder session used the two different inboxes.
