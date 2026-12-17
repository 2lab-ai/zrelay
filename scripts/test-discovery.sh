#!/usr/bin/env bash
# Exercise Java -> Go over the actual wire format without network access or persistent keys.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
javac --release 8 -encoding UTF-8 -d "$work" \
  app/src/main/java/ai/twolab/relay/DiscoveryProof.java tests/DiscoveryFixture.java
java -ea -cp "$work" ai.twolab.relay.DiscoveryFixture > "$work/messages"
cd desktop
ZRELAY_DISCOVERY_FIXTURE="$work/messages" go test -tags interop -count=1 -run '^TestJavaDiscoveryProof$' -v .
