# GoSync Downloads

Start a download on any enrolled computer. That computer gets the original.
The other computers can receive and relay verified chunks before the original
finishes. With no peers, the download continues locally.

![Search results above the live transfer tree](media/downloads/split.png)

## Start here

On macOS or Linux, build from this checkout with Go 1.25.1 or newer.

```sh
go build -o gosync ./cmd/server
./gosync downloads
```

For development, `go run ./cmd/server downloads` opens the same interface.
The program includes the search clients, terminal UI, magnet client and peer
service. It needs no Node.js process or separately installed torrent client.

1. Paste a **magnet link**, a **bare info hash**, an HTTP(S) URL or a local
   path into the search box and press **Enter**. Absolute paths, `~/` and
   local `file:///` URLs work. The download starts
   immediately. Use **Ctrl+D** in place of Enter to choose a destination.
2. For a magnet, wait for metadata. Press **f** to see the name, sizes, local
   progress for each file, destination and info hash. A bare hash needs a
   reachable swarm that can provide metadata. A full magnet may also include
   trackers or specific peers.
3. Close the file list with **Esc** and press **3** for the full tree.
   Select a device with **↑/↓** and press
   **Enter** to inspect its chunks. Press **2** to return to Split.
4. Use **q** in navigation mode or **Ctrl+C** to detach. Reopen the same
   command to check progress. The host continues running until stopped or
   the system ends the process.

For search, type a phrase instead, or press **Enter** with an empty box to
browse. Select a result with **↑/↓**, press **Enter** for details, then **d**
to download. Use **Space** to mark multiple results and **D** to pick a folder.

![Metadata, destination and per-file progress for a pasted magnet](media/downloads/files.png)

The standalone destination is `~/Downloads/GoSync`. Completed files appear
there after final verification. A name collision creates a numbered sibling.
A local file input copies a regular file into the destination. For a separate
application writing to an entire folder over time, see
[transfer sessions](TRANSFER_SESSIONS.md).

## Connect your computers

**For a new standalone group**, start on one computer and invite each of
your other devices once. Do this before opening Downloads for the first
time on the joining devices. On the first computer, create a new private
directory for the second device.

```sh
./gosync downloads invite --name Studio --out "$HOME/Studio-invite"
```

Transfer that directory privately to Studio. It contains Studio’s individual
private key, its certificate and the group’s public CA certificate. Keep the
issuing key on the first computer. Use a separate invitation for each device.

On Studio, point `join` at the received directory and start the background
receiver. Remove the temporary invitation copies securely after enrollment.

```sh
./gosync downloads join --identity "$HOME/Studio-invite"
./gosync downloads start
```

Open `./gosync downloads` on either device. **Esc** then **b** shows discovered
peers. Both hosts must be running. mDNS finds peers on the LAN, and mutual TLS
checks group membership. Only enroll devices you trust to send files. Each
device may originate a download. Automatic reception includes eligible
downloads still being shared when a computer joins or reconnects.

**Already opened Downloads separately on both computers?** Each may have
created its own group. Keep the original profile and specify a fresh
`--profile` directory on the joining device for `join` and every subsequent
command. This also explicitly selects standalone mode if another GoSync
daemon is running.

```sh
./gosync downloads join --identity "$HOME/Studio-invite" --profile "$HOME/.gosync-studio"
./gosync downloads --profile "$HOME/.gosync-studio"
```

