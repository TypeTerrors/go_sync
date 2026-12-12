#!/usr/bin/env bash
# A separate network and mount namespace. Only the fixture bootstrap node
# exists here, and the host machine's resolver and address book are untouched.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
temp=$(mktemp -d)
trap 'rm -f "$temp/hosts" "$temp/seed"; rmdir "$temp"' EXIT
go build -o "$temp/seed" "$here/swarm.go"
cat > "$temp/hosts" <<'HOSTS'
127.0.0.1 localhost Atlas router.utorrent.com router.bittorrent.com dht.transmissionbt.com dht.aelitis.com router.silotis.us dht.libtorrent.org dht.anacrolix.link router.bittorrent.cloud
::1 localhost
HOSTS
export GOSYNC_DEMO_SEED="$temp/seed"
"$here/isolated.sh" unshare --mount --propagation private bash -ec '
  mount --bind "$1" /etc/hosts
  shift
  export GODEBUG=netdns=go
  exec "$@"
' -- "$temp/hosts" "$@"
