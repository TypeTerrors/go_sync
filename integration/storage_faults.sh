#!/usr/bin/env bash
# Linux only. The mount exists solely inside a disposable user/mount namespace.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
volume=$(mktemp -d /tmp/gosync-disk-XXXXXXXX)
trap 'rmdir "$volume"' EXIT
unshare --user --map-root-user --mount --net bash -ec '
  ip link set lo up
  mount -t tmpfs -o size=12M,nodev,noexec,nosuid,mode=0700 tmpfs "$1"
  exec "$2" "$3" "$4" --tiny-volume "$1"
' -- "$volume" "${PYTHON:-python3}" "$here/peer_moves.py" "${1:?provide the GoSync binary}"
