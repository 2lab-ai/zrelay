#!/usr/bin/env bash
# Run tests locally before packaging the native helper for each supported platform.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
base="$PWD"
mkdir -p out
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
bash scripts/test-discovery.sh
cd desktop
go test -count=1 ./...
go vet ./...
for target in darwin-arm64 darwin-amd64 windows-amd64; do
  platform="${target%-*}"
  arch="${target#*-}"
  alias="${target/darwin/macos}"
  bin=zRelay-Connect
  if [[ "$platform" == windows ]]; then bin+=.exe; fi
  dir="$work/$alias"
  mkdir -p "$dir"
  export GOOS="$platform" GOARCH="$arch" CGO_ENABLED=0
  go vet ./...
  go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$dir/$bin" .
  cp "$base/LICENSE" "$base/docs/CONNECT.md" "$dir"
  cp "$(go env GOROOT)/LICENSE" "$dir/GO-LICENSE.txt"
  archive="zRelay-Connect-$alias.zip"
  (cd "$dir"; zip -X -q "$work/$archive" "$bin" LICENSE GO-LICENSE.txt CONNECT.md)
  mv "$work/$archive" "$base/out/"
  (cd "$base/out"; sha256sum "$archive" > "$archive.sha256"; sha256sum -c "$archive.sha256")
done
