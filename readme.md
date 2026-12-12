# GoSync

Start a download on any of your computers. The others can start receiving verified chunks **while the first computer is still downloading**. A receiver can pass those chunks on to another device. With no peers online, the download continues locally.

[Install](docs/INSTALLING.md) · [Connect devices](docs/DOWNLOADS.md#connect-your-computers) · [All walkthroughs](docs/walkthroughs/README.md) · [Test results](docs/results/README.md) · [Apache 2.0](LICENSE)

[![Atlas is 33% through a download. Studio has already verified the first chunks. Select the picture to play the demonstration.](docs/media/walkthroughs/a01.png)](docs/media/walkthroughs/a01.gif)

[Play the first download · 16 s](docs/media/walkthroughs/a01.gif) · [Read the steps](docs/walkthroughs/startup.md#a01)

[Read the guide offline](docs/INSTALLING.md#read-the-guide-offline) with the desktop app or download the separate walkthrough archive for animations.

## Start here

**Development build for macOS and Linux.** The public installer follows published releases. To try the features on this branch, use its matching desktop package or build from this checkout with Go 1.25.1 or newer.

**Use Open LAN only on a network you trust.** New profiles automatically exchange downloads with any compatible GoSync peer on the reachable private LAN. To restrict access, start each device with [`./gosync --mode=terminal --network -`](docs/walkthroughs/startup.md#a24) and enter the same strong, private phrase once.

```sh
go build -o gosync ./cmd/server
./gosync --mode=terminal
```

1. [Start GoSync on each device](docs/walkthroughs/startup.md#a23). For an unattended receiver use `./gosync --mode=background`. New profiles discover each other without invitations.
2. Press **F2** for the menu. Use **↑↓** to choose an item, **Enter** to open it and **Esc** to go back. On a Mac, try **Fn + F2** if the key changes screen brightness.
3. Paste a magnet, info hash, file URL or local path and press **Enter**. To search, type a title, press **Enter**, select a result and choose [**F2 → Download selection**](docs/walkthroughs/transfers.md#c26) or press **d**.
4. If Search has focus, press **Esc**. Press **3** for the transfer tree. Select a device and press **Enter** to inspect its chunks. Open **F2 → Settings** for [Receiving](docs/walkthroughs/receiving.md#d07), Destinations, [Search sources](docs/walkthroughs/transfers.md#c24) and [Connection details](docs/walkthroughs/transfers.md#c23).

For local-only use or an invitation-only group, run `./gosync --mode=terminal --setup` on a fresh profile. [Existing setups keep their settings](docs/DOWNLOADS.md#connect-your-computers).

The source fetches the original. GoSync encrypts each hop between devices with mutual TLS. Magnets use the embedded Go torrent client on the source. Use sources and files you have permission to access and share.

## Where will the copy go?

A new downloads profile receives automatically in **`~/Downloads/GoSync`**. Each receiver verifies its own copy before publishing it. You can skip the receiver menu entirely.

To file downloads elsewhere, [approve a location once on the receiver](docs/walkthroughs/receiving.md#d12). On the source, press **Esc**, **u**, select a peer and press **→**. Choose the final location or press **s** to remember it. During a transfer, select the receiver and press **m** to [change the final location](docs/walkthroughs/receiving.md#d16). The receiver performs the move after verification. A missing drive leaves a recoverable copy and a visible warning.

## One peer, several ways to use it

| What you want | How to do it |
| --- | --- |
| [Start or attach from a terminal](docs/walkthroughs/startup.md#a05) | `gosync --mode=terminal` opens Search and Transfers. |
| [Receive without an open window](docs/walkthroughs/startup.md#a06) | `gosync --mode=background` starts the selected downloads profile. `gosync peer status` checks it. |
| [Use desktop controls](docs/DESKTOP.md) | Open GoSync from Applications or run `gosync --mode=desktop` with the native package. |
| [Search and download](docs/DOWNLOADS.md) | Browse, filter, choose search sources and start a batch. |
| [Receive or route a copy](docs/DOWNLOADS.md#receiving-and-final-locations) | Use the inbox, approve each offer, turn receiving off or remember a destination per peer. |
| [Send a folder](docs/TRANSFER_SESSIONS.md) | Mirror a folder that another app is writing to. Choose **Finish and Verify** when it finishes. |
| [Sync folders](docs/GUIDE.md) | Keep a permanent shared folder on multiple devices. Edits and deletions propagate. Keep a separate backup. |
| [Troubleshoot](docs/DOWNLOADS.md#troubleshooting) | Check connectivity, metadata, blocked destinations and storage. |

Closing the terminal or quitting the tray leaves the peer running. **Stop GoSync** stops it. [What stays running after logout?](docs/INSTALLING.md#what-stays-running)

Already using GoSync for permanent sync? The bare `gosync` command still starts your saved workspace. Read the [upgrade instructions](docs/INSTALLING.md#updating-an-existing-installation) before changing versions.

[Shell examples](docs/walkthroughs/downloads-cli.md) · [Desktop dependencies](docs/DESKTOP_DEPENDENCIES.md) · [Performance](docs/PERFORMANCE.md) · [Record a walkthrough](docs/demo/README.md) · [Release process](docs/RELEASING.md)
