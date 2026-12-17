#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
v6="${PREVIEW6:?Set PREVIEW6 to an unpacked v0.2.0-preview.6 source tree}"
v7="$(cd "../.." && pwd)"
[ -n "${JAVA_HOME:-}" ] || (echo 'Provide JAVA_HOME for OpenJDK 21' >&2; exit 2)
export PATH="$JAVA_HOME/bin:$PATH"
dir=$(mktemp -d)
trap 'rm -rf -- "$dir"' EXIT
src=app/src/main/java/ai/twolab/relay
native=$v7/app/src/main/cpp
mkdir -p "$dir"/{A,B}
java -version
cc --version | head -1
uname -srmo
grep Cpus_allowed_list /proc/self/status
sha256sum "$v6/$src"/{LocalProxy,RelayPage}.java "$v6/bench/RelayBench.java" "$v7/$src"/{LocalProxy,RelayPage}.java "$v7/bench/RelayBench.java" "$native"/{bridge.c,pump.c,pump.h,sigpipe.h,pump_arm64.S} KernelRelay.java host.c
cc -shared -O3 -fPIC -Wall -Wextra -Werror -fvisibility=hidden -I"$JAVA_HOME/include" -I"$JAVA_HOME/include/linux" \
   "$native"/{bridge.c,pump.c,pump_arm64.S} host.c -o "$dir/libzrelay.so"
# Give both fixture servers the same single acceptor. The v6 production proxy is untouched.
sed 's/try (Socket s = origin.accept()) {/Socket accepted; synchronized (origin) { accepted = origin.accept(); } try (Socket s = accepted) {/' "$v6/bench/RelayBench.java" > "$dir/A/RelayBench.java"
javac --release 8 -Xlint:-options -encoding UTF-8 -d "$dir/A" "$v6/$src"/{LocalProxy,RelayPage}.java "$dir/A/RelayBench.java"
javac --release 8 -Xlint:-options -encoding UTF-8 -d "$dir/B" "$v7/$src"/{LocalProxy,RelayPage}.java "$v7/bench/RelayBench.java" KernelRelay.java
sequence=${1:-ABBA}
for ((i=0; i<${#sequence}; i++)); do
  variant=${sequence:i:1}
  flags=()
  case "$variant" in
    A) desc='Preview 6, Java' ;;
    B) desc='Working, JNI splice'; flags=(splice) ;;
    *) exit 2 ;;
  esac
  printf '\nRun %s · %s · %s\n' "$((i+1))" "$variant" "$desc"
  timeout 150s java -Xmx96m --add-opens=java.base/java.net=ALL-UNNAMED --add-opens=java.base/java.io=ALL-UNNAMED \
    -Djava.library.path="$dir" -cp "$dir/$variant" ai.twolab.relay.RelayBench 32 9 "${flags[@]}"
done
