#!/usr/bin/env bash
# Run tests locally before packaging the native helper for each supported platform.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
base="$PWD"
mkdir -p out
ui="${ZRELAY_UI_DIR:-$base/out/ui}"
for arch in amd64 arm64; do
  for name in "macos-$arch.zip" "linux-$arch"; do
    [[ -s "$ui/$name" ]] || { echo "Missing native UI $ui/$name. See docs/BUILD.md." >&2; exit 1; }
  done
done
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
cp "$ui"/{macos-amd64.zip,macos-arm64.zip,linux-amd64,linux-arm64} "$work/"
# Keep the selected local compiler and use only this checkout’s module graph.
export GOTOOLCHAIN=local GOWORK=off
if ! go version | grep -q '^go version go'; then
  echo 'A Go toolchain is required to build zRelay Connect.' >&2
  exit 1
fi
# Reject any download that needs a checksum or version outside the lockfiles.
cp desktop/go.{mod,sum} "$work/"
(
  cd "$work"
  go mod download -json > modules.json
  go mod verify
  cmp go.mod "$base/desktop/go.mod"
  cmp go.sum "$base/desktop/go.sum"
)
if [[ -n "${WINTUN_ZIP:-}" ]]; then
  cp -- "$WINTUN_ZIP" "$work/wintun.zip"
else
  curl --proto '=https' --fail --silent --show-error --location --retry 3 \
    --connect-timeout 15 --max-time 90 https://www.wintun.net/builds/wintun-0.14.1.zip -o "$work/wintun.zip"
fi
export GOPROXY=off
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
  if [[ "$platform" == windows ]]; then
    go build -buildvcs=false -trimpath -ldflags='-s -w -H=windowsgui' -o "$work/ui-$alias" ./cmd/zrelay-ui
  fi
  if [[ "$platform" != darwin ]]; then
    go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$work/cli-$alias" .
  fi
done
cd "$base"
python3 -B scripts/connect_assets.py package "$work"
