#!/usr/bin/env bash
# Only standard Android SDK tools and the JDK. Build and signing can run as separate CI steps.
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
    unset ZRELAY_KEYSTORE_B64 ZRELAY_STORE_PASSWORD ZRELAY_KEY_ALIAS ZRELAY_KEY_PASSWORD
    app=app/src/main
    src="$app/java/ai/twolab/relay"
    mkdir -p "$work"/{tests,classes,generated,dex}
    javac -encoding UTF-8 --release 8 -d "$work/tests" \
      "$src"/{LocalProxy,NetworkPolicy,RelayPage,SessionMeter,WifiProfile,SessionRecovery}.java tests/{LocalProxyTest,NetworkPolicyTest,SessionMeterTest,WifiProfileTest,SessionRecoveryTest}.java
    for test in LocalProxyTest NetworkPolicyTest SessionMeterTest WifiProfileTest SessionRecoveryTest; do
      java -ea -cp "$work/tests" "ai.twolab.relay.$test"
    done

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
    cp MANIFESTO*.md "$work/assets/"
    "$tools/aapt2" compile --dir "$app/res" -o "$work/res.zip"
    "$tools/aapt2" link -I "$android" -A "$work/assets" --manifest "$app/AndroidManifest.xml" \
      --java "$work/generated" "${version[@]}" -o "$work/package.apk" "$work/res.zip"
    mapfile -d '' -t sources < <(find "$app/java" "$work/generated" -type f -name '*.java' -print0)
    javac -encoding UTF-8 -source 8 -target 8 -bootclasspath "$android:$tools/core-lambda-stubs.jar" -d "$work/classes" "${sources[@]}"
    jar --create --file "$work/app.jar" -C "$work/classes" .
    "$tools/d8" --release --min-api 30 --lib "$android" --output "$work/dex" "$work/app.jar"
    zip -q -j "$work/package.apk" "$work"/dex/*.dex
    "$tools/zipalign" -f 4 "$work/package.apk" out/unsigned.apk
  )
fi
if [[ "$mode" == assemble ]]; then exit 0; fi
[[ -f out/unsigned.apk ]] || { echo 'Run assemble first' >&2; exit 1; }
rm -f -- out/zRelay{,-test}.apk{,.sha256}
if [[ -n "${ZRELAY_KEYSTORE_B64:-}${ZRELAY_STORE_PASSWORD:-}${ZRELAY_KEY_ALIAS:-}${ZRELAY_KEY_PASSWORD:-}" ]]; then
  : "${ZRELAY_KEYSTORE_B64:?Missing keystore}" "${ZRELAY_STORE_PASSWORD:?Missing store password}" "${ZRELAY_KEY_ALIAS:?Missing alias}"
  export ZRELAY_KEY_PASSWORD="${ZRELAY_KEY_PASSWORD:-$ZRELAY_STORE_PASSWORD}"
  printf %s "$ZRELAY_KEYSTORE_B64" | base64 --decode > "$work/signing.ks"
  unset ZRELAY_KEYSTORE_B64
  apk=zRelay.apk
else
  apk=zRelay-test.apk
  echo 'Temporary test signature. To update in place, configure a persistent signing key.'
  export ZRELAY_STORE_PASSWORD="$(openssl rand -hex 24)"
  export ZRELAY_KEY_ALIAS=zrelay-test ZRELAY_KEY_PASSWORD="$ZRELAY_STORE_PASSWORD"
  keytool -genkeypair -noprompt -alias "$ZRELAY_KEY_ALIAS" -keystore "$work/signing.ks" \
    -storepass:env ZRELAY_STORE_PASSWORD -keypass:env ZRELAY_KEY_PASSWORD \
    -storetype PKCS12 -keyalg RSA -keysize 2048 -validity 3650 -dname 'CN=zRelay Test'
fi
"$tools/apksigner" sign --ks "$work/signing.ks" --ks-key-alias "$ZRELAY_KEY_ALIAS" \
  --ks-pass env:ZRELAY_STORE_PASSWORD --key-pass env:ZRELAY_KEY_PASSWORD \
  --v4-signing-enabled false --out "$work/$apk" out/unsigned.apk
unset ZRELAY_STORE_PASSWORD ZRELAY_KEY_PASSWORD ZRELAY_KEY_ALIAS
"$tools/zipalign" -c 4 "$work/$apk"
"$tools/apksigner" verify --verbose --print-certs "$work/$apk"
"$tools/aapt2" dump badging "$work/$apk" | sed -n '1p'
mv "$work/$apk" "out/$apk"
rm -f out/unsigned.apk
(cd out && sha256sum "$apk" > "$apk.sha256" && sha256sum -c "$apk.sha256")
printf 'Built out/%s and out/%s.sha256\n' "$apk" "$apk"
