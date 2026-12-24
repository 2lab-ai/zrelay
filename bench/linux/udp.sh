#!/usr/bin/env bash
# OpenJDK 21, loopback-only, no JNI or elevated privileges required.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
dir=$(mktemp -d)
trap 'rm -rf -- "$dir"' EXIT
src=app/src/main/java/ai/twolab/relay
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -proc:none -d "$dir" \
    "$src"/{ConnectDownloads,LocalProxy,MuxProtocol,MuxServer,NetworkPolicy,Upstream,RelayPage,SessionMeter,UploadPace,CreditTuner}.java bench/linux/UdpBench.java
timeout 60s java -Xmx96m -cp "$dir" ai.twolab.relay.UdpBench
