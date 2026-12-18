#!/usr/bin/env bash
# Run tests locally before packaging the native helper for each supported platform.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
base="$PWD"
mkdir -p out
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
# Cross-compile from this checkout using the selected local standard library.
export GOTOOLCHAIN=local GOWORK=off GOFLAGS=-mod=readonly
if ! go version | grep -q '^go version go'; then
  echo 'A Go toolchain is required to build zRelay Connect.' >&2
  exit 1
fi
(cd desktop && go mod download && go mod verify)
export GOPROXY=off
bash scripts/test-discovery.sh
bash scripts/test-tunnel.sh
cd desktop
go test -count=1 ./...
go vet ./...
cp "$(go env GOROOT)/LICENSE" "$work/GO-LICENSE.txt"
for module in github.com/google/btree github.com/metacubex/gvisor golang.org/x/{net,sys,time} golang.zx2c4.com/{wintun,wireguard}; do
  dir="$(go list -m -f '{{.Dir}}' "$module")"
  test -n "$dir"
  printf '\n%s\n' "$module" >> "$work/GO-LICENSE.txt"
  cat "$dir/LICENSE" >> "$work/GO-LICENSE.txt"
  if [[ -f "$dir/NOTICE" ]]; then cat "$dir/NOTICE" >> "$work/GO-LICENSE.txt"; fi
done
for target in {darwin,windows,linux}-{amd64,arm64}; do
  platform="${target%-*}"
  arch="${target#*-}"
  alias="${target/darwin/macos}"
  if [[ "$platform" == windows ]]; then alias+=.exe; fi
  export GOOS="$platform" GOARCH="$arch" CGO_ENABLED=0
  go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$work/$alias" .
done
cd "$base"
python3 -B scripts/connect_assets.py package "$work"
