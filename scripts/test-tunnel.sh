#!/usr/bin/env bash
# Loopback only. No TUN interface, admin privileges or real public connections.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
java -m jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 -Xlint:-options -encoding UTF-8 -proc:none -d "$work" \
  app/src/main/java/ai/twolab/relay/{LocalProxy,RelayPage,ConnectDownloads,NetworkPolicy,TunnelDatagrams}.java \
  tests/TunnelFixture.java
cd desktop
ZRELAY_TUNNEL_CLASSES="$work" go test -tags interop -count=1 -run '^TestJavaTunnel$' -timeout 45s -v .
