#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
case "$*" in
  "") platforms=(darwin linux windows) ;;
  --macos) platforms=(darwin) ;;
  *) echo "Usage: $0 [--macos]" >&2; exit 2 ;;
esac
mkdir -p dist
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
for os in "${platforms[@]}"; do
  for arch in arm64 amd64; do
    bin=air-share
    if [[ $os == windows ]]; then bin=air-share.exe; fi
    target="$stage/$os-$arch"
    mkdir -p "$target"
    echo "Building $os/$arch"
    cgo=0
    if [[ $os == darwin ]]; then cgo=1; fi
    GOOS=$os GOARCH=$arch CGO_ENABLED=$cgo go build -trimpath -ldflags="-s -w" -o "$target/$bin" ./src
    if [[ $os == darwin ]]; then
      codesign --force --sign - "$target/$bin"
    fi
    archive="$stage/air-share-$os-$arch.zip"
    zip -jq "$archive" "$target/$bin" README.md LICENSE
    zip -q "$archive" docs/alfred.jpg docs/notifications.md docs/storage.md
    mv "$archive" dist/
  done
done
