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
   gosync --mode=background --name Atlas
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

[Play 14 s GIF](../media/walkthroughs/f85.gif) · [Full-size still](../media/walkthroughs/f85.png)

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
5. **F2** · Open the Go to menu.
6. **4** · Confirm the same process in Settings.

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
