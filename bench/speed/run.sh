#!/usr/bin/env bash
# Compares the speed of Connect of an older commit with this one on a disposable GitHub runner:
# a real virtual adapter and kernel, the phone code next to it and an emulated round trip.
# It adds a route and needs administrator rights, so it refuses every other computer.
#   OLD=commit   the version to compare with
#   TEST=live    uploads and downloads. RTTS=4,30 FLOWS=1|4 WAYS=up|down limit them
#   TEST=small   small writes and receive buffers, 10 ms
#   PAIRS=8      each is old, new, new, old
#   CEILING=1    the same transfers without the adapter and the TCP stack of Connect
set -euo pipefail
test "${RUNNER_ENVIRONMENT:-}" = github-hosted
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
: "${OLD:?commit}" "${TEST:=live}" "${PAIRS:=8}" "${CEILING:=0}"
export RTTS=${RTTS:-4,30} FLOWS=${FLOWS:-} WAYS=${WAYS:-}
export JAVA_HOME="${JAVA_HOME_21_arm64:-${JAVA_HOME_21_X64:-}}"; export PATH="$JAVA_HOME/bin:$PATH"
T=$RUNNER_TEMP; mkdir -p "$T/old"; git archive "$OLD" | tar -x -C "$T/old"
build() { # name, source
  for f in live small ceiling; do cp "bench/speed/$f.go.txt" "$2/desktop/speed_${f}_test.go"; done
  local device=d; if grep -qr 'func quickDevice(' "$2/desktop"; then device='quickDevice(d)'; fi
  printf 'package main\n\nimport "golang.zx2c4.com/wireguard/tun"\n\nfunc speedDevice(d tun.Device) tun.Device { return %s }\n' "$device" > "$2/desktop/speed_device_test.go"
  mkdir -p "$T/classes-$1"
  javac -nowarn --release 8 -Xlint:-options -encoding UTF-8 -sourcepath "$2/app/src/main/java" -d "$T/classes-$1" bench/speed/SpeedPhone.java
  (cd "$2/desktop" && go test -c -o "$T/$1.test" .)
}
build old "$T/old"; build new .
run() { # name, test, needs the adapter
  (cd "$T" && ${3:+sudo} env PATH="$PATH" RTTS="$RTTS" FLOWS="$FLOWS" WAYS="$WAYS" CLASSES="$T/classes-$1" \
    "$T/$1.test" -test.run "TestSpeed$2\$" -test.count=1 -test.v 2>&1 | grep '^[RC] \|FAIL\|speed_' | sed "s/^R /R $1 /") || echo "FAIL $1"
}
if [[ $CEILING != 0 ]]; then for _ in 1 2 3; do run new Ceiling; done; fi
name=Live; if [[ $TEST == small ]]; then name=Small; fi
for _ in $(seq "$PAIRS"); do for v in old new new old; do run "$v" "$name" adapter; done; done
