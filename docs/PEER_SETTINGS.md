# Manage receiving settings from a trusted device

[Setup](SETUP.md) · [Select receivers and folders](SETUP.md#one-download-two-destinations) · [Watch a remote change](walkthroughs/receiving.md#d47)

Use this when you want to change how another computer receives files. For ordinary downloads, skip this step. **Ctrl+P** then **→** saves a preferred folder on your own device. **Ctrl+P** then **s** opens **Settings** on the highlighted receiver.

Choose [YOLO](#yolo) if every computer in the group should be able to manage each receiver. For narrower access, use a regular password or invitation group and [give one device a permission](#give-atlas-one-permission).

## YOLO

For a laptop that sends downloads to a server, use **Setup → Cascade → YOLO** on both. Choose **Send only** on the laptop and **Send and receive automatically** on the server. You can still change the server’s inbox from the laptop. The laptop skips incoming copies, prevents remote changes to its settings and stops sharing when its last terminal closes.

### Join with one password

1. On each fresh computer on the same trusted LAN, [run `gosync --yolo`](walkthroughs/startup.md#a45). Enter the same long, unique password privately at each prompt. For a background-only start, run `gosync --service --yolo`. To restrict discovery and peer traffic on a computer with several adapters, add [`--lan-interface NAME`](DOWNLOADS.md#keep-a-private-group-on-one-interface).
2. If you already use another profile, [open `gosync --setup`](walkthroughs/startup.md#a44). Select **2 Cascade → YOLO · password + peer controls** with **Space**. Press **↓** then **Space** for **Password**. Enter the password, press **Enter** to keep it, then choose a role with **Space** and press **Enter** to review. Press **a** to save a separate profile, then choose whether to switch. The CLI also accepts `gosync --yolo --profile NEW_DIR` for a new, separate directory.
3. Open **Ctrl+P**. Check the device names and IDs. A regular **Computers with a shared password** group has separate membership even if the password matches. Every device must choose YOLO. There is no invitation or grant step.

The automatic and manual receiving roles start a service. Closing the terminal leaves it running. On the saved profile, `gosync` reopens the terminal without prompting again. To restart a manually stopped service, use `gosync --service` on that profile. **Protect the profile like the password.** GoSync saves a derived group key in `group/lan.json`. Anyone with that key or password can join and change the settings below.

### Choose or create an inbox

On the laptop, press **Ctrl+P**, highlight the desktop and press **s**. In the desktop app, double-click an online YOLO receiver in **Activity → Peers** to open the same controls in Terminal. Check the receiver ID and select **Default inbox**.

| Task | Keys |
| --- | --- |
| Browse the other computer | **↑↓** move, **Enter** or **→** opens, **←** or **Backspace** goes up, **PgUp/PgDn** changes pages. |
| [Choose an existing folder](walkthroughs/receiving.md#d52) | Highlight a folder and press **Space**, or open it and press **Enter** on **Use this folder**. **u** also reviews the open folder. |
| [Create a new folder](walkthroughs/receiving.md#d53) | Open its parent, press **n**, enter one folder name and press **Enter**. |
| Confirm or cancel | Compare the full paths, scroll if needed, then press **a** to apply or **Esc** to go back. Wait for **Applied** on the intended receiver. |

For example, open **/mnt → Media**, highlight **Movies** and press **Space**. You can choose **Movies** even when it already contains subfolders. Check that the review says `/mnt/Media/Movies` before pressing **a**. If a location is marked **Browse only**, open a dedicated folder the receiving account owns and can write to. GoSync keeps the permission and storage checks in place.

The desktop uses its new default for future local downloads and incoming copies from **all** senders that use the inbox. Existing files and active jobs stay in place. To change only where your laptop sends files, press **Ctrl+P**, highlight the desktop and press **→** to choose an approved destination.

### What the group can change

- **Receiving mode** can be automatic, manual or off. Off skips new offers. Other members can turn receiving back on for a service. Only a local user can switch from a **Send only** terminal to a receiving profile.
- **Default inbox** shows eligible folders under the receiver’s home, mounted storage and configured download locations. Members see folder names, paths and available space. They can choose a suitable writable folder, create one new inbox directory or select a locally approved alternative.
- **Destination labels** on locally configured destinations can be renamed. The underlying directory stays in place. Sender-specific access still requires a separate owner grant. Service-managed mappings stay under local control.

The picker omits files, hidden folders, symbolic links, private GoSync state and protected locations. It cannot read file contents, delete existing files, run commands or change passwords, startup, network settings or system permissions. The receiver rechecks the folder and settings when you apply. If someone else made a change, refresh and review again.

### Leave a YOLO group

Stop the YOLO peer with `gosync peer stop` on the selected profile, or use `gosync peer stop --profile DIR` for a specific one. [Choose a different profile](SETUP.md#existing-profiles-and-recovery) before launching again. Changing the default alone can leave the old service running. Check `gosync --status --profile DIR`.

`gosync peer admin list` shows shared group access. Revoking a device grant cannot remove password-based access. To exclude a former member, stop the old services and create separate YOLO profiles with a new password on the remaining computers. Keep the old profiles stopped. Use individual grants below if you need to revoke one device independently.

## Give Atlas one permission

For example, Mini’s owner wants Atlas to switch Mini between automatic receiving and approval. In a regular Named LAN or invitation group, Atlas needs one grant from Mini. Sending a file or joining that group grants no settings access.

1. Connect the two devices directly using a [private Cascade group](SETUP.md#cascade). Mini must be a running standalone receiving service. Atlas can be a send-only terminal or a service. Use matching builds. Open LAN, Solo, relay-only paths and managed Folder Sync hosts cannot serve these remote edits.
2. On Atlas, run `gosync --status --json` and find `downloads.device.id`. Compare all 32 hexadecimal characters with the highlighted device ID in Mini’s **Peers** screen. Verify the receiver ID in the other direction too. A device name or abbreviated ID is insufficient.
3. On **Mini**, replace the example placeholders with the verified full IDs. These commands use the active profile. Append `--profile DIR` for a specific standalone service. [See the owner commands](walkthroughs/receiving.md#d45).

   ```sh
   ADMIN='full-device-id-of-Atlas'
   gosync peer admin list
   gosync peer admin grant "$ADMIN" --read-only
   ```

4. On Atlas, open **Ctrl+P** or **F2 → 3 Peers**, highlight Mini and press **s**. This grant allows reading the receiving mode only. To allow changes, run the following command on Mini.

   ```sh
   gosync peer admin grant "$ADMIN" --mode
   ```

5. On Atlas press **r** to refresh, highlight **Receiving mode**, press **Enter** and choose **automatic**, **manual** or **off**. Press **Enter** to compare the current value with your draft. **Esc** backs out. **a** applies one edit. Wait for **Applied on Mini**. Turning receiving off skips new offers. The settings connection stays available.

Every `grant` **replaces** the previous grant for that administrator. All grants include reading the mode. A second grant with `--mode` replaces any earlier inbox, rename and sender options unless you include those again. Review `gosync peer admin list` after each change. These commands never start a peer.

## Delegate a folder choice

First [approve an inbox locally](walkthroughs/receiving.md#d46) on Mini. Pick an existing, writable, dedicated directory separate from named destinations, other choices, synced folders and private state. The following example assumes `$HOME/Work` already exists on Mini.

```sh
gosync peer admin inbox-add Work "$HOME/Work"
gosync peer admin list
gosync destinations list
```

Copy the inbox ID from the first list. The second list shows named destinations and their own IDs. For a new destination, [grant a sender access locally](DOWNLOADS.md#approve-a-location-once). Grant only the operations Atlas should perform.

```sh
BOX='approved-Work-inbox-id'
gosync peer admin grant "$ADMIN" --inbox "$BOX"
```

Atlas now sees **Default inbox** and can [select Work](walkthroughs/receiving.md#d48). The service rechecks the folder and its disk identity before accepting it. This changes the default for future local downloads and incoming copies on Mini. Existing files and active jobs stay in place. An inbox is a general default for allowed incoming work. Use a named destination for sender-specific access.

### More permissions

| Owner flag | What Atlas can do |
| --- | --- |
| `--read-only` | Read the mode only. Use this flag alone. |
| `--mode` | Change the receiving mode for future offers. |
| `--inbox INBOX_ID` | Select this approved alternative by label. Repeat to offer several. |
| `--rename DESTINATION_ID` | [Rename the displayed label](walkthroughs/receiving.md#d49) on one local destination. The directory stays in place. Senders may need to reselect the label. |
| `--access DESTINATION_ID=SENDER_ID` | [Allow or revoke](walkthroughs/receiving.md#d50) only this sender on only this destination. The sender must be a different device from Atlas and Mini. |

For example, to let Atlas change the mode, choose Work, rename Series and change only Studio’s access to Series, run on Mini

```sh
DEST='destination-id-of-Series-on-Mini'
SENDER='full-device-id-of-Studio'
gosync peer admin grant "$ADMIN" --mode --inbox "$BOX" \
  --rename "$DEST" --access "$DEST=$SENDER"
```

Repeat `--rename` and `--access` only for additional approved entries. With individual grants alone, Atlas cannot grant itself folder access, add remote paths, browse storage, create another administrator, run commands, or change identities, credentials, trust, network or startup settings. The settings protocol returns approved labels, opaque IDs and delegated permissions. Local filesystem paths stay on the receiver. The separate delivery menu retains its optional owner-controlled folder hint.

Container or service configuration owns folders declared through `GOSYNC_DESTINATIONS`. Change those mappings and grants on the host. A settings grant cannot override them. For Docker, run local owner commands inside the receiving container against the mounted profile. Keep the same private identity and profile when recreating it.

## Check the result

| Message | What to do |
| --- | --- |
| **Applied on Mini** | The receiver authenticated the change and returned the updated value and a new revision. |
| **Settings changed** | Another edit or a restart invalidated this draft. Press **r**, inspect the latest state and [review again](walkthroughs/receiving.md#d51). |
| **Access refused** | Check the exact receiver and group. Use YOLO on both computers or have the owner check the administrator ID and grant. |
| **Rejected** or **Unavailable** | Check the local directory, permissions, sender or label. Restore a missing mount before selecting it. |
| **Offline** | Reconnect the direct peer and press **r**. Edits are never queued for later delivery. |
| **Result unknown** | A reply may have been lost after the write. Read the current value before deciding whether to retry. |
| **Unsupported** | Use the local controls or update the receiver. Older peers may still transfer files. |

## Recover locally

For YOLO, [leave the group](#leave-a-yolo-group) first. For an individual grant on Mini, revoke remote authority and restore only the settings you want to change. To pause new offers while checking the current policy, use

```sh
gosync peer admin revoke "$ADMIN"
gosync destinations mode off
gosync destinations list
gosync peer admin list
```

Revocation blocks future edits, including an open draft. It leaves applied settings and files intact. Use **F2 → 4 Settings** on Mini or the local commands below as needed. Set `ORIGINAL_INBOX` to a verified local path before using it.

```sh
gosync destinations default "$ORIGINAL_INBOX"
gosync peer admin inbox-remove "$BOX"
gosync destinations mode manual
```

Removing an inbox choice withdraws it from grants. It leaves the directory and any active default untouched. Use `gosync destinations rename "$DEST" Series` or `gosync destinations revoke "$DEST" --sender "$SENDER"` to undo a specific label or sender change. Recheck the lists before resuming automatic receiving.
