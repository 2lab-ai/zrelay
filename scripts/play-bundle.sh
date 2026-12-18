#!/usr/bin/env bash
# Offline, unsigned AAB path. Never call the APK sign step or generate a debug key.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
unset ZRELAY_ANDROID_SIGNING_IDENTITY ZRELAY_KEYSTORE_B64 ZRELAY_STORE_PASSWORD ZRELAY_KEY_ALIAS ZRELAY_KEY_PASSWORD
export LC_ALL=C.UTF-8
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi

mode=${1:-preflight}
case "$mode:$#" in
    preflight:0|preflight:1|build:1|candidate:1|verify:2|verify-candidate:2) ;;
    *) echo "Usage: bash scripts/play-bundle.sh [preflight | build | candidate | verify FILE.aab | verify-candidate FILE.aab]" >&2; exit 2 ;;
esac
profile=release
artifact=zRelay-unsigned.aab
if [[ $mode == *candidate ]]; then
    profile=qa
    artifact=zRelay-QA-unsigned.aab
    echo 'Internal QA only. The privacy policy may contain draft information. Do not distribute.'
fi

errors=0
missing() { printf 'BLOCKED %s\n' "$1" >&2; errors=1; }
need_file() { [[ -s "$1" ]] || missing "$1"; }
need_exec() { [[ -f "$1" && -x "$1" ]] || missing "$1"; }
for cmd in python3 java sha256sum; do command -v "$cmd" >/dev/null || missing "$cmd"; done
if [[ -n ${BUNDLETOOL_JAR:-} ]]; then
    need_file "$BUNDLETOOL_JAR"
else
    missing 'BUNDLETOOL_JAR must point to a trusted local bundletool-all JAR'
fi
if [[ "$mode" != verify* ]]; then
    command -v javac >/dev/null || missing 'JDK javac for the Connect discovery test'
    GOTOOLCHAIN=local go version 2>/dev/null | grep -q '^go version go' || missing 'Go toolchain for Connect'
    if command -v java >/dev/null; then
        java -m jdk.compiler/com.sun.tools.javac.Main -version || missing 'JDK compiler module'
        java -m jdk.jartool/sun.tools.jar.Main --version || missing 'JDK jar module'
    fi
    if [[ -n ${AAPT2:-} ]]; then
        need_exec "$AAPT2"
    else
        missing 'AAPT2 must point to the local Google Maven executable supporting --proto-format'
    fi
    export ANDROID_HOME="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
    if [[ -d "${ANDROID_HOME:-}" ]]; then
        android="$ANDROID_HOME/platforms/android-37.0/android.jar"
        tools="$ANDROID_HOME/build-tools/35.0.0"
        need_file "$android"
        need_file "$tools/core-lambda-stubs.jar"
        need_exec "$tools/d8"
        need_exec "$tools/zipalign"
    else
        missing 'ANDROID_HOME (platforms;android-37.0 and build-tools;35.0.0)'
    fi
    export ANDROID_NDK_HOME="${ANDROID_NDK_HOME:-${ANDROID_HOME}/ndk/28.2.13676358}"
    if ! grep -Fxq 'Pkg.Revision = 28.2.13676358' "$ANDROID_NDK_HOME/source.properties" 2>/dev/null; then
        missing 'Android NDK r28c (28.2.13676358) for Linux x86-64'
    else
        for bin in llvm-readelf llvm-strip llvm-nm {aarch64-linux-android,armv7a-linux-androideabi,x86_64-linux-android,i686-linux-android}30-clang; do
            need_exec "$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin/$bin"
        done
    fi
    python3 scripts/play_bundle.py source "$profile" || errors=1
else
    need_file "$2"
fi
if (( errors )); then exit 1; fi
bundletool() { java -jar "$BUNDLETOOL_JAR" "$@"; }
bundletool version
if [[ "$mode" == preflight ]]; then echo 'Preflight OK. No bundle was built.'; exit 0; fi

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
verify_bundle() {
    bundletool validate --bundle="$1"
    bundletool dump manifest --bundle="$1" --module=base > "$work/manifest.xml"
    bundletool dump config --bundle="$1" > "$work/config.json"
    python3 scripts/play_bundle.py verify "$1" "$work/manifest.xml" "$work/config.json" "$profile"
}
if [[ "$mode" == verify* ]]; then verify_bundle "$2"; sha256sum "$2"; exit 0; fi

bash scripts/desktop.sh
app=app/src/main
mkdir -p "$work"/{generated,classes,dex,assets}
cp MANIFESTO.md MANIFESTO.ko.md "$app"/assets/privacy-{en,ko}.txt "$work/assets/"
manifest="$app/AndroidManifest.xml"
if [[ $profile == qa ]]; then
    manifest="$work/AndroidManifest.xml"
    python3 scripts/play_bundle.py qa-manifest "$manifest"
fi
"$AAPT2" compile --dir "$app/res" -o "$work/res.zip"
"$AAPT2" link --proto-format -I "$android" -A "$work/assets" --manifest "$manifest" \
    --java "$work/generated" -o "$work/linked.zip" "$work/res.zip"
mapfile -d '' -t sources < <(find "$app/java" "$work/generated" -type f -name '*.java' -print0 | sort -z)
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 \
    -bootclasspath "$android:$tools/core-lambda-stubs.jar" -d "$work/classes" "${sources[@]}"
java -m jdk.jartool/sun.tools.jar.Main --create --file "$work/app.jar" -C "$work/classes" .
"$tools/d8" --release --min-api 30 --lib "$android" --output "$work/dex" "$work/app.jar"
bash scripts/native.sh "$work"
python3 scripts/play_bundle.py module "$work"
bundletool build-bundle --modules="$work/base.zip" --config="$work/bundle-config.json" --output="$work/zRelay.aab"
verify_bundle "$work/zRelay.aab"
python3 -B scripts/connect_assets.py verify-bundle "$work/zRelay.aab"

# Direct Java API leaves signing unconfigured. No access to default debug credentials.
java -cp "$BUNDLETOOL_JAR" scripts/UnsignedApks.java "$work/zRelay.aab" "$work/unsigned.apks" "$AAPT2"
python3 -B scripts/verify-splits.py "$work/zRelay.aab" "$work/unsigned.apks" "$tools/zipalign"

# Expose only the verified bundle. No signing, Play API access or publication.
mkdir -p out
mv "$work/zRelay.aab" "out/$artifact"
(cd out && sha256sum "$artifact" > "$artifact.sha256" && sha256sum -c "$artifact.sha256")
echo "Built out/$artifact ($profile). Unsigned. Device verification is still required."
