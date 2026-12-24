#!/usr/bin/env bash
# Exercise the actual Connect and LocalProxy data paths over loopback.
# ZRELAY_MUX_SCALE=1 bash scripts/test-transport.sh holds 30,000 loopback TCP
# connections. Use an isolated host with at least 65,536 open files per process.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
javac --release 8 -Xlint:-options -encoding UTF-8 -sourcepath app/src/main/java -d "$work" tests/{TransportFixture,MuxFixture,ApprovalFixture}.java
cd desktop
ZRELAY_TRANSPORT_CLASSES="$work" go test -tags interop -count=1 -timeout 4m -run '^TestJava(Transport|Mux|Approval|Pace)$' -v .
