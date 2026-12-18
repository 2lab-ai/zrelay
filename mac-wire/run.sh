#!/bin/bash
set -eu
d="$(dirname "$(realpath "$0")")"
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 -Xlint:-options -proc:none -d "$d" "$1"/app/src/main/java/ai/twolab/relay/{SharingNotice,ConnectDownloads,LocalProxy,IcmpEcho,DiscoveryProof,MacTrust,NetworkPolicy,RelayPage,RelayComparison,SessionMeter,SessionRecovery,LinkGuard,Upstream}.java "$d/MacWire.java"
cd "$2"
# Use normal signed private network identity; only map the source bind to a loopback test socket.
sed 's/LocalAddr: \&net.TCPAddr{IP: ip}/LocalAddr: \&net.TCPAddr{IP: net.ParseIP("127.0.0.1")}/' continuity.go > "$d/continuity-local.go"
printf '{"Replace":{"%s/continuity.go":"%s/continuity-local.go","%s/mac_wire_test.go":"%s/mac_wire_test.go"}}' "$PWD" "$d" "$PWD" "$d" > "$d/overlay.json"
TEST_MAC_WIRE="$d" go test -overlay "$d/overlay.json" -race -run '^TestMacJavaWire$' -v -count=3 .