**Already have a secure GoSync daemon?** A compatible running daemon found
through the saved configuration takes precedence when opening Downloads.
It uses its existing trust group, receive policy, transfer budget and
`Downloads` under its receive directory. Update all participating devices to
a build that includes Downloads. Use `--state-dir PATH` or `--config PATH`
to attach explicitly. An explicitly selected insecure daemon supports local
downloads only. The standalone invitation commands manage standalone
profiles. See [trusted LAN setup](GUIDE.md#trusted-lan-setup) for managed
daemon identities.

![Optional sidebar with devices, latency and receive policy](media/downloads/peers.png)

## Keyboard guide

When the input has focus, printable keys type text. **Esc** switches to
navigation, **/** resumes editing and **?** shows help.

| In navigation mode | Action |
| --- | --- |
| **1** · **2** · **3** | Expand Search, split the screen, expand Transfers |
| **Tab** · **b** | Move between search and transfers, toggle the peer sidebar |
| **←/→** · **↑/↓** | Change category, select a result or device |
| **o** · **Space** | Cycle sort order, mark or unmark a result |
| **Enter** · **d** · **D** | View result details, download, choose folder and download |
| **Ctrl+O** | Choose a local file |
| **s** · **u** | Configure search sources, choose receivers for the next download or batch |
| **[** · **]** · **j** | Previous job, next job, open job history |
| **f** · **PgUp/PgDn** | Open or close file details, page through long lists |
| **p** · **r** · **a** | Pause or resume, retry or resume, accept a manual offer in Transfers |
| **c** · **x** | Cancel the local copy or forget a completed or canceled job, then confirm with **y** |
| **Enter** · **←/→** | Inspect the selected transfer, move through groups of 32 chunks |
| **Esc** · **q** | Go back, detach from the main screen |

The file picker opens directories with **→** and returns with **←**.
**Ctrl+D** selects the current destination directory. The sidebar folds
automatically on narrow screens. Try a 92 × 27 terminal with true color for
the layout shown here. Set `NO_COLOR=1` to use a monochrome terminal.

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
  press **a** to accept it. A canceled copy stops on that computer. Cancellation
  does not delete files or cancel jobs on other computers.
- **Forget** removes local history and stops serving that copy. It keeps the
  published files and remembers the job ID to prevent automatic re-import.
  Forget the job on every device that should stop sharing it.

The preferred fanout is two. If a relay stops responding or its data fails
verification, a receiver can fetch missing chunks from another reachable
holder. With **u** you can restrict the next job to specific known peers.
Select **All** for the default behavior. A restricted job can use only the
selected devices as relays. A device reachable only through another device
needs that intermediate device to participate.

## Search sources

All seven built-ins start enabled. **s** opens the menu, **Space** toggles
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
./gosync downloads --help
./gosync downloads search "field recordings"
./gosync downloads add "$HOME/recordings.zip"
./gosync downloads list
./gosync downloads pause "$JOB_ID"
./gosync downloads resume "$JOB_ID"
./gosync downloads stop
```

Search and list print JSON. Put options after the command and its input.
Quote URLs and magnets so the shell preserves `&` and other special
characters. `add` accepts `--folder PATH` and repeatable `--peer ID` options.
Get job and device IDs from `list`. The commands `retry`, `accept`, `cancel`
and `forget` also take a job ID. The CLI can start the host on demand.

For a continuously supervised receiver, run `./gosync downloads host` in the
foreground under your service manager. For a detached receiver, use `start`.
Stop a running standalone host before changing startup flags. Supply those
flags each time the host starts. `stop` leaves managed daemons alone.

```sh
./gosync downloads start --name Studio --folder "$HOME/Downloads/GoSync" --receive-mode automatic
```

- `--receive-mode automatic|manual|off` controls new incoming downloads.
- `--fanout 2` sets preferred relay fanout. Zero uses a full mesh, allowing
  any reachable holder to supply the next chunk without a preferred parent.
- `--port 0` uses an available port. A fixed port and
  `--peers mac.local:7443,studio.local:7443` help on networks without multicast.
  Allow the chosen TCP port between the devices. `--no-mdns` disables discovery.
- `--no-dht` turns off DHT lookup for magnets. Bare hashes normally require
  DHT. A magnet with explicit peers or trackers can work without it.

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
a private staging path under the destination. Restarts recheck staged bytes.
An HTTP restart uses a validated range where possible and starts a fresh
generation if the resource has changed.

Limits per host include 256 retained jobs. A job supports up to 1 TiB,
8,192 files, 1 MiB of manifest data and 64 selected receivers. Use **j** then
**x** to clear finished jobs that no longer need to be available for peers.
Downloads currently uses the local control socket on macOS and Linux.

See the [verification record](results/DOWNLOADS.md) for the test setup,
reference implementations and remaining platform checks.
