#!/usr/bin/env bash
# Run tests locally before packaging the native helper for each supported platform.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
base="$PWD"
mkdir -p out
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
# Cross-compile from this checkout using the selected local standard library.
export GOTOOLCHAIN=local GOWORK=off GOPROXY=off
if ! go version | grep -q '^go version go'; then
  echo 'A Go toolchain is required to build zRelay Connect.' >&2
  exit 1
fi
bash scripts/test-discovery.sh
bash scripts/test-transport.sh
cd desktop
go test -count=1 ./...
go vet ./...
goroot="$(go env GOROOT)"
go_license="$goroot/LICENSE"
# Homebrew places the Go license beside libexec.
if [[ ! -e "$go_license" && "$goroot" == */libexec ]] &&
    grep -Eq '^Copyright [0-9]{4} The Go Authors\.$' "$goroot/../LICENSE"; then
  go_license="$goroot/../LICENSE"
fi
cp "$go_license" "$work/GO-LICENSE.txt"
for target in {darwin,windows,linux}-{amd64,arm64}; do
  platform="${target%-*}"
  arch="${target#*-}"
  alias="${target/darwin/macos}"
  if [[ "$platform" == windows ]]; then alias+=.exe; fi
  export GOOS="$platform" GOARCH="$arch" CGO_ENABLED=0
  go vet ./...
  go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$work/$alias" .
done
cd "$base"
python3 -B scripts/connect_assets.py package "$work"
