#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
build_flags=$(python3 scripts/build_version.py --ldflags)
mkdir -p dist
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  target_os=${target%/*}
  target_arch=${target#*/}
  suffix=
  if [ "$target_os" = windows ]; then suffix=.exe; fi
  binary="dist/gosync-${target_os}-${target_arch}${suffix}"
  CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go build -trimpath -buildvcs=true -ldflags "$build_flags" -o "$binary" ./cmd/server
  python3 scripts/build_version.py --verify "$binary" --os "$target_os" --arch "$target_arch"
done
