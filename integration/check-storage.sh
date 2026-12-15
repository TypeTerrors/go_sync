#!/usr/bin/env bash
# Check the storage workflow without a user's profile, an existing service or
# a public network. The packaged CLI and all Go test dependencies must be local.
set -euo pipefail
if [[ $# != 1 || ! -f $1 || ! -x $1 || $EUID == 0 ]]; then
    echo "Run unprivileged with: bash integration/check-storage.sh /path/to/GoSync/gosync" >&2
    exit 2
fi
cli=$1
[[ $cli == /* ]] || cli=$PWD/$cli
cd "$(dirname "$0")/.."
python=${PYTHON:-python3}
unset GOSYNC_PRIVATE_LAN
export PYTHONOPTIMIZE=0 GOPROXY=off
case "$(uname -s)" in
    Darwin) runner=("$python") ;;
    Linux) runner=(docs/demo/isolated.sh "$python") ;;
    *) echo "Use a disposable Linux or macOS account" >&2; exit 2 ;;
esac
"$cli" --version
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
echo "Using the supplied CLI on Atlas and for all controls, with gosynclab peers on loopback"
go build -tags=gosynclab -o "$work/gosync-lab" ./cmd/server
"$python" -m unittest discover -s integration -p test_storage_lab.py
"$python" -O -m unittest discover -s integration -p test_storage_lab.py
go test -race -count=1 -run '^Test(BlockedInbox|SystemInbox)' ./internal/downloads
for suite in storage picker routes redirect; do
    GOSYNC_STORAGE_COMPANION="$work/gosync-lab" "${runner[@]}" "integration/peer_$suite.py" "$cli"
done
