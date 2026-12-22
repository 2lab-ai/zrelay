#!/usr/bin/env bash
# Offline host checks only. No key, password, TLS identity or device installation.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
python3 scripts/check-product-text.py
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
p=app/src/main/java/ai/twolab/relay
compiler=(java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8)
"${compiler[@]}" -d "$work" tests/PlaySources.java
java -cp "$work" PlaySources "$p"/*.java
"${compiler[@]}" -d "$work" scripts/VerifyUpload.java tests/UploadRejections.java
java -cp "$work" UploadRejections "$work"
compiler+=(-source 8 -target 8 -Xlint:-options -proc:none)
"${compiler[@]}" -d "$work" "$p"/{SharingNotice,ConnectDownloads,LocalProxy,MuxProtocol,MuxServer,IcmpEcho,DiscoveryProof,MacTrust,ApprovalCode,WifiJoinQr,NetworkPolicy,RelayPage,RelayComparison,SessionMeter,SessionRecovery,LinkGuard,Upstream,HomeState,Trouble,SteadyLink}.java tests/{SharingNoticeTest,PlayPortalTest,ConnectDownloadsTest,LocalProxyTest,GuestScopeTest,MuxServerTest,MuxDiagnosticsTest,UdpRelayTest,EchoRelayTest,KernelPathTest,RelayComparisonTest,MultiDeviceTest,MacTrustTest,ApprovalCodeTest,WifiJoinQrTest,NetworkPolicyTest,SessionMeterTest,SessionRecoveryTest,LinkGuardTest,UpstreamTest,HomeStateTest,SteadyLinkTest}.java
for test in SharingNoticeTest PlayPortalTest ConnectDownloadsTest LocalProxyTest GuestScopeTest MuxServerTest MuxDiagnosticsTest UdpRelayTest EchoRelayTest KernelPathTest RelayComparisonTest MultiDeviceTest MacTrustTest ApprovalCodeTest WifiJoinQrTest NetworkPolicyTest SessionMeterTest SessionRecoveryTest LinkGuardTest UpstreamTest HomeStateTest SteadyLinkTest; do
    java -ea -cp "$work" "ai.twolab.relay.$test"
done
"${compiler[@]}" -d "$work/direct" "$p"/{DirectGroup,LinkGuard}.java tests/direct/*.java
java -ea -cp "$work/direct" ai.twolab.relay.DirectLab
bash scripts/test-native.sh
bash scripts/play-consent-test.sh
python3 -B tests/play_profiles.py
python3 -B tests/connect_assets_test.py
python3 -B scripts/play-public-policy.py --check
