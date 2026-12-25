# Download and mirror with GoSync

[Install and start](INSTALLING.md) · [Receiving](#receiving-and-final-locations) · [Shortcuts](#keyboard-guide) · [Shell examples](#background-operation-and-scripting) · [Troubleshooting](#troubleshooting)

## Start here

### Download on this computer

Run [`gosync`](walkthroughs/startup.md#a32) in a terminal. Use `./gosync` for a local build. Search opens immediately. Paste a magnet link or info hash and press **Enter**, or type a title, press **Enter** and press **d** on a result. Press **f** to see the files. A fresh profile saves them in `~/Downloads/GoSync`.

**Open LAN** can share new downloads automatically. Use it only if you trust every connected LAN. To choose first, run [`gosync --setup`](SETUP.md) before the first normal launch. Leave **Solo** selected for local downloads, choose **Cascade** for independent copies, or **Folder Sync** for ongoing changes. Cascade offers Open LAN first. Select a shared password or individual invitations for a private group. Review with **Enter** and apply with **a**. If you already have a profile, press **Enter** on the saved screen to make the new Solo or Cascade setup your default.

Press [**F1**](walkthroughs/startup.md#a30) for an optional diagram of each workflow. Use **1–4** inside the tour to jump between downloads, copies, [project sync](PROJECTS.md) and [backup](RECOVERY.md). **Esc** returns to what you were doing.

### Keep another copy

On the second computer, run [`gosync --service`](walkthroughs/startup.md#a06) or start the [Linux container](DOCKER.md). Start either computer first. A receiver can [join during a download](walkthroughs/startup.md#a31). Your **origin** is the computer that started this download. It uses the original link. The service can receive and relay verified chunks right away. [See both copies of one torrent](walkthroughs/startup.md#a33).

**Ctrl+P** opens Peers from Search. Each receiving computer uses its own download folder automatically. GoSync calls this folder **Default inbox**. For a different final folder, select a receiver, press **→**, choose an [approved folder](walkthroughs/receiving.md#d41) and press **Enter**. Press **u** in Peers to restrict the next download to specific devices. In Downloads press **Esc**, then **3** for the transfer tree and [check delivery](#when-can-i-close-the-laptop).

**Send only** means your laptop skips downloads from other devices. **Connected to service** means a persistent service is already running and the terminal uses its receiving policy. Closing the terminal leaves that service running. [Check the roles](walkthroughs/startup.md#a29).

On a receiver, open **Search & Download…** from the tray or run `gosync` to start a download there. The other services receive that file, too. Press **F2** to open the menu, even while typing. On a Mac, use **Fn + F2** if F2 controls brightness. Use **↑↓** to choose, **Enter** to open and **Esc** to go back.

**Actions** change with the selection. Highlight a result and [choose **Download selection**](walkthroughs/transfers.md#c26). In Transfers, the same menu offers controls such as **Pause download** and **Resume download**. Choose **Keyboard shortcuts** to look up the keys for common tasks.

**Settings** always includes search and connection details. Attach to a service for receiving controls. A send-only terminal leaves the service’s saved policy unchanged.

| Choose | What you can do |
| --- | --- |
| [Receiving](walkthroughs/receiving.md#d07) | On a service choose Automatic, Manual or Off for incoming jobs. |
| [Destinations](walkthroughs/receiving.md#d04) | On a service set the inbox and approve named folders. |
| [Search sources](walkthroughs/transfers.md#c24) | Select providers with **Space** and save with **Enter**. |
| [Connection details](walkthroughs/transfers.md#c23) | Check your network, device identity and running process. Press **p** here to use a saved profile. |
| [Setup wizard](walkthroughs/startup.md#a39) | Save another profile. Use **Enter** to switch to the new Solo or Cascade setup or **Esc** to keep the current one. |
| [p Saved profiles](walkthroughs/startup.md#a41) | Select a saved Solo or Cascade profile, **Enter** to review, then **a** to switch and remember it. |

To change settings on a different machine, open **Ctrl+P**, highlight the receiver and press **s** for **Settings**. [YOLO](PEER_SETTINGS.md#yolo) shares these controls with all members. Regular private groups use [individual grants](PEER_SETTINGS.md#give-atlas-one-permission) from the receiver. Normal downloads require no administrator privileges.

### Start a download

| Input | How to start |
| --- | --- |
| [Search](walkthroughs/search.md#b02) or [browse](walkthroughs/search.md#b01) | Enter a title or leave the input empty and press **Enter**. Highlight a result, press **Enter** to inspect it, then **d** to start. **D** lets you pick a local folder. |
| [Magnet](walkthroughs/search.md#b15) or [bare info hash](walkthroughs/search.md#b16) | Paste it and press **Enter**. Press **f** to see names, sizes and progress once a swarm peer supplies the metadata. No external client or torrent file is required. |
| [HTTP(S) file URL](walkthroughs/search.md#b17) | Paste and press **Enter**. For any pasted direct input, **Ctrl+D** lets you [choose the local folder first](walkthroughs/search.md#b18). |
| [Local file](walkthroughs/search.md#b19) | **Ctrl+O** opens the picker. You can also enter an absolute path, `~/…` or a local `file:///` URL. GoSync copies the regular file. |
| [Batch](walkthroughs/search.md#b07) | Mark results with **Space**, then press **d**. Review the batch and press **Enter** to start or **Esc** to back out. |
| [Folder being written by another app](TRANSFER_SESSIONS.md) | Use an [invitation-only service](#invitation-only-groups) or managed workspace. Open **F2 → 2** for Folder Transfers to follow a directory until you finish the session. |

The seven built-in search sources start enabled. [Change sources](#search-sources) with **s**. Pasting a recognized direct input bypasses search. Only use files you have permission to download and share.

If a search title did not end in `.zip` and the torrent resolves to a single ZIP file, GoSync [pauses for review](walkthroughs/search.md#b24) before downloading file data or sharing the job. Press **3**, then **p** to see the filename. For an unexpected archive, press **Esc**, then **c** and **y** to cancel. Confirm on the review screen only if you expected the archive and trust its source. In the CLI, `gosync downloads resume ID --confirm` approves just that job. This check compares filenames. It cannot verify the safety of the contents.

For an unfinished download, [pasting its magnet or hash again](walkthroughs/startup.md#a35) selects the existing transfer. A paused download stays paused until you press **p**. Press **r** to retry a failed download. A different destination requires an explicit change on the original transfer.

## Connect your computers

Fresh profiles [discover nearby peers automatically](walkthroughs/startup.md#a23). Run `gosync --service` on every computer that should receive copies and `gosync` where you start the download. On a trusted LAN that is the entire setup. Two send-only terminals cannot receive from each other.

The [Cascade wizard](SETUP.md#cascade) asks who can participate and how this computer should behave. Keep **Send and receive automatically** for a service, choose **Send only** for a temporary sender or choose **Ask before receiving** for a service that waits for approval. Leave the peer list alone for automatic delivery. **Ctrl+P** or **F2 → 3** shows devices and **F2 → Settings → Connection details** shows how this computer connects.

| Who can participate? | How to start |
| --- | --- |
| Compatible devices on a trusted private LAN | `gosync` on the laptop. `gosync --service` or `gosync --tray` on the receivers. |
| Computers with a shared password | [`gosync --mode=terminal --network -`](walkthroughs/startup.md#a24) on the laptop. `gosync --service --network -` on the receivers. Enter the same strong password at each shared network phrase prompt. |
| Computers that manage one another’s receiving settings | [`gosync --yolo`](walkthroughs/startup.md#a45) on each computer with the same unique password. Each runs a sending and receiving service. |
| Only this computer | [`gosync --setup`](walkthroughs/startup.md#a11) and choose **Solo**, or `gosync --service --local-only`. |
| Individually provisioned devices | [Create or join a group](#invitation-only-groups) before the first regular launch. |

**Open LAN** lets any compatible participant on a reachable private LAN send new downloads and run a service that receives yours. Use it only if you trust every connected network. A computer connected to several LANs can relay between them. GoSync checks that each peer holds the key for its advertised certificate and encrypts each hop. Anyone can generate a new identity or use another computer’s name. The key alone cannot tell you who owns the computer.

**Named LAN** adds proof of the shared phrase. Use a password manager to generate a long, unique secret. A Wi-Fi name, hostname or short nickname is easy to guess. `--network -` hides input in a terminal and accepts one line from a pipe. A literal `--network "phrase"` can appear in shell history and process lists. The profile saves a derived key in `group/lan.json`. Protect this file like the phrase itself. `--name` only changes the device label.

**YOLO** is a separate password group. Members can [browse folder names, choose or create an inbox](walkthroughs/receiving.md#d52), edit local destination labels and set receiving to automatic, manual or off on one another’s computers. Use this option only with people you trust with these controls. Choose YOLO and the same password on each computer. Each can choose its own role in **Setup → Cascade**. A **Send only** terminal can manage a receiver without exposing its own folders.

These groups use mDNS on directly connected private networks. Compatibility depends on the LAN protocol. Devices can run different compatible app versions and use Wi-Fi or Ethernet. Joining Cascade does not turn on Folder Sync.

### Keep a private group on one interface

[Watch how to choose and check the interface](walkthroughs/startup.md#a34)

On a Mac or Linux computer with several networks, `gosync peer interfaces` lists the local interface names and addresses without starting a peer. Pick the interface that faces your other devices. Each computer can use a different name. For example, on a laptop using `en0` and a receiver using `eth0`, run the corresponding command on each.

```sh
# Laptop
gosync --mode=terminal --network - --lan-interface en0

# Receiver
gosync --service --network - --lan-interface eth0
gosync --status
```

Enter the same strong phrase privately. An existing Named LAN profile can omit `--network -`. For YOLO, use `gosync --yolo --lan-interface NAME` on both computers. The service saves the interface name. On restart it selects one address on that interface, preferring private IPv4, then a unique local IPv6 address, then link-local IPv4. Put both peers on the same subnet and address family. Verify **Interface** in `--status`, or `lan_interface` and `lan_address` in `--status --json`.

The selection covers GoSync download discovery and both directions of peer traffic. Internet downloads, torrent traffic and separate folder-sync configurations keep their own network behavior. Without a selection, discovery keeps its normal automatic behavior.

If the interface disappears or its address changes, the scoped host stops. Restore the link and restart, or start the stopped peer with a different `--lan-interface`. To resume automatic discovery on all eligible links, stop the host and remove only the `lan-interface` entry from that profile’s `host-options.json`. Keep `group/lan.json` private and intact. This option requires a Named LAN or YOLO profile and cannot be combined with manual addresses, local-only or invitation-only operation.

### Which files arrive later?

- A [returning laptop](walkthroughs/startup.md#a28) in **Send only** sees its local history. It neither imports other jobs nor automatically offers old completed jobs again. Saved incoming jobs stay dormant until the service runs. Local interruptions wait for you to resume.
- A [known Open LAN service](walkthroughs/receiving.md#d39) can catch up from an online service that still has the file and knew it when accepting that job. Each holder remembers up to 64 authenticated services and expires inactive membership after 30 days. Reusing the device name with a new identity gives no access to the old membership. A holder that observes a service change to Off or send-only drops that membership.
- A [brand-new Open LAN receiver](walkthroughs/receiving.md#d40) can join live jobs. A short discovery window covers fast files for the first 15 seconds after admission. Joining later gives no general access to older files. Existing participants and explicitly selected receivers can reconnect. Catching up on an archived job does not reopen it to new devices.
- Named and invitation networks allow eligible services to catch up on retained shared jobs. Private jobs, selected-device restrictions, manual approval and local Forget choices still apply. Catch-up requires a reachable holder with a usable copy. Leave at least one service online.

**Changing an existing setup.** Stop an Open LAN peer with `gosync peer stop`, then run `gosync --service --network -`. Repeat on each device. Reopen the terminal normally. Open LAN history stays on disk and is excluded from the new network. The peer remembers the key across launches. A different phrase needs a fresh profile. Older invitation groups and local-only choices keep their own settings.

To try automatic discovery separately, stop the old downloads peer and choose an unused directory on each device. Add `--network -` to the first command for a private network.

```sh
gosync --service --profile "$HOME/.gosync-lan"
gosync peer select --profile "$HOME/.gosync-lan"
gosync --mode=terminal
```

### Invitation-only groups

**Skip this section for automatic Open LAN or a shared password.** Invitations let one computer issue a separate identity to each participant. After joining, these devices still discover each other automatically.

1. On a fresh profile on the first computer, run `gosync --setup`. Choose **Cascade**, highlight **Individually invited computers (advanced)** and press **Space**. Leave **Group** on **[Create a group](walkthroughs/startup.md#a08)**. Choose how this computer should behave, review and apply. For a headless issuer use [`gosync --service --invite-only`](walkthroughs/peers-cli.md#f67). To keep a temporary sender running after closing its terminal, [start a service from another shell](walkthroughs/startup.md#a26).
2. On that computer, [make one invitation](walkthroughs/startup.md#a09) for the next device. Use a new output directory.

   ```sh
   gosync downloads invite --name Studio --out "$HOME/Studio-invite"
   ```

3. Transfer **only** this directory to Studio through a private channel. It contains Studio’s private key, its certificate and the public CA certificate. Keep the authority on the issuing machine. Make a separate invitation for every device.
4. On a fresh profile on Studio, run `gosync --setup`. Choose **Cascade** and select **Individually invited computers (advanced)**. Move to **Group** and press **Space** to choose **[Join a group](walkthroughs/startup.md#a10)**. Open **Invitation** with **Space** and enter the directory path. Keep **Send and receive automatically** for a receiver. Review and apply. Remove the temporary transport copies after enrollment. For a receiver with no display, use the shell instead.

   ```sh
   gosync downloads join --identity "$HOME/Studio-invite"
   gosync --service
   ```

5. On either computer press **F2 → 3** to inspect peers. mDNS finds devices and mutual TLS checks their identities. In **F2 → Settings → Connection details**, compare the group and security mode on both devices. The next download can start at either end.

**Already have different groups?** Keep both identities. Join the intended group in a fresh profile and [select it](walkthroughs/peers-cli.md#f61). Stop any old peer you no longer want running. Copying a profile between live peers would duplicate its identity.

```sh
gosync downloads join --identity "$HOME/Studio-invite" --profile "$HOME/.gosync-studio"
gosync peer select --profile "$HOME/.gosync-studio"
gosync --service
```

**Already using permanent sync?** Select the [existing configuration](walkthroughs/peers-cli.md#f62). Start the owning service first. Its downloads use its trust group and transfer budget. Existing Open LAN workspaces allow local downloads only. [Move to an authenticated workspace](walkthroughs/startup.md#a13) with a separate identity on each device. See [provisioning](GUIDE.md#provision-trusted-peers) for permanent sync. The standalone invitation commands apply to downloads profiles.

## Receiving and final locations

**Leave receiving on Automatic** on the services for hands-free mirroring. No destination needs to be chosen before downloading. A new downloads profile uses `~/Downloads/GoSync`. A managed folder workspace starts with a `Downloads` directory inside its incoming folder. Open **Open Downloads Folder** in the tray or **F2 → 4 → d** in an attached service terminal to check this computer’s actual inbox.

| When | What to do |
| --- | --- |
| Every download should stay in the inbox | Do nothing. Change the local inbox with **d** on the Destinations screen. [Set a default](walkthroughs/receiving.md#d04). |
| Only some peers should receive this job | On the origin, open **u**. Use **Space** to [choose individual receivers](walkthroughs/receiving.md#d43), **Enter** to save or **Esc** to discard. Use **Space** on **All eligible devices** to [restore automatic distribution](walkthroughs/receiving.md#d03). |
| One receiver should save to a different drive | Approve a location once on that receiver, then [choose it on the source](walkthroughs/receiving.md#d14). Selecting a location alone leaves the other receivers eligible. |
| The transfer already started | On the source press **3**, highlight the receiving device and press **m**. Select a location and press **Enter**. Choose **Default inbox** to [undo a move request](walkthroughs/receiving.md#d35). |
| A file has already been published | On the computer holding that copy, choose it under **j**, press **m**, pick a directory and confirm with **y**. [Move a finished file](walkthroughs/receiving.md#d34). |

### Approve a location once

On the **receiver**, open **F2 → 4 → d** or **Settings → Download Destinations…**. Use **a** to [add an existing folder](walkthroughs/receiving.md#d08), give it a name such as Media, then select that entry and press **Enter**. Highlight the trusted sender and press **Space** to grant access. A new entry is private until you grant access. Connect the sender directly for this step.

The delivery menu shows a label, availability and an opaque ID with a revision. **p** toggles an optional folder hint for approved senders. **n** renames an entry, **r** refreshes the list, and **x** removes the entry after confirmation. [Revoking a sender](walkthroughs/receiving.md#d13) or deleting a location leaves published files intact. Browsing folder names requires the separate [YOLO settings screen](PEER_SETTINGS.md#choose-or-create-an-inbox).

### Pick or remember the final location

**Future downloads** · On the origin press **Ctrl+P**, select the receiver and press **→**. **Enter** saves the highlighted location immediately. [Default inbox](walkthroughs/receiving.md#d42) clears it. This preference belongs to the origin. Other senders, existing files and the receiver’s access policy stay unchanged. A service can also [offer folders through its deployment](DOCKER.md#use-your-plex-libraries).

**One download** · From Search, press **Esc → u**. On the first receiver, **Space** selects just that receiver. Press **Space** on other devices to include them. Add a replacement before deselecting the last one. Use **→** to assign exactly one location to each included device. Changing a folder keeps the same receivers.

For example, both Mini and Studio can offer Movies and Series. [Select Mini → Movies and Studio → Series](walkthroughs/receiving.md#d44). Each row uses that receiver’s independent approval and folder ID. A selection for one device cannot authorize a path on another. Confirm the rows at **Review download** before starting.

- **Enter** applies it to this job. Return to Receivers and confirm with **Enter**. Review the destination when prompted.
- **s** [remembers the location](walkthroughs/receiving.md#d23) on this source for future eligible downloads. Press **Enter** to use it now as well. The preference saves immediately.
- Choose **Default inbox** with **Enter** for [just this job](walkthroughs/receiving.md#d24). Press **s** there to [clear the preference](walkthroughs/receiving.md#d25).

Destination requests need a direct connection to an updated receiver. An automatic late arrival with no explicit reservation uses its inbox. A selected receiver with a named choice, including a remembered one, must confirm it before fetching. An offline, revoked or unavailable location can block the job. Under **Needs destination**, [correct it with **u**](walkthroughs/receiving.md#d28). A duplicate submission keeps the existing job and its location. If the owner revokes permission during transfer, publication can stop until the receiver resolves it.

The receiver stages data privately in its inbox for an incoming mirror. After verification it publishes the copy at the agreed location. No second approval is needed in Automatic mode. A local [override on the receiver](walkthroughs/receiving.md#d26) takes priority. Cross-volume moves keep the original until the destination has been checked and published. A collision gets a numbered sibling.

### Require approval or skip new offers

Choose **F2 → Settings → Receiving** on the receiver. The **m** shortcut in Destinations also opens this choice. **Manual** shows an offer before copying. Select it in Transfers, then press **a** for the inbox, **m** to pick a local folder or **c** to decline. Follow the on-screen confirmation. **Off** skips new offers. Switch back to **Automatic** when ready. These changes apply to download mirrors. [Temporary folder sessions](TRANSFER_SESSIONS.md#receiving-policies) have a separate policy.

[All receiving walkthroughs](walkthroughs/receiving.md) · [Shell commands](walkthroughs/destinations-cli.md) · [Ubuntu controls](walkthroughs/desktop.md#e30-ubuntu)

## Keyboard guide

When the input has focus, printable keys type text. **Esc** switches to
navigation, **/** resumes editing and **?** shows help. If a download is visible, **Tab** lets you check Transfers and return to your unfinished search.

| In navigation mode | Action |
| --- | --- |
| **F1** · **Ctrl+P** | Open the optional tour or the list of peers from Downloads. |
| **F2** then **1**, **2**, **3** or **4** | Open Downloads, Quick tour, Peers or Settings. On a folder-capable profile, **2** opens Folder Transfers. |
| **1** · **2** · **3** | Expand Search, split the screen, expand Transfers |
| **Tab** · **b** | Move between search and transfers, toggle the peer sidebar or open Peers on narrow screens |
| **←/→** · **↑/↓** | Change category, select a result or device |
| **o** · **Space** | Cycle sort order, mark or unmark a result |
| **Enter** · **d** · **D** | View result details, download, choose folder and download |
| **Ctrl+O** | Choose a local file |
| **s** · **u** | Configure search sources, choose receivers for the next download or batch |
| **m** | Move the selected copy in Transfers. In history, act on the local copy. |
| **[** · **]** · **j** | Previous job, next job, open job history |
| **f** · **PgUp/PgDn** | Open or close file details, page through long lists |
| **p** · **r** · **a** | Pause or resume, retry a download or delivery, accept a manual offer on a service |
| **c** · **x** | Cancel the local copy or forget a completed or canceled job, then confirm with **y** |
| **Enter** · **←/→** | Inspect the selected transfer, move through groups of 32 chunks |
| **Esc** · **q** | Go back, request exit from navigation. **Ctrl+C** also works while typing. |

The file picker opens directories with **→** and returns with **←**.
**Ctrl+D** selects the current destination directory. The sidebar folds
automatically below 92 columns or 24 rows. Try a 96 × 28 terminal with true color.
Set `NO_COLOR=1` to use a monochrome terminal.

[Search shortcuts](walkthroughs/search.md) · [Transfer tree and history](walkthroughs/transfers.md) · [Compact view](walkthroughs/transfers.md#c17)

![Search expanded with compact transfer progress](media/downloads/search.png)

## How to read the tree

[![Atlas has a verified copy on Studio and Mini is still at 33 percent](media/walkthroughs/c31.png)](walkthroughs/transfers.md#c31)

The tree follows the supplier reported by each receiver. A solid colored
cell is verified, a dashed cell is receiving or partially verified and a dim
cell is missing. A cell can represent a range of chunks. Rows use the same
offsets so gaps line up. **Enter** on the Transfers screen shows an exact
range for the selected computer.

[![Inspect a relay and its range of verified chunks](media/walkthroughs/c06.png)](walkthroughs/transfers.md#c06)

- **Finding metadata** means the initiating device is looking for a peer
  with the file list. If lookup times out, check connectivity and press **r**.
- **Received** includes swarm bytes that may still need piece checks. The
  percentage counts only verified GoSync bytes on that device. An unknown
  total shows bytes until the source reaches the end.
- **Caught up** means a receiver has all the chunks currently available from the source. More data can still arrive.
- **Local complete** means the file finished on this computer. Other copies may still be pending, offline or unconfirmed. **All copies ready** describes the reported participants in that transfer. A missing receiver can rejoin later.
- **Verified on Studio** means Studio confirmed a verified, published service copy. For a requested destination, the move also has to finish. **Pending** counts receivers still working or waiting. **Offline** counts unreachable participants and offline selected targets.
- **Removed locally** means a published file is missing from its recorded location. **Unavailable** can mean a changed drive or unreadable path. Other devices keep their own copies.
- **Offered** waits for manual approval. With the job selected in Transfers,
  press **a** to accept it. Canceling a local download discards its partial data.
  Use **p** to pause and keep progress. Other devices keep their own jobs.
- **Forget** removes local history and stops serving that copy. It keeps the
  published files and remembers the job ID to prevent automatic re-import.
  Forget the job on every device that should stop sharing it.

When you [switch saved profiles](SETUP.md#switch-away-from-a-running-service) in the same group, GoSync skips jobs that already finished or were forgotten under another saved profile on this computer. This also applies if you moved or removed the file. Only the original profile can confirm its copy. A new download can use the same filename. GoSync adds a number if the name is taken and leaves existing files in place.

The preferred fanout is two. If a [relay stops responding](walkthroughs/transfers.md#c19) or its data fails
verification, a receiver can fetch missing chunks from another reachable
holder. With **u** you can restrict the next job to specific known peers.
Select **All** for the default behavior. A restricted job can use only the
selected devices as relays. A device reachable only through another device
needs that intermediate device to participate.

## When can I close the laptop?

Use **Ctrl+C** in the terminal so GoSync can check before leaving. Closing a laptop lid, killing the process or shutting a terminal window can bypass that check.

| What you see | What to do |
| --- | --- |
| [Safe to disconnect](walkthroughs/transfers.md#c31) | The local work is finished. Each explicitly targeted receiver or reserved route has its own signed confirmation. An unrestricted automatic job with no reserved routes needs one confirmed service copy. Keep that service running for late peers. |
| [Local only](walkthroughs/startup.md#a25) | There is no confirmed copy on a service. A completed solo download needs no exit confirmation. Keep the local file if you need it. To keep a job private, use a local-only profile from the start. |
| [Service copy unconfirmed](walkthroughs/transfers.md#c32) | Keep the sender online. Check for a paused or manual receiver, a missing drive, an incomplete move or an older service. A reported 100% by itself is insufficient. |
| [Keep running](walkthroughs/transfers.md#c27) | Press **Enter** or **Esc** to stay. This is the default for unfinished work, a missing confirmation or a failed check. |
| [Quit and resume later](walkthroughs/transfers.md#c28) | Choose **↓** then **Enter**. Other receivers may need this sender to finish. Reopen the same profile, press **Esc**, **3**, select the job with **[** or **]**, then press **p** to resume. |
| [Completed file awaiting delivery](walkthroughs/transfers.md#c29) | After reopening, keep the original file at its saved path. Select the job in Transfers, open **F2** and choose **Retry delivery** or press **r**. It reuses that file and its original targets without fetching it again. |
| [Connected to service](walkthroughs/startup.md#a17) | Closing this terminal only detaches. The host keeps working. To turn a temporary peer into a service during a download, run [`gosync --service` in another shell](walkthroughs/startup.md#a26). This also enables the profile’s saved receiving policy. |

[Two temporary terminals](walkthroughs/startup.md#a27) share a host. Only the last one needs to check before closing. Below 72 × 20 cells, [the compact warning](walkthroughs/transfers.md#c33) uses **q** to confirm and **Esc** to stay.

**What the check proves.** The sender asks an eligible service directly for a fresh signed response covering the job, generation, final SHA-256 digest and a new random challenge. It checks the response against the connected service’s certificate. A relay’s report about a third device cannot substitute for that device’s own confirmation. The live display can briefly cache a confirmation. The exit check repeats it. This establishes availability at that time. It cannot guarantee that a disk will stay accessible or a service will keep running. Keep independent backups of important data.

### Can I remove the laptop copy?

Yes, after checking the saved copy on the service you intend to keep. With multiple jobs, check each one. [Move or delete the local download](walkthroughs/transfers.md#c30) through your file manager. The other computers keep their files. A later send-only launch leaves the old file absent. **Forget** clears that history entry and stops sharing the job from this device. It leaves finished files on disk.

Keep the inbox and final location outside [permanently synchronized folders](GUIDE.md). Inside such a folder the sync engine can propagate a deletion independently of Downloads.

## Search sources

Every search starts on **All**, including an empty search for browsing.
GoSync asks each enabled source for matches without restricting the category.
Missing or incorrect labels still leave a match visible in **All**. Use **←/→**
to [narrow the current list](walkthroughs/search.md#b03) without another request.
The next search returns to **All**.

All seven built-ins start enabled. Choose **F2 → Settings → Search sources**
or press **Esc**, then **s** from the search field. **Space** toggles one
source and **a** enables every source. **Enter** saves changes to this profile
and repeats the current search. **Esc** discards edits.

Results appear as each source answers. Duplicate hashes merge. Different
versions with distinct hashes stay separate. An em dash indicates an unknown
value. Each source has its own catalog, query support and result limits.

The built-ins are FitGirl, YTS, The Pirate Bay, BitTorrented, EZTV, Nyaa and
SubsPlease. Availability depends on the provider and network. BitTorrented
required sign-in during verification. The optional
`GOSYNC_BITTORRENTED_COOKIE` environment variable is used only on the
BitTorrented HTTPS search request. Treat it as a secret. A failing provider
leaves other results usable.

### SFW only

**SFW only is off by default.** Search results can include adult content.
In **Search sources**, press **f** to switch it on or off, then **Enter** to
save. When enabled, **SFW only** appears above the search field. Enabling all
sources leaves this choice unchanged.

[![Toggle SFW only in Search sources](media/walkthroughs/b23.png)](media/walkthroughs/b23.gif)

GoSync checks titles and tags locally. It can miss unmarked content or hide a
harmless title. A later reply can remove a match if another source flags the
same file. Your search terms still go to enabled providers. Direct links and
existing downloads bypass this check.

The [shell command](walkthroughs/downloads-cli.md#f14) uses the saved setting.
Override it for a single search with either of these commands.

```sh
gosync downloads search "field recordings" --sfw
gosync downloads search "field recordings" --sfw=false
```

### Custom feeds

To add an RSS or Atom feed, put `indexers.json` in your profile and reopen
the UI. Replace the example host with your own indexer. Keep `{query}` in
the URL. Entries can supply magnets, info hashes or direct HTTP(S) enclosures.

```json
{
  "indexers": [
    {
      "name": "My archive",
      "url": "https://example.org/feed?q={query}",
      "categories": ["Movies"]
    }
  ]
}
```

Use a unique name for each feed. Categories are optional. Games, Movies, TV
and Anime match the built-in tabs. Other labels and untagged feeds appear in
**All**. GoSync stores source choices and SFW preferences in `sources.json`
and leaves your feed URLs in `indexers.json`.
Direct `.torrent` import is outside this workflow. File inputs and ordinary
HTTP links are always treated as payloads.

## Background operation and scripting

The default standalone profile is `~/Library/Application Support/gosync/cascade`
on macOS and `$XDG_CONFIG_HOME/gosync/cascade` on Linux, falling back to
`~/.config/gosync/cascade`. It holds identities, job state, preferences and
`host.log`. Keep the profile private and separate from download and sync
directories. The originating device retains its input locally for resumption.

**For scripts**, `gosync --status --json` reads the selected peer without starting it. Check `running` first, then `role` (`interactive` or `service`), `owner`, `terminals` and `downloads.jobs`. A stopped profile with `manually_stopped` set needs an explicit service start. `downloads list` and `destinations list` require a running peer. They report an error if the peer has stopped, even if it stopped just after your status check. Neither command starts a receiver. Job actions and destination changes can still start a persistent host. On a send-only laptop, use the terminal for those actions while it is open.

```sh
gosync --service
gosync downloads --help
gosync downloads search "field recordings"
gosync downloads add "$HOME/recordings.zip"
gosync downloads list --json
gosync --status --json
```

Search and list print a summary in a terminal and JSON when piped or requested with `--json`. Put options after the command and its input.
Quote URLs and magnets so the shell preserves `&` and other special
characters. `add` accepts `--folder PATH` and repeatable `--peer ID` options.
Get job and device IDs from `list`. The commands `pause`, `resume`, `retry`, `accept`, `cancel`
and `forget` take a job ID. The CLI can start a standalone host on demand.

For example, set `peer` to the full receiver ID and `ref` to the approved location's `ID@REVISION` from `gosync destinations list --peer "$peer"`. Set `job` to the full download ID. Each line below is an independent option.

```sh
gosync downloads add "$HOME/recordings.zip" --destination "$peer=$ref"
gosync downloads move "$job" --destination "$peer=$ref"
gosync destinations remember "$peer" "$ref"
gosync destinations reset "$peer"
gosync downloads move "$job" --folder "$HOME/Archive" --confirm
```

`--destination` specifies a location. To limit distribution, also name each allowed `--peer`. Use `DEVICE=default` to override a remembered choice once. Use `--confirm` only for a verified local copy you intend to move. The source cannot relocate a finished copy on someone else's computer.

For Docker or a supervisor, run `gosync --service --foreground`. The [two Linux Compose examples](DOCKER.md) cover discovery and direct addresses. For a detached receiver use `gosync --service`. The previous `downloads host` and `--mode=background` forms still work. A service normally resumes interrupted jobs on restart.

Stop a running standalone host before changing startup flags. Successful startup saves these choices in `host-options.json`. Use `gosync peer stop` for a normal stop. Review active work before using `--force`. See [what stays running](INSTALLING.md#what-stays-running).

```sh
gosync --service --name Studio --folder "$HOME/Downloads/GoSync" --receive-mode automatic
```

- `--receive-mode automatic|manual|off` sets the standalone host's incoming policy. Use `gosync destinations mode` to change only download mirroring while running. `--incoming-folder` can keep [temporary transfers separate](walkthroughs/peers-cli.md#f91).
- `--fanout 2` sets preferred relay fanout. Zero uses a full mesh, allowing
  any reachable holder to supply the next chunk without a preferred parent.
- `--port 0` uses an available port. For invitation groups, a fixed port and
  `--peers mac.local:7443,studio.local:7443` help on networks without multicast.
  Allow the chosen TCP port between the devices. `--no-mdns` disables discovery. Automatic LAN profiles require multicast to mirror.
- `--no-dht` turns off DHT lookup for magnets. Bare hashes normally require
  DHT. A magnet with explicit peers or trackers can work without it.

[Download commands](walkthroughs/downloads-cli.md) · [Destinations](walkthroughs/destinations-cli.md) · [Profiles and host settings](walkthroughs/peers-cli.md)

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| No devices appear | Run `gosync peer status` on both devices. Check local network permission, multicast, the LAN mode and the shared phrase or group. Guest Wi-Fi can isolate clients. A local-only peer cannot mirror. |
| Multicast is blocked | Use an invitation-only group and [add a direct address](walkthroughs/startup.md#a14). |
| My laptop is receiving old files | Check for **Connected to service**. For a laptop that only sends, choose **Cascade → Send only** on the same network in **Settings → Setup wizard**. If a receiving service is active, review its ID and use [Stop & switch](SETUP.md#switch-away-from-a-running-service). |
| Receiving and Destinations are missing | This terminal is send only. Run `gosync` on the service you intend to configure, then **F2 → Settings**. |
| I closed early | Reopen the same profile. Press **p** on the paused job or **r** on a retained file eligible for [Retry delivery](walkthroughs/transfers.md#c29). |
| A peer appears but receives nothing | Check Receiving and the selected devices. Try a new download. Open LAN does not broadcast your entire history to new participants. |
| Search is empty | Try **s** and enable the desired sources. [A provider can be unavailable](walkthroughs/search.md#b14) even if direct links still work. |
| Magnet is waiting for metadata | Check for reachable swarm peers. A bare hash has no tracker list. [Retry](walkthroughs/search.md#b21) once connectivity returns. |
| **Needs destination** before the download starts | Review the location on the source with **u**. A renamed, revoked or unavailable choice may need a new reservation. Check remembered choices for later jobs too. |
| **Needs folder** on one copy | [Reconnect the same drive](walkthroughs/receiving.md#d19), check write access and free space, then press **r**. A different drive at the same path can be rejected. The receiver can use **m** to choose another local folder. Leave private staging data intact. |
| Transfer is finished but a file seems missing | Press **f** on the device holding the copy. Check the chosen folder and look for a [numbered sibling](walkthroughs/receiving.md#d20). A remote move request may have been overridden locally. |
| Tray or terminal reports a stopped profile | Use `gosync --service`, **Start GoSync** or its owning supervisor. Check `gosync --status` for the selected state directory. |

## Data path and limits

The origin uses Go’s HTTP client, a local file reader or the embedded
[anacrolix/torrent client](https://github.com/anacrolix/torrent/tree/v1.61.0)
for magnets. The client can contact public trackers, DHT nodes and swarm
peers, revealing the origin’s network address. Public payload uploads are
disabled. Only the initiating computer needs to contact the upstream source.
Receivers exchange GoSync messages over authenticated gRPC.

Each job has its own signing key. After the source verifies and flushes a
1 MiB chunk, it signs the chunk’s generation, index, length and SHA-256.
Receivers independently check those proofs before advertising the data.
For a multi-file magnet, a chunk can span file boundaries. Each computer
checks the final lengths and digest before publishing. Partial data stays in
private staging. Restarts recheck staged bytes.
An HTTP restart uses a validated range where possible and starts a fresh
generation if the resource has changed.

Limits per host include 256 retained jobs. A job supports up to 1 TiB,
8,192 files, 1 MiB of manifest data and 64 selected receivers. Use **j** then
**x** to clear finished jobs that no longer need to be available for peers.
Downloads currently uses the local control socket on macOS and Linux.

See the [peer role and handoff tests](results/PEER_ROLES.md) and the [engine verification record](results/DOWNLOADS.md) for the test setup,
reference implementations and remaining platform checks.
