# GoSync

Start a download on a laptop. Your NAS can verify the first chunks and relay them to your media server **while the laptop is still downloading**. Once a service confirms a saved copy, the laptop can leave. Reopening GoSync tomorrow won't pull the server's files back onto a send-only laptop.

[Install](docs/INSTALLING.md) · [Connect devices](docs/DOWNLOADS.md#connect-your-computers) · [All walkthroughs](docs/walkthroughs/README.md) · [Test results](docs/results/PEER_ROLES.md) · [Apache 2.0](LICENSE)

[![Atlas is sending verified chunks to Studio while the download continues. Play the first download.](docs/media/walkthroughs/a01.png)](docs/media/walkthroughs/a01.gif)

[Play the first download · 16 s](docs/media/walkthroughs/a01.gif) · [Read the steps](docs/walkthroughs/startup.md#a01) · [Offline guide](docs/INSTALLING.md#read-the-guide-offline)

## Start here

This development branch targets macOS and Linux. The public installer follows published releases. Use a matching desktop package or build the CLI with Go 1.25.1 or newer using `go build -o gosync ./cmd/server`. For a local build use `./gosync` in place of `gosync` below.

**Open LAN is for trusted networks.** Fresh profiles discover one another with mDNS. Any compatible nearby service can receive your new downloads. To limit access, [use the same strong private phrase](docs/walkthroughs/startup.md#a24) on each device from the start.

1. **On each receiver**, run [`gosync --service`](docs/walkthroughs/startup.md#a06). A new service receives automatically in `~/Downloads/GoSync`. No invitation or destination picker is required. For a Plex server, see [Docker on Linux](docs/DOCKER.md).
2. **On the laptop**, run [`gosync`](docs/walkthroughs/startup.md#a05) in a terminal. **Send only** means this session sends the files you start here. **Connected to service** means a service already manages this profile and keeps its receiving policy. [Check the roles](docs/walkthroughs/startup.md#a29).
3. **Find a download.** Paste a magnet, info hash, HTTP(S) file URL or local path and press **Enter**. Or search for a title, press **Enter**, highlight a result and press **d**. [F2 opens the menu](docs/walkthroughs/transfers.md#c26), even while typing. Try **Fn + F2** on a Mac.
4. **Watch the handoff.** Leave the search field with **Esc**, then press **3** for the transfer tree. Wait for [**Safe to disconnect**](docs/walkthroughs/transfers.md#c31) before closing with **Ctrl+C**. That check covers every shared job. Other receivers may still be finishing.

The initiating computer contacts the original source. Magnets use the embedded Go torrent client there. GoSync verifies chunks and uses mutual TLS for transfers between your devices. Use only files and sources you have permission to access and share.

## Where do the files go?

Each receiver verifies its own copy. To use another drive, [approve a location once](docs/walkthroughs/receiving.md#d12) on the service. On the sender, press **Esc**, **u**, select a device and press **→**. Choose the location or press **s** to remember it. During a transfer, press **m** on a receiver to [change where it will finish](docs/walkthroughs/receiving.md#d16). The service performs the move after verification.

[Moving or deleting a standalone download](docs/walkthroughs/transfers.md#c30) affects that computer alone. Keep one verified copy on a service you trust before removing the laptop file. **Permanent folder sync propagates edits and deletions.** Keep standalone downloads outside synced folders.

## One peer, several ways to use it

| What you want | How to do it |
| --- | --- |
| [Download on this device](docs/walkthroughs/startup.md#a25) | A fresh terminal works without receivers. **Local only** means there is no confirmed service copy. |
| [Leave during a transfer](docs/walkthroughs/startup.md#a26) | Run `gosync --service` in a second shell to keep the same job running here. Or [quit and resume later](docs/walkthroughs/transfers.md#c28). |
| [Check progress](docs/walkthroughs/startup.md#a18) | `gosync --status` reads the role, activity and delivery indicators without starting anything. |
| [Use desktop controls](docs/DESKTOP.md) | Open GoSync from Applications or run `gosync --tray` with the native package. [Choose what starts at login](docs/INSTALLING.md#what-stays-running). |
| [Control receiving](docs/DOWNLOADS.md#receiving-and-final-locations) | In a terminal attached to a service, open **F2 → Settings** for Automatic, Manual or Off and approved destinations. |
| [Choose who can join](docs/DOWNLOADS.md#connect-your-computers) | Use Open LAN, a shared phrase or optional invitations. For local-only setup run `gosync --mode=terminal --setup` on a fresh profile. |
| [Send a folder](docs/TRANSFER_SESSIONS.md) | Follow files written by another app. Choose **Finish and Verify** after writing ends. |
| [Keep folders synchronized](docs/GUIDE.md) | Bare `gosync` still starts a saved permanent workspace. Use `gosync --mode=terminal` to open Downloads explicitly. |
| [Troubleshoot a transfer](docs/DOWNLOADS.md#troubleshooting) | Check connectivity, metadata, blocked destinations and delivery. |

[Upgrade notes](docs/INSTALLING.md#updating-an-existing-installation) · [Shell examples](docs/walkthroughs/downloads-cli.md) · [Desktop dependencies](docs/DESKTOP_DEPENDENCIES.md) · [Performance](docs/PERFORMANCE.md) · [Recording](docs/demo/README.md) · [Release process](docs/RELEASING.md)
