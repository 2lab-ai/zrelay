#!/bin/bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd -P)"
mkdir -p "$1"
out="$(cd "$1" && pwd -P)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
plutil -lint "$src/Info.plist"
mkdir "$work/zRelay.iconset"
xcrun --sdk macosx swiftc -swift-version 5 "$src/MakeIcon.swift" -o "$work/render"
"$work/render" "$work/zRelay.iconset"
iconutil -c icns -o "$out/zRelay.icns" "$work/zRelay.iconset"
for arch in arm64 x86_64; do
    file="$out/macos-${arch/x86_64/amd64}"
    xcrun --sdk macosx swiftc -O -swift-version 5 -target "$arch-apple-macosx12.0" \
        "$src/main.swift" "$src/NetworkMonitor.swift" "$src/NetworkPanel.swift" -o "$file"
    lipo "$file" -verify_arch "$arch"
done
host="$(uname -m)"
"$out/macos-${host/x86_64/amd64}" --self-test
