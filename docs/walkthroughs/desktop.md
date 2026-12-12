# Use the tray and desktop settings

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

Desktop clips identify their operating system. See the [desktop guide](../DESKTOP.md) for platform differences.

- [Open the Ubuntu dashboard](#e01-ubuntu) · Ubuntu
- [Open Downloads from the Ubuntu tray](#e02-ubuntu) · Ubuntu
- [Read live traffic in Activity](#e03-ubuntu) · Ubuntu
- [Identify a paired peer](#e04-ubuntu) · Ubuntu
- [Open a specific download from Activity](#e05-ubuntu) · Ubuntu
- [Review a download that needs attention](#e06-ubuntu) · Ubuntu
- [Open Transfer Manager from the tray](#e07-ubuntu) · Ubuntu
- [Open the folder picker from the tray](#e08-ubuntu) · Ubuntu
- [Find the current download inbox](#e09-ubuntu) · Ubuntu
- [Open the permanent sync folder](#e10-ubuntu) · Ubuntu
- [Ask the service to rescan now](#e11-ubuntu) · Ubuntu
- [Start the selected Ubuntu service](#e12-ubuntu) · Ubuntu
- [Stop the Ubuntu peer and its jobs](#e13-ubuntu) · Ubuntu
- [Check the active profile in Settings](#e14-ubuntu) · Ubuntu
- [Prepare a permanent folder without starting](#e15-ubuntu) · Ubuntu
- [Reuse an existing secure configuration](#e16-ubuntu) · Ubuntu
- [Change the temporary transfer inbox](#e17-ubuntu) · Ubuntu
- [Open the incoming folder in Ubuntu](#e18-ubuntu) · Ubuntu
- [Find the private profile folder](#e19-ubuntu) · Ubuntu
- [Read recent service events](#e20-ubuntu) · Ubuntu
- [Start the Ubuntu peer at login](#e21-ubuntu) · Ubuntu
- [Show the Ubuntu tray at login](#e22-ubuntu) · Ubuntu
- [Quit the tray and keep a transfer running](#e23-ubuntu) · Ubuntu
- [Remove the Ubuntu user service](#e24-ubuntu) · Ubuntu
- [Use an existing terminal on Ubuntu](#e25-ubuntu) · Ubuntu
- [Identify an externally supervised peer](#e26-ubuntu) · Ubuntu
- [Pause only the permanent sync folder](#e27-ubuntu) · Ubuntu
- [Resume permanent sync from the tray](#e28-ubuntu) · Ubuntu
- [Inspect a folder session from Activity](#e29-ubuntu) · Ubuntu
- [Set the receiver’s download inbox](#e30-ubuntu) · Ubuntu
- [Ask before accepting downloads](#e31-ubuntu) · Ubuntu
- [Turn off incoming downloads](#e32-ubuntu) · Ubuntu
- [Restore automatic receiving](#e33-ubuntu) · Ubuntu
- [Share a destination with a sender](#e34-ubuntu) · Ubuntu
- [Revoke a sender’s access](#e35-ubuntu) · Ubuntu
- [Rename a location in Settings](#e36-ubuntu) · Ubuntu
- [Share a short folder hint](#e37-ubuntu) · Ubuntu
- [Return to labels only](#e38-ubuntu) · Ubuntu
- [Remove a destination and keep its files](#e39-ubuntu) · Ubuntu
- [Disable automatic peer startup](#e40-ubuntu) · Ubuntu
- [Hide the Ubuntu tray at login](#e41-ubuntu) · Ubuntu
- [Keep the first desktop launch local](#e42-ubuntu) · Ubuntu
- [Join a trusted group from Ubuntu](#e43-ubuntu) · Ubuntu
- [Create a group at desktop startup](#e44-ubuntu) · Ubuntu
- [Open folder setup at first launch](#e45-ubuntu) · Ubuntu
- [Import a workspace at first launch](#e46-ubuntu) · Ubuntu
- [Choose among existing desktop profiles](#e47-ubuntu) · Ubuntu
- [Show only the tray at login](#e53-ubuntu) · Ubuntu
- [Start the peer without a tray](#e54-ubuntu) · Ubuntu

<a id="e01-ubuntu"></a>

## Open the Ubuntu dashboard

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e01-ubuntu.gif) · [Full-size still](../media/walkthroughs/e01-ubuntu.png)

[![Open the Ubuntu dashboard](../media/walkthroughs/e01-ubuntu.png)](../media/walkthroughs/e01-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Choose Open Dashboard to read the current rates.
3. **Click** · Start with an idle peer. Check its name and trust mode.
4. **Watch** · A new download changes the icon, count and traffic graph.
5. **Rates** · Read incoming and outgoing data separately.
6. **Idle** · Check Activity for individual copies when traffic settles.

The dashboard showed live activity, then returned to idle. Both files match.

<a id="e02-ubuntu"></a>

## Open Downloads from the Ubuntu tray

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e02-ubuntu.gif) · [Full-size still](../media/walkthroughs/e02-ubuntu.png)

This recording uses an earlier Settings screen. To check the process ID now, choose **F2 → Settings → Connection details**.

[![Open Downloads from the Ubuntu tray](../media/walkthroughs/e02-ubuntu.png)](../media/walkthroughs/e02-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Select Search & Download. Keep the current peer running.
3. **Click** · The selected peer opens in GNOME Terminal with search focused.
4. **Type** · Begin a search without clicking into the input field.
5. **F2** · Use Go to when you want to confirm the attached device.
6. **4** · Check the peer name and process ID in Settings.

The terminal attached to the host that was already running behind the tray.

<a id="e03-ubuntu"></a>

## Read live traffic in Activity

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e03-ubuntu.gif) · [Full-size still](../media/walkthroughs/e03-ubuntu.png)

[![Read live traffic in Activity](../media/walkthroughs/e03-ubuntu.png)](../media/walkthroughs/e03-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Choose Activity to see the last minute of traffic.
3. **Live** · Check the Live timestamp. Historical readings can be stale.
4. **Rates** · Watch the receive and send rates while a new job runs.
5. **Select** · Select a transfer. Teal shows received data and purple shows sent data.
6. **Result** · Read the completion state. The graph keeps its recent history.

The Activity graph and transfer list updated on the original host. Both files match.

<a id="e04-ubuntu"></a>

## Identify a paired peer

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e04-ubuntu.gif) · [Full-size still](../media/walkthroughs/e04-ubuntu.png)

[![Identify a paired peer](../media/walkthroughs/e04-ubuntu.png)](../media/walkthroughs/e04-ubuntu.gif)

1. **Activity** · Open Activity. Switch from the job list to Peers.
2. **Point** · Select Peers to list the devices this host has seen.
3. **Peers** · Online means the peer is responding. Read its receiving mode.
4. **Click** · Select Studio to display its trusted identity below the table.
5. **Offline** · After disconnection, check Last seen and the last known policy.

Studio changed from online to offline. Its identity stayed selected.

<a id="e05-ubuntu"></a>

## Open a specific download from Activity

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e05-ubuntu.gif) · [Full-size still](../media/walkthroughs/e05-ubuntu.png)

[![Open a specific download from Activity](../media/walkthroughs/e05-ubuntu.png)](../media/walkthroughs/e05-ubuntu.gif)

1. **Activity** · Start in Activity while a download is running.
2. **Transfers** · Find the transfer by name and check its local bytes.
3. **Select** · Read details for this row before opening it.
4. **Double-click** · Follow Glacier into its own transfer tree in the terminal.
5. **Ready** · Check the destination and final state for both devices.

The selected download opened in the terminal and both devices verified the file.

<a id="e06-ubuntu"></a>

## Review a download that needs attention

Ubuntu · [Play 16 s GIF](../media/walkthroughs/e06-ubuntu.gif) · [Full-size still](../media/walkthroughs/e06-ubuntu.png)

This receiver uses Manual. Automatic receivers normally skip this step.

[![Review a download that needs attention](../media/walkthroughs/e06-ubuntu.png)](../media/walkthroughs/e06-ubuntu.gif)

1. **Tray** · Open the indicator when it says Needs attention.
2. **Point** · Choose Activity to find the pending item.
3. **Attention** · Select the pending offer and check the file name.
4. **Double-click** · Open the offer in the terminal and review who sent it.
5. **a** · Accept into the receiver’s default inbox.
6. **Ready** · The file is now verified on this computer.
7. **Check** · Return to Activity. The pending offer has cleared.

Approval cleared the alert and the local file matches the sender’s copy.

<a id="e07-ubuntu"></a>

## Open Transfer Manager from the tray

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e07-ubuntu.gif) · [Full-size still](../media/walkthroughs/e07-ubuntu.png)

[![Open Transfer Manager from the tray](../media/walkthroughs/e07-ubuntu.png)](../media/walkthroughs/e07-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Select Transfer Manager to see this peer’s folder sessions.
3. **Click** · Review the selected peer and its session list.
4. **n** · Open the picker for a new folder transfer.
5. **Esc** · Return to the manager without starting a session.

This terminal shares the tray’s peer. Closing it keeps sessions running.

<a id="e08-ubuntu"></a>

## Open the folder picker from the tray

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e08-ubuntu.gif) · [Full-size still](../media/walkthroughs/e08-ubuntu.png)

[![Open the folder picker from the tray](../media/walkthroughs/e08-ubuntu.png)](../media/walkthroughs/e08-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Select Send a Folder to go straight to the picker.
3. **Click** · The source picker opens before anything is sent.
4. **Tab** · Type a folder path when it is easier than browsing.
5. **Type** · Check the local path. Leave with Esc to cancel this setup.

GoSync opened the source picker. No session starts before review.

<a id="e09-ubuntu"></a>

## Find the current download inbox

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e09-ubuntu.gif) · [Full-size still](../media/walkthroughs/e09-ubuntu.png)

[![Find the current download inbox](../media/walkthroughs/e09-ubuntu.png)](../media/walkthroughs/e09-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Choose Open Downloads Folder on the peer holding the file.
3. **Click** · The file manager opens the selected folder.
4. **Ctrl+L** · Check the full path in the location bar.
5. **Select** · Locate the finished Promenade file in the inbox.

This is the current inbox. For a job saved elsewhere, use f in Transfers.

<a id="e10-ubuntu"></a>

## Open the permanent sync folder

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e10-ubuntu.gif) · [Full-size still](../media/walkthroughs/e10-ubuntu.png)

[![Open the permanent sync folder](../media/walkthroughs/e10-ubuntu.png)](../media/walkthroughs/e10-ubuntu.gif)

1. **Tray** · Open the indicator for the permanent folder profile.
2. **Point** · Move to Folder Sync for permanent folder controls.
3. **Select** · Select Open Sync Folder to see the current workspace.
4. **Click** · The file manager opens the selected shared folder.
5. **Check** · Read its location before changing any files.

The opened directory is the same permanent root the live service reported.

<a id="e11-ubuntu"></a>

## Ask the service to rescan now

Ubuntu · [Play 13 s GIF](../media/walkthroughs/e11-ubuntu.gif) · [Full-size still](../media/walkthroughs/e11-ubuntu.png)

[![Ask the service to rescan now](../media/walkthroughs/e11-ubuntu.png)](../media/walkthroughs/e11-ubuntu.gif)

1. **Tray** · Open the indicator for the permanent folder profile.
2. **Point** · Move to Folder Sync for permanent folder controls.
3. **Select** · Select Rescan Now to request a fresh local scan.
4. **Confirm** · The dialog confirms the local scan. Peers can still be catching up.
5. **Status** · Open the indicator again to see current traffic and peer status.

The local scan timestamp advanced on the same service process.

<a id="e12-ubuntu"></a>

## Start the selected Ubuntu service

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e12-ubuntu.gif) · [Full-size still](../media/walkthroughs/e12-ubuntu.png)

[![Start the selected Ubuntu service](../media/walkthroughs/e12-ubuntu.png)](../media/walkthroughs/e12-ubuntu.gif)

1. **Tray** · Check that this computer’s peer is stopped.
2. **Point** · Choose Start GoSync for the selected profile.
3. **Started** · Wait for the transfer count to return.
4. **Point** · Open the same host in the terminal.
5. **3** · The original job resumes from its saved progress.
6. **Ready** · Verify the file after the download finishes.

The new service process retained the device identity and job ID. The completed file matched the source.

<a id="e13-ubuntu"></a>

## Stop the Ubuntu peer and its jobs

Ubuntu · [Play 13 s GIF](../media/walkthroughs/e13-ubuntu.gif) · [Full-size still](../media/walkthroughs/e13-ubuntu.png)

Use Stop when you intend to interrupt work on this computer. Quit Tray keeps the peer running.

[![Stop the Ubuntu peer and its jobs](../media/walkthroughs/e13-ubuntu.png)](../media/walkthroughs/e13-ubuntu.gif)

1. **Tray** · Check for active work in the open tray menu.
2. **Point** · Choose Stop GoSync to review what will be interrupted.
3. **Review** · Check the process ID and number of affected transfers.
4. **Yes** · Choose Yes only when you are ready to stop this peer.
5. **Stopped** · The peer is stopped. The tray is still available.

The selected service stopped and its active download paused until the next start.

<a id="e14-ubuntu"></a>

## Check the active profile in Settings

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e14-ubuntu.gif) · [Full-size still](../media/walkthroughs/e14-ubuntu.png)

[![Check the active profile in Settings](../media/walkthroughs/e14-ubuntu.png)](../media/walkthroughs/e14-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Select Settings on the peer you want to inspect.
3. **Click** · Read the device name and its download receiving policy.
4. **Folders** · Incoming folder transfers have their own policy and path.
5. **Login** · Check the trust mode and two independent login switches.
6. **Scroll** · Find the path for this profile in Existing configuration.

You can identify the active host, policy and profile without changing any settings.

<a id="e15-ubuntu"></a>

## Prepare a permanent folder without starting

Ubuntu · [Play 18 s GIF](../media/walkthroughs/e15-ubuntu.gif) · [Full-size still](../media/walkthroughs/e15-ubuntu.png)

Stop the current peer before switching profiles. Choose Folder creates an Open LAN configuration. Use Existing lets you select a configuration with mutual TLS.

[![Prepare a permanent folder without starting](../media/walkthroughs/e15-ubuntu.png)](../media/walkthroughs/e15-ubuntu.gif)

1. **Settings** · Open Settings on a stopped peer with no sync folder.
2. **Point** · Select Choose Folder for permanent synchronization.
3. **Click** · Choose a folder outside private state and incoming paths.
4. **Ctrl+L** · Here we choose an empty Archive folder.
5. **Review** · Read the Open LAN warning. Anyone in this group can change files.
6. **Yes** · Approve creating the configuration on this isolated test LAN.
7. **Stopped** · Check the selected path and security mode. Leave sync stopped.

GoSync prepared a separate folder profile. No files were sent. Start is a separate action.

<a id="e16-ubuntu"></a>

## Reuse an existing secure configuration

Ubuntu · [Play 16 s GIF](../media/walkthroughs/e16-ubuntu.gif) · [Full-size still](../media/walkthroughs/e16-ubuntu.png)

Use a trusted local configuration with the original state and identity files. Stop the current peer before switching.

[![Reuse an existing secure configuration](../media/walkthroughs/e16-ubuntu.png)](../media/walkthroughs/e16-ubuntu.gif)

1. **Settings** · Open Settings on the stopped profile.
2. **Scroll** · Find Use Existing under Existing configuration.
3. **Click** · Choose a YAML or JSON configuration for this device.
4. **Ctrl+L** · Select the original configuration file. Keep its history in place.
5. **Check** · Check the imported path and mutual TLS before starting.
6. **Start** · Start only after confirming the folder and its access policy.
7. **Activity** · Find the historical download in the original job list.

The imported configuration kept its previous job, device identity and history.

<a id="e17-ubuntu"></a>

## Change the temporary transfer inbox

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e17-ubuntu.gif) · [Full-size still](../media/walkthroughs/e17-ubuntu.png)

Stop this peer first. Existing sessions keep their own paths.

[![Change the temporary transfer inbox](../media/walkthroughs/e17-ubuntu.png)](../media/walkthroughs/e17-ubuntu.gif)

1. **Settings** · Find Incoming folder transfers on this stopped peer.
2. **Point** · Choose Incoming Folder changes the base for new sessions.
3. **Click** · Choose an existing directory outside permanent sync folders.
4. **Ctrl+L** · Enter the new incoming path and confirm the folder.
5. **Confirm** · Check the new path. The receiving policy stays the same.
6. **Start** · Restart this peer. The download destination has not changed.

New automatic folder transfers will use Incoming. Existing jobs and the download inbox are unchanged.

<a id="e18-ubuntu"></a>

## Open the incoming folder in Ubuntu

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e18-ubuntu.gif) · [Full-size still](../media/walkthroughs/e18-ubuntu.png)

[![Open the incoming folder in Ubuntu](../media/walkthroughs/e18-ubuntu.png)](../media/walkthroughs/e18-ubuntu.gif)

1. **Settings** · Open the Settings window for the selected peer.
2. **Point** · Find Open Incoming Folder under Incoming folder transfers.
3. **Click** · The file manager opens the selected folder.
4. **Ctrl+L** · Check the full path in the location bar.

New automatic folder sessions get their own subfolders here. Download destinations are separate.

<a id="e19-ubuntu"></a>

## Find the private profile folder

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e19-ubuntu.gif) · [Full-size still](../media/walkthroughs/e19-ubuntu.png)

[![Find the private profile folder](../media/walkthroughs/e19-ubuntu.png)](../media/walkthroughs/e19-ubuntu.gif)

1. **Settings** · Open the Settings window for the selected peer.
2. **Scroll** · Locate Open Config Folder below the profile path.
3. **Click** · The file manager opens the selected folder.
4. **Ctrl+L** · Check the full path in the location bar.

The selected profile is open. Keep identity files and private state off shared drives.

<a id="e20-ubuntu"></a>

## Read recent service events

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e20-ubuntu.gif) · [Full-size still](../media/walkthroughs/e20-ubuntu.png)

[![Read recent service events](../media/walkthroughs/e20-ubuntu.png)](../media/walkthroughs/e20-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Select View Logs to inspect recent service events.
3. **Click** · Look for start and stop events with their timestamps.
4. **End** · Go to the latest entry. Read the listening port after startup.

The last startup event matches the current service PID and port. Review logs for private fields before sharing.

<a id="e21-ubuntu"></a>

## Start the Ubuntu peer at login

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e21-ubuntu.gif) · [Full-size still](../media/walkthroughs/e21-ubuntu.png)

[![Start the Ubuntu peer at login](../media/walkthroughs/e21-ubuntu.png)](../media/walkthroughs/e21-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Open Settings for the selected peer.
3. **Click** · Find the two login options in Background peer.
4. **Point** · Enable Start peer at login for the selected profile.
5. **Check** · Only the selected setting has changed. The current peer is still up.

The user service is enabled for future logins. The current host and tray preference stayed unchanged.

<a id="e22-ubuntu"></a>

## Show the Ubuntu tray at login

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e22-ubuntu.gif) · [Full-size still](../media/walkthroughs/e22-ubuntu.png)

[![Show the Ubuntu tray at login](../media/walkthroughs/e22-ubuntu.png)](../media/walkthroughs/e22-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Open Settings for the selected peer.
3. **Click** · Find the two login options in Background peer.
4. **Point** · Enable Show GoSync in the tray at login.
5. **Check** · Only the selected setting has changed. The current peer is still up.

The desktop autostart entry is installed. The peer’s user service preference stayed unchanged.

<a id="e23-ubuntu"></a>

## Quit the tray and keep a transfer running

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e23-ubuntu.gif) · [Full-size still](../media/walkthroughs/e23-ubuntu.png)

This recording uses an earlier Settings screen. To check the process ID now, choose **F2 → Settings → Connection details**.

[![Quit the tray and keep a transfer running](../media/walkthroughs/e23-ubuntu.png)](../media/walkthroughs/e23-ubuntu.gif)

1. **Tray** · Look for the active download in the top panel.
2. **Point** · Choose Quit Tray. Stop GoSync would interrupt the transfer.
3. **Reopen** · Run gosync --mode=terminal. The same job has progressed.
4. **Ready** · Both peers finish verification while the tray is closed.
5. **Settings** · Use F2 then 4 to check the original process ID.

Closing the tray left the host running. The same job reached both devices and their files match.

<a id="e24-ubuntu"></a>

## Remove the Ubuntu user service

Ubuntu · [Play 15 s GIF](../media/walkthroughs/e24-ubuntu.gif) · [Full-size still](../media/walkthroughs/e24-ubuntu.png)

Use this on your own test installation after transfers finish. This action stops the managed peer and removes login integration.

[![Remove the Ubuntu user service](../media/walkthroughs/e24-ubuntu.png)](../media/walkthroughs/e24-ubuntu.gif)

1. **Settings** · Check the selected peer and verify that its work has finished.
2. **Scroll** · Find Remove Service at the bottom of Settings.
3. **Review** · Read the warning about stopping the service and closing the tray.
4. **Yes** · Confirm only when you want to remove login integration.
5. **Run** · Check that the peer is stopped without waking it.

   ```sh
   gosync peer status
   ```

6. **Run** · Check the downloaded file in its original directory.

   ```sh
   ls -lh ~/Downloads/GoSync
   ```


The service and autostart entry are gone. The profile settings and downloaded file are byte-for-byte unchanged.

<a id="e25-ubuntu"></a>

## Use an existing terminal on Ubuntu

Ubuntu · [Play 15 s GIF](../media/walkthroughs/e25-ubuntu.gif) · [Full-size still](../media/walkthroughs/e25-ubuntu.png)

This recording uses an earlier Settings screen. To check the process ID now, choose **F2 → Settings → Connection details**. The tray on this test desktop cannot locate a supported terminal launcher. A shell is already available.

[![Use an existing terminal on Ubuntu](../media/walkthroughs/e25-ubuntu.png)](../media/walkthroughs/e25-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Select Search & Download.
3. **Read** · Check which terminal launchers your desktop can install.
4. **Type** · Or run GoSync in your existing shell.

   ```sh
   gosync --mode=terminal
   ```

5. **Enter** · The terminal interface opens on your running peer.
6. **Check** · Verify the device and process ID in Settings.

The existing shell connected successfully without changing the running peer.

<a id="e26-ubuntu"></a>

## Identify an externally supervised peer

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e26-ubuntu.gif) · [Full-size still](../media/walkthroughs/e26-ubuntu.png)

[![Identify an externally supervised peer](../media/walkthroughs/e26-ubuntu.png)](../media/walkthroughs/e26-ubuntu.gif)

1. **Tray** · Find the running peer. Stop GoSync is unavailable here.
2. **Point** · Check the selected profile in Settings.
3. **Click** · Look for foreground on the device line.
4. **Owner** · The tray cannot take over the foreground process.
5. **Run** · Confirm the owner and process ID from the shell.

   ```sh
   gosync peer status
   ```


Use the original terminal or supervisor to stop the foreground process. The tray left it running.

<a id="e27-ubuntu"></a>

## Pause only the permanent sync folder

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e27-ubuntu.gif) · [Full-size still](../media/walkthroughs/e27-ubuntu.png)

[![Pause only the permanent sync folder](../media/walkthroughs/e27-ubuntu.png)](../media/walkthroughs/e27-ubuntu.gif)

1. **Tray** · Open the indicator for the permanent folder profile.
2. **Point** · Move to Folder Sync for permanent folder controls.
3. **Select** · Choose Pause or Resume Sync while a download is active.
4. **Check** · In Transfer Manager the permanent folder is stopped.
5. **F2 → 1** · Open Downloads. Rivers has continued to receive data.
6. **Ready** · The download finishes while permanent sync stays paused.

Pausing the permanent folder left the peer and its download running.

<a id="e28-ubuntu"></a>

## Resume permanent sync from the tray

Ubuntu · [Play 13 s GIF](../media/walkthroughs/e28-ubuntu.gif) · [Full-size still](../media/walkthroughs/e28-ubuntu.png)

[![Resume permanent sync from the tray](../media/walkthroughs/e28-ubuntu.png)](../media/walkthroughs/e28-ubuntu.gif)

1. **Tray** · Open the indicator for the permanent folder profile.
2. **Point** · Move to Folder Sync for permanent folder controls.
3. **Select** · Choose Pause or Resume Sync with permanent sync paused.
4. **Review** · Confirm that you want to resume exchanging folder changes.
5. **Check** · Open Transfer Manager and confirm permanent sync is running.

The folder resumed on the same host. The completed download stayed in place.

<a id="e29-ubuntu"></a>

## Inspect a folder session from Activity

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e29-ubuntu.gif) · [Full-size still](../media/walkthroughs/e29-ubuntu.png)

[![Inspect a folder session from Activity](../media/walkthroughs/e29-ubuntu.png)](../media/walkthroughs/e29-ubuntu.gif)

1. **Transfers** · Open Activity and look for the Folder row in Transfers.
2. **Click** · Select Rushes. Check its role and state below the table.
3. **Double-click** · Inspect this exact session in Transfer Manager.
4. **f** · After the writer closes, review Finish and Verify.
5. **Enter** · Find the final receipt from Desk in the same session.

Activity opened the selected session by ID. The manifest digests and both files match.

<a id="e30-ubuntu"></a>

## Set the receiver’s download inbox

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e30-ubuntu.gif) · [Full-size still](../media/walkthroughs/e30-ubuntu.png)

Start with the peer running. Open Settings from the tray.

[![Set the receiver’s download inbox](../media/walkthroughs/e30-ubuntu.png)](../media/walkthroughs/e30-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Choose default inbox.
3. **Enter** · Browse to an existing folder on this computer.
4. **Ctrl+L** · You can also paste the full local folder path here.
5. **Saved** · Check the new default inbox.
6. **f** · Open the new job’s files. Its copy is in Screenings.

A download started on Studio arrived in the new default inbox without a folder prompt.

<a id="e31-ubuntu"></a>

## Ask before accepting downloads

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e31-ubuntu.gif) · [Full-size still](../media/walkthroughs/e31-ubuntu.png)

Open Settings on the receiver. This preference controls new downloads.

[![Ask before accepting downloads](../media/walkthroughs/e31-ubuntu.png)](../media/walkthroughs/e31-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **↓** · Highlight Change receiving mode.
3. **Enter** · Read how the three options affect new jobs.
4. **Select** · Choose Manual and press Enter.
5. **Saved** · Check the receiving mode under the device name.
6. **Check** · The incoming job now waits in Activity under Attention.

This peer now waits for approval on new download offers. Temporary folder transfers kept their original receiving policy.

<a id="e32-ubuntu"></a>

## Turn off incoming downloads

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e32-ubuntu.gif) · [Full-size still](../media/walkthroughs/e32-ubuntu.png)

Open Settings on the receiver. This preference controls new downloads.

[![Turn off incoming downloads](../media/walkthroughs/e32-ubuntu.png)](../media/walkthroughs/e32-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **↓** · Highlight Change receiving mode.
3. **Enter** · Read how the three options affect new jobs.
4. **Select** · Choose Off and press Enter.
5. **Saved** · Check the receiving mode under the device name.
6. **Check** · A job started here can still reach Studio.

New incoming jobs are skipped. This device can still start downloads. Temporary folder transfers kept their original receiving policy.

<a id="e33-ubuntu"></a>

## Restore automatic receiving

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e33-ubuntu.gif) · [Full-size still](../media/walkthroughs/e33-ubuntu.png)

Open Settings on the receiver. This preference controls new downloads.

[![Restore automatic receiving](../media/walkthroughs/e33-ubuntu.png)](../media/walkthroughs/e33-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **↓** · Highlight Change receiving mode.
3. **Enter** · Read how the three options affect new jobs.
4. **Select** · Choose Automatic and press Enter.
5. **Saved** · Check the receiving mode under the device name.

The next incoming download will start without an approval prompt. Temporary folder transfers kept their original receiving policy.

<a id="e34-ubuntu"></a>

## Share a destination with a sender

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e34-ubuntu.gif) · [Full-size still](../media/walkthroughs/e34-ubuntu.png)

Open Settings on the receiver. This example has one named destination.

[![Share a destination with a sender](../media/walkthroughs/e34-ubuntu.png)](../media/walkthroughs/e34-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Edit next to Media.
3. **Enter** · Select Manage trusted senders.
4. **Review** · Check Studio’s identity and select Allow.
5. **Saved** · Check for one allowed sender.

Studio can request this folder. The full filesystem path remains private.

<a id="e35-ubuntu"></a>

## Revoke a sender’s access

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e35-ubuntu.gif) · [Full-size still](../media/walkthroughs/e35-ubuntu.png)

Open Settings on the receiver. This example has one named destination.

[![Revoke a sender’s access](../media/walkthroughs/e35-ubuntu.png)](../media/walkthroughs/e35-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Edit next to Films.
3. **Enter** · Select Manage trusted senders.
4. **Review** · Check Studio’s identity and select Revoke.
5. **Saved** · Check that the allowed sender count fell to zero.

Studio can no longer select this location for new jobs.

<a id="e36-ubuntu"></a>

## Rename a location in Settings

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e36-ubuntu.gif) · [Full-size still](../media/walkthroughs/e36-ubuntu.png)

Open Settings on the receiver. This example has one named destination.

[![Rename a location in Settings](../media/walkthroughs/e36-ubuntu.png)](../media/walkthroughs/e36-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Edit next to Media.
3. **Enter** · Choose Rename.
4. **Type** · Enter the new label. The folder itself stays in place.
5. **Saved** · Check the saved label and path.

The location’s ID and path stayed the same. Its new name is Films.

<a id="e37-ubuntu"></a>

## Share a short folder hint

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e37-ubuntu.gif) · [Full-size still](../media/walkthroughs/e37-ubuntu.png)

Open Settings on the receiver. This example has one named destination.

[![Share a short folder hint](../media/walkthroughs/e37-ubuntu.png)](../media/walkthroughs/e37-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Edit next to Media.
3. **Enter** · Select Share a folder hint with allowed senders.
4. **Saved** · Check the hint confirmation.

Studio can see the final folder name, Cinema, alongside the label. It cannot browse the parent folder.

<a id="e38-ubuntu"></a>

## Return to labels only

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e38-ubuntu.gif) · [Full-size still](../media/walkthroughs/e38-ubuntu.png)

Open Settings on the receiver. This example has one named destination.

[![Return to labels only](../media/walkthroughs/e38-ubuntu.png)](../media/walkthroughs/e38-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Edit next to Media.
3. **Enter** · Select Hide folder hint.
4. **Saved** · Only the label will be shared.

Studio still has access. Its list no longer includes the folder hint.

<a id="e39-ubuntu"></a>

## Remove a destination and keep its files

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e39-ubuntu.gif) · [Full-size still](../media/walkthroughs/e39-ubuntu.png)

Open Settings on the receiver. This example has one named destination.

[![Remove a destination and keep its files](../media/walkthroughs/e39-ubuntu.png)](../media/walkthroughs/e39-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Edit next to Films.
3. **Enter** · Choose Remove destination.
4. **Review** · Check which destination you are removing.
5. **Yes** · Confirm to stop offering this location.
6. **Saved** · The saved location is gone. Files remain on disk.

The destination is gone from the list. Its existing file is intact.

<a id="e40-ubuntu"></a>

## Disable automatic peer startup

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e40-ubuntu.gif) · [Full-size still](../media/walkthroughs/e40-ubuntu.png)

[![Disable automatic peer startup](../media/walkthroughs/e40-ubuntu.png)](../media/walkthroughs/e40-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Open Settings for the selected peer.
3. **Click** · Find the two login options in Background peer.
4. **Point** · Clear Start peer at login to disable the user service.
5. **Check** · Only the selected setting has changed. The current peer is still up.

The service is disabled for future logins. This does not stop the active peer.

<a id="e41-ubuntu"></a>

## Hide the Ubuntu tray at login

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e41-ubuntu.gif) · [Full-size still](../media/walkthroughs/e41-ubuntu.png)

[![Hide the Ubuntu tray at login](../media/walkthroughs/e41-ubuntu.png)](../media/walkthroughs/e41-ubuntu.gif)

1. **Tray** · Open the GoSync indicator in the top panel.
2. **Point** · Open Settings for the selected peer.
3. **Click** · Find the two login options in Background peer.
4. **Point** · Clear the tray checkbox to remove desktop autostart.
5. **Check** · Only the selected setting has changed. The current peer is still up.

The tray will stay hidden on the next login. The background service preference stayed unchanged.

<a id="e42-ubuntu"></a>

## Keep the first desktop launch local

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e42-ubuntu.gif) · [Full-size still](../media/walkthroughs/e42-ubuntu.png)

This recording shows an earlier first launch. To see this optional menu now, run `gosync --mode=desktop --setup` on a new profile. A regular launch starts automatic discovery.

[![Keep the first desktop launch local](../media/walkthroughs/e42-ubuntu.png)](../media/walkthroughs/e42-ubuntu.gif)

1. **Launch** · Open GoSync from Applications with no existing profile.
2. **Home** · Select Use this computer only for a local download host.
3. **Confirm** · Confirm this choice with OK.
4. **Tray** · Check for Local downloads only in the indicator.
5. **Settings** · Inspect the saved policy. Receiving is off on this peer.

This device can start downloads with LAN discovery and mirroring disabled.

<a id="e43-ubuntu"></a>

## Join a trusted group from Ubuntu

Ubuntu · [Play 16 s GIF](../media/walkthroughs/e43-ubuntu.gif) · [Full-size still](../media/walkthroughs/e43-ubuntu.png)

This recording shows an earlier first launch. To see this optional menu now, run `gosync --mode=desktop --setup` on a new profile. A regular launch starts automatic discovery. Use a fresh invitation created for this computer. Transfer it privately and keep the issuer key on the first device.

[![Join a trusted group from Ubuntu](../media/walkthroughs/e43-ubuntu.png)](../media/walkthroughs/e43-ubuntu.gif)

1. **Launch** · Open GoSync for the first time on the new device.
2. **↓** · Create a group is for the first device in a new group.
3. **↓** · Highlight Join a group on this device.
4. **Enter** · Choose the invitation directory without opening any key files.
5. **Ctrl+L** · Enter the folder’s path and confirm it.
6. **Activity** · Open Activity and check the paired sender on the Peers tab.
7. **Check** · A download started on Studio now arrives automatically.

The devices share one trust group, have different identities and verified the same file.

<a id="e44-ubuntu"></a>

## Create a group at desktop startup

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e44-ubuntu.gif) · [Full-size still](../media/walkthroughs/e44-ubuntu.png)

This recording shows an earlier first launch. To see this optional menu now, run `gosync --mode=desktop --setup` on a new profile. A regular launch starts automatic discovery. On the first device, use a fresh profile. Each other device should join using its own invitation.

[![Create a group at desktop startup](../media/walkthroughs/e44-ubuntu.png)](../media/walkthroughs/e44-ubuntu.gif)

1. **Launch** · Open GoSync from Applications on the first device.
2. **↓** · Choose Create a group for a new set of devices.
3. **Enter** · Confirm, then open the tray to check the new peer.
4. **Point** · Find Settings to review the receiving policy.
5. **Check** · Read the peer name, automatic receiving and trust mode.

The desktop created a paired-downloads profile and began discovery. The first peer can now issue invitations. Login startup stayed off.

<a id="e45-ubuntu"></a>

## Open folder setup at first launch

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e45-ubuntu.gif) · [Full-size still](../media/walkthroughs/e45-ubuntu.png)

This recording shows an earlier first launch. To see this optional menu now, run `gosync --mode=desktop --setup` on a new profile. A regular launch starts automatic discovery. Choose Folder creates an Open LAN workspace. For mutual TLS, use an existing secure configuration instead.

[![Open folder setup at first launch](../media/walkthroughs/e45-ubuntu.png)](../media/walkthroughs/e45-ubuntu.gif)

1. **Launch** · Open GoSync from Applications on a fresh profile.
2. **End ↑** · Select Set up folder sync.
3. **Enter** · Settings opens. Locate Choose Folder for a new workspace.
4. **Click** · Review the folder browser. No job starts while you browse.
5. **Cancel** · Use Existing is available if you already have a configuration.

The wizard closed without creating a workspace. The peer and login service remain stopped.

<a id="e46-ubuntu"></a>

## Import a workspace at first launch

Ubuntu · [Play 14 s GIF](../media/walkthroughs/e46-ubuntu.gif) · [Full-size still](../media/walkthroughs/e46-ubuntu.png)

This recording shows an earlier first launch. To see this optional menu now, run `gosync --mode=desktop --setup` on a new profile. A regular launch starts automatic discovery. Use a trusted local configuration with its original history.

[![Import a workspace at first launch](../media/walkthroughs/e46-ubuntu.png)](../media/walkthroughs/e46-ubuntu.gif)

1. **Launch** · Open GoSync from Applications on a fresh profile.
2. **End** · Highlight Use existing configuration.
3. **Enter** · Choose your existing JSON or YAML file.
4. **Ctrl+L** · Choose the original local workspace configuration.
5. **Check** · Review the selected folder and trust mode.
6. **Start** · Start is available when you are ready. Leave it stopped for now.

GoSync selected the original workspace without starting it or enabling login.

<a id="e47-ubuntu"></a>

## Choose among existing desktop profiles

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e47-ubuntu.gif) · [Full-size still](../media/walkthroughs/e47-ubuntu.png)

This upgrade has two existing profiles and no saved preference. Check each path before choosing.

[![Choose among existing desktop profiles](../media/walkthroughs/e47-ubuntu.png)](../media/walkthroughs/e47-ubuntu.gif)

1. **Launch** · GoSync found both a workspace and a downloads profile.
2. **Home** · The first entry points to the permanent workspace.
3. **End** · Highlight the downloads profile ending in cascade.
4. **Enter** · Open the tray to inspect the selected peer.
5. **Settings** · Scroll to the profile path and check the directory name.

The tray and CLI use the selected downloads profile. The other workspace stayed stopped.

<a id="e53-ubuntu"></a>

## Show only the tray at login

Ubuntu · [Play 12 s GIF](../media/walkthroughs/e53-ubuntu.gif) · [Full-size still](../media/walkthroughs/e53-ubuntu.png)

Use an initialized downloads profile. This Ubuntu guest has one login and no lingering.

[![Show only the tray at login](../media/walkthroughs/e53-ubuntu.png)](../media/walkthroughs/e53-ubuntu.gif)

1. **Settings** · Open Settings and find the two login checkboxes.
2. **Point** · Enable the tray icon only.
3. **Check** · Leave Start peer at login off.
4. **Sign in** · Sign out and back in. The tray opens with Start GoSync available.
5. **Run** · Read status without waking the stopped peer.

   ```sh
   gosync peer status
   ```


The tray started by itself. Use Start GoSync when you want to receive files.

<a id="e54-ubuntu"></a>

## Start the peer without a tray

Ubuntu · [Play 16 s GIF](../media/walkthroughs/e54-ubuntu.gif) · [Full-size still](../media/walkthroughs/e54-ubuntu.png)

Use an initialized downloads profile. This Ubuntu guest has one login and no lingering.

[![Start the peer without a tray](../media/walkthroughs/e54-ubuntu.png)](../media/walkthroughs/e54-ubuntu.gif)

1. **Settings** · Open Settings and find the two login checkboxes.
2. **Point** · Clear the tray checkbox first.
3. **Click** · The tray is off for the next login. The current icon stays.
4. **Point** · Turn on Start peer at login.
5. **Check** · The peer alone will start next time.
6. **Run** · Sign out and back in. Check the service from a terminal.

   ```sh
   systemctl --user is-active gosync
   ```

7. **Run** · Confirm the background owner and note its process ID.

   ```sh
   gosync peer status
   ```


The user service started on its own. You can open the terminal or tray later.
