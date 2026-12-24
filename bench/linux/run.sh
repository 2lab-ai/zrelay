#!/usr/bin/env bash
# A and B run identical classes. Only B enables the Linux splice adapter.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
order=${1:-ABBA}
size=${2:-32}
rounds=${3:-9}
mbps=${4-}
if [[ $# -gt 4 || ! $order =~ ^[AB]+$ || ! $size =~ ^[1-9][0-9]{0,3}$ || ! $rounds =~ ^[1-9][0-9]{0,3}$ ]] ||
   [[ $# -eq 4 && ! $mbps =~ ^[1-9][0-9]{0,4}$ ]] || (( size > 1024 || rounds > 1000 || mbps > 10000 )); then
    echo 'Usage: bash bench/linux/run.sh [order ABBA] [MiB 1..1024] [rounds 1..1000] [Mbit/s per stream 1..10000]' >&2
    exit 2
fi
limit=150
if [[ -n $mbps ]]; then
    # Four configurations per JVM, three warmups each. Allow 25% pacing overhead.
    limit=$((limit + 5 * (rounds + 3) * size * 8388608 / (mbps * 1000000)))
fi
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
dir=$(mktemp -d)
trap 'rm -rf -- "$dir"' EXIT
src=app/src/main/java/ai/twolab/relay
native=app/src/main/cpp
sources=("$src"/{ConnectDownloads,LocalProxy,MuxProtocol,MuxServer,UploadPace,CreditTuner,NetworkPolicy,Upstream,RelayPage}.java bench/RelayBench.java bench/linux/KernelRelay.java)
java -version
uname -srmo
sha256sum "${sources[@]}" "$native"/{bridge.c,pump.c,pump.h,sigpipe.h,pump_arm64.S} bench/linux/host.c
if [[ $order == *B* ]]; then
    jdk=${JAVA_HOME:-$(dirname "$(dirname "$(readlink -f "$(command -v java)")")")}
    if [[ ! -f "$jdk/include/jni.h" || ! -f "$jdk/include/linux/jni_md.h" ]]; then
        echo 'The splice path needs JAVA_HOME pointing to a Linux JDK with JNI headers. Use order A for Java alone.' >&2
        exit 1
    fi
    cc --version | head -1
    cc -shared -O3 -fPIC -Wall -Wextra -Werror -fvisibility=hidden -I"$jdk/include" -I"$jdk/include/linux" \
       "$native"/{bridge.c,pump.c,pump_arm64.S} bench/linux/host.c -o "$dir/libzrelay.so"
fi
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -proc:none -d "$dir" "${sources[@]}"
printf 'Order %s\n' "$order"
for ((i=0; i<${#order}; i++)); do
    mode=${order:i:1}
    flags=()
    if [[ $mode == B ]]; then flags=(splice); fi
    if [[ -n $mbps ]]; then flags+=("$mbps"); fi
    printf '\nRun %d · %s\n' "$((i+1))" "$mode"
    timeout "${limit}s" java -Xmx96m --add-opens=java.base/java.net=ALL-UNNAMED --add-opens=java.base/java.io=ALL-UNNAMED \
        -Djava.library.path="$dir" -cp "$dir" ai.twolab.relay.RelayBench "$size" "$rounds" "${flags[@]}"
done
