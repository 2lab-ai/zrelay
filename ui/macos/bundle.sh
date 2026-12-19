#!/bin/bash
# Build both Mac architectures with the same pinned Go modules as the CLI.
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p "$1"
out="$(cd "$1" && pwd -P)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
bash ui/macos/build.sh "$tmp"
export GOTOOLCHAIN=local GOWORK=off
(cd desktop && go mod download && go mod verify)
for arch in arm64 amd64; do
    app="$tmp/$arch/zRelay.app"
    c="$app/Contents"
    mkdir -p "$c/MacOS" "$c/Resources"
    cp ui/macos/Info.plist "$c/"
    cp "$tmp/zRelay.icns" scripts/Check.command "$c/Resources/"
    cp "$tmp/macos-$arch" "$c/MacOS/zRelay"
    (cd desktop && GOARCH="$arch" GOOS=darwin CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' -o "$c/Resources/zRelay-Connect" .)
    codesign --force -s - --timestamp=none "$c/Resources/zRelay-Connect"
    codesign --force -s - --timestamp=none "$app"
    codesign --verify --strict --deep "$app"
    if [[ "$arch" == arm64 && "$(uname -m)" == arm64 || "$arch" == amd64 && "$(uname -m)" == x86_64 ]]; then
        "$c/MacOS/zRelay" --self-test
        "$c/Resources/zRelay-Connect" -h
    fi
    (cd "$tmp/$arch" && /usr/bin/zip -X -q -r -D "$out/macos-$arch.zip" zRelay.app)
done
