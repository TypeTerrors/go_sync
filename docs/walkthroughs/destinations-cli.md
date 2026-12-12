# Shell commands for receiver storage

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

These examples use Bash in disposable Linux home directories. Replace the sample IDs, paths and URLs with your own. Confirm the active profile and the full ID before changing a job. Examples with `jq` use it to select fields from GoSync’s JSON output.

- [Change the receive mode from the shell](#f36)
- [Set a new inbox for future downloads](#f37)
- [Add a location for one sender](#f38)
- [Rename a destination by ID](#f39)
- [Allow a sender from the shell](#f40)
- [Revoke a specific grant from the shell](#f41)
- [Choose whether to share a short folder hint](#f42)
- [Read a receiver’s approved locations](#f43)
- [Save a receiver preference from the shell](#f44)
- [Reset a saved receiver preference](#f45)
- [Remove a destination and keep the files](#f83)

<a id="f36"></a>

## Change the receive mode from the shell

[Play 12 s GIF](../media/walkthroughs/f36.gif) · [Full-size still](../media/walkthroughs/f36.png)

Run on the receiver. Check the identity of a sender before granting permission.

[![Change the receive mode from the shell](../media/walkthroughs/f36.png)](../media/walkthroughs/f36.gif)

1. **Run** · Check the profile name, mode and default inbox.

   ```sh
   gosync destinations list
   ```

2. **Run** · Hold new offers for review.

   ```sh
   gosync destinations mode manual
   ```

3. **Run** · Ignore new offers while keeping current jobs.

   ```sh
   gosync destinations mode off
   ```

4. **Run** · Return to automatic receipt.

   ```sh
   gosync destinations mode automatic
   ```


Studio can receive downloads unattended again. Existing files did not move.

<a id="f37"></a>

## Set a new inbox for future downloads

[Play 12 s GIF](../media/walkthroughs/f37.gif) · [Full-size still](../media/walkthroughs/f37.png)

Run on the receiver. Check the identity of a sender before granting permission.

[![Set a new inbox for future downloads](../media/walkthroughs/f37.png)](../media/walkthroughs/f37.gif)

1. **Run** · Check the profile name, mode and default inbox.

   ```sh
   gosync destinations list
   ```

2. **Run** · Create a dedicated private inbox.

   ```sh
   mkdir ~/Archive
   ```

3. **Run** · Save the location for future incoming downloads.

   ```sh
   gosync destinations default ~/Archive
   ```

4. **Run** · Inspect a new file started on Atlas.

   ```sh
   gosync downloads list
   ```


The next automatic download was published in Archive without an approval prompt.

<a id="f38"></a>

## Add a location for one sender

[Play 12 s GIF](../media/walkthroughs/f38.gif) · [Full-size still](../media/walkthroughs/f38.png)

Run on the receiver. Check the identity of a sender before granting permission.

[![Add a location for one sender](../media/walkthroughs/f38.png)](../media/walkthroughs/f38.gif)

1. **Run** · Check the profile name, mode and default inbox.

   ```sh
   gosync destinations list
   ```

2. **Run** · Find the full device ID for Atlas on this network.

   ```sh
   gosync downloads list
   ```

3. **ID** · Verify the identity and copy the sender ID.

   ```sh
   sender=be373e389371772a0b6fbe2403c32472
   ```

4. **Run** · Prepare the local folder.

   ```sh
   mkdir ~/Archive
   ```

5. **Run** · Add the label Media and authorize Atlas.

   ```sh
   gosync destinations add Media ~/Archive --sender "$sender"
   ```


Atlas can request Media. No folder hint is shared.

<a id="f39"></a>

## Rename a destination by ID

[Play 12 s GIF](../media/walkthroughs/f39.gif) · [Full-size still](../media/walkthroughs/f39.png)

Run on the receiver. Check the identity of a sender before granting permission.

[![Rename a destination by ID](../media/walkthroughs/f39.png)](../media/walkthroughs/f39.gif)

1. **Run** · Check the profile name, mode and default inbox.

   ```sh
   gosync destinations list
   ```

2. **ID** · Copy Media’s full local destination ID.

   ```sh
   loc=f4fa8a0d8e06edc36e13e832ae02356f
   ```

3. **Run** · Change only the display name.

   ```sh
   gosync destinations rename "$loc" Films
   ```

4. **Run** · Verify that the entry still points to Archive.

   ```sh
   gosync destinations list
   ```


Films has the same destination ID and local directory as Media.

<a id="f40"></a>

## Allow a sender from the shell

[Play 12 s GIF](../media/walkthroughs/f40.gif) · [Full-size still](../media/walkthroughs/f40.png)

Run on the receiver. Check the identity of a sender before granting permission.

[![Allow a sender from the shell](../media/walkthroughs/f40.png)](../media/walkthroughs/f40.gif)

1. **Run** · Check the profile name, mode and default inbox.

   ```sh
   gosync destinations list
   ```

2. **Run** · Find the full device ID for Atlas on this network.

   ```sh
   gosync downloads list
   ```

3. **ID** · Verify the identity and copy the sender ID.

   ```sh
   sender=d57ef4a01f52cb800391458bf2804953
   ```

4. **ID** · Copy Media’s full local destination ID.

   ```sh
   loc=d2cbb5577186bf84a99426b3ad5d8d3c
   ```

5. **Run** · Grant this sender access to the selected location.

   ```sh
   gosync destinations allow "$loc" --sender "$sender"
   ```


Atlas can now select Media for new copies.

<a id="f41"></a>

## Revoke a specific grant from the shell

[Play 12 s GIF](../media/walkthroughs/f41.gif) · [Full-size still](../media/walkthroughs/f41.png)

Run on the receiver. Check the identity of a sender before granting permission.

[![Revoke a specific grant from the shell](../media/walkthroughs/f41.png)](../media/walkthroughs/f41.gif)

1. **Run** · Check the profile name, mode and default inbox.

   ```sh
   gosync destinations list
   ```

2. **Run** · Find the full device ID for Atlas on this network.

   ```sh
   gosync downloads list
   ```

3. **ID** · Verify the identity and copy the sender ID.

   ```sh
   sender=e881f6ee8b22ba97d1510b82ef6ce507
   ```

4. **ID** · Copy Media’s full local destination ID.

   ```sh
   loc=4580aec1320a1f3e0262d4fcbc819023
   ```

5. **Run** · Withdraw the sender’s permission to request Media.

   ```sh
   gosync destinations revoke "$loc" --sender "$sender"
   ```


The sender no longer sees Media. The directory remains on Studio.

<a id="f42"></a>

## Choose whether to share a short folder hint

[Play 14 s GIF](../media/walkthroughs/f42.gif) · [Full-size still](../media/walkthroughs/f42.png)

Run on the receiver. Check the identity of a sender before granting permission.

[![Choose whether to share a short folder hint](../media/walkthroughs/f42.png)](../media/walkthroughs/f42.gif)

1. **Run** · Check the profile name, mode and default inbox.

   ```sh
   gosync destinations list
   ```

2. **ID** · Copy Media’s full local destination ID.

   ```sh
   loc=5f70ad0422148c7c6f28294f82983c78
   ```

3. **Run** · Share only the last folder name with authorized senders.

   ```sh
   gosync destinations display "$loc" --show-path=true
   ```

4. **Run** · Atlas can now see the hint Archive beside Media.

   ```sh
   gosync destinations list --peer 27da364e05a2704d6902469a4b495bd4
   ```

5. **Run** · Stop sharing the hint from Studio.

   ```sh
   gosync destinations display "$loc" --show-path=false
   ```

6. **Run** · Read the label again. The new response omits Archive.

   ```sh
   gosync destinations list --peer 27da364e05a2704d6902469a4b495bd4
   ```


The folder hint disappeared. The sender still has access by label.

<a id="f43"></a>

## Read a receiver’s approved locations

[Play 12 s GIF](../media/walkthroughs/f43.gif) · [Full-size still](../media/walkthroughs/f43.png)

Run on Atlas. Studio is a directly connected paired device that has granted access to Media.

[![Read a receiver’s approved locations](../media/walkthroughs/f43.png)](../media/walkthroughs/f43.gif)

1. **Run** · Identify the receiving device in the peer list.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use Studio’s full ID.

   ```sh
   peer=01c0d7bd86be5e1d780186181fcfbdd5
   ```

3. **Run** · Read Media’s location ID and revision.

   ```sh
   gosync destinations list --peer "$peer"
   ```

4. **Run** · Check that this location is currently available.

   ```sh
   gosync destinations list --peer "$peer" | jq ".entries[].available"
   ```


Atlas saw only approved entries and an inbox option. The private local path stayed on Studio.

<a id="f44"></a>

## Save a receiver preference from the shell

[Play 14 s GIF](../media/walkthroughs/f44.gif) · [Full-size still](../media/walkthroughs/f44.png)

Run on Atlas. Studio is a directly connected paired device that has granted access to Media.

[![Save a receiver preference from the shell](../media/walkthroughs/f44.png)](../media/walkthroughs/f44.gif)

1. **Run** · Identify the receiving device in the peer list.

   ```sh
   gosync downloads list
   ```

2. **ID** · Use Studio’s device ID from the peer list.

   ```sh
   peer=1027e8498c0072c828291105e02e4461
   ```

3. **Run** · Read the approved labels and current revision.

   ```sh
   gosync destinations list --peer "$peer"
   ```

4. **ID** · Combine Media’s destination ID and revision as ID@REVISION.

   ```sh
   ref=d113cb6142b2c78667aa18d18100d1fd@1
   ```

5. **Run** · Save this preference for future downloads from Atlas.

   ```sh
   gosync destinations remember "$peer" "$ref"
   ```

6. **Run** · Inspect the next completed download on Studio.

   ```sh
   gosync downloads list
   ```


The next download arrived automatically in Archive on Studio.

<a id="f45"></a>

## Reset a saved receiver preference

[Play 12 s GIF](../media/walkthroughs/f45.gif) · [Full-size still](../media/walkthroughs/f45.png)

Run on Atlas. Studio is a directly connected paired device that has granted access to Media.

[![Reset a saved receiver preference](../media/walkthroughs/f45.png)](../media/walkthroughs/f45.gif)

1. **Run** · Identify the receiving device in the peer list.

   ```sh
   gosync downloads list
   ```

2. **ID** · Set the receiver ID you want to reset.

   ```sh
   peer=28ef0d8053b5421d566056c66d7c72b8
   ```

3. **Run** · Review the remembered folder on the source.

   ```sh
   gosync destinations list
   ```

4. **Run** · Clear the remembered choice for this device.

   ```sh
   gosync destinations reset "$peer"
   ```

5. **Run** · Inspect the next completed download on Studio.

   ```sh
   gosync downloads list
   ```


The next download arrived automatically in GoSync on Studio.

<a id="f83"></a>

## Remove a destination and keep the files

[Play 12 s GIF](../media/walkthroughs/f83.gif) · [Full-size still](../media/walkthroughs/f83.png)

Run on the receiver. Check the identity of a sender before granting permission.

[![Remove a destination and keep the files](../media/walkthroughs/f83.png)](../media/walkthroughs/f83.gif)

1. **Run** · Check the profile name, mode and default inbox.

   ```sh
   gosync destinations list
   ```

2. **ID** · Copy Media’s full local destination ID.

   ```sh
   loc=bc5aeb871ddb32ecfca1f6edf305dee0
   ```

3. **Run** · Remove this location from the receiver’s list.

   ```sh
   gosync destinations remove "$loc"
   ```

4. **Run** · The list is now empty on Studio.

   ```sh
   gosync destinations list | jq '.entries'
   ```

5. **Run** · Read an existing file in the same directory.

   ```sh
   cat ~/Archive/Notes.txt
   ```


Studio stopped offering Media to Atlas. The original file remained in Archive.
