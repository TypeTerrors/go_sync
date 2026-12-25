# Native LAN validation

Use a free test computer, VM or isolated Linux network namespace per peer. Changing only the profile or home directory on a host with a running service will not free its slot. Keep production peers and their files outside the test.

`integration/lan.py` runs two or three native GoSync processes on real hosts.
It creates fresh private directories under each user's
`~/.local/state/gosync-lan/<run-id>/<peer>/`, provisions a unique folder identity
and mutual-TLS certificates, and stops its processes when the run ends. Test
files, state and logs remain available for inspection. Authentication uses your
existing SSH configuration/agent or a per-peer SSH control socket; passwords are
never accepted or stored by the harness. Python 3.8+ is required on each host,
and Go 1.25.1+ on the controller to build the Linux/macOS binaries.

Copy `integration/lan.inventory.example.json` outside the repository and replace
the documentation addresses with your actual LAN addresses. The entry without
`ssh` runs locally. A remote entry can optionally set `control` to that target's
already-authenticated SSH control socket. Do not reuse one target's socket for
another target. SSH host-key checking stays enabled.

```sh
python3 integration/lan.py --inventory /private/path/lan.json
```

The default test uses mDNS discovery, mutual TLS and TCP port 54171. The hosts
need multicast discovery and that TCP port reachable on the LAN. Choose another
unused port with `--port`. For a network without multicast, repeat with
`--explicit-peers`; that result is reported separately from mDNS validation.
The runner does not modify firewalls or install a background service.

The workload includes edits from every host, a 64 MiB binary transfer (adjustable
with `--size-mib`), an in-place binary patch, a 32 MiB growing file from every
host, completion verification, a project-directory move, offline deletion and
restart, simultaneous offline edits, conflict resolution and final whole-tree
hash/mode equality. Transfer timings include native file generation, SSH control
polling and hash verification, so they are end-to-end observations, not raw link
throughput. Logs and the full report are saved in the printed private controller
directory, together with the temporary test credentials. Archive only the report
and logs when sharing evidence, not its private keys.

## Private Mac-to-Spark discovery

