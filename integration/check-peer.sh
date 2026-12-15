#!/usr/bin/env bash
# Linux, unprivileged user namespaces, iproute2 and the pyte test environment.
# Build all three revisions before entering the private LAN. No checkout or service changes.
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

build_peer_fixture() {
    local commit=$1 supplied=$2 variable=$3 output
    if [[ -n "$supplied" ]]; then
        realpath -e "$supplied"
        return
    fi
    if ! git cat-file -e "$commit^{commit}" 2>/dev/null; then
        echo "Use the full branch history or set $variable to a CLI built from $commit." >&2
        return 1
    fi
    output="$work/$commit"
    mkdir "$output"
    git archive "$commit" | tar -x -C "$output"
    (cd "$output" && GOWORK=off go build -buildvcs=false \
        -ldflags "-X github.com/TypeTerrors/go_sync/internal/version.Commit=$commit" \
        -o "$output/gosync" ./cmd/server)
    printf '%s\n' "$output/gosync"
}

cli=$(realpath -e "$cli")
old=$(build_peer_fixture bed6d1c62a3ea8f2f6f0863e6cf6c2c0eb21bb86 "${BASELINE_BINARY:-}" BASELINE_BINARY)
previous=$(build_peer_fixture 6b206f4761882fcea26ede49d1509d3e552bd0d2 "${PREVIOUS_BINARY:-}" PREVIOUS_BINARY)
"$cli" --version
"$old" --version
"$previous" --version

"$python" -m unittest discover -s integration -p 'test_*.py'
echo "Checking independent network stacks with the shipping CLI"
docs/demo/isolated.sh "$python" integration/peer_link.py "$cli"
for suite in lab startup lifetime; do
    echo "Checking $suite with the shipping CLI and a loopback companion when needed"
    docs/demo/isolated.sh "$python" "integration/peer_$suite.py" "$cli"
done
echo "Using a gosynclab build for simulated computers on one loopback interface"
cli=$work/gosync-lab
go build -tags=gosynclab -o "$cli" ./cmd/server
for suite in roles automatic navigation storage picker routes moves redirect compat upgrade; do
    echo "Checking $suite"
    args=("$cli")
    case $suite in
        compat|upgrade) args+=("$old") ;;
    esac
    docs/demo/isolated.sh "$python" "integration/peer_$suite.py" "${args[@]}"
done
docs/demo/isolated.sh "$python" integration/peer_previous.py "$cli" "$previous"
docs/demo/isolated.sh "$python" integration/peer_upgrade.py "$cli" "$previous"
docs/demo/swarm.sh "$python" integration/peer_sources.py "$cli"
PYTHON="$python" bash integration/storage_faults.sh "$cli"
