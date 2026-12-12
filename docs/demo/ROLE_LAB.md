# Verify handoff on a Mac and Ubuntu services

This is a release check for real hardware. The [automated peer tests](../../integration/peer_roles.py) exercise the same roles on isolated processes. Record the two kinds of results separately.

Use matching packages from a clean build. Save `gosync --version` on each computer. Use empty test accounts, test storage and an isolated multicast LAN. Keep credentials, identity files, invitations, addresses and raw status private. Run the [Mac](MACOS.md) and [Ubuntu](UBUNTU.md) desktop checks separately from the send-only test. Opening the tray starts a service.

## Prepare one controlled transfer

On the computer that will start a download, run this from a checkout and leave the shell open.

```sh
python3 integration/peer_demo.py --name Coast01
```

Paste the printed loopback URL into **Search** on that computer. The server holds a 24 MiB fixture at 8 MiB and again at 16 MiB. Press Enter in the fixture shell for each release. Save its expected SHA-256. Use a distinct name and a new server for each job. Compare the actual published files using `shasum -a 256 "$FILE"` on macOS or `sha256sum "$FILE"` on Linux. Check the filename, job ID and size as well. The fixture serves the same content under different names. Close each server after verification and require one upstream GET for each uninterrupted fetch.

On any running peer, use `gosync --status --json` and `gosync downloads list --json` to corroborate the UI. For Plex replace `gosync` with `docker compose -f deploy/compose.downloads.yaml exec -T downloads /gosync`. Verify the receiver's own progress row, including its parent. A forwarded report alone cannot confirm storage.

## Day one

1. Start NAS, Plex and Desktop with `gosync --service --fanout 1` or use [Plex in Compose](../DOCKER.md) with `GOSYNC_FANOUT=1`. Keep automatic receipt and the default inbox. Verify three different device IDs and mutual discovery. Stop Desktop with `gosync peer stop` and confirm it stays offline.
2. On the isolated test network allow the laptop and Plex to communicate with NAS while preventing a direct link between the laptop and Plex. Verify the topology. On a fresh Mac account launch `gosync`. Require **Send only** and discovery of NAS. Use `gosync --mode=terminal` if a saved workspace takes precedence. A running downloads service would change this test.
3. Start Coast01 on the Mac. At the first hold verify positive bytes on NAS and on Plex, and NAS as Plex's parent. Pause that job on Plex using `gosync downloads pause JOB_ID`. Release the remaining data. Check the published digest on NAS and the Mac. Require **Safe to disconnect**, a confirmed NAS and a pending receiver. Record the job and peer counts.
4. Quit the Mac terminal. Require `gosync --status --json` to show the temporary host stopped without a manual stop. Move only the disposable Mac copy outside its inbox. Restart NAS and verify its original ID. Use `gosync downloads resume JOB_ID` on Plex and compare both digests. Check that the Mac copy stays absent.
5. Start Sunset02 on NAS with the Mac offline and verify both services. Leave Desktop offline for longer than 15 seconds after completion. Include a physical sleep and wake or an overnight break in the hardware report.

## Day two

1. Restart Desktop using `gosync --service` with its original profile. Start a fourth, completely new Open LAN service. Confirm Desktop catches up on both files. Check that the newcomer receives neither old file.
2. Reopen the Mac terminal. Verify the same identity, **Send only** and **Removed locally** for Coast01. Start Online03 on Desktop. Every eligible service, including the newcomer, should verify it. The Mac should have no new jobs, offers, reservations, payload bytes or restored file. Compare its inbox and private state before and after.
3. Start Tomorrow04 on the Mac. Check live propagation again. Interrupt only the receiver's test network while a partial copy exists, advance the source and restore the link. Verify convergence, a fresh holder confirmation and a clean exit. Compare the four upstream counts and all expected file hashes.
4. Repeat with fresh profiles and the same private phrase via `gosync --mode=terminal --network -` on the Mac and `gosync --service --network -` on services. Follow the [Compose phrase instructions](../DOCKER.md#optional-shared-phrase) for Plex. Give the fourth service a **different** phrase and require zero jobs. The newcomer history limit above applies to Open LAN.

## Faults and desktop integration

- With no services, verify that a finished solo download stays local and exits without a warning. While still downloading, use Ctrl+C, keep running, then explicitly quit and resume from history.
- With Plex paused and the only confirmed copy on a removable NAS volume, safely unmount it. Wait for a fresh check and attempt to quit the Mac. Require a warning. Choose **Keep running**, restore the same volume and verify a fresh confirmation. Repeat the [failed destination move](MACOS.md#repeat-the-first-download-in-both-directions) separately. Never force-eject or remove a busy drive.
- Open `gosync --tray` on a receiver. Attach an ordinary terminal and check **Connected to service**. Close both interfaces while transferring. Verify the same process continues. Test deliberate stop, restart and the login switches through real logout and login on each platform. Repeat with each desktop as source, including the [invitation-only setup](../DOWNLOADS.md#invitation-only-groups).
- Test the [upgrade and restore procedure](../INSTALLING.md) on disposable profiles. Keep the earlier build available. Verify that a legacy receiver alone cannot make a current terminal declare a safe handoff.

Record OS and hardware, package hash, commit, mode, hold and release times, parent and holder checks, file digests, GET counts, reconnect and login outcomes. Mark missing evidence pending. Stop the test services and remove only the test accounts' login items and fixtures.
