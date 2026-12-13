# Reproduce the Ubuntu walkthroughs

These are recordings of the installed Linux package, its StatusNotifier menus, GTK windows, Zenity dialogs, Thunar and GNOME Terminal. The desktop is a private X11 session on Ubuntu 24.04 ARM64 in a KVM guest. Xfce supplies the indicator. A different theme, file manager or panel will look different. This recording setup does not exercise a physical display or a GNOME Shell Wayland session.

**Use a throwaway guest only.** This suite replaces the guest desktop preferences, installs a package, controls the pointer and keyboard, creates trust groups and changes the logged-in account’s services. Keep the guest isolated from real peers. Start from an image with no GoSync data. Never copy the guest’s home, trust material or state to the repository.

For the physical LAN run follow the [two-day handoff check](ROLE_LAB.md) in addition to these guest recordings.

## Provision the guest

1. Create an Ubuntu 24.04 KVM VM named `mirror`. Use a private host link for provisioning. The captures need only loopback and SSH to this guest. Create `tester` (UID 1000, package installation rights in this guest) and `studio` (UID 1001, no sudo). Keep lingering off. Use SSH with PAM and an actual logind session, so `systemctl --user` works. There is no need to share a host session bus.
2. Install the desktop fixture packages below from the distribution. The first installation recording assumes the package dependencies are already available offline. Put a reviewed, locally built `gosync-desktop-linux-arm64.deb` in the tester home. This fixture uses a guest with passwordless sudo for that installation.
3. In each recording account, place only the current `docs/demo/*.py`, `docs/demo/ubuntu_session.sh` and `integration/*.py` at their paths under `~/guide`. Start without the production manifest or images. Set `LANG=C.UTF-8` and use an English desktop.

```sh
sudo apt install --no-install-recommends \
  xvfb xauth x11-utils x11-xserver-utils xdotool openbox dbus-user-session dbus-x11 \
  xfce4-panel xfce4-settings xfconf thunar gvfs gvfs-backends exo-utils dex \
  python3-gi python3-gi-cairo python3-pil python3-pyte gir1.2-gtk-3.0 \
  gir1.2-atspi-2.0 at-spi2-core libxfixes3 libgtk-3-bin librsvg2-common \
  zenity xdg-utils gnome-terminal fonts-jetbrains-mono fonts-dejavu-core \
  fonts-ubuntu yaru-theme-gtk yaru-theme-icon
```

## Run a real desktop session

From a persistent SSH login in the recording account, run the following. On each login the script starts a 1440 × 1080 display with X authority, an Xfce panel, an Openbox window manager, an Ubuntu theme and a 96 × 28 terminal. It applies the account’s XDG autostart entries via `dex`.

```sh
cd "$HOME"
GOSYNC_DISPOSABLE_GUEST=1 bash guide/docs/demo/ubuntu_session.sh
```

Use a second connection to the **same guest account** to drive recordings. The commands below run from the home directory. Start a new recording shell this way after each login.

```sh
cd "$HOME"
. ./.display
export GOSYNC_DISPOSABLE_GUEST=1
record_group() {
  python3 -u guide/docs/demo/ubuntu_clips.py "$1"
}
```

Run these groups **in order** as `tester`. The controls are exercised against real local hosts. Each group needs an undisturbed display. A fresh snapshot is useful if a failed test leaves a modal window open. The package install step is only for the blank image.

```sh
record_group install
record_group intro
record_group activity
record_group destinations
record_group join
record_group errors
record_group welcome
```

The welcome group uses four clean XDG directories. It verifies group creation, the two folder setup choices and profile selection with a legacy configuration present. The live secure workspace retains its previous history. Importing it leaves login and synchronization disabled.

Use the following additional logins as `tester` after the welcome group to verify independent startup. Keep the selected standalone profile, no service installed and both login switches off at the start. The fixture uses a temporary foreground host that exits before logout, leaving no stop marker. Close all sessions between rows. From `studio` confirm `systemctl is-active user@1000.service` is `inactive` and there are no remaining tester processes before the next login.

