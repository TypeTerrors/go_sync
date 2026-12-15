# GoSync Desktop

[Install](INSTALLING.md) · [All desktop walkthroughs](walkthroughs/desktop.md) · [Downloads](DOWNLOADS.md) · [Folder transfers](TRANSFER_SESSIONS.md)

Open **GoSync** from Applications or run `gosync --tray` with the matching desktop package. The tray manages a persistent peer. To use a laptop only for sending, launch [`gosync` in a terminal](walkthroughs/startup.md#a05) without starting the tray or a login service.

[Open the tray during a temporary download](walkthroughs/startup.md#a16-ubuntu) to keep that peer running. The process, identity and job stay the same. Its saved receiving policy now applies. A terminal on this profile shows **Connected to service**. You can [close that terminal](walkthroughs/startup.md#a17) and follow progress in Activity.

**Quit Tray · keep peer running** leaves transfers running. **Stop GoSync** interrupts the peer’s work. To pause only a shared folder, use **Folder Sync → Pause or Resume Sync**. [See the lifecycle table](INSTALLING.md#what-stays-running).

[![Ubuntu Activity showing downloaded bytes, target sizes and transfer states](media/walkthroughs/e05-ubuntu.png)](walkthroughs/desktop.md#e05-ubuntu)

On macOS, [open the menu bar panel](walkthroughs/desktop.md#e01-macos) and [read live progress in Activity](walkthroughs/desktop.md#e03-macos). On Ubuntu, use the dashboard shown above. Where both versions are available, the walkthrough includes a link to the other platform.

## Install

The installer on the default branch retrieves the published release. For these development features use the [matching branch build](INSTALLING.md#try-this-branch).

| Machine | Native desktop package |
| --- | --- |
| Apple Silicon Mac | `gosync-desktop-darwin-arm64.zip` |
| Intel Mac | `gosync-desktop-darwin-amd64.zip` |
| Linux with dpkg and APT, Intel/AMD | `gosync-desktop-linux-amd64.deb` |
| Linux with dpkg and APT, ARM64 | `gosync-desktop-linux-arm64.deb` |

### macOS

[Unzip the package and move GoSync.app](walkthroughs/startup.md#a02-macos) into Applications or your user’s Applications folder. Keep it there so its per-user LaunchAgent can find the bundled command. The supported target is macOS 12 or newer.

**Choose how to share before opening the app for the first time.** Opening a fresh installation directly uses Open LAN. To choose Solo or an invitation group instead, run the bundled command with `--tray --setup` as shown in [installation](INSTALLING.md#macos). Once you have saved a profile, [open the app](walkthroughs/startup.md#a04-macos) and check the menu bar.

The app is ad-hoc signed. It has no Developer ID signature or notarization. Verify its origin before using **System Settings → Privacy & Security → Open Anyway** if Gatekeeper blocks it. Managed Macs can disallow exceptions. Leave Gatekeeper enabled.

Allow local-network access and permission to open Terminal when requested. The bundled app and a program launched from an SSH session can have different macOS privacy permissions. Check **Privacy & Security → Local Network**, **Automation** and **View Logs…** if the background peer cannot reach another device. [Earlier Mac measurements](results/automatic-receiving-macos.md) cover a previous build.

With a GoSync window focused, **⌘1** opens Activity, **⌘,** opens [Settings](walkthroughs/desktop.md#e14-macos), **⌘W** [closes that window](walkthroughs/desktop.md#e51-macos), **⌘M** [minimizes it](walkthroughs/desktop.md#e52-macos) and **⌘Q** [quits the menu bar app](walkthroughs/desktop.md#e23-macos). The Edit menu can [copy a detail](walkthroughs/desktop.md#e48-macos), [select its full text](walkthroughs/desktop.md#e50-macos) or [paste a folder path](walkthroughs/desktop.md#e49-macos).

| On a Mac | Native walkthroughs |
| --- | --- |
| Choose a profile | [Solo](walkthroughs/desktop.md#e42-macos) · [Create a group](walkthroughs/desktop.md#e44-macos) · [Join](walkthroughs/desktop.md#e43-macos) · [Select an existing profile](walkthroughs/desktop.md#e47-macos) |
| Set up Folder Sync | [First launch](walkthroughs/desktop.md#e45-macos) · [Import a configuration](walkthroughs/desktop.md#e46-macos) · [Open the folder](walkthroughs/desktop.md#e10-macos) · [Rescan](walkthroughs/desktop.md#e11-macos) · [Pause](walkthroughs/desktop.md#e27-macos) · [Resume](walkthroughs/desktop.md#e28-macos) |
| Follow a download | [Open Terminal](walkthroughs/desktop.md#e02-macos) · [Attach the tray](walkthroughs/startup.md#a16-macos) · [Check peers](walkthroughs/desktop.md#e04-macos) · [Open a live job](walkthroughs/desktop.md#e05-macos) · [Review an offer](walkthroughs/desktop.md#e06-macos) |
| Send or receive | [Transfer Manager](walkthroughs/desktop.md#e07-macos) · [Send a folder](walkthroughs/desktop.md#e08-macos) · [Find a received folder](walkthroughs/desktop.md#e18-macos) · [Add a destination](walkthroughs/receiving.md#d09-macos) · [Allow a sender](walkthroughs/desktop.md#e34-macos) |

### Ubuntu

[Install the .deb](walkthroughs/startup.md#a03-ubuntu) using APT or a graphical package manager. These walkthroughs use Ubuntu Desktop 24.04. See [Linux desktop requirements](INSTALLING.md#linux-desktop) for other Debian-family systems. The peer runs as your own user. On GNOME, enable **Ubuntu AppIndicators** or **AppIndicator and KStatusNotifierItem Support**. The package recommends `gnome-shell-extension-appindicator`.

Choose **[Open Dashboard](walkthroughs/desktop.md#e01-ubuntu)**. Some panels also open it when you click the indicator. The dashboard shows a graph, counters and quick actions. **Ctrl+O** opens the sync folder from the dashboard. **Ctrl+R** requests a rescan, **Ctrl+,** opens Settings and **Ctrl+Q** quits the tray. In Activity and Settings, **Ctrl+1** opens Activity and **Ctrl+W** or **Esc** closes the current window.

Use GNOME Terminal, Konsole, Xfce Terminal or xterm. If launching a terminal fails, [open one yourself](walkthroughs/desktop.md#e25-ubuntu) and run `gosync --mode=terminal` for downloads or `gosync tui` for an existing folder host.

## First launch

Opening the desktop app starts a receiving service on a fresh profile. The tray and terminal share it. [Open LAN](DOWNLOADS.md#connect-your-computers) allows compatible nearby devices to exchange downloads automatically. It gives them no access to your sync folders. Only use it where you trust every connected network.

No invitation is required for automatic sharing or a shared password. To restrict membership, run `gosync --tray --network -` in a terminal on each new device and enter the same strong password at the shared network phrase prompt. The profile remembers a derived key. Later you can launch from Applications.

To let every computer manage the other members’ receiving settings, run **`gosync --tray --yolo`** from a terminal on each fresh profile. Enter the same unique password privately. You can also select [YOLO in the terminal wizard](walkthroughs/startup.md#a44) and open the tray on that profile. Choose a receiving role for the tray. A YOLO **Send only** profile runs in the terminal and cannot be promoted to a service by the tray. A regular password group stays separate.

For the native choices below, run `gosync --tray --setup` on a new profile. Regular launches skip this dialog. The [terminal wizard](SETUP.md) at `gosync --setup` offers **Solo**, **Cascade** and **Folder Sync**. In [Cascade](SETUP.md#cascade) choose who can participate and whether to receive automatically, send only or ask before receiving. For remote settings use [Peers in the terminal](PEER_SETTINGS.md).

| Choose | Result |
| --- | --- |
| [Use this computer only](walkthroughs/desktop.md#e42-ubuntu) | Search and download locally. LAN mirroring and discovery stay off. |
| [Create a group](walkthroughs/desktop.md#e44-ubuntu) | Start a peer and create a private trust group. [Invite each additional device once](DOWNLOADS.md#invitation-only-groups). |
| [Join a group](walkthroughs/desktop.md#e43-ubuntu) | Select the private invitation directory from the issuing device. This computer can receive automatically. |
| [Set up folder sync](walkthroughs/desktop.md#e45-ubuntu) | Open Settings. **Choose Folder…** prepares a permanent Open LAN workspace. Read the warning before continuing. |
| [Use existing configuration](walkthroughs/desktop.md#e46-ubuntu) | Select a YAML or JSON workspace. This preserves its original configuration, state and security mode. |

Existing users with more than one saved setup can [select a profile](walkthroughs/desktop.md#e47-ubuntu). Opening or importing a permanent folder leaves it stopped until you choose **Start**. A previously stopped downloads profile also waits for an explicit start.

**Permanent folder sync has its own Open LAN setting.** That setting allows other computers in the same LAN group to read, modify and delete files in your shared folder without authentication or encryption. Automatic folder transfers can also write to the incoming folder. Use only a trusted network, keep backups and [configure mutual TLS](GUIDE.md#provision-trusted-peers) for authenticated access. Download mirroring requires mutual TLS even on a legacy workspace.

## Reading the menu

| Menu action | What to look for |
| --- | --- |
| [Search & Download…](walkthroughs/desktop.md#e02-ubuntu) | Open the terminal with search focused. Use **3** to expand Transfers or **F2** to navigate. |
| [Activity…](walkthroughs/desktop.md#e03-ubuntu) | Read the graph and current health. A solid teal line shows incoming traffic and a dashed purple line shows outgoing traffic. |
| [Open Downloads Folder](walkthroughs/desktop.md#e09-ubuntu) | Open this computer’s download inbox. For a moved file, inspect **f** in the selected job instead. |
| Folder Sync | [Open Sync Folder](walkthroughs/desktop.md#e10-ubuntu), [Rescan Now](walkthroughs/desktop.md#e11-ubuntu), [pause](walkthroughs/desktop.md#e27-ubuntu) or [resume](walkthroughs/desktop.md#e28-ubuntu) a permanent workspace. |
| [Transfer Manager…](walkthroughs/desktop.md#e07-ubuntu) or [Send a Folder…](walkthroughs/desktop.md#e08-ubuntu) | Manage temporary transfers or start at the source picker. |
| [Start GoSync](walkthroughs/desktop.md#e12-ubuntu) · [Stop GoSync](walkthroughs/desktop.md#e13-ubuntu) | Control this peer. Review active jobs before stopping. A [foreground host](walkthroughs/desktop.md#e26-ubuntu) stays under its original owner. |
| [Settings…](walkthroughs/desktop.md#e14-ubuntu) · [View Logs…](walkthroughs/desktop.md#e20-ubuntu) | Check the profile, receiving policy and login options or inspect recent events. Keep logs private. |
| Launch at Login | Choose [peer startup](walkthroughs/desktop.md#e21-ubuntu) and [tray visibility](walkthroughs/desktop.md#e22-ubuntu) independently. |
| [Quit Tray · keep peer running](walkthroughs/desktop.md#e23-ubuntu) | Leave the background work running without the indicator. |

### Activity

- **[Peers](walkthroughs/desktop.md#e04-ubuntu)** shows discovered devices and recent folder connections. Select a row to inspect its identity. A recently successful sync is a historical observation.
- In [YOLO](PEER_SETTINGS.md#yolo), double-click a live receiver in **Peers** to open its settings in Terminal. Check the ID, then choose **Default inbox** to [browse folders](walkthroughs/receiving.md#d52) or [create a new inbox](walkthroughs/receiving.md#d53). Offline and historical entries cannot open these controls.
- **[Transfers](walkthroughs/desktop.md#e05-ubuntu)** shows locally verified download bytes and target sizes. Permanent folder rows count payload received on that attempt, excluding blocks reused from disk. Double-click a live download or [folder session](walkthroughs/desktop.md#e29-ubuntu) to open it by ID. Rows with the same name can be different jobs.
- **[Attention](walkthroughs/desktop.md#e06-ubuntu)** collects pending offers, storage problems and peer or scan errors. Inspect the row for details. Historical snapshots are marked and cannot open a live job.

## Controls and existing CLI configurations

### Download destinations

Choose **Settings → Download Destinations…** while the peer is running. The [default inbox](walkthroughs/desktop.md#e30-ubuntu) works automatically. Change the receiving mode to [Manual](walkthroughs/desktop.md#e31-ubuntu), [Off](walkthroughs/desktop.md#e32-ubuntu) or [Automatic](walkthroughs/desktop.md#e33-ubuntu).

To let a particular sender request an automatic final move, [add a named folder](walkthroughs/receiving.md#d09-ubuntu), edit it and [allow that sender](walkthroughs/desktop.md#e34-ubuntu). A name is enough. Sharing a folder hint is optional. You can [rename](walkthroughs/desktop.md#e36-ubuntu), [show](walkthroughs/desktop.md#e37-ubuntu) or [hide the hint](walkthroughs/desktop.md#e38-ubuntu), [revoke a sender](walkthroughs/desktop.md#e35-ubuntu) or [remove the location](walkthroughs/desktop.md#e39-ubuntu). Published files stay intact. The [source can remember the choice](DOWNLOADS.md#pick-or-remember-the-final-location).

### Temporary transfers

Use an [invitation-only service](DOWNLOADS.md#invitation-only-groups) or a managed folder workspace for temporary transfers. For a directory that changes over time, use **Send a Folder…**. Start with a populated or empty directory. Select receiving peers with **Space**, review and start. Once the other program has finished writing, choose **Finish and Verify**. [See the folder steps](walkthroughs/folders.md).

Use **Open Incoming Folder** for the [temporary session inbox](walkthroughs/desktop.md#e18-ubuntu). To change it, stop the peer first and use **[Choose Incoming Folder…](walkthroughs/desktop.md#e17-ubuntu)**. Older sessions keep their destinations. The [temporary transfer policy](TRANSFER_SESSIONS.md#receiving-policies) is independent of download destination rules.

### Permanent workspace

Stop the original foreground process or named service before changing profiles. [Use Existing…](walkthroughs/desktop.md#e16-ubuntu) preserves the existing identity and history. For a separate workspace, [Choose Folder…](walkthroughs/desktop.md#e15-ubuntu) uses the existing known configuration for that folder or creates a new one. State must remain outside the sync root.

Desktop management requires an explicit `state-dir`. Keep its original value and remove any one-time `bootstrap` option after initializing. YAML variables must be available to the service. [Open Config Folder](walkthroughs/desktop.md#e19-ubuntu) on Ubuntu or **Show in Finder** on macOS to locate the files. Stop the workspace before editing paths.

The app manages one login service per user. Ubuntu can adopt the original unmodified `deploy/gosync.service`, backing it up as `gosync.service.before-desktop` and restoring it on removal. Custom units and `gosync@NAME` instances remain separate.

## Background lifecycle and removal

Enable **Start peer at login** for [unattended receiving](walkthroughs/desktop.md#e54-ubuntu). Enable only **Show tray app** or **Show menu bar app** for [an idle indicator](walkthroughs/desktop.md#e53-ubuntu). You can [disable startup](walkthroughs/desktop.md#e40-ubuntu) or [hide the icon](walkthroughs/desktop.md#e41-ubuntu) independently. The tray entry uses `--login` to observe the selected profile without launching a peer. Manually opening the app can start an idle standalone peer. If you explicitly stopped it, choose **Start GoSync** when ready.

- Ubuntu uses the systemd user unit `gosync.service` and journald. The graphical tray uses XDG autostart. A user service can survive logout depending on lingering and session policy.
- macOS uses `~/Library/LaunchAgents/com.typeterrors.gosync.plist` and `~/Library/Logs/GoSync/daemon.log`. Its per-user service ends at logout. The optional tray agent is `com.typeterrors.gosync.tray.plist`.

For removal, finish active transfers, stop any separately supervised or detached host and choose **Settings → [Remove Service…](walkthroughs/desktop.md#e24-ubuntu)**. This removes GoSync’s managed login integration and closes the tray. Then uninstall the package or trash the app. Configurations, history, downloaded files and logs remain on disk.

## Troubleshooting

Check [startup and update issues](INSTALLING.md#troubleshooting-and-removal) and [download or destination problems](DOWNLOADS.md#troubleshooting). If the host will not start, use **View Logs…** to check the selected state path, permissions, occupied port and certificate expiration. Keep the original database. A second instance cannot safely own the same state.

## Building and validation

Run `make desktop` on the target OS and architecture with Go 1.25.1+, a native C compiler and Python 3. Linux needs `dpkg-deb` and `dpkg-shlibdeps` (from `dpkg-dev`). The packager reads the tray binary’s imported symbols to set its library dependencies. macOS needs Xcode Command Line Tools and the system packaging utilities. Native artifacts land in `dist/`.

```sh
CGO_ENABLED=1 go test -race -tags desktop ./internal/desktop/... ./cmd/tray
go vet -tags desktop ./...
# Ubuntu
xvfb-run -a /usr/bin/python3 scripts/test-dashboard.py
# macOS
sh scripts/test-macos-windows.sh
```

[Desktop dependencies](DESKTOP_DEPENDENCIES.md) · [Shared host verification](results/PEER_LIFETIME.md) · [Ubuntu test sessions](demo/UBUNTU.md) · [Release checks](RELEASING.md)
