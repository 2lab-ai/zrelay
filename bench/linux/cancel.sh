#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
root="$(cd "../.." && pwd)"
export PATH="$JAVA_HOME/bin:$PATH"
dir=$(mktemp -d)
trap 'rm -rf -- "$dir"' EXIT
src=app/src/main/java/ai/twolab/relay
native=$root/app/src/main/cpp
cc -shared -O3 -fPIC -Wall -Wextra -Werror -fvisibility=hidden -I"$JAVA_HOME/include" -I"$JAVA_HOME/include/linux" \
   "$native"/{bridge.c,pump.c,pump_arm64.S} host.c -o "$dir/libzrelay.so"
javac --release 8 -Xlint:-options -encoding UTF-8 -d "$dir" "$root/$src"/{ConnectDownloads,LocalProxy,MuxProtocol,MuxServer,UploadPace,CreditTuner,NetworkPolicy,Upstream,RelayPage}.java Cancel.java KernelRelay.java
timeout 45s java -Xmx96m --add-opens=java.base/java.net=ALL-UNNAMED --add-opens=java.base/java.io=ALL-UNNAMED \
   -Djava.library.path="$dir" -cp "$dir" ai.twolab.relay.Cancel
