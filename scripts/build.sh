#!/usr/bin/env bash
# Direct APK with offline Connect downloads. Build and signing can run as separate CI steps.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
sdk="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
: "${sdk:?Set ANDROID_HOME to the Android SDK directory}"
sdk="$(cd "$sdk" && pwd -P)"
tools="$sdk/build-tools/35.0.0"
android="$sdk/platforms/android-37.0/android.jar"
if [[ ! -f "$android" || ! -x "$tools/apksigner" ]]; then
  echo 'Install Android SDK packages platforms;android-37.0 and build-tools;35.0.0.' >&2
  exit 1
fi
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
mkdir -p out
mode=${1:-all}
case "$mode" in
  all|assemble|sign) ;;
  *) echo "Usage: $0 [assemble|sign]" >&2; exit 2 ;;
esac

if [[ "$mode" != sign ]]; then
  # Do not pass signing inputs to test code or the compiler.
  (
    unset ZRELAY_ANDROID_SIGNING_IDENTITY ZRELAY_KEYSTORE_B64 ZRELAY_STORE_PASSWORD ZRELAY_KEY_ALIAS ZRELAY_KEY_PASSWORD
    app=app/src/main
    src="$app/java/ai/twolab/relay"
    mkdir -p "$work"/{tests,classes,generated,dex}
    javac -encoding UTF-8 --release 8 -d "$work/tests" \
      "$src"/{SharingNotice,ConnectDownloads,LocalProxy,MuxProtocol,MuxServer,IcmpEcho,DiscoveryProof,MacTrust,ApprovalCode,WifiJoinQr,NetworkPolicy,RelayPage,SessionMeter,UploadPace,CreditTuner,WifiProfile,SessionRecovery,LinkGuard,Upstream,HomeState,Trouble}.java tests/{UploadPaceTest,CreditTunerTest,SharingNoticeTest,PlayPortalTest,ConnectDownloadsTest,LocalProxyTest,GuestScopeTest,MuxServerTest,MuxDiagnosticsTest,UdpRelayTest,EchoRelayTest,KernelPathTest,MultiDeviceTest,MacTrustTest,ApprovalCodeTest,WifiJoinQrTest,NetworkPolicyTest,SessionMeterTest,WifiProfileTest,SessionRecoveryTest,LinkGuardTest,UpstreamTest,HomeStateTest,ScreenTextTest}.java
    for test in UploadPaceTest CreditTunerTest SharingNoticeTest PlayPortalTest ConnectDownloadsTest LocalProxyTest GuestScopeTest MuxServerTest MuxDiagnosticsTest UdpRelayTest EchoRelayTest KernelPathTest MultiDeviceTest MacTrustTest ApprovalCodeTest WifiJoinQrTest NetworkPolicyTest SessionMeterTest WifiProfileTest SessionRecoveryTest LinkGuardTest UpstreamTest HomeStateTest ScreenTextTest; do
      java -ea -cp "$work/tests" "ai.twolab.relay.$test"
    done

    # The fake framework lives in its own test output and never enters the DEX.
    mkdir -p "$work/direct-test"
    javac -encoding UTF-8 --release 8 -Xlint:-options -d "$work/direct-test" \
      "$src"/{DirectGroup,LinkGuard}.java tests/direct/*.java
    java -ea -cp "$work/direct-test" ai.twolab.relay.DirectLab
    bash scripts/play-consent-test.sh
    bash scripts/test-https.sh
    bash scripts/desktop.sh

    version=()
    if [[ -n ${VERSION_CODE:-} ]]; then
      [[ "$VERSION_CODE" =~ ^[1-9][0-9]{0,9}$ && "$VERSION_CODE" -le 2100000000 ]] || {
        echo 'Invalid VERSION_CODE' >&2; exit 2
      }
      version+=(--version-code "$VERSION_CODE" --replace-version)
    fi
    if [[ -n ${VERSION_NAME:-} ]]; then
      [[ "$VERSION_NAME" =~ ^[0-9][a-zA-Z0-9.+_-]*$ ]] || {
        echo 'Invalid VERSION_NAME' >&2; exit 2
      }
      if (( ${#version[@]} == 0 )); then version+=(--replace-version); fi
      version+=(--version-name "$VERSION_NAME")
    fi

    mkdir -p "$work/assets"
    cp MANIFESTO*.md "$app"/assets/privacy-{en,ko}.txt "$work/assets/"
    "$tools/aapt2" compile --dir "$app/res" -o "$work/res.zip"
    "$tools/aapt2" link -I "$android" -A "$work/assets" --manifest "$app/AndroidManifest.xml" \
      --java "$work/generated" "${version[@]}" -o "$work/package.apk" "$work/res.zip"
    mapfile -d '' -t sources < <(find "$app/java" "$work/generated" -type f -name '*.java' -print0)
    javac -encoding UTF-8 -source 8 -target 8 -bootclasspath "$android:$tools/core-lambda-stubs.jar" -d "$work/classes" "${sources[@]}"
    jar --create --file "$work/app.jar" -C "$work/classes" .
    "$tools/d8" --release --min-api 30 --lib "$android" --output "$work/dex" "$work/app.jar"
    bash scripts/native.sh "$work"
    zip -q -j "$work/package.apk" "$work"/dex/*.dex
    (cd "$work" && zip -0 -q package.apk lib/*/libzrelay.so)
    python3 -B scripts/connect_assets.py embed "$work/package.apk"
    "$tools/zipalign" -f -P 16 4 "$work/package.apk" out/unsigned.apk
    python3 -B scripts/connect_assets.py verify out/unsigned.apk
  )
