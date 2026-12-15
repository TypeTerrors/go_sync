# Run a download peer on Linux with Docker

Use this on an always-on NAS or Plex server. Your laptop starts the download. The container receives verified chunks, saves a copy in its own inbox and can relay it to other services. You can close the laptop once **Safe to disconnect** appears and GoSync finishes its exit check. Deleting a laptop download leaves the server copy alone.

Choose [one automatic inbox](#start-on-a-trusted-lan) or [your existing Plex libraries](#use-your-plex-libraries). Run one GoSync service on the server. With host networking, a native peer and the container share the same host limit. Stop the existing peer before switching to Docker. Both options work if you opened GoSync on your laptop first.

For a folder that must propagate later edits and deletions, see [permanent folder sync](GUIDE.md#run-in-the-background) and [its separate Compose file](../deploy/compose.yaml).

For a private **Cascade** setup, use the terminal wizard’s **Named LAN** choice on the laptop and the [same phrase on the container](#optional-shared-phrase). The origin can [route a single job to several receivers](SETUP.md#one-download-two-destinations). A receiving service can also issue [limited settings grants](PEER_SETTINGS.md) to a trusted device. Bind mounts, deployment-managed labels and their grants remain under local Compose control.

## Start on a trusted LAN

From a GoSync source checkout, use Docker Engine and the Compose plugin on Linux. These commands run one foreground process in [compose.downloads.yaml](../deploy/compose.downloads.yaml). Docker supervises it and restarts it after a crash or host reboot unless you stop it.

1. Pick two **separate, non-overlapping local directories**, outside any synced folder. The first contains private identity keys, network settings, download records and verified progress. Back it up privately. Never copy the same running identity to another device. The second contains media and partial files. Use a non-root account that owns both directories. GoSync creates private files with owner-only permissions, so use Plex’s numeric UID and GID if Plex should read them directly. Mount just the media directory read-only into Plex.

   ```sh
   export GOSYNC_PROFILE="$HOME/.local/share/gosync-plex"
   export GOSYNC_DOWNLOADS="$HOME/Media/GoSync"
   export GOSYNC_UID="$(id -u)" GOSYNC_GID="$(id -g)"
   export GOSYNC_NAME=Plex GOSYNC_PORT=50052
   install -d -m 700 "$GOSYNC_PROFILE" "$GOSYNC_DOWNLOADS"
   ```

   Use new directories or check ownership and permissions of existing directories first. Keep the same exports for later commands or store their resolved values in a private Compose env file. If using an external disk, mount it before creating the inbox. Verify its mount again before starting Docker. A missing bind source fails instead of creating an empty directory.

2. Build and start from the repository root.

   ```sh
   docker compose -f deploy/compose.downloads.yaml build
   docker compose -f deploy/compose.downloads.yaml up -d
   docker compose -f deploy/compose.downloads.yaml exec -T downloads /gosync --status
   ```

   Expect a running **service**, foreground ownership, PID 1 and inbox `/downloads`. Only `/config` and `/downloads` persist. The image includes HTTPS roots. Its read-only filesystem uses a small temporary filesystem at `/tmp`. No shell, tray or init service is needed inside the image.

3. **Optional relay preference.** Each receiver prefers a tree with two children per supplier. To exercise a chain with three computers, set `export GOSYNC_FANOUT=1` on both receiving hosts before starting Compose. Use `0` for a full mesh. Valid values are 0 through 32. A receiver can fall back to another supplier if its preferred relay disappears. The sender needs no special flags. [Watch a pending service finish after the laptop leaves](walkthroughs/transfers.md#c31).

On the Mac open `gosync` in a fresh terminal. If a saved permanent workspace takes precedence, open `gosync --mode=terminal`. Wait for Plex in **F2 → Peers**. Confirm that the header says **Send only** if this computer should never collect the servers’ downloads. Paste a URL, magnet or info hash and press Enter. Check **3 Transfers** for verified bytes and the name of a service holding the finished copy. No destination setup is required.

**Open LAN** lets nearby GoSync installations receive what you share and send downloads to the service. Only use it on a network you trust. The device name is a display label. GoSync checks keys, independently of device names, SSIDs and release versions. Allow mDNS over UDP 5353 and the selected TCP port between participating machines. Avoid router port forwarding. Linux host networking makes the process listen on the host and lets it reach host-local services, so keep the firewall scoped to trusted interfaces.

## Offer named folders from a service

Use any labels that make sense on the origin, such as **Archive**, **Audio** or **Datasets**. In Compose, bind each existing host directory into the GoSync container and list one `Label=/container/path` per line in `GOSYNC_DESTINATIONS`. Grant access with `GOSYNC_ORIGINS`. The [example](../deploy/compose.plex.yaml) uses media folders. Change the labels, paths and bind mounts together for other uses. A destination is for a finished download. To keep later edits and deletions synchronized, follow [project setup](PROJECTS.md).

## Use your Plex libraries

Keep Plex running. Give GoSync a separate inbox for partial files and mount the same two host directories Plex already reads. Once the origin chooses **Movies** or **TV Shows**, GoSync verifies the download and moves it into that library. Plex sees the finished file on its next library scan. Enable automatic scanning in Plex if you want it to appear without a manual scan. An unassigned download stays in the inbox.

```text
Origin (Mac)   ── verified chunks ──►   GoSync on the Plex server
                                       /downloads    inbox
                                            ├──► /movies   Movies
                                            └──► /tv       TV Shows
```

1. In your existing Plex project, add these values to `.env` using your actual host paths. Set the UID and GID to Plex’s **non-root** account. It needs to own and be able to write all three media directories. Use four separate, non-overlapping directories. Create the private profile and inbox first. Never share the profile with Plex.

   ```dotenv
   GOSYNC_PROFILE=/srv/gosync/profile
   GOSYNC_DOWNLOADS=/srv/gosync/inbox
   GOSYNC_MOVIES=/srv/media/Movies
   GOSYNC_TV="/srv/media/TV Shows"
   GOSYNC_UID=1000
   GOSYNC_GID=1000
   GOSYNC_ORIGINS="*"
   ```

   **Use `*` only if every device on this GoSync network may choose these libraries.** On Open LAN that can include a new nearby installation. To restrict folder choices, use the origin's full device ID or a comma-separated list instead. Find it on the origin with `gosync --status --json` under `downloads.device.id`. A device outside the list can still send to the default inbox. Use a [shared phrase](#optional-shared-phrase) to restrict network membership too.

2. With Docker Compose 2.20+ and the GoSync checkout at `./go_sync`, add the top-level `include` to your existing Plex Compose file. Keep your Plex image, settings and current library paths. The example below shows just the relevant lines. The [included GoSync service](../deploy/compose.plex.yaml) uses filesystem bind mounts. No named volumes are needed.

   ```yaml
   include:
     - ./go_sync/deploy/compose.plex.yaml

   services:
     plex:
       # Keep the existing image, config, ports and other volumes here.
       volumes:
         - "${GOSYNC_MOVIES}:/films:ro"
         - "${GOSYNC_TV}:/series:ro"
   ```

   | Existing directory on the Ubuntu host | Plex reads | GoSync writes | Origin sees |
   | --- | --- | --- | --- |
   | `/srv/media/Movies` | `/films` | `/movies` | Movies |
   | `/srv/media/TV Shows` | `/series` | `/tv` | TV Shows |
   | `/srv/gosync/inbox` | Unmounted | `/downloads` | Default inbox |
   | `/srv/gosync/profile` | Unmounted | `/config` | Private |

   Only the **host paths** need to match. Preserve the paths Plex uses inside its own container so its existing libraries keep working. If Plex already has those binds, add just the `include` and set `GOSYNC_MOVIES` and `GOSYNC_TV` to the same absolute paths in `.env`.

   Check the **host** directories for nesting, too. For example, never point `/movies` at `/srv/gosync/inbox/Movies` if `/downloads` already points at `/srv/gosync/inbox`. GoSync can detect nested Linux bind mounts when mount IDs and `/proc/self/mountinfo` are available. Older kernels may only expose the container paths and directory identities.

   Start from that project directory. These commands leave Plex running.

   ```sh
   docker compose up -d --build downloads
   docker compose exec -T downloads /gosync destinations list
   ```

   For a separate stack, run `docker compose -f deploy/compose.plex.yaml up -d --build` from the GoSync checkout with the same variables exported. If you started an inbox-only service before switching projects, stop it first. Keep its profile and inbox paths to preserve its identity.

3. On your Mac, run `gosync` and press **Ctrl+P**. Select **Plex**, press **→**, choose **Movies** or **TV Shows**, then press **Enter**. This origin remembers that choice for future downloads when Plex is connected. Select **Default inbox** to clear the preference. You can change the destination of a running download in Transfers. Finished files stay where they were saved.

   **Ctrl+P does nothing?** Open **F2 → Peers**. Docker reserves Ctrl+P as the start of its detach sequence in an interactive `docker exec` session. If you want to inspect the running service from inside Docker, use `docker compose exec -T downloads /gosync --status`. Run the interactive origin on your laptop.

Only the labels cross the network. To add another library, bind a separate host directory and add a line such as `Music=/music` to `GOSYNC_DESTINATIONS` in the service configuration. Keep the folder names unique and use absolute **container** paths. Apply changes with `docker compose up -d downloads`. Separate bind mounts can require a verified copy even on the same disk, so leave room for the inbox and library copy during the move. A replaced drive stays unavailable until the original returns or you intentionally remove the mapping, restart once, then configure the replacement. Re-select any changed destination on the origin.

**If the destination disappears**, check Transfers on the origin. A queued job can still be waiting for the receiver’s approval. Restore the missing drive and resume the job, or correct the destination in Transfers. GoSync preserves a file with the same name and adds a number to the incoming copy. Wait for **Safe to disconnect** before removing a local copy. [Reproduce the Plex delivery checks](LAN_TESTING.md#plex-delivery) with generated files and empty test libraries.

### The same folders without Docker

On a stopped receiver, point the same two settings at existing local folders. Supply them on every service launch.

```sh
GOSYNC_DESTINATIONS="Movies=$HOME/Media/Movies
TV Shows=$HOME/Media/TV Shows" GOSYNC_ORIGINS='*' gosync --service
```

The same trust rules apply. With no library settings, `gosync --service` alone provides an automatic inbox. The ordinary laptop command stays `gosync`.

## Build on a different machine

You can use Docker Buildx on one processor to prepare an image for another. The compiler runs on the build machine. The final image contains the target Linux binary and CA roots. Run the service on the Linux server so its discovery traffic reaches the LAN.

For example, prepare an image for a 64-bit Intel or AMD Plex server from a clean checkout. For an ARM64 server, replace `amd64` with `arm64` in both sets of commands. Check the server with `uname -m`. `x86_64` corresponds to `amd64` and `aarch64` to `arm64`.

```sh
docker buildx build --platform linux/amd64 \
  --build-arg GOSYNC_COMMIT="$(git rev-parse HEAD)" \
  --tag gosync-downloads:amd64 \
  --output type=docker,dest=gosync-amd64.tar .
```

Copy the image archive and `deploy/compose.downloads.yaml` to the Linux machine. Keep the Compose file in the `deploy` directory. After [preparing the two folders and exporting their settings](#start-on-a-trusted-lan), load and start the local image.

```sh
docker image load -i gosync-amd64.tar
export GOSYNC_IMAGE=gosync-downloads:amd64
docker run --rm --network=none "$GOSYNC_IMAGE" --version
docker compose -f deploy/compose.downloads.yaml up -d --no-build
docker compose -f deploy/compose.downloads.yaml exec -T downloads /gosync --status
```

Keep `GOSYNC_IMAGE` set when recreating the service. For an update, load the replacement and use `up -d --no-build` again with the same profile and downloads paths.

## Optional shared phrase

Set the same private phrase once on each device to restrict membership. Use fresh profiles or stop the existing Open LAN services before switching. On a terminal, use `gosync --mode=terminal --network -`. For the container, first build the image. Use a one-off foreground launch with the same mounts.

```sh
docker compose -f deploy/compose.downloads.yaml stop
docker compose -f deploy/compose.downloads.yaml run --rm downloads \
  --service --foreground --network - --folder=/downloads \
  --name="$GOSYNC_NAME" --port="$GOSYNC_PORT"
```

Enter the phrase at the hidden prompt. After the listening message, press Ctrl+C once to end this one-off process. Start normally with `up -d`. The derived key stays in the private profile. Different phrases cannot join. Avoid putting the phrase in command arguments, Compose files or logs.

For a multi-network Linux receiver, list the interfaces visible inside the container with `docker compose -f deploy/compose.downloads.yaml run --rm --no-deps downloads peer interfaces`. Add `--lan-interface NAME` to the one-off Named LAN command above. Use the LAN interface shown in the container. With host networking this is usually the host's Ethernet or Wi-Fi interface. The profile remembers the choice. Check it after `up -d` with `docker compose -f deploy/compose.downloads.yaml exec downloads /gosync --status`. A missing interface prevents startup. See [private interface selection](DOWNLOADS.md#keep-a-private-group-on-one-interface) for recovery.

## When multicast is unavailable

Use the [address override](../deploy/compose.addresses.yaml) with **fresh invitation profiles**. Addresses alone cannot authenticate a device. Do this only if you need to bypass discovery. An existing Open LAN or phrase profile refuses a manual address list.

Prepare a new GoSync profile on each host and build the image as above. On the first device, issue one separate invitation per receiver. This example uses a new, private directory outside the media library.

```sh
install -d -m 700 "$HOME/gosync-enrollment"
docker compose -f deploy/compose.downloads.yaml run --rm -T \
  -v "$HOME/gosync-enrollment:/enroll" downloads \
  downloads invite --name Backup --out /enroll/new
```

Transfer only `new` through a secure channel to `$HOME/gosync-enrollment/new` on the second device. Join there once. Protect the invitation as a private key and remove the transfer copies after enrollment.

```sh
docker compose -f deploy/compose.downloads.yaml run --rm -T \
  -v "$HOME/gosync-enrollment:/enroll:ro" downloads \
  downloads join --identity /enroll/new
```

On each host set `GOSYNC_PEERS` to the **other** host’s reachable address and configured port, or a comma-separated list. Give each device its own display name. Use the same two files for start, status and stop.

```sh
export GOSYNC_PEERS=192.168.1.25:50052
docker compose -f deploy/compose.downloads.yaml -f deploy/compose.addresses.yaml up -d
docker compose -f deploy/compose.downloads.yaml -f deploy/compose.addresses.yaml \
  exec -T downloads /gosync --status
```

## Check or recover a service

```sh
docker compose -f deploy/compose.downloads.yaml exec -T downloads /gosync downloads list --json
docker compose -f deploy/compose.downloads.yaml logs --tail 40 downloads
docker compose -f deploy/compose.downloads.yaml stop
docker compose -f deploy/compose.downloads.yaml up -d
```

- Use Docker to stop or restart a supervised service. A normal stop sends SIGTERM and allows 45 seconds for shutdown. The next start loads saved work. A forced restart may repeat unverified chunks. HTTP resume also depends on the upstream server supporting byte ranges.
- If **Needs folder** appears, restore the original drive and access for the container UID. Retry with `docker compose -f deploy/compose.downloads.yaml exec -T downloads /gosync downloads resume JOB_ID`. A missing or unwritable destination cannot confirm delivery. Avoid redirecting private state to an empty mount to fix a permissions problem.
- You can start the service offline. Discovery retries as interfaces return. A previously known eligible service can catch up from another holder. A new Open LAN installation cannot request the old archive. A temporary laptop never imports it.
- The production tests use isolated Ubuntu guests. See [commands and evidence](results/PEER_ROLES.md#linux-containers).
