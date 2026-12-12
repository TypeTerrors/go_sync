# Shell commands for folder sessions

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

These examples use Bash in disposable Linux home directories. Replace the sample IDs, paths and URLs with your own. Confirm the active profile and the full ID before changing a job. Examples with `jq` use it to select fields from GoSync’s JSON output.

- [List live folder sessions](#f46)
- [Find a folder receiver’s ID](#f47)
- [Add a folder peer by address](#f48)
- [Start a folder transfer from the shell](#f49)
- [Read the participants in a folder session](#f50)
- [Accept an offered folder from the shell](#f51)
- [Request final verification from the shell](#f52)
- [Cancel one folder session by ID](#f53)
- [Resume a canceled folder session by ID](#f54)
- [Stop permanent sync and keep the host](#f55)
- [Start permanent sync on the same host](#f56)
- [Open Transfer Manager from the shell](#f57)
- [Jump straight to the folder wizard](#f58)
- [Open a specific folder transfer by ID](#f59)

<a id="f46"></a>

## List live folder sessions

[Play 12 s GIF](../media/walkthroughs/f46.gif) · [Full-size still](../media/walkthroughs/f46.png)

Start the paired host before attaching to its folder controls.

[![List live folder sessions](../media/walkthroughs/f46.png)](../media/walkthroughs/f46.gif)

1. **Run** · Check which host you are inspecting.

   ```sh
   gosync session list | jq '.device.name'
   ```

2. **Run** · Read each session’s name, ID, role and state.

   ```sh
   gosync session list | jq '.sessions[] | {label,id,role,state}'
   ```

3. **Run** · Find the current source or receiving path.

   ```sh
   gosync session list | jq '.sessions[].folder'
   ```


The running host reported the active session and the correct source folder.

<a id="f47"></a>

## Find a folder receiver’s ID

[Play 12 s GIF](../media/walkthroughs/f47.gif) · [Full-size still](../media/walkthroughs/f47.png)

Folder transfers use their own peer IDs. Use the ID from `session peers` for this tool.

[![Find a folder receiver’s ID](../media/walkthroughs/f47.png)](../media/walkthroughs/f47.gif)

1. **Run** · Count known devices that support folder sessions.

   ```sh
   gosync session peers | jq length
   ```

2. **Run** · Find Studio’s folder peer ID and incoming policy.

   ```sh
   gosync session peers | jq '.[] | {name,id,receive_mode}'
   ```

3. **Run** · Read the inbox label and last contact time.

   ```sh
   gosync session peers | jq '.[] | {name,receive_folder,last_seen}'
   ```


Atlas found the correct folder peer ID for Studio without exposing a private folder path.

<a id="f48"></a>

## Add a folder peer by address

[Play 12 s GIF](../media/walkthroughs/f48.gif) · [Full-size still](../media/walkthroughs/f48.png)

Both peers belong to one group. Use the actual address and listening port of your paired peer. This loopback address exists only in the example.

[![Add a folder peer by address](../media/walkthroughs/f48.png)](../media/walkthroughs/f48.gif)

1. **Run** · Begin with no known receiver addresses.

   ```sh
   gosync session peers
   ```

2. **Run** · Connect to the other peer’s listening address.

   ```sh
   gosync session add-peer 127.0.0.1:41363
   ```

3. **Run** · Check the device ID and receive mode before sending.

   ```sh
   gosync session peers | jq '.[] | {name,id,receive_mode}'
   ```

4. **Run** · The same host also appears in Downloads.

   ```sh
   gosync downloads list
   ```


The two tools found Studio. Use each tool’s own ID for its commands.

<a id="f49"></a>

## Start a folder transfer from the shell

[Play 12 s GIF](../media/walkthroughs/f49.gif) · [Full-size still](../media/walkthroughs/f49.png)

Create a source folder called Clips. Existing files and future changes will be shared with the selected receiver.

[![Start a folder transfer from the shell](../media/walkthroughs/f49.png)](../media/walkthroughs/f49.gif)

1. **Run** · Find Studio’s folder peer ID.

   ```sh
   gosync session peers | jq '.[] | {name,id,receive_mode}'
   ```

2. **ID** · Use the folder peer ID for Studio.

   ```sh
   peer=d22127164c64bd39a8fe3c3ea9c1d922
   ```

3. **Run** · Start a one-way transfer. Keep the returned session ID.

   ```sh
   gosync session create --source ~/Clips --peer "$peer" --label Clips | jq .id
   ```

4. **Run** · The source keeps watching for future writes.

   ```sh
   gosync session list | jq '.sessions[] | {label,id,role,state}'
   ```


Studio received Notes.txt in a new directory and Atlas kept watching Clips.

<a id="f50"></a>

## Read the participants in a folder session

[Play 12 s GIF](../media/walkthroughs/f50.gif) · [Full-size still](../media/walkthroughs/f50.png)

Start the paired host before attaching to its folder controls.

[![Read the participants in a folder session](../media/walkthroughs/f50.png)](../media/walkthroughs/f50.gif)

1. **Run** · Find Clips. Check its state and role.

   ```sh
   gosync session list | jq '.sessions[] | {label,id,role,state}'
   ```

2. **ID** · Copy the full session ID.

   ```sh
   sid=97d71fdd0cf59f881d77b41b9beb9e43
   ```

3. **Run** · Read the current path and tracked bytes.

   ```sh
   gosync session inspect "$sid" | jq '{label,state,folder,bytes}'
   ```

4. **Run** · Check the receiver’s state and directory label.

   ```sh
   gosync session inspect "$sid" | jq '.participants[] | {state,destination}'
   ```


The participant’s directory label matched the session folder on Studio.

<a id="f51"></a>

## Accept an offered folder from the shell

[Play 12 s GIF](../media/walkthroughs/f51.gif) · [Full-size still](../media/walkthroughs/f51.png)

Studio has a pending folder offer in Manual mode. Use a new, empty directory on the receiver.

[![Accept an offered folder from the shell](../media/walkthroughs/f51.png)](../media/walkthroughs/f51.gif)

1. **Run** · Find Clips. Check its state and role.

   ```sh
   gosync session list | jq '.sessions[] | {label,id,role,state}'
   ```

2. **ID** · Copy the full session ID.

   ```sh
   sid=811b867b9c57f4947f218fb746518fdf
   ```

3. **Run** · Prepare an empty directory exclusively for Clips.

   ```sh
   mkdir ~/Rushes
   ```

4. **Run** · Accept on Studio and check the returned local path.

   ```sh
   gosync session accept "$sid" --destination ~/Rushes | jq .folder
   ```

5. **Run** · Read the file received from Atlas.

   ```sh
   cat ~/Rushes/Notes.txt
   ```


The offered session started in the selected empty folder on Studio.

<a id="f52"></a>

## Request final verification from the shell

[Play 12 s GIF](../media/walkthroughs/f52.gif) · [Full-size still](../media/walkthroughs/f52.png)

Run on the source after closing the external writer.

[![Request final verification from the shell](../media/walkthroughs/f52.png)](../media/walkthroughs/f52.gif)

1. **Run** · Find Clips. Check its state and role.

   ```sh
   gosync session list | jq '.sessions[] | {label,id,role,state}'
   ```

2. **ID** · Copy the full session ID.

   ```sh
   sid=dc7f5189b803eb19de26b62861100f13
   ```

3. **Run** · Start verification only after the last write.

   ```sh
   gosync session finish "$sid"
   ```

4. **Run** · Check for complete and a receipt from Studio.

   ```sh
   gosync session inspect "$sid" | jq '{state,receipt:.participants[].receipt}'
   ```


The source and receiver verified the same manifest and Studio returned a receipt.

<a id="f53"></a>

## Cancel one folder session by ID

[Play 12 s GIF](../media/walkthroughs/f53.gif) · [Full-size still](../media/walkthroughs/f53.png)

This command cancels immediately. Check the session ID first.

[![Cancel one folder session by ID](../media/walkthroughs/f53.png)](../media/walkthroughs/f53.gif)

1. **Run** · Find Clips. Check its state and role.

   ```sh
   gosync session list | jq '.sessions[] | {label,id,role,state}'
   ```

2. **ID** · Copy the full session ID.

   ```sh
   sid=378416fbe830d9017ffadcfa726c9d2f
   ```

3. **Run** · Stop watching only the chosen session.

   ```sh
   gosync session cancel "$sid"
   ```

4. **Run** · Check for canceled. The source and earlier copy remain.

   ```sh
   gosync session inspect "$sid" | jq '{label,state,folder,bytes}'
   ```


The session stopped and the earlier file remained on both computers.

<a id="f54"></a>

## Resume a canceled folder session by ID

[Play 12 s GIF](../media/walkthroughs/f54.gif) · [Full-size still](../media/walkthroughs/f54.png)

The source changed while the session was canceled. Studio kept its earlier copy.

[![Resume a canceled folder session by ID](../media/walkthroughs/f54.png)](../media/walkthroughs/f54.gif)

1. **Run** · Find Clips. Check its state and role.

   ```sh
   gosync session list | jq '.sessions[] | {label,id,role,state}'
   ```

2. **ID** · Copy the full session ID.

   ```sh
   sid=d55e4c81c48f63ce65e90c906070ba9d
   ```

3. **Run** · Resume using the same retained session ID.

   ```sh
   gosync session resume "$sid"
   ```

4. **Run** · The source is watching again.

   ```sh
   gosync session inspect "$sid" | jq '{label,state,folder,bytes}'
   ```


Studio reused its receiving folder and caught up with the source.

<a id="f55"></a>

## Stop permanent sync and keep the host

[Play 12 s GIF](../media/walkthroughs/f55.gif) · [Full-size still](../media/walkthroughs/f55.png)

Use a running configuration with permanent synchronization, called Sync.json here.

[![Stop permanent sync and keep the host](../media/walkthroughs/f55.png)](../media/walkthroughs/f55.gif)

1. **Run** · Read the running peer’s PID and current sync state.

   ```sh
   gosync session list --config Sync.json | jq '{pid,permanent}'
   ```

2. **Run** · Change only the permanent job on this host.

   ```sh
   gosync session permanent-stop --config Sync.json
   ```

3. **Run** · Verify the state change and compare the PID.

   ```sh
   gosync session list --config Sync.json | jq '{pid,permanent}'
   ```


Permanent sync is paused. The same GoSync peer is still running.

<a id="f56"></a>

## Start permanent sync on the same host

[Play 12 s GIF](../media/walkthroughs/f56.gif) · [Full-size still](../media/walkthroughs/f56.png)

Use a running configuration with permanent synchronization, called Sync.json here.

[![Start permanent sync on the same host](../media/walkthroughs/f56.png)](../media/walkthroughs/f56.gif)

1. **Run** · Read the running peer’s PID and current sync state.

   ```sh
   gosync session list --config Sync.json | jq '{pid,permanent}'
   ```

2. **Run** · Change only the permanent job on this host.

   ```sh
   gosync session permanent-start --config Sync.json
   ```

3. **Run** · Verify the state change and compare the PID.

   ```sh
   gosync session list --config Sync.json | jq '{pid,permanent}'
   ```

4. **Run** · Read the change made on Studio during the pause.

   ```sh
   cat ~/Shared/Edit.txt
   ```


Permanent sync is running. The same GoSync peer is still running.

<a id="f57"></a>

## Open Transfer Manager from the shell

[Play 12 s GIF](../media/walkthroughs/f57.gif) · [Full-size still](../media/walkthroughs/f57.png)

Start the paired host before attaching to its folder controls.

[![Open Transfer Manager from the shell](../media/walkthroughs/f57.png)](../media/walkthroughs/f57.gif)

1. **Type** · Use the folder manager’s direct entry point.

   ```sh
   gosync tui
   ```

2. **Enter** · Check the connected peer in the terminal.
3. **Enter** · Open the selected temporary session.
4. **Esc** · Return to the manager without stopping the host.
5. **q** · Detach and return to your shell.

The manager detached. The same peer remained available.

<a id="f58"></a>

## Jump straight to the folder wizard

[Play 14 s GIF](../media/walkthroughs/f58.gif) · [Full-size still](../media/walkthroughs/f58.png)

Start the paired host before attaching to its folder controls.

[![Jump straight to the folder wizard](../media/walkthroughs/f58.png)](../media/walkthroughs/f58.gif)

1. **Type** · Use the folder manager’s direct entry point.

   ```sh
   gosync tui --new
   ```

2. **Enter** · Check the connected peer in the terminal.
3. **End** · In this example Clips is the last directory.
4. **Enter** · Open it to check the contents.
5. **Esc** · Return to the manager without stopping the host.
6. **q** · Detach and return to your shell.

The manager detached. The same peer remained available.

<a id="f59"></a>

## Open a specific folder transfer by ID

[Play 14 s GIF](../media/walkthroughs/f59.gif) · [Full-size still](../media/walkthroughs/f59.png)

Start the paired host before attaching to its folder controls.

[![Open a specific folder transfer by ID](../media/walkthroughs/f59.png)](../media/walkthroughs/f59.gif)

1. **Run** · Find the ID of the target session.

   ```sh
   gosync session list | jq '.sessions[] | {label,id,role,state}'
   ```

2. **ID** · Copy its full ID.

   ```sh
   sid=5f1d563f688af96187f6676d5452bb87
   ```

3. **Type** · Use the folder manager’s direct entry point.

   ```sh
   gosync tui --session "$sid"
   ```

4. **Enter** · Check the connected peer in the terminal.
5. **Esc** · Return to the manager without stopping the host.
6. **q** · Detach and return to your shell.

The manager detached. The same peer remained available.