fi
if [[ "$mode" == assemble ]]; then exit 0; fi
[[ -f out/unsigned.apk ]] || { echo 'Run assemble first' >&2; exit 1; }
rm -f -- out/zRelay{,-test}.apk{,.sha256}
# Only the signing step receives the release identity. Never pass the key in argv.
pinned=8ec76fbae4b32a225576bc39a8fa4e5c279e443dbf967d9d5dab8fa21185e6aa
private_signing=false
if [[ -n "${ZRELAY_ANDROID_SIGNING_IDENTITY:-}" ]]; then
  umask 077
  [[ "$ZRELAY_ANDROID_SIGNING_IDENTITY" == *.* ]] || { echo 'Malformed signing identity' >&2; exit 1; }
  printf %s "${ZRELAY_ANDROID_SIGNING_IDENTITY%%.*}" | base64 --decode > "$work/key.pk8"
  printf %s "${ZRELAY_ANDROID_SIGNING_IDENTITY#*.}" | base64 --decode > "$work/certificate.der"
  unset ZRELAY_ANDROID_SIGNING_IDENTITY
  actual=$(sha256sum "$work/certificate.der" | cut -d' ' -f1)
  [[ "$actual" == "$pinned" ]] || { echo 'Wrong signing certificate' >&2; exit 1; }
  openssl x509 -in "$work/certificate.der" -inform DER -out "$work/certificate.crt"
  openssl x509 -in "$work/certificate.crt" -checkend 86400 -noout
  openssl pkey -in "$work/key.pk8" -inform DER -pubout > "$work/key.pub"
  openssl x509 -in "$work/certificate.crt" -pubkey -noout > "$work/certificate.pub"
  cmp -s "$work/key.pub" "$work/certificate.pub" || { echo 'Signing key mismatch' >&2; exit 1; }
  apk=zRelay.apk
  private_signing=true
elif [[ "${ZRELAY_REQUIRE_SIGNING:-false}" == true ]]; then
  echo 'Release identity unavailable. Refusing to change the signing certificate.' >&2
  exit 1
elif [[ -n "${ZRELAY_KEYSTORE_B64:-}${ZRELAY_STORE_PASSWORD:-}${ZRELAY_KEY_ALIAS:-}${ZRELAY_KEY_PASSWORD:-}" ]]; then
  : "${ZRELAY_KEYSTORE_B64:?Missing keystore}" "${ZRELAY_STORE_PASSWORD:?Missing store password}" "${ZRELAY_KEY_ALIAS:?Missing alias}"
  export ZRELAY_KEY_PASSWORD="${ZRELAY_KEY_PASSWORD:-$ZRELAY_STORE_PASSWORD}"
  printf %s "$ZRELAY_KEYSTORE_B64" | base64 --decode > "$work/signing.ks"
  unset ZRELAY_KEYSTORE_B64
  apk=zRelay.apk
else
  apk=zRelay-test.apk
  echo 'Test build only. Signed with a temporary key.'
  export ZRELAY_STORE_PASSWORD="$(openssl rand -hex 24)"
  export ZRELAY_KEY_ALIAS=zrelay-test ZRELAY_KEY_PASSWORD="$ZRELAY_STORE_PASSWORD"
  keytool -genkeypair -noprompt -alias "$ZRELAY_KEY_ALIAS" -keystore "$work/signing.ks" \
    -storepass:env ZRELAY_STORE_PASSWORD -keypass:env ZRELAY_KEY_PASSWORD \
    -storetype PKCS12 -keyalg RSA -keysize 2048 -validity 3650 -dname 'CN=zRelay Test'
fi
if [[ "$private_signing" == true ]]; then
  flags=(--key "$work/key.pk8" --cert "$work/certificate.crt")
else
  flags=(--ks "$work/signing.ks" --ks-key-alias "$ZRELAY_KEY_ALIAS" --ks-pass env:ZRELAY_STORE_PASSWORD --key-pass env:ZRELAY_KEY_PASSWORD)
fi
"$tools/apksigner" sign "${flags[@]}" --v4-signing-enabled false --out "$work/$apk" out/unsigned.apk
rm -f -- "$work/key.pk8" "$work/signing.ks"
unset ZRELAY_STORE_PASSWORD ZRELAY_KEY_PASSWORD ZRELAY_KEY_ALIAS
"$tools/zipalign" -c -P 16 4 "$work/$apk"
"$tools/apksigner" verify --verbose --print-certs "$work/$apk" | tee "$work/verification.txt"
if [[ "$private_signing" == true ]]; then
  grep -Fxq "Signer #1 certificate SHA-256 digest: $pinned" "$work/verification.txt" || exit 1
  grep -Fxq 'Number of signers: 1' "$work/verification.txt" || exit 1
fi
"$tools/aapt2" dump badging "$work/$apk" | sed -n '1p'
mv "$work/$apk" "out/$apk"
rm -f out/unsigned.apk
(cd out && sha256sum "$apk" > "$apk.sha256" && sha256sum -c "$apk.sha256")
printf 'Built out/%s and out/%s.sha256\n' "$apk" "$apk"
