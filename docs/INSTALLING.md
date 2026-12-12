# Install and start GoSync

[GoSync](../readme.md) · [First launch](DESKTOP.md#first-launch) · [Startup walkthroughs](walkthroughs/startup.md) · [Release process](RELEASING.md)

## Try this branch

The download, destination and shared peer controls in these guides require a **matching development build**. Check `gosync --version` on each device. The public installer follows published releases, which may have older controls.

- **Ubuntu Desktop 24.04+** · In the directory containing the native package, run `sudo apt install ./gosync-desktop-linux-$(dpkg --print-architecture).deb`. Open **GoSync** from Applications. [Watch the installation](walkthroughs/startup.md#a03-ubuntu).
- **macOS 12+** · Open the matching desktop zip in Finder, move **GoSync.app** to Applications and open it there. The companion command is inside the app. If you installed in your own Applications folder, run `export PATH="$HOME/Applications/GoSync.app/Contents/MacOS:$PATH"` in the current shell. For system Applications, use `/Applications/GoSync.app/Contents/MacOS` instead. See [Mac permissions](DESKTOP.md#macos).
- **CLI only** · From the checkout with Go 1.25.1 or newer, run `go build -o gosync ./cmd/server`. Use `./gosync` in place of `gosync` for the examples. A standalone CLI supports the terminal and background modes. Desktop mode needs the companion in the native package.

You can build the native desktop package with `make desktop` on each supported system. See [build dependencies](DESKTOP.md#building-and-validation). An Apple Silicon CLI by itself contains no menu-bar app.

## Read the guide offline

The development desktop package includes searchable steps, commands and results. Open `/usr/share/doc/gosync-desktop/Walkthroughs.html` on Ubuntu. On macOS, choose **Show Package Contents** on GoSync.app and open `Contents/Resources/Walkthroughs.html`.

For the animations, extract the separate `gosync-walkthroughs.zip` with its media folder intact and open `GoSync/index.html`. Press **/** to find a key, command or task, **Enter** to open the first match and **Esc** to clear the search. Select **Play GIF** when you want motion. The [recording guide](demo/README.md#export-an-offline-guide) explains how to build this archive from the checkout.

## Start a peer

Pick a starting point. The terminal and tray control the same selected profile. They can stay open together.

| Start from | What happens |
| --- | --- |
| **GoSync** in Applications or `gosync --mode=desktop` | Open desktop controls. **Search & Download…** opens the terminal on this peer. [Ubuntu example](walkthroughs/startup.md#a04-ubuntu) |
| `gosync --mode=terminal` or `gosync downloads` | [Open Downloads](walkthroughs/startup.md#a05). A fresh profile [discovers download peers automatically](walkthroughs/startup.md#a23). Existing profiles keep their settings. |
| `gosync --mode=background` or `gosync peer start` | [Start the selected downloads peer](walkthroughs/startup.md#a06) with no window. On a clean machine this starts Open LAN. |
| `gosync --mode=background --network -` | [Enter a shared phrase](walkthroughs/startup.md#a24) once on each device to restrict membership. Use `--mode=terminal` to open Search too. |
| `gosync --mode=terminal --setup` or `gosync --mode=desktop --setup` | On a new profile, choose local use or [an invitation-only group](DOWNLOADS.md#invitation-only-groups). |
| `gosync peer status` | [Check without starting](walkthroughs/startup.md#a18). Add `--json` for structured output. `peer attach` can start a peer and print status. |
| `gosync downloads host --profile DIR` | [Keep the host in the foreground](walkthroughs/startup.md#a07) for a supervisor. Use its controls to stop it. |
| `gosync` or `gosync --config FILE` | Run the saved permanent workspace as a foreground service. Existing scripts keep their original behavior. |

**For a receiver that needs no attention**, [start the peer](DOWNLOADS.md#connect-your-computers) and enable **Start peer at login** in Settings. Leave receiving on **Automatic**. You can keep the tray hidden. For one session, `gosync --mode=background` is sufficient.

A deliberate stop stays in effect when you reopen the tray or terminal. Use **Start GoSync** or `gosync --mode=background` to restart a downloads profile. A stopped permanent workspace needs **Start GoSync** or its original supervisor. Opening the terminal does not silently start syncing shared folders.

If you have several saved setups, select one in the startup chooser. From a shell use `gosync peer select --profile DIR` for an initialized downloads profile or `gosync peer select --config FILE` for a workspace. A one-off `--state-dir DIR` connects to an existing daemon. Check the exact state path and process ID in `peer status` before changing a selection. Other running profiles keep their jobs.

## What stays running?

| Action | Background work | Interface and next login |
| --- | --- | --- |
| **q** in navigation, **Ctrl+C** in the TUI, or closing its terminal | Downloads, relays, folder sessions and sync continue on the host. | Reopen [the same job](walkthroughs/downloads-cli.md#f35) from the tray or terminal. |
| Close Settings or Activity | No change. | The tray stays available. |
| **Quit Tray · keep peer running** | No change. [See the running peer](walkthroughs/desktop.md#e23-ubuntu). | The tray closes. Its login setting stays as selected. |
| **Pause or Resume Sync** | Only permanent sync pauses. Downloads and temporary transfers continue. | Resume from the same control. |
| **Stop GoSync** or `gosync peer stop` | Interrupts this host’s jobs. Check for active work before confirming with `--force`. Other devices keep their copies. | The tray can stay open. A stop leaves login settings unchanged. |
| Sign out of macOS | A per-user LaunchAgent ends at logout. | The two login switches control which components return at sign-in. |
| Last Ubuntu logout | A normal systemd user service ends with its user manager. Other sessions, lingering and local policy can keep it alive. | The graphical tray closes. [Watch a login cycle](walkthroughs/startup.md#a20-ubuntu). |
| Close the shell running a foreground daemon | A supervisor or shell can end it. A detached process has no guarantee across logout or reboot. | For unattended use configure login startup or a [dedicated service](GUIDE.md#run-in-the-background). |

The two switches work independently. [Start only the peer](walkthroughs/desktop.md#e54-ubuntu), [show only the tray](walkthroughs/desktop.md#e53-ubuntu), enable both or leave both off. Disabling startup affects **future** logins. It leaves a running process alone. After upgrading an older tray autostart entry, turn **Show tray app** or **Show menu bar app** off and on once to write the current launch command.

## Install a published release

For a released version on macOS or Ubuntu Desktop, run as your normal desktop user.

```sh
curl -fsSL https://raw.githubusercontent.com/TypeTerrors/go_sync/main/install.sh | bash
```

The installer selects a compatible published package, checks its SHA-256 digest and opens GoSync when a graphical session is available. Ubuntu asks for administrator access during package installation. macOS installs in `~/Applications/GoSync.app` by default. Review the options below before using this on a machine with an existing installation.

**Trust matters.** By default any compatible GoSync peer on your reachable private LAN can send and receive new downloads. Use a strong shared phrase on every device before downloading on a shared network. The older **Open LAN** option for permanent folders lets other peers in the same LAN group read, edit and delete shared files without authentication or encryption. Only use it on an isolated, trusted network. Keep separate backups and use [mutual TLS](GUIDE.md#trusted-lan-setup) for authenticated folder sync.

## Platform notes

**Mac:** builds are ad-hoc signed, not Developer ID signed or notarized. If
Gatekeeper blocks the app, verify the source and use **System Settings → Privacy
& Security → Open Anyway** where available. Managed Macs can prohibit exceptions.
The installer never disables Gatekeeper or removes quarantine attributes. The
menu-bar icon has no Dock icon. Allow local-network access if prompted.

**Ubuntu:** the `.deb` installs the GTK dashboard, dialog, and session-bus runtime
dependencies through `apt`. Ubuntu's AppIndicator extension must be enabled to
show the tray icon; standard Ubuntu Desktop normally includes it. If missing,
install `gnome-shell-extension-appindicator` with the package manager and enable
it in Extensions. The installer does not install recommended desktop extensions
automatically. A graphical session and systemd user services are required to run
the app; installation in a server/container does not create a desktop session.
If `curl` is missing, install it with Ubuntu's package manager first.

## Updating an existing installation

1. Check `gosync peer status` and finish active moves. Choose **Stop GoSync**, then **Quit Tray**. Stop any separate CLI daemon through its owner.
2. Keep the previous binaries. Back up the stopped profile including identity, private state, configuration and any data you need to restore. Keep this backup private and separate from synchronized folders.
3. Install the matching package. Use the same release installer only when updating to a published release.
4. Open GoSync. Check the selected profile before choosing **Start GoSync**. Compare the device and group, inbox, policy, login settings and history with your previous setup. Try a small test transfer.

For rollback, stop the new host and keep its current data separately. Restore the previous program and its matching stopped state together. Preserve files created since the backup. Avoid opening a newer database with an older binary. Never run the restored identity and the upgraded one at the same time.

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
| `--download-only DIR` | Save the verified native package and checksum; do not install. Existing output files are not overwritten. |
| `--github-auth` | Use the authenticated GitHub CLI for private repository access. |
| `--help` | Show supported options. |

For example, install without opening the app:

```sh
curl -fsSL https://raw.githubusercontent.com/TypeTerrors/go_sync/main/install.sh | bash -s -- --no-launch
```

The installer targets the native architecture, including Apple Silicon when the
Terminal is running under Rosetta. Unsupported distributions and architectures
stop before installation. Ubuntu root automation may use `--no-launch`; normal
desktop users should run without `sudo` so the UI belongs to their own session.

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
- **Ubuntu package error:** read apt's explanation (permissions, network or package
  locks), fix that condition and rerun. Configuration is not reset.
- **No icon after installation:** open GoSync from Applications; on GNOME check
  the AppIndicator extension. On macOS check Gatekeeper and privacy permissions.

To uninstall, first stop any detached peer. Use **Settings → Remove Service…** if you installed login integration. Then remove the Ubuntu package with the graphical package manager
or trash `GoSync.app`. Configuration, synchronized files, history and logs remain.
[Service lifecycle and removal details](DESKTOP.md#background-lifecycle-and-removal).
