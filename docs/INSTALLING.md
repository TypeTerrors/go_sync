# Install and start GoSync

[GoSync](../readme.md) · [First launch](DESKTOP.md#first-launch) · [Startup walkthroughs](walkthroughs/startup.md) · [Release process](RELEASING.md)

## Try this branch

[Install the latest published package](#install-a-published-release) for everyday use. Check `gosync --version` on each device. If the controls in this checkout are newer than the published release, use a matching build from the same commit.

- **[Linux desktop](#linux-desktop)** · In the directory containing the native package, run `sudo apt-get install --no-remove ./gosync-desktop-linux-$(dpkg --print-architecture).deb`. Open **GoSync** from Applications. [Watch the Ubuntu installation](walkthroughs/startup.md#a03-ubuntu).
- **macOS 12+** · [Open the matching desktop ZIP in Finder and move GoSync.app](walkthroughs/startup.md#a02-macos) to Applications. Follow the [Mac first-launch steps](#macos) to choose a profile before opening the app.
- **CLI only** · From the checkout with Go 1.25.1 or newer, run `go build -o gosync ./cmd/server`. Use `./gosync` in place of `gosync` for the examples. A standalone CLI supports the terminal and background modes. Desktop mode needs the companion in the native package.

You can build the native desktop package with `make desktop` on each supported system. See [build dependencies](DESKTOP.md#building-and-validation). An Apple Silicon CLI by itself contains no menu-bar app.

### macOS

Opening the app directly on a fresh profile starts an Open LAN receiver. It can exchange downloads automatically without invitations. Use this only if you trust every connected LAN. To choose first, open Terminal. Set `APP` to the installed copy. Use `/Applications/GoSync.app` for a system-wide installation.

```sh
APP="$HOME/Applications/GoSync.app"
export PATH="$APP/Contents/MacOS:$PATH"
gosync --version
gosync-desktop --version
gosync --setup
```

Both versions should show the same commit. The [terminal wizard](SETUP.md) opens on Solo. Choose [Cascade](SETUP.md#cascade) for automatic copies, a shared password or individual invitations. For a temporary sender, use the terminal alone. Opening the tray starts or attaches to a service.

The separate `gosync --tray --setup` dialog on a fresh profile offers [Use this computer only](walkthroughs/desktop.md#e42-macos), [create a group](walkthroughs/desktop.md#e44-macos), [join by invitation](walkthroughs/desktop.md#e43-macos) or [import an existing configuration](walkthroughs/desktop.md#e46-macos). Check [Mac permissions](DESKTOP.md#macos) if the app cannot open Terminal.

## Read the guide offline

The desktop package includes searchable steps, commands and results. Open `/usr/share/doc/gosync-desktop/Walkthroughs.html` on Ubuntu. On macOS, choose **Show Package Contents** on GoSync.app and open `Contents/Resources/Walkthroughs.html`.

For the animations, extract the separate `gosync-walkthroughs.zip` with its media folder intact and open `GoSync/index.html`. Press **/** to find a key, command or task, **Enter** to open the first match and **Esc** to clear the search. Select **Play GIF** when you want motion. The [recording guide](demo/README.md#export-an-offline-guide) explains how to build this archive from the checkout.

## Start a peer

For [a torrent on this computer](walkthroughs/startup.md#a32), run `gosync` and paste a magnet or search for a title. Press **F1** for the optional tour. A fresh quick launch shares automatically on Open LAN. Use it only on a trusted network. To keep downloads local or create a private group, start with [`gosync --setup`](SETUP.md).

For [a copy on another computer](walkthroughs/startup.md#a33), also run `gosync --service` on that computer or [use Docker](DOCKER.md). It can join after you open the laptop. **Ctrl+P** shows receivers and optional folders.

For edits in both directions, [set up permanent project sync](PROJECTS.md). For an independent archive, [back up a stopped replica](RECOVERY.md).

| Start from | What happens |
| --- | --- |
| `gosync` in a fresh interactive terminal | [Search opens](walkthroughs/startup.md#a05) on a temporary **Send only** peer. It [discovers services](walkthroughs/startup.md#a29) and sends what you start here. Files from elsewhere stay off this device. |
| `gosync` on a running downloads service | **Connected to service** means the terminal controls the existing host and keeps its receiving policy. Closing the terminal leaves the service running. |
| `gosync --service` | [Start or reuse a persistent peer](walkthroughs/startup.md#a06). A fresh profile receives automatically. [Starting it mid-download](walkthroughs/startup.md#a26) keeps the same process, identity and transfer. |
| `gosync --service --foreground` | [Run under a supervisor](walkthroughs/startup.md#a07) or Docker. Use that supervisor to stop it. |
| **GoSync** in Applications or `gosync --tray` | Open [desktop controls](walkthroughs/startup.md#a04-ubuntu) for a persistent peer. **Search & Download…** opens the terminal on it. |
| `gosync --status` | [Check without starting](walkthroughs/startup.md#a18). Add `--json` for the role, process owner and delivery details. |
| `gosync --service --network -` | [Enter a shared phrase](walkthroughs/startup.md#a24) once per device to restrict membership. On the laptop use `gosync --mode=terminal --network -`. |
| `gosync --setup` or `gosync --mode=terminal --setup` | [Preview Solo, Cascade and Folder Sync](walkthroughs/startup.md#a36). Press **Enter** to review and **a** to apply. Existing profiles stay intact. |
| `gosync --tray --setup` | Open the [native desktop choices](DESKTOP.md#first-launch) on a new profile. |
| `gosync peer admin list` | Check [delegated permissions](PEER_SETTINGS.md) on a running receiver. This command never starts a service. |
| `gosync` with a saved default permanent workspace, or `gosync --config FILE` | Run the existing foreground sync service. Choosing **Use now & make default** for Solo or Cascade changes future interactive launches. Explicit configuration paths and non-interactive workspace scripts retain their startup behavior. |

The original commands still work. `downloads` and `--mode=terminal` open the terminal, `--mode=desktop` opens the tray, and `--mode=background` or `peer start` starts a service. `downloads host` runs in the foreground. `peer status` is read-only. `peer attach` can start a service.

**For a receiver that needs no attention**, [start the peer](DOWNLOADS.md#connect-your-computers) and enable **Start peer at login** in Settings. Leave receiving on **Automatic**. You can keep the tray hidden. To leave it running in this login session, `gosync --service` is sufficient. [A returning service can recover missed files](walkthroughs/receiving.md#d39) from a service that retained them.

A deliberate stop stays in effect when you reopen the tray or terminal. Use **Start GoSync** or `gosync --service` to restart a downloads profile. `gosync --status --json` reports `manually_stopped` after an explicit stop. [Closing a send-only terminal normally](walkthroughs/startup.md#a27) leaves no stop marker. A stopped permanent workspace needs **Start GoSync** or its original supervisor. Opening the terminal does not silently start syncing shared folders.

GoSync runs **one peer per computer**. Reopening the terminal or tray attaches to the selected peer. To [switch between saved Solo and Cascade setups](SETUP.md#existing-profiles-and-recovery), open **F2 → 4 Settings → p Saved profiles** or press **p** in `gosync --setup`. Review with **Enter**. Use **a** to confirm, or **s** for [Stop & switch](SETUP.md#switch-away-from-a-running-service) when a different idle service is running. A manually stopped profile asks for **Restart & make default**.

On Linux, the limit applies across logins and profiles in the same network namespace, including host-network containers. Separate container networks and VMs are independent. On macOS it applies across logins on the machine. If an older release left multiple hosts, stop the extras through their original owners before switching. For scripts, `gosync peer select --profile DIR` and `gosync peer select --config FILE` save a default without stopping a running host. A one-off `--state-dir DIR` connects to an existing daemon.

## What stays running?

| Action | Background work | Interface and next login |
| --- | --- | --- |
| **Ctrl+C** or **q** in navigation on a temporary peer | The last terminal checks for unfinished work and a fresh service copy for every shared job. **Keep running** is the default if either check fails. | **Quit and resume later** keeps local progress. In Transfers use **p** to resume or **r** to retry delivery of a retained file. Closing the terminal window abruptly can skip the warning. |
| Close a terminal attached to a service | Downloads, relays, folder sessions and sync continue on the host. | Reopen [the same job](walkthroughs/downloads-cli.md#f35) from the tray or terminal. |
| Close Settings or Activity | No change. | The tray stays available. |
| **Quit Tray · keep peer running** | No change. [See the running peer](walkthroughs/desktop.md#e23-ubuntu). | The tray closes. Its login setting stays as selected. |
| **Pause or Resume Sync** | Only permanent sync pauses. Downloads and temporary transfers continue. | Resume from the same control. |
| **Stop GoSync** or `gosync peer stop` | Interrupts this host’s jobs. Check for active work before confirming with `--force`. Other devices keep their copies. | The tray can stay open. A stop leaves login settings unchanged. |
| Sign out of macOS | A per-user LaunchAgent ends at logout. | The two login switches control which components return at sign-in. |
| Last Ubuntu logout | A normal systemd user service ends with its user manager. Other sessions, lingering and local policy can keep it alive. | The graphical tray closes. [Watch a login cycle](walkthroughs/startup.md#a20-ubuntu). |
| Close the shell running a foreground daemon | A supervisor or shell can end it. A detached process has no guarantee across logout or reboot. | For unattended use configure login startup or a [dedicated service](GUIDE.md#run-in-the-background). |

The two switches work independently. [Start only the peer](walkthroughs/desktop.md#e54-ubuntu), [show only the tray](walkthroughs/desktop.md#e53-ubuntu), enable both or leave both off. Disabling startup affects **future** logins. It leaves a running process alone. After upgrading an older tray autostart entry, turn **Show tray app** or **Show menu bar app** off and on once to write the current launch command.

## Install a published release

On macOS or a compatible Linux desktop, run as your normal desktop user.

```sh
curl -fsSL https://raw.githubusercontent.com/TypeTerrors/go_sync/main/install.sh | bash
```

The installer selects a published package for your architecture, checks its SHA-256 digest and opens GoSync when a graphical session is available. Linux asks for administrator access only after APT checks the dependencies. macOS installs in `~/Applications/GoSync.app` by default. Review the options below before using this on a machine with an existing installation.

For a fresh profile, opening GoSync starts **Open LAN**. To choose Solo or a private group first, install without opening the app, then run `gosync --setup`. On a Mac, [add the bundled CLI to your terminal path](#macos) first.

```sh
curl -fsSL https://raw.githubusercontent.com/TypeTerrors/go_sync/main/install.sh | bash -s -- --no-launch
```

**Trust matters.** On Open LAN, nearby GoSync installations can receive your shared downloads. An automatic service can also receive theirs. Use a strong shared phrase on every device before downloading on a shared network. The older **Open LAN** option for permanent folders lets other peers in the same LAN group read, edit and delete shared files without authentication or encryption. Only use it on an isolated, trusted network. Keep separate backups and use [mutual TLS](GUIDE.md#trusted-lan-setup) for authenticated folder sync.

## Platform notes

**Mac:** builds are ad-hoc signed, not Developer ID signed or notarized. If
Gatekeeper blocks the app, verify the source and use **System Settings → Privacy
& Security → Open Anyway** where available. Managed Macs can prohibit exceptions.
The installer never disables Gatekeeper or removes quarantine attributes. The
menu-bar icon has no Dock icon. Allow local-network access if prompted.

### Linux desktop

The same installer works with Debian-family package tools. It uses `dpkg --print-architecture` to choose `amd64` or `arm64`, then checks the downloaded package name and architecture with `dpkg-deb`. APT simulates installation against your current package lists before asking for administrator access. Both the simulation and installation refuse to remove packages.

Ubuntu 24.04 is the build and desktop test platform. Other distributions, including Pop!_OS, go through the same package checks. A successful dependency check alone cannot confirm tray support on your desktop. The Pop!_OS 22.04 graphical session has not been tested.

- **Installer** · Use Bash, curl, SHA-256 tools, dpkg, APT, `pgrep` (procps) and sudo. Python 3 selects the latest release unless you pass an exact tag.
- **Runtime** · Current packages require glibc 2.34 or newer. APT also checks for systemd, Zenity, xdg-utils, Python 3 with GTK 3, GObject and Cairo bindings, and librsvg. Read APT’s explanation if a dependency is missing. If your package lists are stale, run `sudo apt-get update` and retry.
- **Tray** · Sign in to a graphical session with a D-Bus session bus, systemd user services and AppIndicator support. On GNOME, enable `gnome-shell-extension-appindicator` in Extensions if needed.
- **Headless or terminal only** · Download `gosync-linux-amd64` or `gosync-linux-arm64` and `SHA256SUMS` from the [same release](https://github.com/TypeTerrors/go_sync/releases). Verify the binary against its checksum and make it executable. The standalone CLI can run `gosync --service` without the GTK desktop package.

## Updating an existing installation

**Changed terminal lifetime.** Earlier versions left the downloads host running after the last window closed. The [last standalone terminal](walkthroughs/startup.md#a27) now ends the temporary peer. Previously accepted incoming jobs wait for a service. A local interrupted job waits for [Resume](walkthroughs/transfers.md#c28). A [returning laptop](walkthroughs/startup.md#a28) can send another file without downloading old jobs. For unattended receiving or relay, start `gosync --service` or use the login service. Existing background hosts continue until stopped. Older receivers can transfer data but cannot prove a saved copy to the new sender. Upgrade the receiving services before depending on [**Safe to disconnect**](DOWNLOADS.md#when-can-i-close-the-laptop). If a receiver finished on an older version, keep the file on the source, restart that same receiver with its existing identity and use [Retry delivery](walkthroughs/transfers.md#c29) from the source's retained history.

**Scripts that inspect jobs.** `gosync downloads list` and `gosync destinations list` now report an error if no peer is running. An inspection after closing the laptop terminal leaves receiving off. Use `gosync --status --json` to check `running`. If a script relied on listing to start a receiver, start it explicitly with `gosync --service`.

1. Check `gosync --status` (or `gosync peer status` on older versions) and finish active moves. Choose **Stop GoSync**, then **Quit Tray**. Stop any separate CLI daemon through its owner.
2. Keep the previous binaries. Back up the stopped profile including identity, private state, configuration and any data you need to restore. Keep this backup private and separate from synchronized folders.
3. Install the matching package. Use the same release installer only when updating to a published release.
4. Open GoSync. Check the selected profile before choosing **Start GoSync**. Compare the device and group, inbox, policy, login settings and history with your previous setup. Try a small test transfer.

For rollback, stop the new host and keep its current data separately. Restore the previous program and its matching stopped state together. Preserve files created since the backup. Avoid opening a newer database with an older binary. Never run the restored identity and the upgraded one at the same time.

Restore the original inbox **in place** on the original volume. Recreating a directory with the same name can change its identity. **Needs folder** protects a paused download from writing to the wrong disk. Reconnect the original volume and retry. A different folder must be chosen through the receiving controls, never by editing a saved volume identifier.

Updates preserve configuration, synchronized files, security settings, and state.
A running daemon/tray or loaded Mac LaunchAgent blocks replacement. On macOS an
existing `/Applications/GoSync.app` is updated in place if writable. If both the
system and user Applications folders contain GoSync, select the intended one with
`--app-dir`. Administrator-owned apps can be updated manually using Finder.
An unsuccessful Mac app replacement restores the old app where possible; if
restoration cannot complete, the installer prints the retained backup location.

A CLI installation can be adopted through **Settings → Use Existing…**, keeping its explicit state directory. See [migration details](DESKTOP.md#controls-and-existing-cli-configurations).
The tray manages one configuration and does not replace custom service units.

## Download first, inspect, then run

Piping a script to Bash executes code from this repository. If you prefer to
inspect it first:

```sh
curl -fsSL https://raw.githubusercontent.com/TypeTerrors/go_sync/main/install.sh -o install-gosync.sh
less install-gosync.sh
bash install-gosync.sh
```

Both methods trust the repository and its HTTPS downloads. A checksum detects a
mismatched or corrupted package; it is not an independent publisher signature.
Manual `.app` and `.deb` downloads remain available in
[GitHub Releases](https://github.com/TypeTerrors/go_sync/releases).

## Options

Pass options to the downloaded script, or append `-s -- OPTIONS` after `bash` in
the copy/paste command.

| Option | Behavior |
|---|---|
| `--no-launch` | Install without opening the tray. Useful for managed deployment. |
| `--version TAG` | Install an exact `v_<6-character SHA>.<hex timestamp>` release. |
| `--app-dir /absolute/directory` | Choose the Mac directory containing `GoSync.app`. |
| `--download-only DIR` | Save the verified native package and checksum without installing. On Linux this requires dpkg and dpkg-deb, skips APT and leaves running peers alone. Existing output files are preserved. |
| `--github-auth` | Use the authenticated GitHub CLI for private repository access. |
| `--help` | Show supported options. |

The installer targets the native architecture, including Apple Silicon when the
Terminal is running under Rosetta. Unsupported architectures stop before
installation. Linux root automation may use `--no-launch`. Run without `sudo`
on a desktop so the UI belongs to your own session.

### Private repository access

The public command works after the repository becomes public. While it is
private, collaborators with an authenticated [GitHub CLI](https://cli.github.com/)
can use:

```sh
gh api repos/TypeTerrors/go_sync/contents/install.sh -H 'Accept: application/vnd.github.raw+json' | bash -s -- --github-auth
```

GitHub authentication is used only to read the script and release assets. No
credentials are written to GoSync's configuration or copied to another computer.

## Troubleshooting and removal

- **404 fetching the script:** a private repository is invisible to anonymous
  requests. Use the collaborator method above until public access is enabled.
- **No compatible release:** a release may still be building. Retry once all
  desktop assets are published, or choose an existing complete tag.
- **Checksum/signature failure:** installation stops. Retry the download; report
  a persistent mismatch rather than bypassing verification.
- **GoSync is running:** stop the daemon and quit the tray before updating.
- **Linux package error** · Check [desktop requirements](#linux-desktop) and the APT error. Resolve package locks, access or repository problems before retrying. Existing configuration is preserved.
- **No icon after installation:** open GoSync from Applications; on GNOME check
  the AppIndicator extension. On macOS check Gatekeeper and privacy permissions.

To uninstall, first stop any detached peer. Use **Settings → Remove Service…** if you installed login integration. Then remove the Linux package with the graphical package manager
or trash `GoSync.app`. Configuration, synchronized files, history and logs remain.
[Service lifecycle and removal details](DESKTOP.md#background-lifecycle-and-removal).