| Login | Run as tester |
| --- | --- |
| First | `record_group tray-before` then `touch ~/.quitdisplay` and log out |
| Second | `record_group tray-after` then `record_group peer-before`, `touch ~/.quitdisplay` and log out |
| Third | `record_group peer-after` to verify the peer alone is running |

The last check leaves a user service running in the test account. Use **Settings → Remove Service…** in this guest or revert the guest snapshot after collecting evidence.

Run the login groups as `studio`. After each indicated logout, close every remaining login to this account. From `tester`, check that `systemctl is-active user@1001.service` becomes `inactive` and no processes owned by `studio` remain. Account inspection from a new SSH connection as `studio` would itself log that account back in. Wait for user-manager shutdown before starting the next login. The suite checks the old and new service PIDs, device and group identity and build version.

| Login | Run as studio |
| --- | --- |
| First | `record_group login` then `touch ~/.quitdisplay` and log out |
| Second | `record_group before-logout` then `touch ~/.quitdisplay` and log out |
| Third | `record_group after-login` then `record_group service`, `record_group permanent` and `record_group folder-session` |

The recording helper samples the actual X11 root and XFixes pointer, checks window titles and accessibility roles, and measures bounds before cropping. The clips hold real application states for reading. Transfer rates and login delays are independent of GIF timing. Recheck the selection and final frames when changing themes or the panel. The profile, labels, file names and file contents are disposable.

## Bring back the captures

Copy just `guide/docs/demo/walkthroughs.json` and `guide/docs/media/walkthroughs/*-ubuntu.{gif,png}` from each guest account, preserving the `docs` hierarchy in two empty directories. Review for private data before importing. From the working tree, with the recording Python environment active, run the following.

```sh
python docs/demo/guides.py --write --import-captures /path/to/tester/guide /path/to/studio/guide
python docs/demo/guides.py
```

The importer decodes each GIF, checks its still, build stamp, timings, size and hashes, rejects duplicate variants, and regenerates the task pages. Keep macOS checks separate. Shut down and discard the guest after qualification.

## Repeat the first download on two installed desktops

Use two **independent** recording guests with separate blank tester accounts, network addresses and GoSync identities. Keep each guest hostname `mirror` for the safety check. Give each a second virtual Ethernet adapter. Connect only those two adapters to a private multicast network, with distinct IP addresses on the same subnet. Keep management access separate. Set up each desktop as above and install matching native packages.

On a private test LAN, use [Open LAN or the same network profile](../DOWNLOADS.md#connect-your-computers) on both devices. Give the hosts distinct names. Leave automatic receipt enabled, skip permanent sync and let multicast find the other device. Use one shell on each guest over its management link. Leave the display clear of unrelated terminals. The two roles drive the installed tray, Activity and GNOME Terminal.

```sh
cd "$HOME"
. ./.display
export GOSYNC_DISPOSABLE_GUEST=1
python3 guide/docs/demo/ubuntu_pair.py source Harbor
```

On the other guest use the same setup and replace `source Harbor` with `receiver Harbor`. Start the two scripts within 90 seconds of one another. Use a fresh label on each run. Wait at each of the following prompts until **both** machines have reached it.

1. At **Detached** each has verified 8 MiB. Both GoSync terminals and trays have closed. Press **Enter** at the source and then at the receiver.
2. At **Advanced** each has verified 16 MiB while both interfaces are still closed. Check that the job ID is the same on both and that each retained its own PID and identity. Press **Enter** on both to reopen Activity and follow the live transfer into its terminal tree.
3. At **Reopened** compare the jobs. The source has highlighted the receiver and checked **Pause** and **Request move**. With previous jobs it also checks **Jobs**. Press **Enter** at the source and then at the receiver. Require two matching SHA-256 values for 24 MiB, one upstream request, two passing results and the same running peers. Repeat with reversed roles and a new label.

For an interrupted LAN run, disconnect only the receiver’s test adapter at the first hold. Release the source and confirm that the receiver stays at 8 MiB. Reconnect within 90 seconds and require it to catch up before opening either interface. For a drive test use the [controlled fixture and removal procedure](MACOS.md#repeat-the-first-download-in-both-directions) with the same test LAN. Record guest results separately from physical machines.
