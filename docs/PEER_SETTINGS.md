# Manage receiving settings from a trusted device

[Setup](SETUP.md) · [Select receivers and folders](SETUP.md#one-download-two-destinations) · [Watch a remote change](walkthroughs/receiving.md#d47)

Use this when you want to change how another computer receives files. For ordinary downloads, skip this step. **Ctrl+P** then **→** saves a preferred folder on your own device. **Ctrl+P** then **s** opens **Settings** on the highlighted receiver.

For example, Mini’s owner wants Atlas to switch Mini between automatic receiving and approval. Atlas needs one grant from Mini. Neither sending a file, sharing a network phrase, nor receiving an invitation creates a settings grant.

## Give Atlas one permission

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

Repeat `--rename` and `--access` only for additional approved entries. Atlas cannot grant itself folder access, add remote paths, browse storage, create another administrator, run commands, or change identities, credentials, trust, network or startup settings. The settings protocol returns approved labels, opaque IDs and delegated permissions. Local filesystem paths stay on the receiver. The separate delivery menu retains its optional owner-controlled folder hint.

Container or service configuration owns folders declared through `GOSYNC_DESTINATIONS`. Change those mappings and grants on the host. A settings grant cannot override them. For Docker, run local owner commands inside the receiving container against the mounted profile. Keep the same private identity and profile when recreating it.

## Check the result

| Message | What to do |
| --- | --- |
| **Applied on Mini** | The receiver authenticated the change and returned the updated value and a new revision. |
| **Settings changed** | Another edit or a restart invalidated this draft. Press **r**, inspect the latest state and [review again](walkthroughs/receiving.md#d51). |
| **Access refused** | Have the owner check the exact receiver, administrator ID and grant. Send permission alone is insufficient. |
| **Rejected** or **Unavailable** | Check the local directory, permissions, sender or label. Restore a missing mount before selecting it. |
| **Offline** | Reconnect the direct peer and press **r**. Edits are never queued for later delivery. |
| **Result unknown** | A reply may have been lost after the write. Read the current value before deciding whether to retry. |
| **Unsupported** | Use the local controls or update the receiver. Older peers may still transfer files. |

## Recover locally

On Mini, revoke remote authority first. Restore only the settings you want to change. To pause new offers while checking the current policy, use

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