Use two disposable accounts on an isolated multicast LAN, with no access to ordinary devices or the internet. Keep production services and login items out of the trial. For a stock comparison, extract the unmodified Mac and Linux ARM64 CLIs from the same commit. Check the archive hashes, both `--version` lines and the full revision before starting. Use the [Mac terminal check](demo/MACOS.md#check-a-terminal-attached-to-a-private-service) separately.

On **both** hosts set `CLI` to the absolute path of the test executable. In a clean shell with no `GOSYNC_*` variables run `"$CLI" peer interfaces`. Verify direct routes in both directions, the interface names, subnet, address family and multicast support. Stop if the network boundary or either peer is uncertain. Set `LINK` to that machine’s verified interface and `LABEL` to `Atlas` on the Mac or `Studio` on the Spark. Start each peer with the same new random phrase at the hidden prompt. Keep all command output private.

```sh
umask 077
trial=$(mktemp -d /tmp/gosync-named.XXXXXXXX) || exit 1
trial=$(cd "$trial" && pwd -P) || exit 1
profile="$trial/profile"
test_peer() {
    HOME="$trial" XDG_CONFIG_HOME="$trial/config" XDG_STATE_HOME="$trial/state" \
        XDG_CACHE_HOME="$trial/cache" "$CLI" "$@" --profile "$profile"
}
test_peer --service --network - --lan-interface "$LINK" --no-dht --name "$LABEL" --json
test_peer peer status --json
```

1. Require `running`, `role=service`, `lan=named`, discovery enabled and the expected `lan_interface` and `lan_address` on each host. Check the profile path and record the two device IDs privately. Only after both checks succeed, use `test_peer downloads list --json` to require exactly the other ID online on each machine. Use no `--peers`, address injection or overlay.
2. In a separate Mac shell run `python3 integration/peer_demo.py` with the [test dependencies](demo/session-requirements.txt). On the Mac run `test_peer --mode=terminal --lan-interface "$LINK"`, paste the generated loopback URL and confirm the transfer. The receiver should see the same job ID and nonzero verified bytes while the source is held at 8 MiB. Check that its final file is absent. The terminal can detach while the service continues.
3. On the Spark confirm the process belongs to this trial and that the synthetic job is the only work. Run `test_peer peer stop --force` and confirm it is stopped. Release the source to 16 MiB. Restart only that Spark profile with `test_peer --service --lan-interface "$LINK" --no-dht --json`. The interface selector requires saved Named LAN membership. Require a new process with the same device ID, automatic rediscovery of the exact pair, and progress beyond the first hold before releasing the final bytes.
4. Require both jobs to finish. On Atlas require `delivery.holders` to contain just Studio’s ID and no missing receipt. Run `shasum -a 256` on the Mac and `sha256sum` on the Spark against the final paths. Both files must match the fixture’s digest. Close the fixture and require one upstream GET.
5. On each host stop only the test profile with `test_peer peer stop` and check `test_peer peer status --json`. On interruption inspect any active job before stopping it. Once stopped, remove only the two newly created trial directories, including their derived keys. Keep the sanitized results. Use the [separate Plex trial](#native-origin-and-ubuntu-receiver) for indexing and final-name visibility.

## YOLO receiving controls

Use the [test environment](demo/README.md#recording-environment) and set `CLI` to the absolute path of the matching executable. The first command runs on macOS or Linux without joining a group. The other checks require isolated Linux namespaces.

```sh
python3 integration/peer_yolo.py "$CLI"
docs/demo/isolated.sh unshare --mount --pid --fork --kill-child --mount-proc \
  python3 integration/single_host.py "$CLI"
work=$(mktemp -d)
go build -tags=gosynclab -o "$work/gosync-lab" ./cmd/server
docs/demo/isolated.sh python3 integration/peer_yolo.py "$work/gosync-lab" --isolated
```

The second check uses the shipping CLI. Competing logins and profiles must produce one host. A stale review, new work or another terminal must block a switch. After a confirmed switch the original profile must be recoverable. Two separate Linux network stacks then run the laptop and receiver. A temporary filesystem mounted over `/mnt` inside the private mount namespace supplies a browse-only drive with a writable Movies folder. The test selects Movies, preserves the existing Archive subfolder and checks the one-way download, signed receipt and restart. Use `--previous PATH` for an additional check with a YOLO build from before the one-peer limit.

The mounted folder check also opens **Peers → Settings → Default inbox** on a send-only laptop. It creates a lowercase folder that sorts onto the second page of 56 siblings and verifies that the receiver confirms it and the picker highlights it. The test changes the directory on the receiver, checks refresh, navigation and reopening, then stops the test receiver and checks that the picker reports the offline state.

The receiver also runs the setup wizard after a live transfer reaches 100% and the origin gets a signed receipt. With the origin still online, the test switches to a new YOLO profile in the same group, sends a second job, switches back and sends a third. Each profile must skip the jobs the other completed. The original file must keep its contents, inode and modification time.

The Forget check creates two ZIP files and transfers one in each direction. The laptop confirms **Forget** for both in Downloads. The server keeps both copies. After replacing the test executable and reconnecting with the same identities, the laptop receives a new job. It then switches profiles in the same group and starts another download before the server rejoins. Neither old ID may return from the origin or a relay. Submitting the same ZIP again must generate a fresh ID, deliver a numbered copy and leave all original files unchanged.

The final command simulates multiple computers on the same loopback interface. The test-only `gosynclab` build gives each disposable home its own host lock. Never use it for a release, installed service or hardware qualification. Two YOLO services start and a third joins from the terminal on `mirror0`. A different YOLO password and an ordinary Named LAN using the same password must both stay separate. Expect two reciprocal inbox changes, receiving-mode edits from the third computer, a restart and two independent synthetic downloads. Check the SHA-256 of each file on all three machines and zero deliveries to the other two services.

For a hardware repeat use **new disposable accounts** with synthetic home folders, no personal files or mounted personal volumes, and an isolated private LAN. YOLO exposes directory names and permits inbox changes. Follow the [Mac-to-Spark preflight](#private-mac-to-spark-discovery) on each machine. Use a new trial directory and the `test_peer` helper above, replacing the service launch with the following commands on both.

```sh
mkdir "$trial/Inbox" "$trial/Projects"
test_peer --service --yolo --lan-interface "$LINK" --no-dht --name "$LABEL" --folder "$trial/Inbox" --json
test_peer peer status --json
```

Enter the same one-time generated password privately. Check `lan=yolo`, `role=service`, both interface addresses and exactly the intended device IDs. Do not supply peer addresses. On the Mac open `test_peer --mode=terminal`, press **Ctrl+P**, select the Spark and press **s**. Open **Default inbox**, open **Projects**, then use **u** and **a**. On the Spark repeat in reverse with **n** to create a folder inside the Mac’s **Projects**. Check each local inbox with `test_peer downloads list --json`. Require empty individual grant lists.

Repeat the held transfer, receiver restart, rediscovery, signed receipt, digest and cleanup steps above with the new inboxes. Check that an ordinary password group stays separate. Stop both trial profiles before removing the disposable test data. Keep this trial separate from the Named LAN and Plex tests.

## Private interface check on Linux

To verify that a bare terminal attaches and detaches without replacing a private service, use `docs/demo/isolated.sh python3 integration/named_session.py "$CLI" --interface mirror0 --isolated-lan`. See the [separate Mac terminal check](demo/MACOS.md#check-a-terminal-attached-to-a-private-service) for native attachment.

Use a packaged Linux CLI, an unprivileged user with user namespaces, iproute2, util-linux and the [Python test dependencies](demo/session-requirements.txt). These checks create private network and PID namespaces. The origin sees 14 eligible interfaces. A peer with the same phrase on an excluded link and another with a different phrase on the selected link must both stay disconnected.

```sh
python3 integration/lan_interface.py "$CLI"
python3 integration/lan_interface.py "$CLI" --ipv6
python3 integration/lan_interface.py "$CLI" --previous "$OLDER_TRUSTED_CLI"
```

The last check pairs the new origin with a compatible earlier Named LAN receiver using IPv4, then upgrades the receiver on the same profile. It checks the existing device identity, private membership and verified copy.

Each run uses the terminal and service, probes the excluded link, verifies a signed receipt and 8,388,925 bytes, removes carrier on the virtual pair and restarts with saved settings. The test then removes the selected address while the interface stays up. The peer must stop, refuse to start on another interface and use the replacement address after restart. A new transfer must get its own receipt. For the physical trial record [the selected interface](DOWNLOADS.md#keep-a-private-group-on-one-interface), build identities and restart results separately. Keep real identifiers and the shared phrase out of reports.

## IPv4-only discovery

Run `python3 integration/lan_interface.py "$CLI" --ipv4-only` with the Linux test dependencies above. This separate check starts a send-only terminal with no IPv6 address and reserves its IPv6 mDNS port inside the isolated namespace. The test opens **Peers** with **Ctrl+P** before starting a dual-stack receiver. Both devices must discover each other on the default interfaces and authenticate on Named LAN. The receiver must appear as **Direct** in the origin's peer list. This exercises automatic discovery without a manual address or interface selection.

## Two-host Linux LAN result

On 2026-11-21, an ARM64 DGX Spark and an x86-64 Linux host passed all 20
checks over their directly connected wired LAN. Both used native processes,
mDNS and mutual TLS. The 64 MiB static transfer sent exactly 64 MiB of application
payload and converged in 4.244 seconds including the controller's validation.
Each host's 32 MiB growing transfer reached its peer while its writer was active.
All test processes stopped afterward. A sanitized report is retained in
`results/native-lan-two-peer.json`; host addresses and home paths are omitted.

This establishes a two-machine Linux LAN result. Mac-to-Linux and three-machine
LAN behavior are not yet validated. The separate
[native Mac desktop checks](results/native-macos-desktop.json) use two loopback
mutual-TLS peers with explicit addresses, so they do not establish physical-LAN or
mDNS behavior. To add a Mac, add an inventory entry with its
LAN address and SSH target, or run this controller locally on the Mac and make
the two Linux entries remote. Use Python 3 and working SSH access on each
host. The runner builds the appropriate Darwin ARM64/amd64 binary automatically.

## Solo torrent on a native terminal

Use a disposable account, the [terminal test dependencies](demo/session-requirements.txt), a matching CLI and a checkout with the Go dependencies already cached. Run from the repository root. This checks first launch, Search focus, **F1**, title search, a magnet interrupted after verified progress, explicit resume, a bare hash, a real three-minute metadata timeout and retry. It compares all 30 files after the temporary host stops. The title comes from a local test catalog. No receiver is required.

On Linux, the wrapper sets up a throwaway network and filesystem view.

```sh
docs/demo/swarm.sh python3 -u integration/peer_sources.py /path/to/gosync --solo
```

For the short first-launch and recovery check alone use `--solo-recovery`. It cancels setup in an empty home, chooses local-only, rejects a malformed magnet and interrupts a real private torrent. After the test damages one staged piece and the metadata cache, a plain relaunch and repeat paste must select the existing paused transfer. The test resumes explicitly, checks fresh fixture queries and compares all 30 files after the terminal closes.

For **macOS or the separate-machine test below**, use a test LAN with no internet route or access to everyday devices. On the origin, the bootstrap names on the `127.0.0.1 localhost Atlas` line of [swarm.sh](demo/swarm.sh) must resolve only to `127.0.0.1`. Use isolated lab DNS. Leave the regular network and the computer’s hosts file alone. The temporary seeder checks these answers before use and exits if any address is external. Set the variables below only in this test shell. They do not isolate the network.

```sh
(
  set -e
  work=$(mktemp -d)
  trap 'rm -f "$work/seed"; rmdir "$work"' EXIT
  go build -o "$work/seed" ./docs/demo/swarm.go
  GOSYNC_PRIVATE_LAN=1 GODEBUG=netdns=go GOSYNC_DEMO_SEED="$work/seed" \
    python3 -u integration/peer_sources.py /path/to/gosync --solo
)
```

The solo test uses a temporary home, an explicit profile and a fresh Named LAN phrase for every case. The harness answers the hidden prompt. On macOS the test configuration goes under `Library/Application Support` in that home. Check the unconfigured first launch separately on a fully isolated machine. Follow the [native desktop procedure](demo/MACOS.md) for privacy prompts, menu-bar actions and attachment.

## Storage and blocked downloads

Use a disposable, unprivileged account, the [terminal dependencies](demo/session-requirements.txt) and a matching CLI. The following checks work without a second machine. Each run creates a new invitation group, private homes and a local HTTP fixture. Commands select the test profiles explicitly. A missing identity, an unexpected network or a stopped peer aborts the operation. These tests use loopback addresses, disable multicast and disable the torrent DHT. The optional Linux discovery case runs only on the isolated test interface.

From a checkout with the Go dependencies cached, run the storage checks with the extracted CLI. The script prints the binary revision and runs the profile guards with Python assertions both enabled and disabled before starting any peers.

```sh
cli=/path/to/GoSync/gosync
bash integration/check-storage.sh "$cli"
```

On macOS the restart test uses a real folder under `/tmp`. GoSync records its `/private/tmp` spelling, keeps the original directory identity and rejects a replacement. The terminal test revokes a folder before confirmation, restarts the origin, and checks that the same job is still blocked. A deliberate correction must make exactly one request and leave a verified copy on each machine.

On macOS, run `sh scripts/test-macos-windows.sh` separately from a graphical login to verify the four controller actions and window closure. This AppKit fixture does not start a daemon. On Linux, the storage script uses [isolated.sh](demo/isolated.sh) and includes private discovery. Use `bash integration/storage_faults.sh "$cli"` for the separate full-disk test in a temporary mount namespace.

## Plex delivery

Use an unprivileged test account with Docker Engine and Compose on Linux, FFmpeg, Go and the [terminal test dependencies](demo/session-requirements.txt). Use a static Linux CLI and matching local receiver image. Load the Ubuntu and official Plex base images ahead of time and choose a trusted digest for Plex. The tests never pull images. Run from a checkout of the same revision.

```sh
cli=/path/to/GoSync/gosync
image=gosync-downloads:local
plex=plexinc/pms-docker@sha256:REPLACE_WITH_DIGEST
python3 integration/compose_plex.py "$image" --reader ubuntu:24.04
python3 integration/plex_delivery.py "$cli" "$image" "$plex"
```

To test an upgrade during the interruption, add `--upgrade-from "$previous_image"` to the second command. Use a trusted earlier local GoSync image with a different recorded commit and support for private Named LAN and destination grants. The earlier receiver gets only the internal test bridge. It may predate `--lan-interface`. At the first checkpoint the test kills that container and switches to the candidate image on the same binds. It must get a new container ID, keep the receiver identity and verified progress, and finish in the chosen library. This option is limited to the single-machine trial.

The first check uses container loopback. It exercises an absent bind source, a different directory under the same name, grants, collision handling, recovery and a read-only library reader. The second uses an internal Docker network for a laptop and receiver. Both Plex delivery tests prepare a disposable Named LAN on loopback before exposing the service to the test network. They pass the random phrase through standard input and the hidden prompt. An unclaimed Plex server runs on loopback alone with read-only binds to empty test libraries. Each trial uses a private torrent with generated video.

- Start the laptop first and discover the new service by mDNS. The single-machine trial scopes both download peers to `eth0` on the internal bridge. Select Movies and interrupt the receiver after both ends verify chunks. The restarted receiver must retain its identity and previously verified progress.
- Force a full Plex scan during each partial transfer. Require zero items, then wait for the Plex filesystem watcher to index the finished file automatically. Linux inotify watches the bind across the entire transfer. Only a single rename into the final name may appear outside private staging. Rescan and compare the exact paths and SHA-256 hashes.
- Remove only the laptop’s copy. Leave the receiver online. Reopen the laptop, select TV Shows and repeat. The old movie must remain on the server and absent on the laptop.
- Reconnect again. Send a non-video fixture with the same name as a file in the remembered library. Verify the original inode and contents, the numbered copy and receipt. Check both video hashes and confirm that neither video returns to the laptop, including after the temporary host exits.

Use the default short reconnects for a release check. The foreground test keeps the disposable containers and private test folders until it finishes. Run the [physical LAN checks](#native-lan-validation) separately. Docker multicast and local Plex indexing do not prove that your router passes mDNS, that external metadata is available or that a TV client can play a file.

### Native origin and Ubuntu receiver

Use the isolated network and origin DNS from [the solo trial](#solo-torrent-on-a-native-terminal). Keep only the two disposable test machines on this LAN. The test permits every origin with the trial's Named LAN phrase to select either generated library. The Linux receiver uses the shipped host network and restart policy. Keep the service port free and leave all production profiles and services outside the trial.

Run from the **Ubuntu receiver** with the same Docker, Python, FFmpeg and local image prerequisites as above. Configure `test-origin` as an SSH alias for the unprivileged Mac or Linux test account with Python 3.8+ available. Verify the host key beforehand. Use a local Docker Engine and trusted matching ZIPs with their `.zip.sha256` files. The controller builds the seeder for the origin, or accepts `--seed /path/to/native-seeder` compiled from [swarm.go](demo/swarm.go) for its OS and CPU.

1. Verify the ZIPs and image against the trusted build's checksums. Load the matching Linux image on the receiver. The CLI inside it and the Mac archive must report the same build. Use a pinned, local, unclaimed Plex image for the test.
2. Run `./gosync peer interfaces` from the extracted Mac CLI. On Ubuntu use `docker run --rm --pull=never --network=host --cap-drop=ALL "$image" peer interfaces`. These read-only commands do not join a group. Select the interfaces on the isolated LAN, for example `en0` and `enp1s0`. Keep all test library paths separate from your media.
3. From the repository root on the Ubuntu receiver, substitute the SSH alias, ZIP directory, image references and interface names. Both interface flags are required for this hardware test. If you prepared the native seeder in advance, include `--seed "$packages/seed-macos-arm64"` for an Apple Silicon origin.

```sh
packages=/path/to/trusted-build
image=gosync-downloads:YOUR_LOCAL_TAG
plex=plexinc/pms-docker@sha256:REPLACE_WITH_DIGEST
python3 -u integration/plex_lan.py test-origin "$image" "$plex" \
  --packages "$packages" --isolated-lan \
  --origin-interface en0 --receiver-interface enp1s0
```

Stop if the private bootstrap check fails. An unmodified CLI, no injected overlay and the correct network boundary are essential for this trial. Keep application credentials, SSH details and device identifiers out of shared logs.

The default checks two quick reconnects. For a timed trial set `--off-seconds` and keep both systems and the foreground controller running. A separate pseudo-terminal opens the origin's temporary profile with `--network -`. The controller selects **Movies** and then **TV Shows** through the UI, checks signed receipts and exact file hashes, closes the terminal and removes only its verified test copy. Before and after the second download it checks that the first copy remains absent on the origin. The independently running Plex scanner sees only read-only test directories. The controller creates its own temporary folders and does not change DNS, install software, update a real library or open a Plex port.

Record both OS versions and the matching build IDs. A remote terminal exercises the real origin executable and network. Verify the native desktop separately. If the controller loses access to the origin, inspect the test account for leftover temporary files before reusing it.

## Private project handoff

On two **disposable** Mac or Linux accounts with separate LAN addresses, use the [same SSH inventory](#native-lan-validation). Install Go 1.25.1+, TypeScript 5.9 and Node 22 on both test machines. Make `go`, `tsc` and `node` available to non-interactive SSH sessions through `PATH` or `~/bin`. These tools run the sample projects only. GoSync itself needs none of them. The controller uses Python 3.10+ and each peer needs Python 3.8+.

```sh
python3 integration/project_lan.py --inventory /private/path/pair.json
```

The default builds fresh CLIs. To check release artifacts instead, add `--packages /path/to/trusted-build` with the matching CLI zip and `.zip.sha256` for each platform, including the controller. Use `--explicit-peers` to test direct addresses instead of mDNS. Choose an unused TCP port with `--port` (default 54261).

The test provisions a private CA, distinct identities and a fresh group under `~/.local/state/gosync-project-lan/`. Exercise a case-sensitive and a case-insensitive volume if possible. The controller reports the observed behavior of each volume. It checks both directions of atomic saves, executable permissions, exclusions, offline changes, restored versions, deletion, conflicts and filenames that differ only by case. It builds only verified fixture bytes in temporary directories outside sync with module downloads disabled. Stop on any failure and inspect the private test directories. Delete them and the controller’s printed temporary directory when finished. They contain test credentials.

For the offline handoff, both services stop before the two editors replace different source files. Each edit preserves the original length and modification time. The test checks that both builds work after reconnect, nested secrets stay local and a rule for `/dist/` leaves `site/dist/kept.ts` accessible. A broken ignore file must block a rescan until repaired. A second reconnect must preserve both versions of a conflicting edit under the same conflict ID.

## Protected recovery

Use four disposable machines, two per [project inventory](#private-project-handoff), plus a private Linux or macOS controller with Python 3.11+. Use separate test networks for the two pairs. Each host needs a unique address and SSH alias. Keep the controller and its storage inaccessible to both groups. Allow space for several full copies of the test file and the compilers’ caches.

```sh
python3 integration/recovery_lan.py \
  --inventory /private/path/live.json \
  --recovery-inventory /private/path/clean.json \
  --packages /path/to/trusted-build
```

Omit `--packages` to build from the current checkout. The drill creates only test credentials and data. It starts with the sample project and a 64 MiB file. The controller retains an encrypted copy in a read-only directory, separately records hashes and the recovery point, then allows a deletion to propagate to both original replicas and stops their sync services.

The controller checks for exit code 1 with no success output on overdue and future recovery points, missing storage and a damaged copy. Recovery must reject missing or incorrect keys. Even with a new checksum for the damaged bytes, a flipped or truncated authentication tag must prevent publication. A killed extraction must leave the final name free for retry, and a further attempt must preserve the recovered directory. The controller checks the original services are still stopped before and after recovering to the new pair.

The second pair starts with fresh identities and no sync history. The first clean machine gets a temporary test identity for decryption and removes it before starting sync. The timer covers group provisioning on already booted hosts, archive transfer, recovery, validation, joining the second machine and application tests. The controller reports elapsed times and exit codes. Keep the report private until reviewed. Remove the private test folders and credentials after the run.

Read-only permissions in the lab protect against accidental writes by the test account. They do not simulate a provider’s retention lock or an offsite failure. Rehearse those controls and real alert delivery separately with your operators. See the [recovery guide](RECOVERY.md#plan-for-an-outage).

### Extend the drill through the next backup

These are additional manual checks for an isolated test environment. Keep each generation, its receipt and its recovery key until the drill ends.

1. On a separate read-only copy, keep the original UTC time and checksum. Run [`backup check`](RECOVERY.md#check-the-protected-copy) just before and just after the warning threshold. With the example policy the 75-minute check should fail after 75 minutes while the four-hour check still passes. Repeat with `--max-age 2h` and `--max-age 4h` as the copy ages. Independently verify the digest even after the age check fails.
2. Unmount the primary archive, power down the original project machines and use the secondary copy. For a recovery time that includes provisioning, start the timer before booting the replacement machines. Restore only if the selected recovery point meets your incident policy. Use fresh identities and an empty second replica. Record when each machine passes its file and application checks.
3. Disconnect the first replacement. On the second, make a known edit and delete one test file. Reconnect the first, verify the exact changes on both machines and run the application tests again.
4. Use a new test key pair for the next backup. Copy only the new public recipient to the backup replica. Stop that replica after it catches up, make the encrypted backup, verify the protected copy, then restart the replica and check that it rejoins.
5. With both groups off, restore each generation on a recovery computer. Use a different directory name for each and leave both paths absent before recovery. Compare each tree to its own manifest. The deleted file should exist only in the earlier restore. For two distinct single-recipient archives, try each with the other key and an unused destination. Both attempts should fail without publishing a directory.
