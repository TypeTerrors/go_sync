# Choose how this computer shares files

[GoSync](../readme.md) · [Watch the wizard](walkthroughs/startup.md#a36) · [Download and receive](DOWNLOADS.md) · [Manage a receiver](PEER_SETTINGS.md)

Run `gosync --setup` in a terminal. It starts on **Solo**. You can compare the three presets, edit a draft and cancel without saving a profile, starting a peer or installing anything at login.

**For automatic copies on a trusted LAN, you can skip setup.** On fresh profiles, run `gosync --service` on each receiving computer, then `gosync` on the computer starting the download. Compatible peers discover each other without a password or invitation. This is **Open LAN**. Use it only if you trust everyone on every connected LAN. To keep downloads local, apply Solo before the first ordinary launch. Existing profiles keep their previous startup behavior.

[![Guide.pdf downloads on this computer while a laptop and a desktop PC each receive a copy. Select to compare Solo, Cascade and Folder Sync.](media/walkthroughs/a36.png)](media/walkthroughs/a36.gif)

**How files move** uses sample files and computers. In Solo, `Guide.pdf` stays here. In Cascade, watch the laptop and desktop start receiving it before the download finishes. Deleting a finished copy leaves the others alone. In Folder Sync, an edit on the other computer comes back to this one. A deletion travels the same way.

## Use the wizard

1. Compare the diagrams with **← Previous** and **→ Next**, **Tab** and **Shift+Tab**, or **1**, **2**, **3**.
2. Use **↑↓** or **j/k** to move the cursor. **●** marks the selected answer. Press **Space** or **e** to select an answer, switch **Group** between create and join, or edit a field. **Ctrl+U** clears an editor. **Enter** keeps the edit and **Esc** discards it.
3. Press **Enter** to review. If the cursor is on an unselected answer, the first **Enter** selects it. Use **↑↓** to scroll through a long review. **Esc** or **Backspace** returns to the choices. **q** or **Ctrl+C** cancels from review.
4. Check the participants, role and folder. Only **a** on the summary applies the draft. For open sharing the action reads **Apply Open LAN**. Setup never installs a system service or login item.
5. On an existing installation, press **Enter** to [use the new profile now and make it the default](walkthroughs/startup.md#a42). If another service is running, review its ID and press **s** for [Stop & switch](#switch-away-from-a-running-service). **Esc** keeps your previous profile active.

A 96 × 28 terminal shows the full layout. The minimum is 72 × 20. Press **m** to switch between still and animated examples. For a static preview from the beginning, run `GOSYNC_REDUCED_MOTION=1 gosync --setup`. **F1** in the main app still opens the read-only tour.

## Solo

Choose **Solo**, keep `~/Downloads/GoSync` or edit **Save to**, then **Enter** and **a**. [Watch the local-only setup](walkthroughs/startup.md#a11). Search opens after the first setup. Paste a magnet link or info hash and press **Enter**. For search results use **d**.

GoSync peer discovery, receiving and sharing are off for this profile. Search providers and the torrent client still use the network. Removing a file removes your local copy. Keep an independent backup of anything important.

## Cascade

The **origin** is whichever computer starts this download. As it downloads, receivers can forward verified chunks to other computers. Only finished, verified copies appear in each destination. These copies stay independent after delivery.

Press **2** in `gosync --setup`. Cascade starts with **Everyone on my LAN (automatic)** and **Send and receive automatically** selected. On a trusted network, press **Enter** to review and **a** to apply those choices. To match a temporary `gosync` sender, select **Send only** before review.

### Who can participate?

Choose the same option on the participating computers. You can start either end first.

| Answer | How computers join |
| --- | --- |
| [Everyone on my LAN (automatic)](walkthroughs/startup.md#a23) | Open LAN discovers compatible peers automatically. Any reachable service can receive new downloads and anyone on those LANs can offer files to your services. A computer on multiple networks can relay between them. |
| [Computers with a shared password](walkthroughs/startup.md#a40) | Named LAN uses one strong, random password on every computer. Select this answer, move to **Password** and press **Space**. Anyone with the password can join. GoSync masks it and stores a derived key. Protect the profile like a password. |
| [Individually invited computers (advanced)](DOWNLOADS.md#invitation-only-groups) | Choose **Create a group** on one computer and **Join a group** on each additional one. Each gets its own private invitation directory. On small screens this option reads **Private invitations (advanced)**. |
| [YOLO · password + peer controls](walkthroughs/startup.md#a44) | Select YOLO with **Space**, move to **Password** and press **Space**. Enter the same long, unique password on every computer. Members can browse folder names, choose or create an inbox, edit labels and change the receiving mode on each receiving service. |

For a private group from the shell, use `gosync --mode=terminal --network -` on a fresh sender and `gosync --service --network -` on each fresh receiver. The prompt calls the password a **shared network phrase**. Use [interface selection](DOWNLOADS.md#keep-a-private-group-on-one-interface) to restrict Named LAN to one adapter.

### How should this computer behave?

Each computer can choose its own role, including in [YOLO](PEER_SETTINGS.md#yolo). Any role can start a download. For a laptop and a home server, choose **Cascade → YOLO** and set the same password on both. Choose [Send only](walkthroughs/startup.md#a46) on the laptop and [Send and receive automatically](walkthroughs/startup.md#a44) on the server. **Solo** keeps all GoSync sharing off.

On a fresh computer `gosync --yolo` starts an automatic receiver. A YOLO sender can use **Ctrl+P → s** to manage a receiver. Other members cannot browse that sender’s folders or turn on receiving. To use this computer as a receiver, choose a receiving profile in setup. Ordinary password groups have separate membership and use individual grants for remote settings.

| Answer | After applying on a fresh profile |
| --- | --- |
| **Send and receive automatically** | A service accepts copies automatically. Search opens on that service. Closing the terminal leaves it running. |
| **Send only** | Search opens. This session sends new downloads and skips incoming jobs. The last terminal offers an exit check. Two send-only computers cannot receive each other’s downloads. |
| **Ask before receiving** | A service waits for your approval before receiving each incoming job. Outgoing downloads still share automatically. [Preview approval and cancel](walkthroughs/startup.md#a22). |

Running `gosync` on a computer with a service attaches to it and uses its receiving policy. To restart a stopped receiver, use `gosync --service` with the same profile. For always-on Linux hosts see [Docker bind mounts](DOCKER.md). For optional login behavior see [desktop settings](DESKTOP.md).

### One download, two destinations

Leave the receiver list alone for automatic delivery. **Default inbox** means the receiving computer’s download folder. To send to a different folder, the receiver first [approves its own labels](DOWNLOADS.md#approve-a-location-once) for the origin.

The routing walkthrough names its two computers **Mini** and **Studio**. Use the computer names and folder labels you see on your network.

1. On the origin, highlight a search result and press **u**. For a pasted link, use **Ctrl+P**, then **u** before submitting the link.
2. [Choose receivers](walkthroughs/receiving.md#d43) with **Space**. The first press on Mini selects only Mini. Move to Studio and press **Space** to include both. Future peers are excluded. Select **All eligible devices** explicitly to go back to automatic delivery.
3. Highlight Mini and press **→**. Choose **Movies** and press **Enter**. Highlight Studio, press **→**, choose **Series** and press **Enter**. These labels come from each receiver. The folder picker leaves the receiver set unchanged.
4. Press **Enter** to keep the selection for this submission. Press **d** on the result, or submit the link. [Check the review rows](walkthroughs/receiving.md#d44) against the receiver IDs. **Esc** goes back. **Enter** starts the job.

| Receiver | Final folder for this job | If both offer Movies |
| --- | --- | --- |
| Mini | Movies | This choice uses Mini’s own approval and folder. |
| Studio | Series | Studio’s Movies stays untouched. |

A label never identifies a folder on its own. An explicit named choice needs an online, direct receiver and a current grant. A missing or changed choice can block the job at **Needs destination**. Use **u** on the blocked transfer, pick a valid folder or deliberately choose **Default inbox**, and review again. A selected computer using its default folder can catch up when it comes online. A late unselected device gets nothing from a restricted job.

In Transfers, wait for the individual signed confirmations. An unrestricted job with no named routes can hand off to one verified service. For selected devices or named routes, check each required copy. Use **Ctrl+C** for a fresh exit check. [Deleting the standalone origin copy](DOWNLOADS.md#can-i-remove-the-laptop-copy) leaves other copies intact. A new send-only session will not pull those files back. Keep download folders separate from Folder Sync.

## Folder Sync

Choose this preset for a shared working folder. Any trusted member can **create, edit, rename and delete** files on the others. Use an independent [backup](RECOVERY.md), set [ignore rules](PROJECTS.md) first and review the initial contents. Development projects are one use case.

1. On the first computer [create a group](walkthroughs/startup.md#a37). Choose an existing dedicated folder and a public folder ID, for example `workspace`. Review and apply. Record the configuration and private authority paths from the saved screen.
2. On the first computer, copy the `AUTHORITY=…` assignment from the saved screen into your shell. Issue a different identity for each additional device using a fresh output location. Deliver only the issued directory to the intended computer over a private, authenticated channel. Keep the signing key private.

   ```sh
   umask 077
   gosync trust issue --authority "$AUTHORITY" --name Studio --out "$HOME/Studio-identity"
   ```

3. On Studio, [join a group](walkthroughs/startup.md#a38) with the same folder ID, the issued identity directory and an **existing empty folder**. A nonempty join is refused. Use separate identities even when the folders have identical names.
4. On the saved screen use **Enter** to start now or **Esc** to leave the saved configuration stopped. Start both peers for the initial sync. A fresh default workspace runs in the foreground with `gosync`. A separate one uses the displayed `gosync --config FILE` command. A receiver for standalone downloads is a separate choice.

Edits can propagate while devices are online. Wait for convergence before switching computers. See [offline edits and conflicts](PROJECTS.md#undo-a-change-or-resolve-a-conflict) and [restore with sources offline](RECOVERY.md).

## Existing profiles and recovery

### Switch from Solo to a saved Cascade profile

**Local downloads only** with **Discovery Off** means the active profile is local, even if you saved Cascade earlier. **Send only** is a separate choice. A Cascade sender discovers receiving services and skips incoming downloads.

1. Open **F2 → 4 Settings**. On a Mac, use **Fn + F2** if F2 changes the screen brightness.
2. Press **p** for **Saved profiles** in Settings or **Connection details**. Select **Cascade** with **↑↓**. Check the network, role, folder and device ID. Match the receiver’s network. Only use **Open LAN** if you trust everyone on every connected network.
3. Press **Enter** to review. Press **a** for **Use now & make default**. If an unfinished transfer triggers a warning, **Keep running** cancels the switch. You can try again after the transfer finishes.
4. Check **Settings → Connection details** for your network and **Automatic · mDNS** on a LAN profile. Open **Ctrl+P** from Search to see peers. The next `gosync` opens the selected profile. Repeat the steps to return to Solo.

[![Select a saved Cascade profile from Settings](media/walkthroughs/a41.png)](media/walkthroughs/a41.gif)

**No Cascade entry yet?** Open **Settings → Setup wizard → 2 Cascade**. Pick your network and role, then **Enter** to review, **a** to save and **Enter** to switch. Use **Send only** on a laptop that should send its own downloads. Keep **Send and receive automatically** on a computer that should receive them after its terminal closes.

### Keep or reopen a separate profile

**Esc** on the saved screen [keeps the current default](walkthroughs/startup.md#a39). From `gosync --setup`, **o** [opens the new profile once](walkthroughs/startup.md#a43) when the computer is free. **c** shows the optional shell command. **p** in the setup wizard also opens saved profiles. A deliberately stopped peer asks you to **Restart & make default** before it starts again.

### Switch away from a running service

GoSync runs one peer on a computer. Multiple terminals and the tray can attach to it. A second profile cannot start a second service alongside it.

1. In the attached terminal, open **F2 → 4 Settings → p Saved profiles**. Look for **Running** and compare the device IDs.
2. Choose the profile you want and press **Enter**. If another service is running, check the service ID in the confirmation. Press **s** for [Stop & switch](walkthroughs/startup.md#a47), or **Esc** to leave it alone. The same choice appears after saving a new profile.
3. If GoSync reports another window or active transfers, close that window or finish those transfers, then reopen the list. For a service run by Docker, a login manager or a foreground process, stop it through its owner first. A service from an older release may need a restart with the current version.

The new default takes effect after a successful connection. Switching preserves both profiles, their files and their histories. Use a separate folder for each profile. Login items keep their existing settings. Reopen an already running tray to pick up the new default.

**Finished downloads stay put.** When you switch Cascade profiles in the same group on this computer, GoSync checks the saved download IDs before accepting offers from the origin or a relay. If a file already finished, changing the inbox or receiving mode won’t fetch it again. New downloads and missed jobs can still arrive. Starting the same download again yourself creates a new job.

To see the original transfer, share its copy or confirm delivery from that device ID, reopen the profile that received it. The new profile keeps its own history and permissions. If it had a partial copy that another profile finished, GoSync pauses it. Resume only if you want another copy.

The picker lists Solo and Cascade profiles saved by GoSync. Folder Sync keeps its separate setup and start controls. An explicit terminal default takes precedence over a saved workspace when you type `gosync` interactively. Use `gosync --config FILE` to start that workspace. Scripts can still use `gosync peer select --profile DIR` or `gosync peer select --config FILE` for other initialized paths. Stop unwanted hosts using their original supervisor or [peer controls](INSTALLING.md#start-a-peer). Never copy a live identity between devices.

If GoSync reports a saved profile is missing its group, leave the settings and data intact. Restore this device’s original `group` directory from a trusted backup while stopped, or run `gosync --setup` to save a separate profile. GoSync refuses to replace a missing group with a fresh identity.

The separate `gosync --tray --setup` command opens the [native desktop dialog](DESKTOP.md#first-launch). The three-preset wizard runs in the terminal.
