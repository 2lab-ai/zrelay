#!/usr/bin/env bash
# Run the loopback harness with LocalProxy loaded from an installed zRelay APK.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
serial=${1:-}
size=${2:-8}
rounds=${3:-5}
if [[ -z $serial || $# -gt 3 || ! $size =~ ^[1-9][0-9]{0,3}$ || ! $rounds =~ ^[1-9][0-9]{0,3}$ ]] ||
   (( size > 1024 || rounds > 1000 )); then
    echo 'Usage: bash scripts/bench-android.sh SERIAL [MiB 1..1024] [rounds 1..1000]' >&2
    exit 2
fi
sdk="${ANDROID_HOME:?Set ANDROID_HOME}"
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
adb=("${ADB:-$sdk/platform-tools/adb}" -s "$serial")
apk=$("${adb[@]}" shell pm path ai.twolab.relay | tr -d '\r' | sed -n 's/^package://p')
[[ $apk =~ ^/data/app/[a-zA-Z0-9./=~_-]+/base\.apk$ ]] || { echo "Expected one installed zRelay APK" >&2; exit 1; }
tmp=$(mktemp -d)
remote=''
cleanup() {
    if [[ -n $remote ]]; then "${adb[@]}" shell rm -f "$remote" || true; fi
    rm -rf -- "$tmp"
}
trap cleanup EXIT
mkdir -p "$tmp"/{classes,dex}
src=app/src/main/java/ai/twolab/relay
javac --release 8 -Xlint:-options -encoding UTF-8 -d "$tmp/classes" "$src"/{ConnectDownloads,LocalProxy,MuxProtocol,MuxServer,UploadPace,CreditTuner,NetworkPolicy,Upstream,RelayPage}.java bench/RelayBench.java
# The harness is the only code pushed. All relay classes come from the installed APK.
"$sdk/build-tools/35.0.0/d8" --min-api 30 --lib "$sdk/platforms/android-37.0/android.jar" \
    --output "$tmp/dex" "$tmp"/classes/ai/twolab/relay/RelayBench*.class
jar --create --file "$tmp/harness.jar" -C "$tmp/dex" classes.dex
name=$("${adb[@]}" shell mktemp /data/local/tmp/zrelay-bench.XXXXXXXX | tr -d '\r')
[[ $name =~ ^/data/local/tmp/zrelay-bench\.[a-zA-Z0-9]{8}$ ]] || exit 1
remote=$name
"${adb[@]}" push "$tmp/harness.jar" "$remote"
"${adb[@]}" shell chmod 400 "$remote"
"${adb[@]}" shell "CLASSPATH=$remote:$apk app_process /system/bin ai.twolab.relay.RelayBench $size $rounds"
