# GoSync operating guide

[GoSync](../readme.md) · [Set up a private project](PROJECTS.md) · [Back up and recover](RECOVERY.md) · [Launch modes](INSTALLING.md#start-a-peer) · [Permanent sync and recovery examples](walkthroughs/maintenance-cli.md)

**This guide covers permanent folders.** Use this mode to keep a shared directory synchronized across computers, including edits and deletions. A saved default workspace still starts with `gosync`.

For downloads that should stay on the NAS after the laptop copy is gone, start `gosync --service` on the NAS and open [Downloads](DOWNLOADS.md) with `gosync --mode=terminal` on the laptop. Look for **Send only** and [check the handoff before leaving](DOWNLOADS.md#when-can-i-close-the-laptop). Keep the inbox and final location outside any synchronized folder. For an unattended Plex server use [the download-specific Compose example](DOCKER.md). A [temporary folder transfer](TRANSFER_SESSIONS.md) follows changes made by a different program.

GoSync is a Go service that mirrors a directory between peers. Automatic LAN
setup needs only a folder selection; mutual TLS is available for authenticated,
encrypted deployments. Peers
find one another with mDNS or explicitly configured addresses, and exchange
files over gRPC. It supports verified incremental growing-file transfers,
bidirectional edits and conflict preservation, project exclusions, resumable
recovery, and cascading distribution. Ten-peer operation and fault recovery are
validated in Docker. A native Linux ARM64/AMD64 two-host wired-LAN run also passed.
The [native Mac checks](results/MACOS_SETUP.md) cover private loopback transfers.
Physical Mac and Windows trials and a three-host LAN remain open for this revision.

## Build and test

For a prebuilt app, use the [matching package](INSTALLING.md).
For graphical operation, see [GoSync Desktop](DESKTOP.md):
macOS menu-bar and Ubuntu tray controls, folder selection, service management,
and existing CLI configuration adoption. Quitting the tray keeps syncing.

Requires Go 1.25.1 or newer. Generated protobuf files are checked in; `protoc` is
only needed when changing the protocol.

```sh
make build
make test         # unit/RPC tests with the race detector; requires a C compiler
make benchmark    # repeatable append/overwrite/truncate payload and logical-I/O costs
make integration  # isolated three-container regression suite; requires Docker Compose and Python 3
make qualification # full Docker suites; also needs NET_ADMIN and kernel netem support
```

The integration suite builds a static binary, starts three peers on an internal
Docker bridge, and exercises real mDNS discovery. Each peer has a different
local sync path and port. It checks byte equality, executable permissions,
empty/nested/hidden files, file and directory renames, truncation, atomic editor
saves, offline updates/deletions, restart recovery, and clean shutdown. It also
checks that both replicas grow during a continuous download and that a same-size
binary patch propagates from another peer. It removes
its containers/network in a `finally` block and prints the temporary location of
its logs, fixtures, and JSON results. The test image and build cache remain reusable.
`make integration` also runs the three-peer startup suite: folder-only initialization,
saved YAML with environment expansion, automatic LAN discovery, and restart recovery.
It also runs the native three-peer [temporary transfer session suite](TRANSFER_SESSIONS.md#qualification-and-current-scope)
with disposable mutual-TLS identities, covering growing files, verified completion,
interruption/restart, and independent permanent synchronization.

## Temporary download transfers

On a managed workspace or invitation-only service, follow an external writer with **Send a Folder…** in the tray or **F2 → 2** in the terminal. Choose the source folder and receivers. Each Automatic receiver creates a separate directory in its incoming folder. Manual receivers choose an empty destination for the offer. The source may be empty before a download begins. Existing contents are included too.
Temporary sessions share the running daemon and its transfer limits. Use
**Finish and Verify** after writing ends to require verified receipts from every
selected receiver. Closing the menu keeps transfers running.

The [transfer session guide](TRANSFER_SESSIONS.md) covers terminal controls,
the scripting API, destination ownership, security, cancellation, restart, and
the first version's direct-transfer limits. `gosync session permanent-stop`
stops only the configured permanent folder job. Stopping the OS service stops
the entire daemon and interrupts its sessions as well.

## Simple LAN startup

For source code and private files, follow [private project setup](PROJECTS.md). The short example below is for an isolated trusted network where every participant may read and change the folder.

Run once on each computer, choosing the local folder to synchronize:

```sh
gosync init --sync-folder /path/to/shared
gosync
```

`init` saves a YAML configuration, selects a state directory outside the shared
folder, and prepares local history. The following `gosync` command loads the saved
configuration automatically. mDNS is enabled, and all default LAN setups join the
`gosync-lan` group. Local folder names and paths can differ. Peer addresses,
pairing codes, shared IDs, and certificate provisioning are unnecessary.

The generated config uses `insecure: true`: peers in this LAN group may read and
modify the selected folder without authentication, and transfers are unencrypted.
Use `init --identity PATH` for the optional mutual-TLS configuration described
below. Invalid identity bundles fail; they never fall back to LAN mode.

The default configuration is `gosync/default.yaml` inside the operating system's
user configuration directory:

| Platform | Typical location |
|:---|:---|
| Linux | `~/.config/gosync/default.yaml` (respects `XDG_CONFIG_HOME`) |
| macOS | `~/Library/Application Support/gosync/default.yaml` |
| Windows | `%AppData%\gosync\default.yaml` |

State defaults to the configuration filename with `.state` appended. Both paths
are printed during setup. Keep state on that computer across restarts; do not copy
it between peers. A saved `default.json` is also recognized when `default.yaml`
is absent. Existing configurations are never overwritten by `init`.

To choose a config location, use `gosync init --config ./peer.yaml --sync-folder
/path/to/shared`, then `gosync --config ./peer.yaml`. Use `--state-dir` to override
the state location. Config and state must stay outside the shared folder, including
through symlinks. Each additional folder needs its own config/state and port; use
an explicit `--folder-id` to create a separate LAN group when desired.

LAN initialization intentionally publishes existing files in the selected folder.
That one-time choice is stored in local history, **not** as a permanent bootstrap
setting. `init --bootstrap join` instead archives existing contents before joining.
Normal restarts keep the identity and deletion history; lost state with a nonempty
folder still requires an explicit recovery choice. With `--identity`, the existing
config-only setup behavior is preserved unless `init --bootstrap` is specified.

### YAML and environment variables

YAML files (`.yaml`/`.yml`) load through [gonfig](https://github.com/TypeTerrors/gonfig)
v0.1.5. They support comments, `${NAME}`, and `${NAME:-default}`. Missing variables
without defaults fail clearly. No `.env` files are loaded implicitly. For example,
the generated settings can be edited to use:

```yaml
sync-folder: '${GOSYNC_FOLDER:-/data/shared}'
state-dir: '${GOSYNC_STATE:-/data/gosync-state}'
folder-id: gosync-lan
insecure: true
sync-interval: 1s
fanout: 2
```

Environment substitution happens before YAML parsing; values must be valid within
their YAML quoting. CLI flags override config values. Relative paths resolve beside
the config file. Unknown keys, nested values, and invalid flag values are rejected.
Legacy `.json` files still work with their existing literal-string behavior.
`init --config peer.json` continues to write JSON. A manually created config does
not perform initialization; for a nonempty folder without history, use the
one-time bootstrap flags described below.

## Run

Use a separate persistent state directory for every peer, outside its sync folder.
The folder is created if missing. When a new state directory is paired with a
nonempty folder, choose an explicit bootstrap policy:

- `--bootstrap seed` publishes the existing contents as intentional local data.
  Use it when establishing the first source.
- `--bootstrap join` moves existing top-level entries into a protected local
  `.gosync-local-prejoin-ID` archive before joining the shared history. This keeps
  stale copies from silently resurrecting deletions after state loss. Stop other
  writers during this per-entry archival step. Normal restarts retain the same
  identity and do not repeat bootstrap.

Private `.gosync-local-` archives are neither advertised nor remotely writable.
They are retained for manual inspection/restoration and are never pruned as sync
history. State contains the peer's identity, file
revisions, deletion records, and retained overwritten file contents. Do not copy
one peer's state directory to another running peer or delete it to reset a peer:
doing so loses deletion history and can reintroduce old files.

For an isolated local test:

```sh
./gosync --sync-folder ./files-a --state-dir ./state-a --port 50051 --insecure
./gosync --sync-folder ./files-b --state-dir ./state-b --port 50052 --insecure
```

mDNS uses `_gosync-v2._tcp` and the peer's persistent identity and advertised port.
For networks where multicast is unavailable, configure both directions explicitly:

```sh
./gosync --sync-folder ./files-a --state-dir ./state-a --port 50051 \
  --no-mdns --peers 127.0.0.1:50052 --insecure
./gosync --sync-folder ./files-b --state-dir ./state-b --port 50052 \
  --no-mdns --peers 127.0.0.1:50051 --insecure
```

Other flags:

| Flag | Default | Purpose |
|---|---|---|
| `--repair-interval` | `1m` | Maximum cache age before full content verification |
| `--sync-interval` | `1s` | Periodic reconciliation and recursive scan interval |
| `--chunk-size` | `64` | Delta block size requested by this peer, in KiB; 1–1024 |
| `--debug` | false | Log discovery and retry failures |
| `--tls-cert`, `--tls-key`, `--tls-ca` | unset | Mutual TLS credentials |
| `--insecure` | false | Enable automatic LAN access without peer authentication or encryption; saved by LAN `init` |

Local roots may differ. Wire paths are relative and accessed through `os.Root`,
which confines operations even if a path is replaced with an escaping symlink.
Symlinks and special files are not synchronized. Dotfiles are included. The
reserved `.gosync-stage-` and `.gosync-local-` prefixes are always excluded;
`.gosyncignore` adds project-specific exclusions.

## Trusted LAN setup

Use a private CA dedicated to peers that are allowed to read and modify this
shared directory. mDNS discovers addresses; it does not authorize peers. All peers
sharing this CA belong to the same trust group; there are no per-folder ACLs yet.
Each peer needs its own certificate/key, a DNS SAN of `gosync`, and both server
and client authentication usages. Mutual TLS requires TLS 1.3 and rejects peers
without a trusted certificate. There is no interactive pairing UI yet.

The `trust` commands below provide a built-in provisioning workflow. As an
alternative, use OpenSSL (keep the CA private key on the signing
machine; repeat the peer-key/CSR/signing commands with unique names for each peer):

```sh
umask 077
openssl req -x509 -newkey ed25519 -nodes -keyout ca.key -out ca.crt \
  -days 365 -subj '/CN=GoSync private CA' \
  -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign,cRLSign'
openssl req -newkey ed25519 -nodes -keyout peer-a.key -out peer-a.csr -subj '/CN=peer-a'
printf 'subjectAltName=DNS:gosync\nextendedKeyUsage=serverAuth,clientAuth\nkeyUsage=digitalSignature\n' > peer.ext
openssl x509 -req -in peer-a.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -out peer-a.crt -days 90 -extfile peer.ext
./gosync --sync-folder ./files-a --state-dir ./state-a \
  --tls-cert peer-a.crt --tls-key peer-a.key --tls-ca ca.crt
```

## Transfer and recovery behavior

Filesystem events prompt recursive scans; periodic scans catch missed events.
A SHA-256 digest and file length detect content changes. Unchanged file digests
and canonical 64 KiB block hashes are cached in memory after verifying file
identity, size, permissions and modification time. Watch events invalidate the
cache; `--repair-interval` forces periodic full verification even when an edit
preserves its timestamp or an event is missed. Startup begins with an empty cache.
Destination commits always rehash local contents and never trust this cache. Badger persists a logical
revision and originating peer ID, independently of wall-clock time. Deletions
are persistent tombstones, so a returning peer can learn that a file was removed.
Renames synchronize as deletion of the old path plus creation of the new path.
Matching local or retained contents are reused, so unchanged moves can transfer
zero content payload. Whole-directory moves are not globally atomic.

Peers reconcile manifests repeatedly. For a newer revision, the receiver seeds
an isolated staging file from its current local bytes and streams their block
signatures to the sender in small batches. Updated peers use a rolling checksum
to find reusable full blocks even after insertions, deletions, or moved ranges.
A weak checksum only identifies candidates; SHA-256 must match before the sender
references local bytes. The receiver validates every copy reference and rechecks
shifted bytes before writing them. The assembled staging file is checked for
exact length and whole-file SHA-256 before an atomic rename. Neither unverified
chunks nor an interrupted transfer are written into the live destination. Empty
files work without data chunks. Truncation is
implicit in replacing the whole file. The receiver rechecks its current local
state before committing, so an edit made during a transfer cancels that commit.
Errors leave the revision pending for retry instead of dropping a queued update.
One unavailable peer does not block other peer workers. Cancellation stops
connections, filesystem watches, and the gRPC server before closing the database.

For fresh, same-origin growth, updated peers first try `ReadAppend`: the sender
reads and sends only the requested suffix, and the receiver seeds a private stage
from its existing local bytes without preparing block signatures. The sender must
still advertise the requested revision, and the live local basis must have the
expected previous length. Negotiation occurs before copying that basis, so older
peers do not cause duplicate preparation.

Growth is only a hint. The receiver rereads and hashes the **entire staged file**,
including its old prefix. If that hash does not match the advertised target, it
retries ordinary delta matching once in the same attempt. An overwrite followed
by an append therefore converges correctly, but costs an extra suffix transfer,
copy, and verification pass. Malformed replies and transport failures are errors,
not reasons to bypass integrity checks. The existing uncached local-content check
still protects edits made while receiving, and publication remains atomic.

This fast path reduces source transfer reads and signature/index work; it does
not remove full source scans, final verification, or destination local-edit
checks. On filesystems without reflinks, atomic staging still copies the old
prefix. Interrupted stages use the existing rehashed rolling/fixed resume path;
stage size is never treated as proof of a valid received prefix. A newer source
announcement also falls back to bounded delta matching. Both peers need the new
RPC to obtain these savings; there is no configuration or state migration.
See [the repeated-growth comparison](PERFORMANCE.md#cheaper-growing-file-replication)
for measured costs and the overwrite-plus-growth tradeoff.

The suffix sender does not inspect skipped bytes. If those bytes change before
the next source scan, the receiver may still reconstruct the earlier advertised
snapshot from its own prefix, but only if the complete target hash matches. The
next source scan advertises the new contents. This is verification of a bounded
snapshot, not proof that a still-active writer has finished.

A scan captures the file length at its start, hashes exactly that bounded prefix,
and allows the file to grow beyond it. The sender serves that prefix even if a
newer append revision has already been observed. Changes within the requested
prefix cause a hash failure and retry rather than publishing inconsistent bytes.
Receivers therefore see successive verified prefixes while an append-only
writer continues. File size and zero-filled preallocated ranges do not imply completion; a visible
replica may still be shorter than the source. A producer can explicitly mark a
finished file, and receivers can verify that exact version:

```sh
# Run after the producer closes its writer:
./gosync complete --file ./files-a/download.bin
# On any receiver; exits nonzero until both the marker and matching bytes arrive:
./gosync verify-complete --file ./files-b/download.bin
```

The `.gosync-complete.json` sidecar contains the filename, size and SHA-256 and is
synchronized like an ordinary file. Its presence alone is not proof of completion:
verification hashes the local file. A later edit invalidates the old marker.
Preallocated downloads can fill blocks in any order; unfilled zeros remain
ordinary bytes until changed. A producer must decide when its work is finished. Existing file handles on
the receiving machine keep their old inode after atomic replacement; reopen the
path to see the latest snapshot.

With the default 64 KiB blocks, a small insertion normally sends the inserted
bytes and any unmatched block fragments, instead of retransmitting all later
bytes merely because their offsets changed. Whole-block moves can reuse all file
content. Partial final blocks are reused only at their original offsets; a shifted
short tail is sent again. Same-offset appends can reuse a previous short tail, and
prefix truncations need no file-data payload. Weak-checksum collisions can reduce
reuse, but cannot authorize a copy without a matching SHA-256. Block signatures,
copy references, and protocol framing add traffic beyond file-data payload.
See [the reproducible comparison](PERFORMANCE.md#matching-after-insertions) for
measured payload and local I/O costs.

Per-file version vectors distinguish causal successors from independent edits.
Concurrent same-path edits choose a deterministic `(revision, origin)` winner;
this is not a semantic merge or a wall-clock last-writer rule. Differing losing
contents are preserved in `.gosync-conflicts/ID/data`, with the original path and
revision in `details.json`. These conflict artifacts synchronize to every peer.
Merged histories ensure that a later edit made after seeing both versions is a
normal successor. Identical concurrent contents merge histories without creating
extra copies. Older v2 records without vectors are treated conservatively.
Edit/delete conflicts preserve either the edited bytes or a deletion notice.
A directory deletion or file replacement cannot erase retained local children:
the directory is kept as a causally newer revision and the incoming operation
(or replacement file) is preserved in the conflict folder. Parent/type conflicts
may need another reconciliation pass before their children can transfer.

Ordinary overwritten/deleted file contents are also retained locally under
`STATE/versions/SHA256(relative-path)-SHA256(contents)`.
A same-origin update that preserves the old file as an exact prefix (and keeps
its permissions) does not create a full backup: all previous bytes still exist
in the new version. This prevents a growing download from accumulating a full
backup for every intermediate length. Overwrites, deletions, and differing-origin
updates still retain the previous contents.
These backups are local to the overwritten peer, are not synchronized, and have
no automatic expiry. They preserve losing content but do not provide an automatic
conflict-resolution UI. Local edits/deletions made by the user are not themselves
versioned backups. Keep state backed up when testing valuable files.

## Compatibility and remaining work

Protocol v2 intentionally rejects the old v1 push RPCs, which could write paths
outside the configured folder. All peers must run at least v2. The new `ReadDelta`
RPC is additive: updated receivers fall back to full-file `ReadFile` transfers
when an older v2 peer returns `Unimplemented`; old v2 receivers still work with
updated senders. `ReadRollingDelta` adds shifted-block matching without changing
`ReadDelta`. Updated receivers negotiate it before preparing a rolling basis,
then fall back to fixed-offset deltas if unsupported. Cold transfers without a
local basis and targets smaller than one block use the existing fixed-offset path.
No configuration or state migration is needed; both peers need the update for
shifted matching.
Incremental/growing-file guarantees require updated peers.
The default state folder is now `badgerdb-v2`; v1 metadata is not migrated. The original public Go
service internals were replaced as part of this lifecycle repair.

Remaining limitations:

- Delta sync reduces network payload, but verification of changed files, staging copies, and
  verification still perform substantial local disk I/O. RAM for a transfer's
  basis hashes grows with its block count. The in-memory block index reduces repeated scans. Linux attempts copy-on-write
  staging on reflink-capable filesystems, otherwise it copies the basis normally.
  Prefix preservation is checked during final verification without another pass.
  The rolling index is capped at 262,144 basis blocks (16 GiB with default blocks);
  larger bases use fixed-offset matching. Rolling signatures require reading the
  basis, and shifted copies add local reads and writes. Less network payload does
  not guarantee lower CPU use or faster completion on a fast local network.
- Append-only writers can keep running during replication. Continuously rewriting
  existing bytes can invalidate snapshots and postpone convergence until those
  bytes stabilize. Preallocated/out-of-order downloads have no "which ranges are
  complete" metadata; their zero-filled ranges are treated as ordinary bytes.
- Interrupted delta transfers retain private staging data and a journal under
  `STATE/transfers`. After reconnect or restart, every retained block is rehashed
  and compared with the source; corrupted or stale blocks are retransmitted.
  A newer revision can reuse a valid earlier prefix. Only one transfer per path
  writes staging at a time. Successful commits, deletions and invalid transfers
  clean up staging. Transient interruptions retain at most one partial file per
  path; pending data has no automatic age-based expiry yet. A resumed rolling
  transfer freezes its stage into one private `.gosync-stage-*.basis` snapshot so
  shifted writes cannot overwrite bytes needed later. This can require up to one
  additional basis-sized file while the attempt is active (reflink where supported,
  copying otherwise). It is removed on return, replaced after a crash on the next
  attempt, and removed by transfer cleanup. Legacy v2 full-file fallback cannot
  resume at block granularity.
- Cascading/swarm routing and bandwidth scheduling remain future work.
- Manifests are currently a single RPC response (gRPC's default 4 MiB limit).
  Pagination is needed before very large directory trees.
- Directory permissions are local; regular-file permission bits are copied.
  Ownership, timestamps, ACLs, hard links, symlinks and sparse-file layout are not
  replicated. Atomic replace has been exercised on Linux; other OSes need testing.
- File commits are atomic, but a multi-file project update or rename is not a
  transaction. Network partitions allow temporary divergence.
- History pruning is explicit, using the command below. Compact deletion floors
  retain per-path causal information indefinitely; forgetting all deletion history
  cannot be made safe for arbitrary offline peers. Fresh-state joins require an
  explicit bootstrap policy. Compacted-floor recovery requires updated peers or
  bidirectional reconciliation with older v2 peers.
- Docker tests establish behavior on one host, not LAN throughput or scalability.

Implementation entry points are `cmd/server/main.go`, `internal/servers/file.go`
(scans, confinement, atomic apply), `meta.go` (persistent revisions), `grpc.go`
(verified transfer), `append.go` (verified suffix candidates),
`delta.go` (fixed-offset compatibility), `rolling.go` and
`rolling_match.go` (shifted-block transport and matching),
`conn.go` (reconciliation/retry), and `mdns.go` (discovery).

To regenerate protobufs, install `protoc`, run `make install` for the pinned Go
plugins, put `$(go env GOPATH)/bin` on PATH, and run `make generate_proto`.

## Transfer measurements

Each running service atomically exports `STATE/metrics.json` every second and
once after shutdown. Counters include attempts/failures, aggregate transfer time,
file payload sent/received, reused bytes, and logical regular-file reads/writes
for scanning, transfer, staging, verification and backups. They reset at restart.
Reused bytes include completed transport attempts whose append prefix may later
fail whole-file verification; they are not a count of committed replica bytes.
They exclude protocol framing, TLS, database I/O and filesystem metadata, and do
not measure physical device traffic. Live counters are sampled independently.

`make benchmark` measures a 2 MiB file using append (1 KiB), overwrite (one byte),
and truncation (to 1 MiB). Setup is excluded. The `converge-ms/op` field covers
edit detection through destination commit. See `docs/PERFORMANCE.md` for baseline
measurements and subsequent comparisons.

## Retiring old history

Stop the service before using its state directory from another process:

```sh
./gosync prune --sync-folder ./files-a --state-dir ./state-a --older-than 720h
```

This removes aged local backups and abandoned partial transfers and compacts
aged tombstones out of ordinary manifests. It never prunes synchronized conflict
artifacts or private bootstrap archives. Active transfers are skipped. JSON output
reports counts of each operation. Backups without an expired age are retained.

Compact deletion floors remain in Badger and preserve the logical clock and
causal context. When a returning peer mentions an old path, the deletion becomes
active again and is sent to that peer. Thus an offline copy cannot silently
resurrect just because retention ran. Deliberately recreating a file inherits its
retained history and is treated as a new edit. Retention is not automatic by default.

## Project exclusions

Place a `.gosyncignore` in the shared root. It synchronizes before other changes.
For example:

```text
node_modules/
.git/
/dist/
**/*.tmp
```

Patterns without `/` match names at any depth. A leading `/` anchors at the root;
other slash-containing patterns are also root-relative. `*`, `?`, character classes
and whole-component `**` are supported; a trailing `/` matches directories and
all descendants. Blank lines and `#` comments are ignored. Negation and backslash
escapes are unsupported and reported as configuration errors. This is a small
explicit glob language, not the full Git ignore language.

Excluded paths stay on disk and are neither advertised, served nor overwritten.
Adding a rule does not remove replicas already present. Removing a rule makes
those local files eligible again; divergent edits can create conflicts. The
policy and `.gosync-conflicts` cannot exclude themselves. Install the policy
before starting peers if the excluded data must never be shared.

Unchanged copies and renames reuse matching local content or retained versions.
The receiver rehashes those bytes and verifies the full result; an unchanged move
can require zero file-content payload. A move combined with an edit may require
more data when no matching basis remains. Renames are represented as a deletion
and creation, so a whole directory move is eventually consistent, not one atomic
operation across machines.

## Filesystem semantics

Regular files, empty files, directories and binary bytes are supported. Regular
file permission bits and modification times (millisecond precision) propagate;
a timestamp-only change reuses existing content. Directory modes and timestamps
are local, with new directories created as `0755`. Ownership, ACLs, extended
attributes, creation/access times, hard-link relationships and sparse allocation
are not mirrored. Hard links are treated as independent regular files.

Symlinks, sockets, devices and named pipes stay local and are omitted from the
manifest. They do not block unrelated files. Remote changes cannot overwrite
these objects or traverse a symlink parent, even when it points inside the root.
Replace or exclude an unsupported object explicitly to resolve a blocked path.
File publication is atomic; whole-tree operations are eventually consistent.

Large project manifests and known-path requests use bounded streaming batches
between updated peers. Older v2 peers use the unary fallback and remain subject
to its 4 MiB message limit. Metadata still occupies memory proportional to the
number of tracked paths and causal identities; streaming removes the per-message
limit, not those total resource costs.

Names must be UTF-8 in Unicode NFC form, use `/` on the wire, and fit 255 bytes
per component. Windows device names, trailing dots/spaces, control characters
and `< > : " \\ | ? *` are rejected. Unicode case-fold collisions are rejected,
including untracked destination files; case-only renames should use an
intermediate distinct name. An ambiguous local tree stops manifest publication
with an error until renamed or excluded, rather than selecting one spelling.
Linux is runtime-tested in Docker. Windows amd64 and macOS arm64 are build-checked;
watcher behavior, filesystem timestamp/mode differences and service installation
on those systems still require native validation. Windows does not provide POSIX
executable-bit semantics. This is regular-file mirroring, not a filesystem image.

Peers exchange a small node/generation announcement each interval and fetch
manifests when either side changes. Chunk retrieval remains a separate verified
RPC. Generations include a process-session token, so a restart forces fresh
reconciliation. Older v2 peers fall back to periodic full manifests.

## Cascading transfers

`--fanout 2` (default) selects a deterministic tree rooted at each revision's
origin. All peers exchange small announcements; a receiver normally fetches file
content from its parent in that tree. `--fanout 0` selects the full-mesh baseline.
The data is independently hashed and verified at each relay. Per-path transfer
serialization suppresses duplicate downloads after another source succeeds.

After at least three seconds without its preferred relay's revision, a receiver
can use any authenticated holder. This supports departed origins, partitions and
unequal discovery views. The configured fanout is a preferred topology, not a
hard upload cap during recovery or membership changes. Metadata discovery still
uses a full mesh; large populations require additional control-plane scaling.

`--transfers 2` bounds concurrent uploads and downloads separately.
`--upload-limit BYTES_PER_SECOND` caps aggregate outgoing file payload (zero is
unlimited), with a burst of at most one configured chunk. Protocol overhead is
not included. Updated delta senders yield after `--transfer-quantum` payload
bytes (default 8 MiB), retaining the receiver's verified-on-reuse partial data.
At low upload limits, the quantum shrinks to about two seconds of payload, with
one chunk as the minimum. Small files are scheduled first within each directory
depth, so a large transfer does not indefinitely hold a slot. Hashing and local
I/O still cost time, and legacy full-file senders cannot yield this way.

## Provision trusted peers

```sh
gosync trust init --out ./authority
gosync trust issue --authority ./authority --name host-a --out ./host-a-identity
gosync trust issue --authority ./authority --name host-b --out ./host-b-identity
```

Keep the authority directory private and offline when unused. Transfer each
peer's identity directory through a trusted channel to that peer only; compare
the CA fingerprint through a trusted channel when pairing. Each bundle contains
its own private key, a certificate for mutual TLS, and the public CA certificate.
It does not contain the CA signing key. Existing output directories are rejected.
Certificates default to one year; `--days` changes their lifetime. To renew, issue
a new bundle into a new directory and restart the peer using it. Certificate
revocation lists are not implemented: remove trust in the old CA and re-provision
remaining peers if a trusted key is compromised. Discovery alone grants no trust.

## Save a configuration

```sh
gosync init --config ./host-a.json --sync-folder /data/project \
  --state-dir /data/gosync-project-state --identity ./host-a-identity
# Use the printed folder ID on every other peer:
gosync init --config ./host-b.json --sync-folder /other/project \
  --state-dir /other/gosync-project-state --identity ./host-b-identity \
  --folder-id THE_SAME_FOLDER_ID
gosync --config ./host-a.json --bootstrap seed
gosync --config ./host-b.json
```

For a new peer whose root already contains files, deliberately select `seed` or
`join` as described above. Leave that one-time bootstrap choice out of persistent
configuration so lost state requires a new decision. Subsequent starts need only
`gosync --config FILE`. YAML and JSON are supported. Config keys are long flag names without `--`; durations
are strings such as `"500ms"`, booleans/numbers are native values, and explicit flags
override the file. Unknown keys fail. Relative filesystem paths resolve relative
to the configuration file. Generated files and identity directories are private.

The folder ID is persisted with node history and cannot be changed in place.
mDNS filters by folder ID, and every RPC checks it, including explicit peer
connections. It is a namespace, not a secret or a substitute for mutual TLS:
all certificates signed by the configured CA are trusted. Old unnamed folders
remain compatible with the empty namespace; name them explicitly to isolate them.
Run one configured service per shared folder, using a distinct port/state directory.

## Check service health

`gosync status --state-dir /path/to/state` reads the service's private, atomic
`status.json` without locking its database. It reports node/folder identity,
scan errors, unsupported paths, conflict and partial-transfer counts, active
transfers, payload counters, and each peer's last attempt/success/error. Active
transfer progress distinguishes received payload from total target size; reused
bytes and preallocated staging lengths are not presented as verified progress.
Snapshots update once per second and on shutdown; `stale: true` means a running
snapshot is over five seconds old. This is observed local health, not proof that
an unreachable peer is current. Peer failures retry automatically. Check TLS
paths/expiry, folder ID and reachability for persistent errors; inspect
`.gosync-conflicts/*/details.json` to find the original path of a preserved edit.

## Run in the background

For a [downloads receiver](walkthroughs/startup.md#a06), pair the device once and use `gosync --mode=background`. Enable **Start peer at login** if you want it to return automatically. For another supervisor, use `gosync downloads host --profile /absolute/path/to/profile` in the foreground. See [what stays running](INSTALLING.md#what-stays-running).

The following commands install a **permanent workspace** service. Skip them if GoSync Desktop already manages your unit. For a Linux user systemd session, an example Open LAN setup follows. Use the [secure setup](#trusted-lan-setup) for authenticated access.

```sh
make install install-service
gosync init --sync-folder /path/to/shared  # once, if not already configured
systemctl --user daemon-reload
systemctl --user enable --now gosync
journalctl --user -u gosync -f
```

The `gosync.service` unit loads the default YAML/JSON config using the same bare
startup command. Existing named JSON deployments still use the template unit:

```sh
# Save the configuration at ~/.config/gosync/project.json first.
systemctl --user daemon-reload
systemctl --user enable --now gosync@project
journalctl --user -u gosync@project -f
systemctl --user restart gosync@project
systemctl --user stop gosync@project
```

The unit restarts failures and sends SIGTERM for a graceful stop. It uses the
user's permissions; enable user lingering separately if it must run after logout.
No service is installed or enabled merely by building. `make install-tools`
installs the protobuf generators. `make dist` builds amd64/arm64 binaries for
Linux, macOS and Windows. The separate desktop package supplies a macOS
LaunchAgent; see [desktop lifecycle and validation](DESKTOP.md). Windows service
installation is not supplied.

For a persistent download receiver on Linux, including a Plex server, use the
[downloads Compose guide](DOCKER.md). Downloaded copies are independent.
The following configuration is for permanent folder synchronization and
propagates edits and deletions.

`docker build -t gosync:local .` builds the production image. The example
`deploy/compose.yaml` mounts configuration/identity read-only and data/state
separately. Set `GOSYNC_CONFIG`, `GOSYNC_IDENTITY`, `GOSYNC_FILES`, `GOSYNC_STATE`,
and the matching UID/GID before starting it. Its host networking is intended for
Linux mDNS; use explicit peers and published TCP ports where host networking or
multicast is unavailable. The Docker regression suites use isolated networks,
not host networking. Keep roots/state on persistent writable storage owned by
the configured UID. Back up private state and trust material separately.

## Inspect, verify and recover

```sh
# Online: request and wait for a full rehash (bypasses the scan cache).
gosync rescan --state-dir /data/gosync-project-state
# Stop the service for commands that open its database:
gosync inspect --sync-folder /data/project --state-dir /data/gosync-project-state
gosync verify --sync-folder /data/project --state-dir /data/gosync-project-state
gosync history --sync-folder /data/project --state-dir /data/gosync-project-state --path src/main.go
gosync restore --sync-folder /data/project --state-dir /data/gosync-project-state \
  --path src/main.go --version VERSION_ID_FROM_HISTORY
gosync restore --sync-folder /data/project --state-dir /data/gosync-project-state \
  --conflict CONFLICT_DIRECTORY_ID
```

`verify` reports differences from saved revisions and exits nonzero when it finds
any; it does not adopt disk changes. Those differences may be intentional edits,
so inspect them before restarting synchronization. `restore` checks the retained
content hash, preserves the replaced file in history, and records the restored
bytes as a new local edit that propagates on restart. Historical backups retain
bytes, not all original metadata; they restore with mode `0644`. Visible data
conflicts retain the original mode. Conflicts describing deletion or directory
operations require inspecting their details and explicitly applying the desired
local operation. Keep external writers stopped during offline recovery. Backups
are recovery aids, not a substitute for independent backups.

`make integration` runs the file/mDNS suite; `python3 integration/operations.py`
exercises real provisioned mutual TLS, configuration, namespace isolation,
status, rescan, verification, history, restoration and clean lifecycle in Docker.

The complete repeatable test entry point is `make qualification`. It runs race
checks, mDNS/file regressions, secure operations, ten-peer/every-origin streaming,
and the Docker network/resource fault suite, followed by vet. Network faults
are confined to disposable container namespaces. An extended GitHub Actions
workflow is available through manual `workflow_dispatch`; it uploads reports
and logs, not generated test private keys. See `docs/PERFORMANCE.md` for measured
costs, tuning decisions and the explicit validation limits.

For the native two/three-host runner and the completed Linux ARM64/AMD64 validation,
see [LAN testing](LAN_TESTING.md).
