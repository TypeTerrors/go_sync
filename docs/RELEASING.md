# Publishing GoSync from main

[← Back to GoSync](../readme.md)

The [release workflow](../.github/workflows/TagReleaseBuildPush.yaml) runs on
pushes to `main`, including pull request merges. Follow the build in
[Actions → Publish main releases](https://github.com/TypeTerrors/go_sync/actions/workflows/TagReleaseBuildPush.yaml).
The [installer](INSTALLING.md#install-a-published-release) keeps serving the previous
compatible package until the new [GitHub release](https://github.com/TypeTerrors/go_sync/releases)
is public.

| Event | Result |
|:---|:---|
| Direct push or PR merge to `main` | Tag the final pushed commit, run checks, build packages and publish |
| Push containing several commits | One release for the tip of the push |
| Push to any other branch or tag, deletion, or PR activity alone | No release or automatic tag |
| **Run workflow** with `main` selected | Recover the current tip, reusing its tag if one exists |
| Rerun of an earlier run | Retry the original commit without replacing public assets |

The branch filter is explicit. If you rename `main`, update the workflow guards
and the installer links too.

## Tags and exact source versions

Tags use the project's original `v_<6-character SHA>.<hex Unix timestamp>` format.
Release display names use `v_<6-character SHA>.<YYYYMMDD>`. For example, a run
created for commit `1234567890ab…` at `2026-11-22T00:00:00Z` produces

- Tag `v_123456.6b023080`
- Release name `v_123456.20261122`

The tag uses the time GitHub created the workflow run. This keeps a local
computer's clock or a delayed build from changing release order. The date in the
release name is the UTC date from that tag. A manual run for the same full SHA
reuses its existing tag, even on another day. An ambiguous or conflicting tag
stops the workflow for investigation.

Both build jobs check out the exact commit recorded for the event. Later pushes
cannot change the source under a running build. Runs for the same SHA are
serialized. The tag is created before testing, so a tag alone does not mean the
release succeeded. The workflow never moves an existing tag.

### Identity inside the executable

Release builds embed that **exact tag and full source SHA** in both `gosync` and
`gosync-desktop` with Go linker `-X` values. `gosync --version` (or `gosync version`)
and CLI help display the built version; the terminal menu footer and desktop tray
display the same release tag. `gosync-desktop --version` prints its identity
without starting the tray. No configuration file, network lookup, or separately
installed version file controls these labels.

The release jobs pass `needs.tag.outputs.tag` and `needs.tag.outputs.sha` to both
build scripts through `GOSYNC_RELEASE_TAG` and `GOSYNC_RELEASE_COMMIT`. Before
compiling, the shared build helper validates the tag format, its six-character
commit prefix, the full checked-out SHA, the local tag target, and a clean working
tree. Tracked edits and untracked source files prevent release stamping; ignored
build outputs such as `dist/` do not. Build checkouts fetch the full history and
tags while continuing to select the exact event SHA.

Ordinary `go build`, `make dist`, and `make desktop` builds remain clearly marked
`dev`, with the source revision and dirty indication when Go records them. They
never adopt the most recent Git tag automatically, even when run from a tagged
checkout. When Go has no VCS metadata, the honest fallback is `dev (commit unknown)`;
the executable does not run Git to invent missing build information. A deliberate
local release build requires an existing, fetched tag:

```sh
git fetch origin --tags
git switch --detach v_123456.6b023080  # replace with the actual release tag
export GOSYNC_RELEASE_TAG=v_123456.6b023080
export GOSYNC_RELEASE_COMMIT=$(git rev-parse HEAD)
make dist
make desktop  # run separately on each native desktop target
```

Do this in a clean checkout; development work belongs on its own branch. Unset
both `GOSYNC_RELEASE_TAG` and `GOSYNC_RELEASE_COMMIT` when returning to development.
The scripts reject partial, malformed, mismatched, or dirty release identities.
They pass linker flags as a quoted argument without shell evaluation.

Native builds verify both executables' actual `--version` output before desktop
packaging. All six CLI targets also receive architecture checks and source metadata
checks when Go records that metadata (some toolchains omit it in Git worktrees);
foreign-platform executables are not claimed to have run on the build host. Go
omits linker flags from build metadata with `-trimpath`, so metadata inspection
alone is not proof of a displayed tag. Fixture tests compile and execute both
entrypoints with the real version package to verify the linker contract.

Desktop packages additionally contain `build-info.json` with the full tag, SHA,
and source modification flag. Ubuntu exposes the tag/revision in the package's
`X-GoSync-Release-Tag` and `X-GoSync-Revision` fields. macOS records
`GoSyncReleaseTag` and `GoSyncRevision` in `Info.plist`; `CFBundleVersion` remains
numeric for Apple compatibility. Development DEBs use a `~dev` version suffix.
These metadata files supplement the executable's built-in identity.

The desktop packager includes the Go distribution's license and patent notice. It extracts the selected modules with source checksums in `go.sum`, including dependencies whose sources the current desktop build did not need to compile. A cold build needs the configured Go module proxy or a populated offline module cache. To prepare an offline build on the same platform, run `python3 scripts/package_notices.py dist/third-party` while connected to the proxy, then run `go mod verify`. Check that the checkout is still clean.

The Ubuntu packager uses the commit time as `SOURCE_DATE_EPOCH` for `dpkg-deb` unless the caller sets it. To compare a repeat build, use the same clean revision, platform, toolchain, dependencies and file creation mask from checkout through packaging. Compare `sha256sum dist/gosync-desktop-linux-*.deb` from both builds.

Previously published assets are immutable. Older releases without embedded tags
are not relabeled or rebuilt in place; this behavior begins with the release
that introduces it.

## Release contents and checks

Pushes to `main` run the release behavior tests, Go race tests, `go vet`, and
the three-container mDNS/file regression suite before building all six binaries:

| Platform | amd64 / Intel or AMD | arm64 / ARM or Apple Silicon |
|:---|:---|:---|
| Linux | `gosync-linux-amd64` | `gosync-linux-arm64` |
| macOS | `gosync-darwin-amd64` | `gosync-darwin-arm64` |
| Windows | `gosync-windows-amd64.exe` | `gosync-windows-arm64.exe` |

`SHA256SUMS` accompanies the six raw executables. Linux/macOS CLI users also
need to make the executable runnable. Windows CLI builds remain cross-compiled.

Four additional native desktop packages are built in a separate matrix:

| Runner | Desktop download |
|---|---|
| `ubuntu-24.04` | `gosync-desktop-linux-amd64.deb` |
| `ubuntu-24.04-arm` | `gosync-desktop-linux-arm64.deb` |
| `macos-15-intel` | `gosync-desktop-darwin-amd64.zip` |
| `macos-15` (Apple Silicon) | `gosync-desktop-darwin-arm64.zip` |

Every desktop package has its own `.sha256` file. Each matrix job verifies its
native architecture, runs desktop race tests/vet, and packages both the tray and
daemon. macOS bundles use CGO/Cocoa and ad-hoc signatures; Developer ID signing
and notarization need separately configured credentials. See [desktop setup and
validation](DESKTOP.md). PR CI runs the same native build matrix without publishing.
Homebrew and Windows desktop installers remain separate future work.

The publishing job verifies the expected files and their checksums, creates a
draft with generated release notes, uploads all fifteen files, and only then makes
the release public. A serialized publishing step marks it **Latest** only if no
newer complete release exists, comparing the hexadecimal release timestamps. An
older build finishing late cannot displace a newer release. Tag names stay in the
original SHA/timestamp format.

## Runner and permissions

Jobs use GitHub-hosted Ubuntu/macOS runners and the built-in `GITHUB_TOKEN`.
No custom runner or `ACCESS_TOKEN` secret is required. Repository or organization
policies must permit Actions and the declared `contents: write` permission.

The tag job reads the workflow run's creation time with `actions: read`.
Only the tag and publish jobs have `contents: write`. They use inline API calls
and never check out or execute repository code. Test and build jobs have
read-only access to the source, no persisted checkout credentials and no Go
cache. The publisher handles the current run's artifacts as data. No exception
to GitHub's public repository event policy is required.

GitHub suppresses most new workflow triggers from operations made with
`GITHUB_TOKEN`, so publication deliberately happens in the same workflow as tag
creation. It does not depend on a second tag-push workflow firing.

## Recovering a failed run

Open **Actions → Publish main releases**, choose the failed run and rerun its
failed jobs or all jobs. This retries the same commit even if `main` has advanced.
If the push was missed, choose **Run workflow** and select **main**. This builds
the tip at the time of dispatch. Other branches and tags are skipped.

- A failed test or build leaves the tag and no public release.
- An interrupted upload leaves a draft; a rerun replaces draft assets and
  publishes only after all uploads succeed.
- A complete published release is left untouched. Missing public assets,
  unexpected draft assets, or a moved tag require investigation instead of
  automatic replacement.
- Build artifacts expire after seven days. Rerun all jobs to rebuild them if
  retrying publication after that period.

Merging a change to this workflow into `main` triggers the updated workflow
itself. No additional version bump or tag push is needed.

## Local validation

```sh
node --test scripts/release-workflow.test.cjs
python3 scripts/test-build-version.py
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
make dist
make desktop # native host only; see desktop build dependencies
```

The Node tests execute the workflow's actual GitHub API scripts with a simulated
GitHub API and temporary local artifacts. They cover branch selection, exact
commits, duplicate runs, invalid tags, interrupted uploads, incomplete public
releases, and bad checksums. They create no real tags or releases. The ordinary
regression workflow also runs these tests and workflow linting on pushes and PRs.
Build-identity tests create temporary Git repositories and test-only tags,
exercise rejected source/tag combinations, and execute native linker fixtures.
They never create tags or change release artifacts in the project repository.

GitHub references: [push events](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#push),
[token-trigger behavior](https://docs.github.com/en/actions/how-tos/writing-workflows/choosing-when-your-workflow-runs/triggering-a-workflow),
and the [release API](https://docs.github.com/en/rest/releases/releases).

### Rebuild the Linux receiver archives

Use a clean checkout of the application commit, Docker Buildx with timestamp rewriting, Bash and GNU gzip. Run this in a disposable build environment. It exports two local archives without starting a service or publishing an image.

```bash
set -euo pipefail
test -z "$(git status --porcelain)"
commit=$(git rev-parse HEAD)
epoch=$(git show -s --format=%ct)
output=$(mktemp -d)
echo "$output"
for arch in arm64 amd64
do
  file="$output/gosync-downloads-linux-$arch.tar"
  tag="gosync-downloads:$(git rev-parse --short=12 HEAD)-$arch"
  docker buildx build --progress=plain --no-cache --provenance=false \
    --platform "linux/$arch" --build-arg "SOURCE_DATE_EPOCH=$epoch" \
    --build-arg "GOSYNC_COMMIT=$commit" --tag "$tag" \
    --output "type=docker,rewrite-timestamp=true,dest=$file" .
  gzip -n -6 "$file"
done
(cd "$output" && sha256sum *.tar.gz > SHA256SUMS)
```

Compare the two `SHA256SUMS` files from separate clean builds. Record the resolved `golang:1.25` digest from the plain log, the builder platform, Buildx and engine versions. A floating base tag can change between builds.

Keep `--no-cache` for the comparison. BuildKit caps newer layer timestamps at the commit time. It can retain older directory timestamps from cached layers. In the [receiver trial](results/OVERNIGHT.md#packaging-and-coverage-limits), that changed the archive digest even though the executable and CA file matched.

### Rehearse an Ubuntu upgrade

On each target architecture use two trusted desktop packages in increasing version order. For the previous package you can use the [installer](INSTALLING.md#options) with `--download-only DIR`. Use an unprivileged account with Python 3.10 or later and the desktop runtime dependencies already available.

```sh
python3 scripts/test-deb-upgrade.py /path/to/previous.deb /path/to/candidate.deb
```

The check installs both packages into one temporary directory with a separate dpkg database. It rejects maintainer scripts, checks the CLI and tray versions and packaged help after each install, and uses an invitation made by the earlier CLI with its replacement. For an older release that predates downloads and the HTML guide, it verifies that the new CLI can read the same private workspace with receiving still off. It skips dependency resolution and triggers. No service starts.

To check actual transfer state on an isolated Linux test machine, use the two extracted CLIs with the new build first. This second test uses Python dependencies from `docs/demo/session-requirements.txt`.

```sh
docs/demo/isolated.sh python3 integration/peer_upgrade.py /path/to/new/gosync /path/to/old/gosync
```

## Desktop installer

The root [install.sh](../install.sh) is served from `main` for the README's
copy/paste command. Anonymous script and package downloads require a public
repository. Private collaborators can use the authenticated method in the
[installation guide](INSTALLING.md#private-repository-access).

The installer selects the greatest hexadecimal release timestamp from the most
recent 100 releases that have both the native desktop asset and its checksum.
Drafts, prereleases and incomplete packages are excluded. This deliberately does
not rely on GitHub's **Latest** badge, whose ordering can differ with these
non-semantic-version tags. `--version TAG` selects an exact build instead.

The **Desktop installer** workflow runs contract tests on all four native
platforms, installs a real published Ubuntu package, and installs/replaces the
real macOS app. It uses `--no-launch`; these checks do not exercise GUI onboarding
or Gatekeeper on a clean Mac. It uses the repository-scoped token while the
repository is private, without embedding credentials in the installer.

Local installer checks:

```sh
bash -n install.sh
shellcheck install.sh
python3 scripts/test-installer.py
bash install.sh --github-auth --download-only /tmp/gosync-packages
python3 integration/install.py --packages /tmp/gosync-packages --tag RELEASE_TAG
python3 integration/install.py --packages /tmp/gosync-packages --tag RELEASE_TAG --image ubuntu:22.04
python3 integration/install.py --packages /tmp/gosync-packages --tag RELEASE_TAG --image debian:12-slim
python3 integration/install.py --packages /tmp/gosync-packages --tag RELEASE_TAG --image ubuntu:20.04 --expect-unmet-libc
```

Replace `RELEASE_TAG` with the exact tag printed by the download step. Omit
`--github-auth` for public access. The Docker checks run the installer in disposable
containers using the downloaded package and checksum. Ubuntu 24.04 is the default.
Successful runs check both executable versions, GTK imports and absence of service
activation. The Ubuntu 20.04 check expects the current glibc requirement to fail and
verifies that APT leaves the package database unchanged. These tests do not exercise
the graphical session or tray shell.
