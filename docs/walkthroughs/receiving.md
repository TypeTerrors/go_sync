# Receive files and choose destinations

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

- [Receive automatically in your chosen inbox](#d04)
- [Turn off receiving and keep downloading](#d07)
- [Add a destination with the folder picker](#d08)
- [Add a private location in Ubuntu Settings](#d09-ubuntu)
- [Rename a destination](#d11)
- [Allow a sender and show a folder hint](#d12)
- [Choose where one receiver will save a copy](#d14)

<a id="d04"></a>

## Receive automatically in your chosen inbox

[Play 18 s GIF](../media/walkthroughs/d04.gif) · [Full-size still](../media/walkthroughs/d04.png)

On the receiver, open **F2 → 4 Settings**. Both devices are paired.

[![Receive automatically in your chosen inbox](../media/walkthroughs/d04.png)](../media/walkthroughs/d04.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open the settings for incoming downloads.
3. **d** · Choose a default inbox for future downloads.
4. **Enter** · Use the highlighted Cinema folder.
5. **Reopen** · Studio received chunks while its terminal was closed.
6. **Ready** · Wait for verification on both devices.
7. **Esc** · Leave the search field to use shortcuts.
8. **f** · Read the finished file path under Save to.

Studio received the file without a prompt. Both SHA-256 checks match.

<a id="d07"></a>

## Turn off receiving and keep downloading

[Play 20 s GIF](../media/walkthroughs/d07.gif) · [Full-size still](../media/walkthroughs/d07.png)

On the receiver, open **F2 → 4 Settings**. Both devices are paired.

[![Turn off receiving and keep downloading](../media/walkthroughs/d07.png)](../media/walkthroughs/d07.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open the settings for incoming downloads.
3. **m** · Open the policy menu.
4. **↑** · Highlight Off.
5. **Enter** · Stop accepting new downloads on this device.
6. **Reopen** · Atlas started a job. Studio has no new copy.
7. **Paste** · Paste a different URL on Studio.
8. **Enter** · Start a local download while receiving is off.
9. **Ready** · Studio can still send its own download to Atlas.

Studio skipped the incoming job and completed its own. Atlas received Studio’s copy.

<a id="d08"></a>

## Add a destination with the folder picker

[Play 14 s GIF](../media/walkthroughs/d08.gif) · [Full-size still](../media/walkthroughs/d08.png)

On the receiver, open **F2 → 4 Settings**. Both devices are paired.

[![Add a destination with the folder picker](../media/walkthroughs/d08.png)](../media/walkthroughs/d08.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open the settings for incoming downloads.
3. **a** · Start adding a named location.
4. **Enter** · Choose the highlighted directory.
5. **Type** · Give it a short name for senders to recognize.
6. **Enter** · Save the location. It starts out private.

Studio now has a private Media entry. Select it and press Enter to allow a sender.

<a id="d09-ubuntu"></a>

## Add a private location in Ubuntu Settings

[Play 16 s GIF](../media/walkthroughs/d09-ubuntu.gif) · [Full-size still](../media/walkthroughs/d09-ubuntu.png)

Start with the peer running. Open Settings from the tray.

[![Add a private location in Ubuntu Settings](../media/walkthroughs/d09-ubuntu.png)](../media/walkthroughs/d09-ubuntu.gif)

1. **Settings** · Choose Download Destinations on the receiving device.
2. **Select** · Highlight Add a destination.
3. **Enter** · Browse to an existing folder on this computer.
4. **Ctrl+L** · You can also paste the full local folder path here.
5. **Enter** · The folder stays private until you grant access.
6. **Type** · Use a label the sender can recognize. Confirm with Enter.
7. **Saved** · Check Media and its count of allowed senders.

Media is saved locally. No sender has access yet.

<a id="d11"></a>

## Rename a destination

[Play 16 s GIF](../media/walkthroughs/d11.gif) · [Full-size still](../media/walkthroughs/d11.png)

On the receiver, open **F2 → 4 Settings**. Both devices are paired.

[![Rename a destination](../media/walkthroughs/d11.png)](../media/walkthroughs/d11.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open the settings for incoming downloads.
3. **↓** · Select Media.
4. **n** · Edit the label for the selected location.
5. **Ctrl+U** · Clear the old label.
6. **Type** · Enter the new label.
7. **Enter** · Save the name and check the path below.

The name changed to Films. The folder and its ID are unchanged.

<a id="d12"></a>

## Allow a sender and show a folder hint

[Play 16 s GIF](../media/walkthroughs/d12.gif) · [Full-size still](../media/walkthroughs/d12.png)

On the receiver, open **F2 → 4 Settings**. Both devices are paired.

[![Allow a sender and show a folder hint](../media/walkthroughs/d12.png)](../media/walkthroughs/d12.gif)

1. **Settings** · Check the device name and the current receiving policy.
2. **d** · Open the settings for incoming downloads.
3. **↓** · Select Media.
4. **Enter** · Review trusted senders by name and device ID.
5. **Space** · Allow Atlas to request this destination.
6. **Esc** · Return to Media. Its path is still private.
7. **p** · Optionally share a short folder hint with allowed senders.

Only Atlas has permission. Press p again to hide the hint.

<a id="d14"></a>

## Choose where one receiver will save a copy

[Play 22 s GIF](../media/walkthroughs/d14.gif) · [Full-size still](../media/walkthroughs/d14.png)

Studio has shared Media with Atlas. The other devices keep their own defaults.

[![Choose where one receiver will save a copy](../media/walkthroughs/d14.png)](../media/walkthroughs/d14.gif)

1. **Select** · Highlight a title in the search results.
2. **u** · Open Receivers. Leave All eligible devices checked.
3. **↓** · Highlight Studio without changing who receives a copy.
4. **→** · See the locations Studio has approved for Atlas.
5. **↓** · Highlight Media. No remote filesystem is exposed.
6. **Enter** · Use this choice for the selected receiver.
7. **Enter** · Keep the receiver list and return to results.
8. **d** · Review the destination before starting.
9. **Enter** · Start the job after Studio confirms the location.
10. **Ready** · Both devices have finished checking their files.

Studio staged the file in its inbox, then moved the verified copy to Media.
