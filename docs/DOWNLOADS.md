# Download and mirror with GoSync

[Install and start](INSTALLING.md) · [Receiving](#receiving-and-final-locations) · [Shortcuts](#keyboard-guide) · [Shell examples](#background-operation-and-scripting) · [Troubleshooting](#troubleshooting)

Any connected computer can start the next download. The others can relay verified data as soon as they receive it. Leave the peers running and use the defaults for unattended downloads. There is no folder to select before each transfer.

[![A source and receiver making progress at different speeds](media/walkthroughs/a01.png)](walkthroughs/startup.md#a01)

## Start here

Open **Search & Download…** from GoSync Desktop or run `gosync --mode=terminal`. For a local build, use `./gosync` instead of `gosync`. Press **F2** to open the menu, even while typing. On a Mac, use **Fn + F2** if F2 controls brightness. Use **↑↓** to choose, **Enter** to open and **Esc** to go back.

**Actions** change with the selection. Highlight a result and [choose **Download selection**](walkthroughs/transfers.md#c26). In Transfers, the same menu offers controls such as **Pause download** and **Resume download**. Choose **Keyboard shortcuts** to look up the keys for common tasks.

**Settings** has four rows.

| Choose | What you can do |
| --- | --- |
| [Receiving](walkthroughs/receiving.md#d07) | Choose Automatic, Manual or Off for incoming jobs. |
| [Destinations](walkthroughs/receiving.md#d04) | Set your inbox and manage approved folders. |
| [Search sources](walkthroughs/transfers.md#c24) | Select providers with **Space** and save with **Enter**. |
| [Connection details](walkthroughs/transfers.md#c23) | Check your network, device identity and running process. Network access is set at startup. |

### Start a download

| Input | How to start |
| --- | --- |
| [Search](walkthroughs/search.md#b02) or [browse](walkthroughs/search.md#b01) | Enter a title or leave the input empty and press **Enter**. Highlight a result, press **Enter** to inspect it, then **d** to start. **D** lets you pick a local folder. |
| [Magnet](walkthroughs/search.md#b15) or [bare info hash](walkthroughs/search.md#b16) | Paste it and press **Enter**. Press **f** to see names, sizes and progress once a swarm peer supplies the metadata. No external client or torrent file is required. |
| [HTTP(S) file URL](walkthroughs/search.md#b17) | Paste and press **Enter**. For any pasted direct input, **Ctrl+D** lets you [choose the local folder first](walkthroughs/search.md#b18). |
| [Local file](walkthroughs/search.md#b19) | **Ctrl+O** opens the picker. You can also enter an absolute path, `~/…` or a local `file:///` URL. GoSync copies the regular file. |
| [Batch](walkthroughs/search.md#b07) | Mark results with **Space**, then press **d**. Review the batch and press **Enter** to start or **Esc** to back out. |
| [Folder being written by another app](TRANSFER_SESSIONS.md) | Use an [invitation-only profile](#invitation-only-groups) or managed workspace. Open **F2 → 2** for Folder Transfers to follow a directory until you finish the session. |

The seven built-in search sources start enabled. [Change sources](#search-sources) with **s**. Pasting a recognized direct input bypasses search. Only use files you have permission to download and share.

## Connect your computers

On a fresh profile, [open Search on one computer and leave the other running](walkthroughs/startup.md#a23). Either can start the next download. The peer list is optional. **F2 → 3** shows devices and **F2 → Settings → Connection details** shows how this computer connects.

| Who should receive downloads? | How to start each device |
| --- | --- |
| Anyone running compatible GoSync on a trusted private LAN | `gosync --mode=terminal` opens Search. `gosync --mode=background` runs without a window. The desktop app uses the same default. |
| Only devices with your shared phrase | [`gosync --mode=terminal --network -`](walkthroughs/startup.md#a24) or `gosync --mode=background --network -`. Enter the same strong phrase once per device. |
| Only this computer | [`gosync --mode=terminal --setup`](walkthroughs/startup.md#a11) and choose **Use this computer only**, or `gosync --mode=background --local-only`. |
| Individually provisioned devices | [Create or join a group](#invitation-only-groups) before the first regular launch. |

**Open LAN** allows any compatible participant on a reachable private LAN to send and receive new downloads. Use it only if you trust every connected network. A computer connected to several LANs can relay between them. GoSync checks that each peer holds the key for its advertised certificate and encrypts each hop. Anyone can generate a new identity or use another computer’s name. The key alone cannot tell you who owns the computer.

**Named LAN** adds proof of the shared phrase. Use a password manager to generate a long, unique secret. A Wi-Fi name, hostname or short nickname is easy to guess. `--network -` hides input in a terminal and accepts one line from a pipe. A literal `--network "phrase"` can appear in shell history and process lists. The profile saves a derived key in `group/lan.json`. Protect this file like the phrase itself. `--name` only changes the device label.

Both modes use mDNS on directly connected private networks. Compatibility depends on the LAN protocol, independent of the application version, Wi-Fi name or whether a device uses Ethernet. New peers on Open LAN can join live jobs and briefly discover fast downloads during the first 15 seconds of a copy. Existing participants can reconnect. Named peers can also catch up on completed jobs from their network. Use a private profile for sensitive downloads. Neither mode shares watched folders or permanent sync directories.

**Changing an existing setup.** Stop an Open LAN peer with `gosync peer stop`, then run `gosync --mode=background --network -`. Repeat on each device. Reopen the terminal normally. Open LAN history stays on disk and is excluded from the new network. The peer remembers the key across launches. A different phrase needs a fresh profile. Older invitation groups and local-only choices keep their own settings.

To try automatic discovery separately, stop the old downloads peer and choose an unused directory on each device. Add `--network -` to the first command for a private network.

```sh
gosync --mode=background --profile "$HOME/.gosync-lan"
gosync peer select --profile "$HOME/.gosync-lan"
gosync --mode=terminal
```

### Invitation-only groups

1. On the first computer, run `gosync --mode=terminal --setup` and choose **[Create a group](walkthroughs/startup.md#a08)**. For a headless issuer use [`gosync --mode=background --invite-only`](walkthroughs/peers-cli.md#f67). Use **Ctrl+C** to close the terminal if you want to use the same shell. The peer stays up.
2. On that computer, [make one invitation](walkthroughs/startup.md#a09) for the next device. Use a new output directory.

   ```sh
   gosync downloads invite --name Studio --out "$HOME/Studio-invite"
   ```

3. Transfer **only** this directory to Studio through a private channel. It contains Studio’s private key, its certificate and the public CA certificate. Keep the authority on the issuing machine. Make a separate invitation for every device.
4. On a fresh profile on Studio, run `gosync --mode=terminal --setup`, choose **[Join a group](walkthroughs/startup.md#a10)** and select or paste the invitation directory. Remove the temporary transport copies after enrollment. For a receiver with no display, use the shell instead.

   ```sh
   gosync downloads join --identity "$HOME/Studio-invite"
   gosync --mode=background
   ```

5. On either computer press **F2 → 3** to inspect peers. mDNS finds devices and mutual TLS checks their identities. In **F2 → Settings → Connection details**, compare the group and security mode on both devices. The next download can start at either end.

**Already have different groups?** Keep both identities. Join the intended group in a fresh profile and [select it](walkthroughs/peers-cli.md#f61). Stop any old peer you no longer want running. Copying a profile between live peers would duplicate its identity.

```sh
gosync downloads join --identity "$HOME/Studio-invite" --profile "$HOME/.gosync-studio"
gosync peer select --profile "$HOME/.gosync-studio"
gosync --mode=background
```

**Already using permanent sync?** Select the [existing configuration](walkthroughs/peers-cli.md#f62). Start the owning service first. Its downloads use its trust group and transfer budget. Existing Open LAN workspaces allow local downloads only. [Move to an authenticated workspace](walkthroughs/startup.md#a13) with a separate identity on each device. See [provisioning](GUIDE.md#provision-trusted-peers) for permanent sync. The standalone invitation commands apply to downloads profiles.

## Receiving and final locations

**Leave everything on Automatic** to download once and mirror to all eligible peers. A new downloads profile uses `~/Downloads/GoSync`. A managed folder workspace starts with a `Downloads` directory inside its incoming folder. Open **Open Downloads Folder** in the tray or **F2 → 4 → d** in the terminal to check this computer’s actual inbox.

| When | What to do |
| --- | --- |
| Every download should stay in the inbox | Do nothing. Change the local inbox with **d** on the Destinations screen. [Set a default](walkthroughs/receiving.md#d04). |
| Only some peers should receive this job | On the source, **u** opens Receivers. Use **Space** to choose specific devices, **Enter** to apply or **Esc** to discard. Clear the selection on **All** to [restore automatic distribution](walkthroughs/receiving.md#d03). |
| One receiver should save to a different drive | Approve a location once on that receiver, then [choose it on the source](walkthroughs/receiving.md#d14). Selecting a location alone leaves the other receivers eligible. |
| The transfer already started | On the source press **3**, highlight the receiving device and press **m**. Select a location and press **Enter**. Choose **Default inbox** to [undo a move request](walkthroughs/receiving.md#d35). |
| A file has already been published | On the computer holding that copy, choose it under **j**, press **m**, pick a directory and confirm with **y**. [Move a finished file](walkthroughs/receiving.md#d34). |

### Approve a location once

On the **receiver**, open **F2 → 4 → d** or **Settings → Download Destinations…**. Use **a** to [add an existing folder](walkthroughs/receiving.md#d08), give it a name such as Media, then select that entry and press **Enter**. Highlight the trusted sender and press **Space** to grant access. A new entry is private until you grant access. Connect the sender directly for this step.

The sender sees a label, availability and an opaque ID with a revision. It cannot browse your filesystem. **p** toggles an optional folder hint for approved senders. **n** renames an entry, **r** refreshes the list, and **x** removes the entry after confirmation. [Revoking a sender](walkthroughs/receiving.md#d13) or deleting a location leaves published files intact.

### Pick or remember the final location

On the **source**, press **Esc → u**, select the receiver and press **→**. Pick an approved location.

- **Enter** applies it to this job. Return to Receivers and confirm with **Enter**. Review the destination when prompted.
- **s** [remembers the location](walkthroughs/receiving.md#d23) on this source for future eligible downloads. Press **Enter** to use it now as well. The preference saves immediately.
- Choose **Default inbox** with **Enter** for [just this job](walkthroughs/receiving.md#d24). Press **s** there to [clear the preference](walkthroughs/receiving.md#d25).

Destination requests need a direct connection to an updated receiver. A late, offline or relay-only device uses its own inbox when it joins a job without an explicit reservation. A choice already attached to a job is checked before downloading. If the location changed or the sender lost access, **Needs destination** lets you [correct it with **u**](walkthroughs/receiving.md#d28). A duplicate submission keeps the existing job and its location.

The receiver stages data privately in its inbox for an incoming mirror. After verification it publishes the copy at the agreed location. No second approval is needed in Automatic mode. A local [override on the receiver](walkthroughs/receiving.md#d26) takes priority. Cross-volume moves keep the original until the destination has been checked and published. A collision gets a numbered sibling.

### Require approval or skip new offers

Choose **F2 → Settings → Receiving** on the receiver. The **m** shortcut in Destinations also opens this choice. **Manual** shows an offer before copying. Select it in Transfers, then press **a** for the inbox, **m** to pick a local folder or **c** to decline. Follow the on-screen confirmation. **Off** skips new offers. Switch back to **Automatic** when ready. These changes apply to download mirrors. [Temporary folder sessions](TRANSFER_SESSIONS.md#receiving-policies) have a separate policy.

[All receiving walkthroughs](walkthroughs/receiving.md) · [Shell commands](walkthroughs/destinations-cli.md) · [Ubuntu controls](walkthroughs/desktop.md#e30-ubuntu)

## Keyboard guide

When the input has focus, printable keys type text. **Esc** switches to
navigation, **/** resumes editing and **?** shows help. If a download is visible, **Tab** lets you check Transfers and return to your unfinished search.

| In navigation mode | Action |
| --- | --- |
| **F2** then **1**, **2**, **3** or **4** | Switch to Downloads, Folder Transfers, Peers or Settings. Without F2 the numbers change the download layout. |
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
| **p** · **r** · **a** | Pause or resume, retry or resume, accept a manual offer in Transfers |
| **c** · **x** | Cancel the local copy or forget a completed or canceled job, then confirm with **y** |
| **Enter** · **←/→** | Inspect the selected transfer, move through groups of 32 chunks |
| **Esc** · **q** | Go back, detach from the main screen |

The file picker opens directories with **→** and returns with **←**.
**Ctrl+D** selects the current destination directory. The sidebar folds
automatically below 92 columns or 24 rows. Try a 96 × 28 terminal with true color.
Set `NO_COLOR=1` to use a monochrome terminal.

[Search shortcuts](walkthroughs/search.md) · [Transfer tree and history](walkthroughs/transfers.md) · [Compact view](walkthroughs/transfers.md#c17)

![Search expanded with compact transfer progress](media/downloads/search.png)

## How to read the tree

![Expanded Transfers view showing the origin and the three receiving devices](media/downloads/transfers.png)

The tree follows the supplier reported by each receiver. A solid colored
cell is verified, a dashed cell is receiving or partially verified and a dim
cell is missing. A cell can represent a range of chunks. Rows use the same
offsets so gaps line up. **Enter** on the Transfers screen shows an exact
range for the selected computer.

![Inspecting the selected receiver and a range of its chunks](media/downloads/inspect.png)

- **Finding metadata** means the initiating device is looking for a peer
  with the file list. If lookup times out, check connectivity and press **r**.
- **Received** includes swarm bytes that may still need piece checks. The
  percentage counts only verified GoSync bytes on that device. An unknown
  total shows bytes until the source reaches the end.
- **Caught up** means a receiver has all the verified bytes currently
  available from the source. **Local complete** means another reported
  device has yet to finish. Disconnected peers retain their last progress
  while the host is running.
- **Offered** waits for manual approval. With the job selected in Transfers,
  press **a** to accept it. Canceling a local download discards its partial data.
  Use **p** to pause and keep progress. Other devices keep their own jobs.
- **Forget** removes local history and stops serving that copy. It keeps the
  published files and remembers the job ID to prevent automatic re-import.
  Forget the job on every device that should stop sharing it.

The preferred fanout is two. If a [relay stops responding](walkthroughs/transfers.md#c19) or its data fails
verification, a receiver can fetch missing chunks from another reachable
holder. With **u** you can restrict the next job to specific known peers.
Select **All** for the default behavior. A restricted job can use only the
selected devices as relays. A device reachable only through another device
needs that intermediate device to participate.

## Search sources

All seven built-ins start enabled. Choose **F2 → Settings → Search sources** or press **s** in navigation mode. Then **Space** toggles
one source, **a** enables all, **Enter** saves and **Esc** discards edits.
Results appear as each source answers. Duplicate hashes merge and an em dash
indicates an unknown value. Queries go to enabled providers. Pasting a valid
direct input bypasses search.

![Source preferences with the seven built-in providers and one example feed](media/downloads/sources.png)

The built-ins are FitGirl, YTS, The Pirate Bay, BitTorrented, EZTV, Nyaa and
SubsPlease. Availability depends on the provider and network. BitTorrented
required sign-in during verification. The optional
`GOSYNC_BITTORRENTED_COOKIE` environment variable is used only on the
BitTorrented HTTPS search request. Treat it as a secret. A failing provider
leaves other results usable.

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

Use a unique name for each feed. Supported categories are Games, Movies, TV
and Anime. The source menu stores disabled names separately in `sources.json`.
Direct `.torrent` import is outside this workflow. File inputs and ordinary
HTTP links are always treated as payloads.

## Background operation and scripting

The default standalone profile is `~/Library/Application Support/gosync/cascade`
on macOS and `$XDG_CONFIG_HOME/gosync/cascade` on Linux, falling back to
`~/.config/gosync/cascade`. It holds identities, job state, preferences and
`host.log`. Keep the profile private and separate from download and sync
directories. The originating device retains its input locally for resumption.

```sh
gosync downloads --help
gosync downloads search "field recordings"
gosync downloads add "$HOME/recordings.zip"
gosync downloads list --json
gosync peer status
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

For a supervised receiver, run `gosync downloads host --profile DIR` in the
foreground. For a detached receiver, use `--mode=background`.
Stop a running standalone host before changing startup flags. Successful startup saves these choices in `host-options.json`. Use `gosync peer stop` for a normal stop. Review active work before using `--force`. See [what stays running](INSTALLING.md#what-stays-running).

```sh
gosync --mode=background --name Studio --folder "$HOME/Downloads/GoSync" --receive-mode automatic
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
| A peer appears but receives nothing | Check Receiving and the selected devices. Try a new download. Open LAN does not broadcast your entire history to new participants. |
| Search is empty | Try **s** and enable the desired sources. [A provider can be unavailable](walkthroughs/search.md#b14) even if direct links still work. |
| Magnet is waiting for metadata | Check for reachable swarm peers. A bare hash has no tracker list. [Retry](walkthroughs/search.md#b21) once connectivity returns. |
| **Needs destination** before the download starts | Review the location on the source with **u**. A renamed, revoked or unavailable choice may need a new reservation. Check remembered choices for later jobs too. |
| **Needs folder** on one copy | [Reconnect the same drive](walkthroughs/receiving.md#d19), check write access and free space, then press **r**. A different drive at the same path can be rejected. The receiver can use **m** to choose another local folder. Leave private staging data intact. |
| Transfer is finished but a file seems missing | Press **f** on the device holding the copy. Check the chosen folder and look for a [numbered sibling](walkthroughs/receiving.md#d20). A remote move request may have been overridden locally. |
| Tray or terminal reports a stopped profile | Use **Start GoSync** or its owning supervisor. Check `gosync peer status` for the selected state directory. |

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

See the [verification record](results/DOWNLOADS.md) for the test setup,
reference implementations and remaining platform checks.
