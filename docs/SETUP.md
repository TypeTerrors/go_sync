# Choose how this computer shares files

[GoSync](../readme.md) · [Watch the wizard](walkthroughs/startup.md#a36) · [Download and receive](DOWNLOADS.md) · [Manage a receiver](PEER_SETTINGS.md)

Run `gosync --setup` in a terminal. It starts on **Solo**. You can compare the three presets, edit a draft and cancel without saving a profile, starting a peer or installing anything at login.

Bare `gosync` still opens Search on a fresh installation. That quick launch uses **Open LAN**, where other reachable GoSync services can receive downloads automatically. Use it only on trusted networks. To keep files on your computer, apply Solo before your first ordinary launch. Existing profiles keep their previous startup behavior.

[![The terminal wizard previews sends to a NAS, a second receiver and a default inbox](media/walkthroughs/a36.png)](media/walkthroughs/a36.gif)

## Use the wizard

1. Compare the diagrams with **← Previous** and **→ Next**, **Tab** and **Shift+Tab**, or **1**, **2**, **3**. The right side illustrates an example. It makes no connections.
2. Use **↑↓** or **j/k** to highlight a choice. **Space** or **e** cycles an option or opens the editor. **Ctrl+U** clears a text field. **Enter** keeps an edit and **Esc** discards it.
3. Press **Enter** outside an editor to review the whole draft. Use **↑↓** to scroll. **Esc** or **Backspace** returns to the choices. **q** or **Ctrl+C** cancels from review.
4. Press **a** on the summary to apply. Check the result before closing. Setup never installs a system service or login item.

A 96 × 28 terminal shows the full layout. The minimum is 72 × 20. Press **m** to pause or resume animation. For a static preview from the beginning, run `GOSYNC_REDUCED_MOTION=1 gosync --setup`. **F1** in the main app still opens the read-only tour.

## Solo

Choose **Solo**, keep `~/Downloads/GoSync` or edit **Save to**, then **Enter** and **a**. [Watch the local-only setup](walkthroughs/startup.md#a11). Search opens after the first setup. Paste a magnet link or info hash and press **Enter**. For search results use **d**.

GoSync peer discovery, receiving and sharing are off for this profile. Search providers and the torrent client still use the network. Removing a file removes your local copy. Keep an independent backup of anything important.

## Cascade

The **origin** is the device that starts this download. Each service can also originate its own download. Receivers can relay verified chunks while the file is arriving. Only verified completed copies appear in the chosen destination. They stay independent after delivery.

| On this device | Choose **This device** | After applying on a fresh profile |
| --- | --- | --- |
| Laptop used to download | **Send only** | Search opens. This session sends new downloads and skips incoming jobs. It offers an exit check before the last terminal closes. |
| Always-on receiver | **Receive automatically** | A service starts. The terminal attaches to it. Closing the terminal leaves the service running. |
| Receiver needing approval | **Ask before receiving** | A service starts and waits for approval of new offers. Keep someone available to answer. |

Choose the same trust method on the participating computers. You can start either end first.

- **Named LAN** is the simplest private option. Enter a strong random phrase on each device. Anyone with it can join the group. Avoid the Wi-Fi name or a nickname. Input is masked and the profile stores a derived key. Protect the profile like a password. [Watch the receiving side](walkthroughs/startup.md#a40). For a headless receiver use `gosync --service --network -`. For multiple network adapters see [interface selection](DOWNLOADS.md#keep-a-private-group-on-one-interface).
- **Create a group** issues individual identities. Choose **Join a group** on each additional device with its own invitation directory. [Create and deliver an invitation](DOWNLOADS.md#invitation-only-groups) privately. A peer’s name is for display. Check the full device ID when granting access.

On an existing private service, `gosync` opens its terminal and uses its receiving policy. On a stopped receiver, use `gosync --service` to start the service for the selected profile again. For always-on Linux hosts see [Docker bind mounts](DOCKER.md). For optional login behavior see [desktop settings](DESKTOP.md).

### One download, two destinations

Leave the receiver list alone for automatic delivery to eligible services. Each has a default inbox. To send to specific folders, the receiver first [approves its own labels](DOWNLOADS.md#approve-a-location-once) for the origin.

1. On the origin, highlight a search result and press **u**. For a pasted link, use **Ctrl+P**, then **u** before submitting the link.
2. [Choose receivers](walkthroughs/receiving.md#d43) with **Space**. The first press on Mini selects only Mini. Move to Studio and press **Space** to include both. Future peers are excluded. Select **All eligible devices** explicitly to go back to automatic delivery.
3. Highlight Mini and press **→**. Choose **Movies** and press **Enter**. Highlight Studio, press **→**, choose **Series** and press **Enter**. These labels come from each receiver. The folder picker leaves the receiver set unchanged.
4. Press **Enter** to keep the selection for this submission. Press **d** on the result, or submit the link. [Check the review rows](walkthroughs/receiving.md#d44) against the receiver IDs. **Esc** goes back. **Enter** starts the job.

| Receiver | Final folder for this job | If both offer Movies |
| --- | --- | --- |
| Mini | Movies | This choice uses Mini’s own approval and folder. |
| Studio | Series | Studio’s Movies stays untouched. |

A label never identifies a folder on its own. An explicit named choice needs an online, direct receiver and a current grant. A missing or changed choice can block the job at **Needs destination**. Use **u** on the blocked transfer, pick a valid folder or deliberately choose **Default inbox**, and review again. A selected device with only its default inbox can catch up when it comes online. A late unselected device gets nothing from a restricted job.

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

**F2 → 4 Settings → Setup wizard** [saves a separate profile](walkthroughs/startup.md#a39). It leaves the active terminal and service running as before. `gosync --setup` also saves separately if a profile exists. Use a dedicated folder and the command shown after saving. Use `gosync --status` to check the active host. Starting a second service can require a separate port.

To change your default deliberately, run `gosync peer select --profile DIR` for a downloads profile or `gosync peer select --config FILE` for a Folder Sync workspace. Select your previous path again to switch back. Already-running processes keep their own jobs. Stop unwanted hosts using their original supervisor or [peer controls](INSTALLING.md#start-a-peer). Never copy a live identity between devices.

If GoSync reports a saved profile is missing its group, leave the settings and data intact. Restore this device’s original `group` directory from a trusted backup while stopped, or run `gosync --setup` to save a separate profile. GoSync refuses to replace a missing group with a fresh identity.

The separate `gosync --tray --setup` command opens the [native desktop dialog](DESKTOP.md#first-launch). The three-preset wizard runs in the terminal.
