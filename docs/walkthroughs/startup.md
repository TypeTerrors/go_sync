# Start, pair and run in the background

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

Desktop clips identify their operating system. See the [desktop guide](../DESKTOP.md) for platform differences.

- [Download once and watch both copies grow](#a01)
- [Install the Mac app](#a02-macos) · macOS
- [Install the Ubuntu desktop package](#a03-ubuntu) · Ubuntu
- [Start the menu bar app](#a04-macos) · macOS
- [Start the desktop controls on Ubuntu](#a04-ubuntu) · Ubuntu
- [Start a send-only terminal](#a05)
- [Run in the background and attach to it](#a06)
- [Run under a foreground supervisor](#a07)
- [Create an invitation-only group](#a08)
- [Issue a private invitation](#a09)
- [Join an invitation-only group](#a10)
- [Download on this computer only](#a11)
- [Choose an existing peer and keep its history](#a12)
- [Upgrade a legacy workspace deliberately](#a13)
- [Connect by address without multicast](#a14)
- [Attach a terminal to a busy peer](#a15-macos) · macOS
- [Attach the terminal to a busy tray peer](#a15-ubuntu) · Ubuntu
- [Attach the tray to a running download](#a16-macos) · macOS
- [Open the tray after starting a download](#a16-ubuntu) · Ubuntu
- [Close the terminal and leave a job running](#a17)
- [Check a stopped peer without starting it](#a18)
- [Stop the peer that owns a running job](#a19)
- [Check the Linux service across logout](#a20-ubuntu) · Ubuntu
- [Leave first launch without enrolling](#a22)
- [Discover download peers automatically](#a23)
- [Use a shared LAN phrase](#a24)
- [Download without a receiver](#a25)
- [Keep a live download running in the background](#a26)
- [Share one temporary peer between terminals](#a27)
- [Open the laptop again tomorrow](#a28)
- [Check the role of each computer](#a29)
- [Take the quick tour](#a30)
- [Add a receiver during a download](#a31)
- [Download a torrent on this computer](#a32)
- [Send a torrent to another computer as it downloads](#a33)
- [Choose one interface for a private LAN](#a34)
- [Resume a paused torrent from the same link](#a35)
- [Choose how this computer shares files](#a36)
- [Create a private Folder Sync group](#a37)
- [Join a trusted Folder Sync group](#a38)
- [Save a second profile from Settings](#a39)
- [Set up a private Cascade receiver](#a40)
- [Switch from Solo to a saved Cascade profile](#a41)
- [Make a new Cascade setup the default](#a42)
- [Open a second profile once](#a43)
- [Set up a YOLO group with shared controls](#a44)
- [Join a YOLO group from the terminal](#a45)
- [Set up a send-only YOLO laptop](#a46)
- [Switch from a running service to a saved sender](#a47)

<a id="a01"></a>

## Download once and watch both copies grow

[Play 16 s GIF](../media/walkthroughs/a01.gif) · [Full-size still](../media/walkthroughs/a01.png)

On a trusted LAN, run `gosync --service` on Studio, then `gosync` on Atlas. Leave Studio on Automatic.

[![Download once and watch both copies grow](../media/walkthroughs/a01.png)](../media/walkthroughs/a01.gif)

1. **Start** · Atlas is send only. Search is ready and Studio is online.
2. **Type** · Search by title. You can also paste a link or a hash.
3. **Enter** · Read the matches and check the highlighted title.
4. **d** · Start the selected result. Studio joins automatically.
5. **3** · Expand Transfers. Studio already has verified chunks.
6. **Watch** · Follow the two progress bars as the source keeps downloading.
7. **Ready** · Studio confirmed a verified file. It’s safe to close Atlas.

The receiver got its first chunks before the source finished. Both files have the same SHA-256 digest.

<a id="a02-macos"></a>

## Install the Mac app

macOS · [Play 15 s GIF](../media/walkthroughs/a02-macos.gif) · [Full-size still](../media/walkthroughs/a02-macos.png)

Use the verified Mac archive in a disposable account with Solo already configured.

[![Install the Mac app](../media/walkthroughs/a02-macos.png)](../media/walkthroughs/a02-macos.gif)

1. **Archive** · Verify the checksum of gosync-desktop-darwin-arm64.zip.
2. **Extract** · Open the ZIP with Archive Utility. Find GoSync beside the archive.
3. **Move** · Move GoSync into your Applications folder. Open the app from there.
4. **Launch** · Open the menu bar item. This test profile is set up for Solo.

The extracted app passed signature checks and opened the saved Solo profile.

<a id="a03-ubuntu"></a>

## Install the Ubuntu desktop package

Ubuntu · [Play 16 s GIF](../media/walkthroughs/a03-ubuntu.gif) · [Full-size still](../media/walkthroughs/a03-ubuntu.png)

Use a verified .deb for your CPU. Launch with gosync --tray for automatic discovery. This example chooses the optional invitation setup. The guest already has a terminal and indicator.

[![Install the Ubuntu desktop package](../media/walkthroughs/a03-ubuntu.png)](../media/walkthroughs/a03-ubuntu.gif)

1. **Type** · Use the local package for this computer’s architecture.

   ```sh
   sudo apt install --no-install-recommends -y ./gosync-desktop-linux-arm64.deb
   ```

2. **Enter** · Review the package name and wait for setup.
3. **Run** · Check the installed build before launching it.

   ```sh
   gosync --version
   ```

4. **Type** · Open the optional first-launch menu.

   ```sh
   gosync --tray --setup
   ```

5. **Enter** · Choose how this device will receive files on first launch.
6. **↓** · Choose Create a group for invitation-only sharing.
7. **Tray** · Confirm with Enter, then open the indicator at the top right.

The installed desktop package starts a peer without requiring a permanent sync folder.

<a id="a04-macos"></a>

## Start the menu bar app

macOS · [Play 13 s GIF](../media/walkthroughs/a04-macos.gif) · [Full-size still](../media/walkthroughs/a04-macos.png) · [Watch on Ubuntu](#a04-ubuntu)

Use a verified GoSync.app and an existing Solo profile.

[![Start the menu bar app](../media/walkthroughs/a04-macos.png)](../media/walkthroughs/a04-macos.gif)

1. **Finder** · Find the verified GoSync.app in the test Applications folder.
2. **Menu** · Open the GoSync menu bar item.
3. **Activity** · Open Activity from the new GoSync menu bar item.
4. **Activity** · Confirm that this window belongs to the local-only profile.

The staged app opened in the menu bar and attached to the intended Solo profile.

<a id="a04-ubuntu"></a>

## Start the desktop controls on Ubuntu

Ubuntu · [Play 14 s GIF](../media/walkthroughs/a04-ubuntu.gif) · [Full-size still](../media/walkthroughs/a04-ubuntu.png) · [Watch on macOS](#a04-macos)

After the first launch, select GoSync from Applications or use the desktop flag shown here.

[![Start the desktop controls on Ubuntu](../media/walkthroughs/a04-ubuntu.png)](../media/walkthroughs/a04-ubuntu.gif)

1. **Type** · Start the tray for the selected profile.

   ```sh
   gosync --tray
   ```

2. **Tray** · Open the new indicator. Read the device name and status.
3. **Point** · Open Settings to inspect this profile.
4. **Click** · The live peer already works with no permanent sync folder.
5. **Inspect** · Select View Activity to check the current peer and transfers.
6. **Activity** · The Activity window can monitor downloads on its own.

Desktop mode attached to the same peer. A sync folder is optional.

<a id="a05"></a>

## Start a send-only terminal

[Play 14 s GIF](../media/walkthroughs/a05.gif) · [Full-size still](../media/walkthroughs/a05.png)

Studio is running `gosync --service` on this trusted LAN.

[![Start a send-only terminal](../media/walkthroughs/a05.png)](../media/walkthroughs/a05.gif)

1. **Run** · Start from an idle profile with no process.

   ```sh
   gosync peer status
   ```

2. **Type** · Start Downloads without a background service.

   ```sh
   gosync
   ```

3. **Enter** · Check Send only. Search already has focus.
4. **Online** · Studio appears without opening a second window.
5. **Type** · Type immediately. Search already has focus.
6. **Enter** · Read the matching results while the peer stays online.

Closing the last terminal ends this session. Downloads started elsewhere stay on the other devices.

<a id="a06"></a>

## Run in the background and attach to it

[Play 14 s GIF](../media/walkthroughs/a06.gif) · [Full-size still](../media/walkthroughs/a06.png)

Use a terminal on the computer that should receive files. Choose a trusted LAN.

[![Run in the background and attach to it](../media/walkthroughs/a06.png)](../media/walkthroughs/a06.gif)

1. **Type** · Run a peer without opening either interface.

   ```sh
   gosync --service
   ```

2. **Enter** · This computer now accepts new downloads in the background.
3. **Run** · The same process is online. Check the matching PID.

   ```sh
   gosync --status
   ```

4. **Type** · Attach to this peer from your shell.

   ```sh
   gosync
   ```

5. **Enter** · Connected to service means this peer can receive.
6. **Ctrl+C** · Close this view. The service keeps running.

Both commands used a single peer. The detached host stays up when you close the interface.

<a id="a07"></a>

## Run under a foreground supervisor

[Play 14 s GIF](../media/walkthroughs/a07.gif) · [Full-size still](../media/walkthroughs/a07.png)

Use two shells. A supervisor such as a service manager can own the first command.

[![Run under a foreground supervisor](../media/walkthroughs/a07.png)](../media/walkthroughs/a07.gif)

1. **Type** · Run the standalone peer in the foreground on this shell.

   ```sh
   gosync --service --foreground --name Atlas --no-mdns
   ```

2. **Enter** · Leave this process running. Open a second shell.
3. **Run** · Check that the owner is foreground.

   ```sh
   gosync peer status
   ```

4. **Run** · The controller directs you to the process owner.

   ```sh
   gosync peer stop
   ```

5. **Ctrl+C** · Return to the first shell. Stop the process you started.
6. **Run** · Confirm that the foreground peer stopped.

   ```sh
   gosync peer status
   ```


GoSync respected the external owner. The first shell controlled this host.

<a id="a08"></a>

## Create an invitation-only group

[Play 25 s GIF](../media/walkthroughs/a08.gif) · [Full-size still](../media/walkthroughs/a08.png)

Run `gosync --setup` on a new profile. Use invitations only for individual device identities. Automatic LAN sharing and shared passwords skip this step.

[![Create an invitation-only group](../media/walkthroughs/a08.png)](../media/walkthroughs/a08.gif)

1. **Start** · Review the three choices for this device.
2. **2** · Choose Cascade for independent copies on other computers.
3. **↓ × 2** · Highlight individually invited computers.
4. **Space** · Choose invitations. Keep Create a group on the first computer.
5. **↓ × 4** · Highlight Send only for this temporary sender.
6. **Space** · Select Send only. Other computers can still receive files.
7. **Enter** · Review the new private group and the local folder.
8. **a** · Apply and open this computer as a sender.
9. **F2 4** · Open the menu and choose Settings on the sender.
10. **↓** · Highlight Connection details.
11. **Enter** · Check the security method and trust group.

Atlas now owns this group. Issue a separate invitation for each additional device.

<a id="a09"></a>

## Issue a private invitation

[Play 12 s GIF](../media/walkthroughs/a09.gif) · [Full-size still](../media/walkthroughs/a09.png)

Only invitation groups need this step. Skip it for Open LAN or a shared password. Run on the computer that created the invitation group.

[![Issue a private invitation](../media/walkthroughs/a09.png)](../media/walkthroughs/a09.gif)

1. **Run** · Check the issuing device and profile.

   ```sh
   gosync peer status
   ```

2. **Type** · Give the new device a name and use a new private directory.

   ```sh
   gosync downloads invite --name Studio --out ./Invitation
   ```

3. **Enter** · Create a unique identity for Studio.
4. **Run** · Transfer just this directory through a private channel.

   ```sh
   ls -d ./Invitation
   ```


The invitation contains a private device key. Never share it with another device or send the group authority. Remove transport copies after enrolling Studio.

<a id="a10"></a>

## Join an invitation-only group

[Play 25 s GIF](../media/walkthroughs/a10.gif) · [Full-size still](../media/walkthroughs/a10.png)

Only for invitation groups. Transfer this computer’s invitation privately and confirm the issuer. Open LAN and shared passwords skip this step.

[![Join an invitation-only group](../media/walkthroughs/a10.png)](../media/walkthroughs/a10.gif)

1. **Start** · Run gosync --setup on the device receiving the invitation.
2. **2** · Choose Cascade. Keep automatic sending and receiving.
3. **↓ × 2** · Highlight individually invited computers.
4. **Space** · Select the advanced invitation option.
5. **↓ × 2** · Highlight Group.
6. **Space** · Choose Join a group.
7. **↓ Space** · Move to Invitation and edit the directory path.
8. **Paste** · Paste the path to the invitation directory.
9. **Enter × 2** · Keep the path and review the setup.
10. **a** · Start this computer’s receiving service.
11. **Ctrl+P** · Studio discovered Atlas automatically using mDNS.

Both peers discovered each other without a manual address. The certificates belong to one group and two distinct devices.

<a id="a11"></a>

## Download on this computer only

[Play 16 s GIF](../media/walkthroughs/a11.gif) · [Full-size still](../media/walkthroughs/a11.png)

Run `gosync --setup` on a new profile.

[![Download on this computer only](../media/walkthroughs/a11.png)](../media/walkthroughs/a11.gif)

1. **Start** · Review the three choices for this device.
2. **Enter** · Review the Solo profile and its local folder.
3. **a** · Apply and check Local downloads only.
4. **Type** · Type a short search on this computer.
5. **Enter** · Browse the matching results.
6. **d** · Start a local download. No receiver is required.
7. **3** · Only the source appears in the transfer tree.

The verified file is in your download folder. This profile does not advertise or mirror downloads.

<a id="a12"></a>

## Choose an existing peer and keep its history

[Play 12 s GIF](../media/walkthroughs/a12.gif) · [Full-size still](../media/walkthroughs/a12.png)

GoSync found both a folder configuration and a previously used downloads profile. This menu appears only until you choose.

[![Choose an existing peer and keep its history](../media/walkthroughs/a12.png)](../media/walkthroughs/a12.gif)

1. **Start** · Check both paths. Each profile keeps its own state.
2. **↓** · Highlight the downloads profile that has the existing job.
3. **Enter** · Remember this selection and return to its history.
4. **Esc** · Leave search so you can open Jobs.
5. **j** · Check the existing file in Downloads.

The existing job and PID survived selection. Use gosync peer select to choose another initialized profile.

<a id="a13"></a>

## Upgrade a legacy workspace deliberately

[Play 23 s GIF](../media/walkthroughs/a13.gif) · [Full-size still](../media/walkthroughs/a13.png)

Stop and back up the old workspace. Use jq to inspect a copy, a new empty Trusted folder and fresh state. Keep the authority private.

[![Upgrade a legacy workspace deliberately](../media/walkthroughs/a13.png)](../media/walkthroughs/a13.gif)

1. **Run** · Inspect the old file offline. An insecure workspace lacks authentication.

   ```sh
   gosync config --config legacy.json | jq '{folder, insecure}'
   ```

2. **Run** · Create a private authority for the new workspace.

   ```sh
   gosync trust init --out ./authority
   ```

3. **Run** · Issue an identity to this device only.

   ```sh
   gosync trust issue --authority ./authority --name Atlas --out ./ID
   ```

4. **Run** · Create the new config with a separate folder and shared folder ID.

   ```sh
   gosync init --config secure.json --sync-folder Trusted --identity ID --folder-id Reef
   ```

5. **Run** · A dry run rejects mixing open LAN mode and TLS.

   ```sh
   gosync config --config secure.json --insecure
   ```

6. **Run** · Start the new workspace in another shell and check its status.

   ```sh
   gosync peer status --config secure.json
   ```

7. **F2** · Open the menu in the terminal attached to secure.json.
8. **4** · From the menu, open Settings on the new workspace.
9. **↑ × 2** · Move past Setup wizard to Connection details.
10. **Enter** · Verify mutual TLS on the replacement workspace.

The original configuration and history stayed untouched. For the local test, start the new workspace in another shell with `gosync --config secure.json --no-mdns --no-dht --device-name Atlas`. Attach with `gosync --mode=terminal --config secure.json` to check mutual TLS. Give each additional device its own identity and the same folder ID.

<a id="a14"></a>

## Connect by address without multicast

[Play 14 s GIF](../media/walkthroughs/a14.gif) · [Full-size still](../media/walkthroughs/a14.png)

Pair both devices first. The local example uses loopback. Substitute the other device’s LAN address and listening port.

[![Connect by address without multicast](../media/walkthroughs/a14.png)](../media/walkthroughs/a14.gif)

1. **Type** · Enter the known address of the other peer.

   ```sh
   gosync --mode=background --no-mdns --peers 127.0.0.1:34039
   ```

2. **Enter** · Start Studio with direct connections only.
3. **Run** · Check the connected count without opening the tray.

   ```sh
   gosync peer status
   ```

4. **Run** · Open Downloads on the same peer.

   ```sh
   gosync --mode=terminal
   ```

5. **Esc** · Leave the text field.
6. **b** · Find Atlas in the connected devices panel.

Studio connected to the paired device by address with multicast disabled.

<a id="a15-macos"></a>

## Attach a terminal to a busy peer

macOS · [Play 16 s GIF](../media/walkthroughs/a15-macos.gif) · [Full-size still](../media/walkthroughs/a15-macos.png) · [Watch on Ubuntu](#a15-ubuntu)

Open Activity during a download on the background service.

[![Attach a terminal to a busy peer](../media/walkthroughs/a15-macos.png)](../media/walkthroughs/a15-macos.gif)

1. **Transfers** · Find Northern-Lights.bin and note the 8 MiB received.
2. **Search & Download** · Choose Search & Download from the same menu.
3. **Terminal** · Find the same job. Terminal shows decimal megabytes.
4. **Progress** · Check that more data arrives on this service.
5. **Complete** · Wait for the verification bar to fill.

The tray and Terminal shared one peer, one job and one upstream request.

<a id="a15-ubuntu"></a>

## Attach the terminal to a busy tray peer

Ubuntu · [Play 20 s GIF](../media/walkthroughs/a15-ubuntu.gif) · [Full-size still](../media/walkthroughs/a15-ubuntu.png) · [Watch on macOS](#a15-macos)

[![Attach the terminal to a busy tray peer](../media/walkthroughs/a15-ubuntu.png)](../media/walkthroughs/a15-ubuntu.gif)

1. **Activity** · In Activity, note the current job and verified size.
2. **Tray** · Close Activity and open the indicator. The peer is still busy.
3. **Point** · Choose Search & Download to attach a second interface.
4. **Click** · The same job is active in the terminal.
5. **3** · Expand Transfers. The verified byte count has increased.
6. **F2** · Open the terminal menu to find Settings.
7. **4** · Open Settings and check the device name.
8. **↑ × 2** · Move past Setup wizard to Connection details. This older clip predates the new row and shows one press.
9. **Enter** · Confirm the original process ID in Connection details.

The tray and terminal shared one job, one peer process and one upstream request.

<a id="a16-macos"></a>

## Attach the tray to a running download

macOS · [Play 13 s GIF](../media/walkthroughs/a16-macos.gif) · [Full-size still](../media/walkthroughs/a16-macos.png) · [Watch on Ubuntu](#a16-ubuntu)

Start the background peer and open its terminal.

[![Attach the tray to a running download](../media/walkthroughs/a16-macos.png)](../media/walkthroughs/a16-macos.gif)

1. **Search** · Select a result in the terminal. Leave the tray closed.
2. **d** · Start the download and leave this terminal open.
3. **Activity** · Open GoSync for this profile. Choose Activity in its menu.
4. **Transfers** · Find the same job at 16 MiB in the Transfers tab.

The tray joined the running peer and showed the same transfer progressing.

<a id="a16-ubuntu"></a>

## Open the tray after starting a download

Ubuntu · [Play 14 s GIF](../media/walkthroughs/a16-ubuntu.gif) · [Full-size still](../media/walkthroughs/a16-ubuntu.png) · [Watch on macOS](#a16-macos)

[![Open the tray after starting a download](../media/walkthroughs/a16-ubuntu.png)](../media/walkthroughs/a16-ubuntu.gif)

1. **Paste** · In terminal mode, enter a direct download link.
2. **Enter** · Start the download. Leave the terminal running.
3. **Tray** · Launch GoSync from Applications. Open the new tray indicator.
4. **Point** · Choose Activity to inspect the running job.
5. **Transfers** · Find Sunset with more bytes received on the same peer.
6. **Ready** · Both copies have finished. The tray shows the final state.

The tray joined a running peer without restarting its download.

<a id="a17"></a>

## Close the terminal and leave a job running

[Play 18 s GIF](../media/walkthroughs/a17.gif) · [Full-size still](../media/walkthroughs/a17.png)

Atlas and Studio have already been paired.

[![Close the terminal and leave a job running](../media/walkthroughs/a17.png)](../media/walkthroughs/a17.gif)

1. **Run** · Start a background peer and check its PID.

   ```sh
   gosync --service
   ```

2. **Run** · Attach while the original download is still running.

   ```sh
   gosync
   ```

3. **Esc** · Leave the search field to use navigation keys.
4. **3** · Check the progress on both devices before closing.
5. **Ctrl+C** · Detach the interface. The background peer keeps running.
6. **Run** · The PID is unchanged and the file has grown.

   ```sh
   gosync peer status
   ```

7. **Run** · Reopen the same job. Both devices have more data.

   ```sh
   gosync
   ```

8. **Ready** · Wait until both copies have been checked.

Both devices progressed during the detach. The job ID and process ID stayed the same.

<a id="a18"></a>

## Check a stopped peer without starting it

[Play 12 s GIF](../media/walkthroughs/a18.gif) · [Full-size still](../media/walkthroughs/a18.png)

Atlas and Studio have already been paired.

[![Check a stopped peer without starting it](../media/walkthroughs/a18.png)](../media/walkthroughs/a18.gif)

1. **Type** · Check the selected profile. This command is read-only.

   ```sh
   gosync --status
   ```

2. **Enter** · Stopped means there is no host for this profile.
3. **Run** · Check again. The status check has left it stopped.

   ```sh
   gosync peer status
   ```


No process or socket was created by the two status checks.

<a id="a19"></a>

## Stop the peer that owns a running job

[Play 16 s GIF](../media/walkthroughs/a19.gif) · [Full-size still](../media/walkthroughs/a19.png)

Atlas and Studio have already been paired.

[![Stop the peer that owns a running job](../media/walkthroughs/a19.png)](../media/walkthroughs/a19.gif)

1. **Run** · Start a background peer and check its PID.

   ```sh
   gosync --service
   ```

2. **Run** · Review the active job before stopping this profile.

   ```sh
   gosync peer status
   ```

3. **Run** · Read the warning. The active peer is still running.

   ```sh
   gosync peer stop
   ```

4. **Run** · Confirm only when it is safe to interrupt this device.

   ```sh
   gosync peer stop --force
   ```

5. **Run** · The selected peer is stopped. The tray alone cannot receive.

   ```sh
   gosync peer status
   ```

6. **Run** · Start it again explicitly and check its new PID.

   ```sh
   gosync --mode=background
   ```

7. **Run** · The saved job has finished on the restarted peer.

   ```sh
   gosync peer status
   ```


The stopped profile restarted under a new PID and finished the original job.

<a id="a20-ubuntu"></a>

## Check the Linux service across logout

Ubuntu · [Play 15 s GIF](../media/walkthroughs/a20-ubuntu.gif) · [Full-size still](../media/walkthroughs/a20-ubuntu.png)

In this Ubuntu account, Start peer at login and Show tray at login are on. The user manager has no lingering and this is the last session. Other desktop and logout policies can differ.

[![Check the Linux service across logout](../media/walkthroughs/a20-ubuntu.png)](../media/walkthroughs/a20-ubuntu.gif)

1. **Run** · Check whether GoSync will start with your user service manager.

   ```sh
   systemctl --user is-enabled gosync
   ```

2. **Run** · Check the logout policy. This account has no lingering.

   ```sh
   loginctl show-user "$USER" -p Linger
   ```

3. **Run** · Note the service owner and process ID before signing out.

   ```sh
   gosync peer status
   ```

4. **Sign in** · Sign out of the last session and back in. Find the tray icon.
5. **Run** · Check for an active service with a new process ID.

   ```sh
   systemctl --user show gosync -p ActiveState -p MainPID
   ```

6. **Run** · Compare that ID with the peer, then check the device name.

   ```sh
   gosync peer status
   ```


The service ended after the last logout and started again with the same device identity. The tray reopened independently through desktop autostart.

<a id="a22"></a>

## Leave first launch without enrolling

[Play 21 s GIF](../media/walkthroughs/a22.gif) · [Full-size still](../media/walkthroughs/a22.png)

Use a new profile before choosing how to connect.

[![Leave first launch without enrolling](../media/walkthroughs/a22.png)](../media/walkthroughs/a22.gif)

1. **Type** · Open the optional wizard on a new profile.

   ```sh
   gosync --setup
   ```

2. **Enter** · Start with Solo. This is a preview.
3. **→** · Switch to Cascade. Open LAN needs no password or invite.
4. **↓ × 6** · Highlight Ask before receiving.
5. **Space** · Require approval for incoming files. Sending stays automatic.
6. **Enter** · Review who can receive your downloads. Nothing has started.
7. **Esc** · Go back to the draft.
8. **q** · Cancel the whole wizard without applying.
9. **Run** · The profile remains stopped.

   ```sh
   gosync peer status
   ```


The wizard created no identity or profile. GoSync stayed stopped.

<a id="a23"></a>

## Discover download peers automatically

[Play 20 s GIF](../media/walkthroughs/a23.gif) · [Full-size still](../media/walkthroughs/a23.png)

Use a trusted private LAN. Studio is running `gosync --service`. Both devices have fresh profiles.

[![Discover download peers automatically](../media/walkthroughs/a23.png)](../media/walkthroughs/a23.gif)

1. **Run** · Start a receiving service on Atlas.

   ```sh
   gosync --service --name Atlas
   ```

2. **Type** · Attach to the same service from this shell.

   ```sh
   gosync
   ```

3. **Enter** · The header shows Open LAN and one other computer.
4. **F2** · Open the menu to find Peers.
5. **3** · Find Studio in Peers. No invitation was needed.
6. **Esc** · Return to Downloads while Studio is downloading.
7. **Esc** · Leave the search field to use navigation shortcuts.
8. **3** · Expand Transfers to see the first chunks on Atlas.
9. **Ready** · Both copies are verified.

Atlas automatically received a download started on Studio. Both copies match and only Studio fetched the original.

<a id="a24"></a>

## Use a shared LAN phrase

[Play 14 s GIF](../media/walkthroughs/a24.gif) · [Full-size still](../media/walkthroughs/a24.png)

Start Studio with `gosync --service --network -`. Pick a long, random phrase. Use the same phrase on Atlas.

[![Use a shared LAN phrase](../media/walkthroughs/a24.png)](../media/walkthroughs/a24.gif)

1. **Type** · Use a dash to keep the phrase out of shell history.

   ```sh
   gosync --mode=terminal --network -
   ```

2. **Enter** · Type the shared phrase. The terminal hides your input.
3. **Enter** · Check for Named LAN at the top of Search.
4. **Online** · Studio has proved it knows the same phrase.
5. **F2** · Open the menu to find Peers.
6. **3** · Check the other computer in Peers.

The profile remembers a derived key. Future launches can omit `--network`. A different phrase cannot join this LAN.

<a id="a25"></a>

## Download without a receiver

[Play 14 s GIF](../media/walkthroughs/a25.gif) · [Full-size still](../media/walkthroughs/a25.png)

No service is online. This example uses a fresh profile on a trusted LAN.

[![Download without a receiver](../media/walkthroughs/a25.png)](../media/walkthroughs/a25.gif)

1. **Run** · Start with gosync. The search field is ready.

   ```sh
   gosync
   ```

2. **Type** · Search for the title as usual.
3. **Enter** · Select the title you want.
4. **d** · Start a download on this computer.
5. **3** · Local only means this is your only copy.
6. **Ctrl+C** · Close the temporary peer. Keep the file.

The local file stays in the inbox. No other computer has confirmed a copy.

<a id="a26"></a>

## Keep a live download running in the background

[Play 20 s GIF](../media/walkthroughs/a26.gif) · [Full-size still](../media/walkthroughs/a26.png)

Open two shells on Atlas. A service can also receive files. Use a trusted network.

[![Keep a live download running in the background](../media/walkthroughs/a26.png)](../media/walkthroughs/a26.gif)

1. **Run** · Start in the first shell. Check Send only.

   ```sh
   gosync
   ```

2. **Search** · Search for coast and highlight the first match.
3. **d** · Start the selected search result.
4. **Run** · In the second shell, note the PID and temporary role.

   ```sh
   gosync --status
   ```

5. **Type** · Ask this same profile to stay up and receive files.

   ```sh
   gosync --service
   ```

6. **Enter** · The role changed. The PID stayed the same.
7. **Return** · Check Connected to service in the first shell.
8. **Ctrl+C** · Close the interface. The service stays up.
9. **Run** · The original process finished the download.

   ```sh
   gosync --status
   ```


Atlas kept the same job and identity. Reopen with gosync. Use gosync peer stop to stop the service.

<a id="a27"></a>

## Share one temporary peer between terminals

[Play 20 s GIF](../media/walkthroughs/a27.gif) · [Full-size still](../media/walkthroughs/a27.png)

Use two terminals with the same profile and no running service.

[![Share one temporary peer between terminals](../media/walkthroughs/a27.png)](../media/walkthroughs/a27.gif)

1. **Run** · Open Downloads in the first shell.

   ```sh
   gosync
   ```

2. **Run** · Open another view in a second shell.

   ```sh
   gosync
   ```

3. **Esc** · With two windows open, the footer offers Detach.
4. **Ctrl+C** · Close only the second view.
5. **Run** · One terminal still owns the temporary peer.

   ```sh
   gosync --status
   ```

6. **Esc** · Go back to the first shell. The footer now offers Quit.
7. **Ctrl+C** · Close the last view. There is no pending work.
8. **Run** · Listing needs a live peer and leaves this one stopped.

   ```sh
   gosync downloads list
   ```

9. **Run** · Check that the temporary peer is still stopped.

   ```sh
   gosync --status
   ```


Only the final close ended this session. Neither inspection started a receiver.

<a id="a28"></a>

## Open the laptop again tomorrow

[Play 23 s GIF](../media/walkthroughs/a28.gif) · [Full-size still](../media/walkthroughs/a28.png)

Atlas already sent Harbor to Studio and moved its local copy away. Studio downloaded Evening while Atlas was off.

[![Open the laptop again tomorrow](../media/walkthroughs/a28.png)](../media/walkthroughs/a28.gif)

1. **Run** · Open Atlas again. It starts in Send only.

   ```sh
   gosync
   ```

2. **History** · The old file is listed as removed. It stays off Atlas.
3. **Esc** · Leave the search field.
4. **j** · Check Jobs. Studio’s Evening file is absent.
5. **Esc** · Return to the main view.
6. **/** · Focus Search for a new download.
7. **Type** · Search for today’s title.
8. **Enter** · Review the matching title.
9. **d** · Send the new download to Studio.
10. **Ready** · The new copy is verified on Studio.

Atlas sent today’s file without importing Studio’s files or restoring yesterday’s local copy.

<a id="a29"></a>

## Check the role of each computer

[Play 18 s GIF](../media/walkthroughs/a29.gif) · [Full-size still](../media/walkthroughs/a29.png)

Atlas is a temporary sender. Studio is running gosync --service.

[![Check the role of each computer](../media/walkthroughs/a29.png)](../media/walkthroughs/a29.gif)

1. **Start** · Read the role beside the LAN name.
2. **F2** · Find Peers in the menu.
3. **3** · Studio is a service with automatic receiving.
4. **Esc** · Return to Downloads.
5. **F2** · Find Settings for this device.
6. **4** · Atlas can choose search sources and check its connection.
7. **↓** · Highlight Connection details.
8. **Enter** · Check Atlas’s role and trust mode together.

Only a receiving service shows Receiving and Destinations. Open gosync on that computer to change them.

<a id="a30"></a>

## Take the quick tour

[Play 23 s GIF](../media/walkthroughs/a30.gif) · [Full-size still](../media/walkthroughs/a30.png)

Start with a fresh profile on a trusted network.

[![Take the quick tour](../media/walkthroughs/a30.png)](../media/walkthroughs/a30.gif)

1. **Run** · Search is ready. The tour is optional.

   ```sh
   gosync
   ```

2. **F1** · The origin is the computer that starts a download.
3. **Enter** · A second computer can save and forward verified chunks.
4. **Enter** · In a shared project, edits and deletions go both ways.
5. **Enter** · Keep an independent backup so you can undo a deletion.
6. **Enter** · Return to Search. You can also leave at any time with Esc.

The tour leaves your settings alone. Open it again with F1.

<a id="a31"></a>

## Add a receiver during a download

[Play 19 s GIF](../media/walkthroughs/a31.gif) · [Full-size still](../media/walkthroughs/a31.png)

Run `gosync` on Atlas. Both computers are on the same trusted LAN.

[![Add a receiver during a download](../media/walkthroughs/a31.png)](../media/walkthroughs/a31.gif)

1. **Atlas** · Start a download even if the other computer is off.
2. **Type** · Type a title on Atlas.
3. **Enter** · Select a result.
4. **d** · Start downloading here.
5. **Run** · On the second computer, start the receiving service.

   ```sh
   gosync --service --name Plex
   ```

6. **3** · Back on Atlas, see Plex copying the first half automatically.
7. **Ready** · Wait for Safe to disconnect before leaving Atlas.

Both computers have matching files. Plex received its copy without a second source download.

<a id="a32"></a>

## Download a torrent on this computer

[Play 19 s GIF](../media/walkthroughs/a32.gif) · [Full-size still](../media/walkthroughs/a32.png)

Use a magnet you have permission to download and share. This example uses a private test swarm on a trusted LAN with no GoSync receivers.

[![Download a torrent on this computer](../media/walkthroughs/a32.png)](../media/walkthroughs/a32.gif)

1. **Run** · Start GoSync. The search field is ready for a link.

   ```sh
   gosync
   ```

2. **Paste** · Paste a magnet link. A bare info hash works too.
3. **Enter** · Start downloading. GoSync asks the swarm for the title.
4. **f** · Check the file list and the local save folder.
5. **Esc** · Return to the download. All 30 files have been verified.
6. **3** · Local only means there is no confirmed GoSync service copy.
7. **Ctrl+C** · Close GoSync. The downloaded files stay on this computer.

The torrent finished on Atlas without a second computer. Its files are in ~/Downloads/GoSync.

<a id="a33"></a>

## Send a torrent to another computer as it downloads

[Play 20 s GIF](../media/walkthroughs/a33.gif) · [Full-size still](../media/walkthroughs/a33.png)

Use two computers on one trusted LAN. This recording uses a private torrent swarm and test files.

[![Send a torrent to another computer as it downloads](../media/walkthroughs/a33.png)](../media/walkthroughs/a33.gif)

1. **Run** · Start a receiver on Studio. The name is optional.

   ```sh
   gosync --service --name Studio
   ```

2. **Run** · Open GoSync on Atlas. Studio appears automatically.

   ```sh
   gosync
   ```

3. **Paste** · Paste a magnet link on Atlas.
4. **Enter** · Only Atlas needs the link.
5. **3** · Watch Studio receive chunks while Atlas is downloading.
6. **Ready** · Wait for Safe to disconnect. Check Studio’s completed copy.
7. **Ctrl+C** · Close the laptop session. Studio keeps its copy.

Studio saved a separate copy of all 30 files. Start another download on Atlas whenever you like.

<a id="a34"></a>

## Choose one interface for a private LAN

[Play 18 s GIF](../media/walkthroughs/a34.gif) · [Full-size still](../media/walkthroughs/a34.png)

Use a fresh profile on Linux or macOS. Replace `mirror0` with the name on this computer. Choose a strong shared phrase.

[![Choose one interface for a private LAN](../media/walkthroughs/a34.png)](../media/walkthroughs/a34.gif)

1. **Run** · Find the local interface facing the other devices.

   ```sh
   gosync peer interfaces
   ```

2. **Type** · Start a private receiver on that interface.

   ```sh
   gosync --service --network - --lan-interface mirror0
   ```

3. **Enter** · Enter the same phrase on each device. Input stays hidden.
4. **Enter** · Check Named LAN and the selected address.
5. **Run** · Check the interface again without restarting the service.

   ```sh
   gosync --status
   ```


The profile remembers the interface. If the link goes down, restore it and restart the service.

<a id="a35"></a>

## Resume a paused torrent from the same link

[Play 15 s GIF](../media/walkthroughs/a35.gif) · [Full-size still](../media/walkthroughs/a35.png)

A torrent is paused in the same profile. The recording uses local-only setup and a private test swarm.

[![Resume a paused torrent from the same link](../media/walkthroughs/a35.png)](../media/walkthroughs/a35.gif)

1. **Run** · Reopen GoSync. Your unfinished download stays paused.

   ```sh
   gosync
   ```

2. **Paste** · Paste the original magnet or its info hash into Search.
3. **Enter** · GoSync selects the existing transfer. Check the verified bytes.
4. **p** · Resume this transfer when you are ready.
5. **Verified** · On this device means the local copy is complete.

The original transfer finished with all 30 files. If the paused job is already selected, press **p** directly.

<a id="a36"></a>

## Choose how this computer shares files

[Play 25 s GIF](../media/walkthroughs/a36.gif) · [Full-size still](../media/walkthroughs/a36.png)

On fresh profiles, `gosync --service` receives new downloads from `gosync` on a trusted LAN. No invitation is required. Use the optional wizard to compare sharing options before starting.

[![Choose how this computer shares files](../media/walkthroughs/a36.png)](../media/walkthroughs/a36.gif)

1. **Type** · Open the wizard. Previewing a preset does not start a peer.

   ```sh
   gosync --setup
   ```

2. **Enter** · Solo saves Guide.pdf on this computer only.
3. **→** · The laptop and desktop get copies as this computer downloads.
4. **→** · Add a file here. An edit on the other computer comes back.
5. **m** · Use a still example. Press m again to animate.
6. **←** · Choose who can join. Then choose how this computer receives files.
7. **Enter** · Review Open LAN. Use it only if you trust every connected network.
8. **q** · Leave without creating a profile.

Preview left the machine unchanged. Use **1**, **2**, **3**, **Tab** or **Shift+Tab** to choose a preset. **↑↓** or **j/k** move the cursor. **Space** or **e** selects an answer or edits a field. **Enter** on a selected answer opens review. **Esc** or **Backspace** returns to the draft. Only **a** on review applies it. Set `GOSYNC_REDUCED_MOTION=1` to start with static diagrams.

<a id="a37"></a>

## Create a private Folder Sync group

[Play 18 s GIF](../media/walkthroughs/a37.gif) · [Full-size still](../media/walkthroughs/a37.png)

Back up and review `~/Work` first. Run `gosync --setup` on the computer with the initial files.

[![Create a private Folder Sync group](../media/walkthroughs/a37.png)](../media/walkthroughs/a37.gif)

1. **3** · Choose Folder Sync. Trusted devices can edit and delete files.
2. **↓** · Choose Sync folder.
3. **Space** · Edit the local folder path.
4. **Paste** · Point to the reviewed folder on this device.
5. **Enter** · Keep this path in the draft.
6. **↓** · Keep workspace or edit the shared folder ID with Space.
7. **Enter** · Read the warning about edits and deletions.
8. **a** · Save the profile. Enter starts sync and Esc closes this screen.

GoSync saved the private configuration. **Enter** runs Folder Sync in the foreground. **Esc** closes the wizard with the profile saved. Subsequent bare launches use the saved default. Scroll long summaries with **↑↓**.

<a id="a38"></a>

## Join a trusted Folder Sync group

[Play 24 s GIF](../media/walkthroughs/a38.gif) · [Full-size still](../media/walkthroughs/a38.png)

Start `gosync --setup` with an empty `~/Work` folder. Obtain a distinct identity and the same folder ID from the group owner. Here the ID is `workspace`.

[![Join a trusted Folder Sync group](../media/walkthroughs/a38.png)](../media/walkthroughs/a38.gif)

1. **3** · Choose Folder Sync. Trusted devices can edit and delete files.
2. **Space** · Switch from creating a group to joining one.
3. **↓** · Choose Sync folder.
4. **Space** · Edit the local folder path.
5. **Paste** · Use an existing empty folder.
6. **Enter** · Keep this path in the draft.
7. **↓ × 2** · Keep the matching folder ID and highlight Identity.
8. **Space** · Open the identity directory field.
9. **Paste** · Use only the directory issued to this computer.
10. **Enter × 2** · Keep the path and review what this group can change.
11. **a** · Save the profile. Enter starts sync and Esc closes this screen.

GoSync saved the private configuration. **Enter** runs Folder Sync in the foreground. **Esc** closes the wizard with the profile saved. Subsequent bare launches use the saved default. Scroll long summaries with **↑↓**.

<a id="a39"></a>

## Save a second profile from Settings

[Play 22 s GIF](../media/walkthroughs/a39.gif) · [Full-size still](../media/walkthroughs/a39.png)

Open the terminal on an existing profile. Use a separate local folder for the new one.

[![Save a second profile from Settings](../media/walkthroughs/a39.png)](../media/walkthroughs/a39.gif)

1. **F2** · Open the menu.
2. **4** · Open Settings.
3. **↑** · Wrap to Setup wizard.
4. **Enter** · Create a separate Solo profile.
5. **Space** · Edit where this new profile saves files.
6. **Ctrl+U** · Clear the proposed folder.
7. **Paste** · Use a separate download folder.
8. **Enter × 2** · Finish editing and review the new profile.
9. **a** · Save the profile. The current service stays on until you switch.
10. **Esc** · Keep the original default and return to Settings.

The existing peer and default stayed unchanged. **s** would have stopped the idle service and switched to Solo. Press **p** in Settings to review this profile later.

<a id="a40"></a>

## Set up a private Cascade receiver

[Play 21 s GIF](../media/walkthroughs/a40.gif) · [Full-size still](../media/walkthroughs/a40.png)

Use `gosync --setup` on a fresh profile. For a private Named LAN, share one strong password with your computers. You can skip invitations.

[![Set up a private Cascade receiver](../media/walkthroughs/a40.png)](../media/walkthroughs/a40.gif)

1. **2** · Choose Cascade. Keep automatic sending and receiving.
2. **↓** · Highlight the shared password option for a private group.
3. **Space** · Select it. Only computers with the same password can join.
4. **↓ × 3** · Highlight Password.
5. **Space** · Open the masked input.
6. **Paste** · Use the same strong password on each computer.
7. **Enter** · Keep the password in the draft.
8. **Enter** · Check Named LAN, the download folder and the receiving service.
9. **a** · Apply and connect to the receiving service.

The private service stays running when the terminal closes. Setup leaves login items unchanged. Choose **Send only** on a temporary sender and enter the same password. The shell prompt for `--network -` calls it a shared network phrase.

<a id="a41"></a>

## Switch from Solo to a saved Cascade profile

[Play 20 s GIF](../media/walkthroughs/a41.gif) · [Full-size still](../media/walkthroughs/a41.png)

Cascade was saved earlier. GoSync still opens on Solo. Studio is receiving on the same private network as the saved profile.

[![Switch from Solo to a saved Cascade profile](../media/walkthroughs/a41.png)](../media/walkthroughs/a41.gif)

1. **Solo** · Local downloads only means discovery is off.
2. **F2** · Open the menu.
3. **4** · Open Settings.
4. **↑ × 2** · Highlight Connection details.
5. **Enter** · Check the active network. Discovery is off on Solo.
6. **p** · Open saved profiles here or directly from Settings.
7. **↓** · Highlight Cascade. Check its network and folder.
8. **Enter** · Review the device and who can connect.
9. **a** · Make Cascade the default and find Studio.

Studio appeared without re-entering a password or creating another profile. The wizard also opens this list with **p**. Use **↑↓** or **j/k** to select, **Esc**, **←** or **Backspace** to go back, and **q** or **Ctrl+C** to cancel. A manually stopped peer requires **Restart & make default**.

<a id="a42"></a>

## Make a new Cascade setup the default

[Play 12 s GIF](../media/walkthroughs/a42.gif) · [Full-size still](../media/walkthroughs/a42.png)

In `gosync --setup`, choose Cascade, the same private password as Studio and **Send only**. Review with Enter.

[![Make a new Cascade setup the default](../media/walkthroughs/a42.png)](../media/walkthroughs/a42.gif)

1. **Review** · Check Named LAN, the role and the folder.
2. **a** · Save Cascade alongside Solo.
3. **Enter** · Open Cascade now and use it on future launches.

Studio appeared automatically. Plain `gosync` will open this Cascade profile. To keep Solo as the default, press **Esc** on the saved screen instead.

<a id="a43"></a>

## Open a second profile once

[Play 12 s GIF](../media/walkthroughs/a43.gif) · [Full-size still](../media/walkthroughs/a43.png)

Open `gosync --setup` with an existing default. This example uses another Solo profile.

[![Open a second profile once](../media/walkthroughs/a43.png)](../media/walkthroughs/a43.gif)

1. **Enter** · Review the separate setup.
2. **a** · Save it. The previous default is still selected.
3. **c** · Show the optional command for scripts.
4. **c** · Hide the command. You can open the profile from here.
5. **o** · Open once and leave the default alone.

The new profile opens for this session. **Esc** on the saved screen would have left it closed. The next ordinary launch uses the original default.

<a id="a44"></a>

## Set up a YOLO group with shared controls

[Play 19 s GIF](../media/walkthroughs/a44.gif) · [Full-size still](../media/walkthroughs/a44.png)

Run `gosync --setup` on a fresh profile. Use a long, unique password. Everyone who knows it can join on the LAN and manage receiving settings on each receiver.

[![Set up a YOLO group with shared controls](../media/walkthroughs/a44.png)](../media/walkthroughs/a44.gif)

1. **2** · Choose Cascade for independent copies on several computers.
2. **↓ × 3** · Highlight YOLO to share inbox and receiving controls.
3. **Space** · Select YOLO. Each computer can choose its own role.
4. **↓ Space** · Open the masked password field.
5. **Paste** · Enter the password you will use on the other computers.
6. **Enter** · Keep the password in this draft.
7. **Enter** · Check who can browse folders and change this inbox.
8. **a** · Start this peer. The terminal can now close.

The first computer is ready. On a fresh second computer, run `gosync --yolo` and enter the same password. Existing profiles can save a separate YOLO setup and choose whether to switch.

<a id="a45"></a>

## Join a YOLO group from the terminal

[Play 12 s GIF](../media/walkthroughs/a45.gif) · [Full-size still](../media/walkthroughs/a45.png)

Desktop is already using YOLO. On Atlas, start with a fresh profile on the same trusted LAN. A regular Named LAN with the same password remains separate.

[![Join a YOLO group from the terminal](../media/walkthroughs/a45.png)](../media/walkthroughs/a45.gif)

1. **Type** · On the next computer, start YOLO.

   ```sh
   gosync --yolo
   ```

2. **Enter** · Read what the group can change on this computer.
3. **Password** · Enter the same password privately. GoSync finds Desktop.
4. **Ctrl+P** · Open Peers and check Desktop’s device ID.
5. **s** · Open its settings without an individual grant.

Both computers can send, receive and manage each other’s inbox. For a background-only start, use `gosync --service --yolo`. Keep the password out of the command line.

<a id="a46"></a>

## Set up a send-only YOLO laptop

[Play 24 s GIF](../media/walkthroughs/a46.gif) · [Full-size still](../media/walkthroughs/a46.png)

Run `gosync --setup` on a fresh profile. Use a long, unique password. Everyone who knows it can join on the LAN and manage receiving settings on each receiver.

[![Set up a send-only YOLO laptop](../media/walkthroughs/a46.png)](../media/walkthroughs/a46.gif)

1. **2** · Choose Cascade for independent copies on several computers.
2. **↓ × 3** · Highlight YOLO to share inbox and receiving controls.
3. **Space** · Select YOLO. Each computer can choose its own role.
4. **↓ Space** · Open the masked password field.
5. **Paste** · Enter the password you will use on the other computers.
6. **Enter** · Keep the password in this draft.
7. **↓ × 2** · Highlight Send only on this laptop.
8. **Space** · Select Send only. The laptop skips incoming copies.
9. **Enter** · Review the private group and the local folder.
10. **a** · Start the sender. Closing the last terminal ends sharing.

On the server choose **Send and receive automatically** with the same YOLO password. The laptop can send downloads and manage receivers. It keeps its own folders private. Reopening `gosync` uses the same send-only profile.

<a id="a47"></a>

## Switch from a running service to a saved sender

[Play 15 s GIF](../media/walkthroughs/a47.gif) · [Full-size still](../media/walkthroughs/a47.png)

This laptop has an idle service and a saved **Send only** profile. You can also press **s** on the saved screen just after creating that profile. Close any other terminal attached to the service first.

[![Switch from a running service to a saved sender](../media/walkthroughs/a47.png)](../media/walkthroughs/a47.gif)

1. **F2** · Open the main menu on the current peer.
2. **4** · Open this computer’s settings.
3. **p** · Find the service marked Running. Check its device ID.
4. **↓** · Highlight the profile marked Send only.
5. **Enter** · Verify the old service ID and the new role before switching.
6. **s** · Stop the idle service and open the saved sender.

One peer is active. Both profiles and their files are preserved. **Esc** cancels before the switch. If the service is busy, finish its transfers and reopen Saved profiles. To go back, choose the old profile and confirm **Restart & make default**.
