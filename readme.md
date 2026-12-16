# GoSync

**[Watch one download reach seven computers.](#cascade)** GoSync can share pieces of a torrent as they arrive.

[Install](#start-here) · [Solo](#solo) · [Cascade](#cascade) · [Folder Sync](#folder-sync) · [Setup](#choose-a-preset)

## Solo

![A photo downloads piece by piece onto one laptop. The finished photo stays there.](docs/media/modes/solo.gif)

Search by title or paste a magnet link. GoSync’s built-in torrent client saves the file here. LAN sharing stays off.

[Still image](docs/media/modes/solo.png) · [Set up Solo](#1-download-a-torrent-here) · [Terminal demo](docs/media/walkthroughs/a32.gif)

## Cascade

![A Mac joins six computers. As the photo downloads, the Mac sends pieces to two computers and each passes them to two more. All seven finish with a copy.](docs/media/modes/cascade.gif)

In this group, your Mac sends verified pieces to two computers. Each passes them to two more **while the Mac is still downloading**. Delete a finished copy and the others stay put.

[Still image](docs/media/modes/cascade.png) · [Set up Cascade](#2-send-a-copy-while-the-torrent-downloads) · [Terminal demo](docs/media/walkthroughs/a33.gif)

## Folder Sync

![Adding a photo updates three folders. A developer saves app.js on a laptop, continues on a desktop, and both laptops receive the new line of code.](docs/media/modes/folder-sync.gif)

- **Keep copies current.** Drop a photo into a shared folder. The other trusted computers get it as they connect.
- **Switch computers.** Save `app.js` on your laptop. Once it syncs, keep coding on your desktop. Save there and the edit travels back to both laptops.

Renames and deletions travel too. Keep an [independent backup](#4-back-up-and-recover) for recovery.

[Still image](docs/media/modes/folder-sync.png) · [Set up Folder Sync](#3-continue-a-project-on-another-computer) · [Terminal demo](docs/media/walkthroughs/f94.gif)

## Start here

**Install on macOS 12+ or a [compatible Linux desktop](docs/INSTALLING.md#linux-desktop) with dpkg and APT.** The installer verifies the [release](https://github.com/TypeTerrors/go_sync/releases) checksum and opens the app. A fresh profile starts sharing on **Open LAN**. To keep files local or choose a private group first, [install without launching](docs/INSTALLING.md#install-a-published-release) and run `gosync --setup` before opening the app.

```sh
curl -fsSL https://raw.githubusercontent.com/TypeTerrors/go_sync/main/install.sh | bash
```

[Mac terminal setup](docs/INSTALLING.md#macos) · [Updates](docs/INSTALLING.md#updating-an-existing-installation) · [CLI downloads](https://github.com/TypeTerrors/go_sync/releases)

**Want several computers to keep a copy as you download?** On fresh profiles, GoSync finds the other computers automatically. No wizard, password or invitation is required.

**Use this shortcut only if you trust every connected LAN.** With **Open LAN**, any reachable GoSync service on those networks can receive your new downloads. Other participants can send files to your services.

| Where | Run | What happens |
| --- | --- | --- |
| Each computer that should keep a copy | [`gosync --service`](docs/walkthroughs/startup.md#a06) | It stays in the background and receives automatically. |
| The computer starting the download | [`gosync`](docs/walkthroughs/startup.md#a05) | Search opens. Start a download and GoSync sends verified chunks as they arrive. |

The computer starting this download is its **origin**. A fresh terminal alone runs **Send only**. If a service is already running, `gosync` attaches to it and you can send and receive on the same computer. Existing profiles keep their settings.

## Choose a preset

Run **`gosync --setup`** to compare the presets in the terminal. Press **Enter** to review and **a** to apply. Previewing starts no peer.

**Already set up Cascade but still seeing “Local downloads only”?** Press **p** in **F2 → 4 Settings** or **Connection details**. Highlight Cascade on the same network as your receiver. Press **Enter** to review and **a** to open it now and make it your default. [Watch the switch](docs/walkthroughs/startup.md#a41).

| [Choose a preset](docs/SETUP.md) | What happens |
| --- | --- |
| [Solo](docs/walkthroughs/startup.md#a11) | Save downloads on this computer only. GoSync discovery and sharing stay off. |
| [Cascade](docs/SETUP.md#cascade) | Share downloads on your LAN, with a shared password or by invitation. Choose [YOLO](#change-another-computers-inbox-with-yolo) to share receiving controls too. Each computer keeps its finished copy. |
| [Folder Sync](docs/walkthroughs/startup.md#a37) | Keep a shared folder up to date across trusted devices. Later edits, renames and deletions travel too. |

![The setup wizard compares Solo, Cascade and Folder Sync. In Cascade, a laptop and desktop PC receive Guide.pdf as this computer downloads it.](docs/media/walkthroughs/a36.gif)

[Watch the 25-second walkthrough](docs/media/walkthroughs/a36.gif) · [View the wizard still](docs/media/walkthroughs/a36.png) · [Read the steps](docs/walkthroughs/startup.md#a36) · [All walkthroughs](docs/walkthroughs/README.md)

### 1. Download a torrent here

For a local-only profile, run

```sh
gosync --setup
```

Leave **Solo** selected, press **Enter** to review and **a** to apply. On a fresh install, Search opens and future `gosync` launches use Solo. Paste a magnet or hash and press **Enter**. To search by title, type a name, press **Enter**, highlight a result and press **d**. Press **f** to inspect the files. The default folder is `~/Downloads/GoSync`.

Search starts on **All** so a missing or incorrect category won’t hide a match. Adult results can appear by default. To enable [SFW only](docs/DOWNLOADS.md#sfw-only), press **Esc → s → f → Enter** from the search field.

[Watch the 19-second magnet download](docs/media/walkthroughs/a32.gif) · [View the still](docs/media/walkthroughs/a32.png) · [Search by title](docs/walkthroughs/startup.md#a25) · [Take the optional F1 tour](docs/walkthroughs/startup.md#a30)

### 2. Send a copy while the torrent downloads

To try the wizard’s example on a trusted LAN with fresh profiles, run `gosync --service` on a laptop and a desktop PC, then `gosync` on this computer. Start a download here. The laptop and desktop can receive verified parts of the file while it downloads and pass them on to each other. Each computer keeps an independent copy. You can start the next download on any of the three.

The [**Cascade wizard**](docs/SETUP.md#cascade) separates two choices.

- **Who can participate?** Keep **Everyone on my LAN** for automatic discovery on trusted networks. To limit the group, choose [**Computers with a shared password**](docs/walkthroughs/startup.md#a40) and use the same strong password on each computer. Only the advanced [**Individually invited computers**](docs/DOWNLOADS.md#invitation-only-groups) option needs an invitation per device.
- **How should this computer behave?** Keep **Send and receive automatically** to start a service, choose **Send only** for a temporary sender, or **Ask before receiving** to approve incoming files. All three can start downloads.

Once the computers are connected, you can choose where each copy goes.

- **Skip folder selection** to use each computer’s default download folder, called **Default inbox** in GoSync. To remember a folder for future jobs, press **Ctrl+P**, highlight the computer, press **→** and choose an approved label with **Enter**.
- **Route one download** with **u**. Use **Space** to select computers and **→** to pick a folder on each. [Check the computers and folders](docs/walkthroughs/receiving.md#d44) before pressing **Enter** to start.
- **Check before leaving.** Press **Esc**, then **3** to see each copy. Use **Ctrl+C** for a fresh check. **Safe to disconnect** requires a signed confirmation from each explicit receiver. An unrestricted automatic job needs one confirmed service copy. Check the intended receiver before removing your local file.
- **Come back tomorrow.** Deleting a standalone download here leaves completed copies on the other computers in place. A new **Send only** session skips other devices’ downloads. On the receiver, `gosync` attaches to the service and closing the terminal leaves it running.

[Watch two computers](docs/media/walkthroughs/a33.gif) · [View the still](docs/media/walkthroughs/a33.png) · [Watch a receiver join mid-download](docs/walkthroughs/startup.md#a31) · [Linux Docker service](docs/DOCKER.md) · [Use Plex’s existing bind mounts](docs/DOCKER.md#use-your-plex-libraries) · [Pick a destination](docs/walkthroughs/receiving.md#d41)

#### Change another computer’s inbox with YOLO

For a laptop that sends downloads to a server, open **F2 → 4 Settings → Setup wizard** on each computer, or start with `gosync --setup`. Choose **2 Cascade → YOLO · password + peer controls**. Use **Space** to select answers and enter the same long, unique password on both computers.

- **Laptop** · Choose [Send only](docs/walkthroughs/startup.md#a46). The laptop skips incoming copies. Closing the last terminal stops sharing.
- **Server** · Choose [Send and receive automatically](docs/walkthroughs/startup.md#a44). The service keeps receiving after you close its terminal.

Review with **Enter** and apply with **a**. GoSync runs one peer per computer. If another service is active, review its ID before pressing **s** for [Stop & switch](docs/walkthroughs/startup.md#a47). For automatic receiving on both fresh computers, [`gosync --yolo`](docs/walkthroughs/startup.md#a45) starts a service on each. A regular password group has separate membership.

**Everyone in YOLO can see folder names and manage each receiver.** A send-only terminal keeps its own folders private. Press **Ctrl+P** on the laptop and highlight the server.

- To keep the server’s default inbox, press **→** and [choose an approved destination](docs/walkthroughs/receiving.md#d41) for your copies.
- To change the server’s default for future downloads and incoming copies, press **s → Default inbox**. Highlight a folder and press **Space**, or open it and choose **Use this folder** even when it has subfolders. Press **n** to create a subfolder. Review the full path and press **a** to apply. Existing files stay where they are.

![A laptop opens Desktop’s receiving settings, browses Desktop’s folders and chooses Projects as its new default inbox.](docs/media/walkthroughs/d52.gif)

[Join from the terminal](docs/walkthroughs/startup.md#a45) · [View the still](docs/media/walkthroughs/d52.png) · [Create an inbox](docs/walkthroughs/receiving.md#d53) · [What members can change](docs/PEER_SETTINGS.md#yolo)

### 3. Continue a project on another computer

Use [**Folder Sync**](docs/SETUP.md#folder-sync) to pick up work where you left it. Save a Go test on your laptop, wait for it to arrive on your desktop, then fix the code there. The fix travels back to the laptop. Any member can make the next edit.

[Set up a private project](docs/PROJECTS.md) with a separate identity for each computer. Seed the reviewed folder once and join with an empty folder on the other machine. Use `.gosyncignore` for secrets, dependencies and build output. **Edits, renames and deletions propagate in both directions.** Keep standalone download folders outside the project.

[Watch the Go test move between machines](docs/walkthroughs/folders.md#f94) · [Resolve concurrent edits](docs/PROJECTS.md#undo-a-change-or-resolve-a-conflict) · [Run sync in the background](docs/GUIDE.md#run-in-the-background)

### 4. Back up and recover

A synchronized deletion can reach every live replica. Keep an [independent encrypted backup](docs/RECOVERY.md) on protected storage. Give a stopped, up-to-date replica the public key. Keep the recovery key offline and the checksum in a separate trusted record. You can check a backup without decrypting it and restore on a clean computer without the old peers.

[Create an encrypted backup](docs/walkthroughs/maintenance-cli.md#f98) · [Check and recover it](docs/walkthroughs/maintenance-cli.md#f99) · [Watch a plain tar drill](docs/walkthroughs/maintenance-cli.md#f96) · [Find a deleted file on a replica](docs/walkthroughs/folders.md#f95)

## Where do the files go?

| Task | What happens to the files |
| --- | --- |
| Download | The local path is visible in Search. **D** on a result or **Ctrl+D** on a pasted link chooses a different local folder. |
| Send a copy | The receiving computer checks each part, then moves the finished copy to the approved folder. [Reset to Default inbox](docs/walkthroughs/receiving.md#d42) or [change a running transfer](docs/walkthroughs/receiving.md#d16). |
| Sync a project | Each peer has its own local path. Peers share supported files and folders that pass the exclusion rules. |
| Recover | A fresh directory holds the recovered files for review. No peer starts automatically. |

## One peer, several ways to use it

| What you want | How to do it |
| --- | --- |
| [Check activity](docs/walkthroughs/startup.md#a18) | `gosync --status` checks the host without starting one. |
| [Keep a download running](docs/walkthroughs/startup.md#a26) | Run `gosync --service` in a second shell on the same computer. This also enables receiving according to its policy. |
| [Use desktop controls](docs/DESKTOP.md) | Open GoSync from Applications or run `gosync --tray` with the macOS or Linux desktop package. |
| [Control receiving](docs/DOWNLOADS.md#receiving-and-final-locations) | Attach to the service and open **F2 → Settings** for Automatic, Manual or Off and approved destinations. |
| [Manage a receiver](docs/PEER_SETTINGS.md) | In **Peers**, highlight the receiver and press **s** for **Settings**. Choose YOLO for shared controls or grant one trusted device limited access. |
| [Send a folder once](docs/TRANSFER_SESSIONS.md) | Follow files written by another app and finish with **Finish and Verify**. |
| [Use a saved default workspace](docs/GUIDE.md) | Bare `gosync` starts that workspace until you [choose a new terminal default](docs/SETUP.md#existing-profiles-and-recovery). Use `gosync --config FILE` to open a specific workspace. |

To [build the current source](docs/INSTALLING.md#try-this-branch) with Go 1.25.1 or newer, run `go build -o gosync ./cmd/server` and use `./gosync` locally. Only download and share files you have permission to use.

[Download guide](docs/DOWNLOADS.md) · [Offline walkthroughs](docs/INSTALLING.md#read-the-guide-offline) · [Test results](docs/results/OVERNIGHT.md) · [Performance](docs/PERFORMANCE.md) · [Release process](docs/RELEASING.md) · [Apache 2.0](LICENSE)
