#!/usr/bin/env bash
# Linux, unprivileged user namespaces, iproute2 and the pyte test environment.
# Build both sides before entering the private LAN. No checkout or service changes.
set -euo pipefail
cd "$(dirname "$0")/.."
python=${PYTHON:-python3}
export PYTHONOPTIMIZE=0 PYTHONUNBUFFERED=1
"$python" -c 'import pyte'
docs/demo/isolated.sh true

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cli=${PEER_BINARY:-}
if [[ -z "$cli" ]]; then
    cli=$work/gosync
    go build -o "$cli" ./cmd/server
fi

baseline=bed6d1c62a3ea8f2f6f0863e6cf6c2c0eb21bb86
old=${BASELINE_BINARY:-}
if [[ -z "$old" ]]; then
    if ! git cat-file -e "$baseline^{commit}" 2>/dev/null; then
        echo "Use the full branch history or set BASELINE_BINARY to a CLI built from $baseline." >&2
        exit 1
    fi
    old=$work/gosync-before
    mkdir "$work/before"
    git archive "$baseline" | tar -x -C "$work/before"
    (cd "$work/before" && GOWORK=off go build -buildvcs=false \
        -ldflags "-X github.com/TypeTerrors/go_sync/internal/version.Commit=$baseline" \
        -o "$old" ./cmd/server)
fi
cli=$(realpath -e "$cli")
old=$(realpath -e "$old")
"$cli" --version
"$old" --version

"$python" -m unittest discover -s integration -p 'test_*.py'
for suite in lab startup roles automatic link lifetime navigation storage picker routes moves redirect compat upgrade; do
    echo "Checking $suite"
    args=("$cli")
    case $suite in
        compat|upgrade) args+=("$old") ;;
    esac
    docs/demo/isolated.sh "$python" "integration/peer_$suite.py" "${args[@]}"
done
PYTHON="$python" bash integration/storage_faults.sh "$cli"
