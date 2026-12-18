#!/usr/bin/env bash
# Exercise the actual Connect and LocalProxy data paths over loopback.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
javac --release 8 -Xlint:-options -encoding UTF-8 -sourcepath app/src/main/java -d "$work" tests/TransportFixture.java
cd desktop
ZRELAY_TRANSPORT_CLASSES="$work" go test -tags interop -count=1 -timeout 25s -run '^TestJavaTransport$' -v .
