#!/usr/bin/env bash
# Usage: bash scripts/bench.sh [MiB per stream] [rounds]. Needs JDK 17+ only.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
src=app/src/main/java/ai/twolab/relay
javac --release 8 -Xlint:-options -encoding UTF-8 -d "$tmp" "$src"/{ConnectDownloads,LocalProxy,MuxProtocol,MuxServer,UploadPace,CreditTuner,NetworkPolicy,Upstream,RelayPage}.java bench/RelayBench.java
java -cp "$tmp" ai.twolab.relay.RelayBench "$@"
