#!/usr/bin/env bash
# Exercise the installed entry points in disposable homes. Each fixture owns
# a network namespace. A private PID namespace also reaps detached test peers
# if the test times out before normal cleanup.
set -euo pipefail
cd "$(dirname "$0")/.."

python=${PYTHON:-python3}
"$python" -c 'import sys, pyte; sys.exit(0 if __debug__ else "Enable Python assertions")'
umask 077
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
for name in "${!GOSYNC_@}"; do unset "$name"; done
unset DBUS_SESSION_BUS_ADDRESS DISPLAY WAYLAND_DISPLAY XDG_RUNTIME_DIR

cli=${PEER_BINARY:-}
if [[ -z $cli ]]; then
    cli=$work/gosync
    go build -o "$cli" ./cmd/server
fi
cli=$(realpath -e "$cli")
"$cli" --version
previous=()
if [[ -n ${SETUP_PREVIOUS_BINARY:-} ]]; then
    previous=(--previous "$(realpath -e "$SETUP_PREVIOUS_BINARY")")
    "${previous[1]}" --version
fi

run_fixture() {
    local driver=$1 test=$2
    shift 2
    echo "Checking $test"
    timeout --kill-after=8s 150s "docs/demo/$driver.sh" \
        unshare --mount --pid --fork --kill-child --mount-proc \
        "$python" -u "integration/$test.py" "$cli" "$@"
}

# Verify the shipping CLI first, across both separate OS network stacks
# and multiple competing profiles on one computer.
host_previous=()
if [[ -n ${HOST_PREVIOUS_BINARY:-} ]]; then
    host_previous=(--previous "$(realpath -e "$HOST_PREVIOUS_BINARY")")
fi
run_fixture isolated single_host "${host_previous[@]}"
run_fixture swarm peer_sources --solo-recovery

# Remaining simulations share a loopback interface. A test-only build gives
# each disposable HOME its own machine slot, never a runtime production flag.
echo "Using a gosynclab build for simulated computers on one loopback interface"
cli=$work/gosync-lab
go build -tags=gosynclab -o "$cli" ./cmd/server
run_fixture isolated setup_wizard
run_fixture isolated named_session --isolated-lan --interface mirror0
run_fixture isolated peer_navigation
run_fixture isolated selected_receivers
run_fixture isolated peer_routes
run_fixture isolated peer_settings "${previous[@]}"
run_fixture isolated peer_yolo --isolated
run_fixture swarm routed_magnet
