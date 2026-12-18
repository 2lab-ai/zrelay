#!/usr/bin/env bash
# Exercise the real Linux TUN in an anonymous network namespace. Compile before
# privilege elevation. The test never runs ip or touches DNS on the host.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../desktop"
if [[ $(uname -s) != Linux ]] || ! command -v unshare >/dev/null || [[ ! -c /dev/net/tun ]]; then
  echo 'SKIP isolated TUN test: Linux unshare or /dev/net/tun unavailable'
  exit 0
fi
elevate=()
if (( EUID != 0 )); then
  elevate=(sudo -n)
fi
unshare=$(command -v unshare)
if ! "${elevate[@]}" "$unshare" --net -- /bin/true; then
  echo 'SKIP isolated TUN test: network namespace creation unavailable'
  exit 0
fi
hostns=$(readlink /proc/self/ns/net)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
CGO_ENABLED=0 GOTOOLCHAIN=local GOWORK=off go test -mod=readonly -tags isolated -c -o "$work/test" .
"${elevate[@]}" "$unshare" --net -- /usr/bin/env ZRELAY_PARENT_NETNS="$hostns" \
  "$work/test" -test.run '^TestIsolatedLinuxTunnel$' -test.timeout 45s -test.v
