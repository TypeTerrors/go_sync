#!/usr/bin/env bash
# Give the disposable test peers their own LAN and a harmless fixture hostname.
# Run only on Linux with unprivileged user namespaces and iproute2 available.
set -eu
GOSYNC_PARENT_MOUNT_NS=$(readlink /proc/self/ns/mnt)
export GOSYNC_PARENT_MOUNT_NS
exec unshare --user --map-root-user --mount --net --uts bash -ec '
  hostname Atlas
  ip link set lo up
  ip link add mirror0 type dummy
  ip address add 10.71.0.1/24 dev mirror0
  ip link set mirror0 multicast on up
  ip route add 224.0.0.0/4 dev mirror0
  export GOSYNC_PRIVATE_LAN=1
  exec "$@"
' -- "$@"
