#!/usr/bin/env bash
# Build only with the pinned NDK, without a host libc or runtime C++ dependency.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
out="${1:?Usage: bash scripts/native.sh ABSOLUTE_DIRECTORY}"
[[ "$out" = /* ]] || exit 2
version=28.2.13676358
ndk="${ANDROID_NDK_HOME:-${ANDROID_HOME:?Set ANDROID_HOME}/ndk/$version}"
if ! grep -Fxq "Pkg.Revision = $version" "$ndk/source.properties"; then
    echo "Install ndk;$version or set ANDROID_NDK_HOME to NDK r28c." >&2
    exit 1
fi
bin="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin"
src=app/src/main/cpp
for pair in arm64-v8a:aarch64-linux-android armeabi-v7a:armv7a-linux-androideabi x86_64:x86_64-linux-android x86:i686-linux-android; do
    abi=${pair%:*}
    target=${pair#*:}
    mkdir -p "$out/lib/$abi"
    lib="$out/lib/$abi/libzrelay.so"
    "$bin/${target}30-clang" -O3 -Wall -Wextra -Werror -fPIC -fvisibility=hidden \
        -fstack-protector-strong -D_FORTIFY_SOURCE=2 -shared -Wl,-z,relro,-z,now,-z,noexecstack \
        -Wl,-z,max-page-size=16384,--no-undefined,-soname,libzrelay.so \
        "$src/bridge.c" "$src/echo.c" "$src/receipt.c" "$src/pump.c" "$src/pump_arm64.S" -landroid -o "$lib"
    "$bin/llvm-strip" --strip-unneeded "$lib"
    "$bin/llvm-readelf" -lW "$lib" | awk '/ LOAD / { n++; if ($NF != "0x4000") exit 1 } END {if (!n) exit 1}'
    "$bin/llvm-nm" -D "$lib" | grep -F 'Java_ai_twolab_relay_KernelRelay_transfer'
    "$bin/llvm-nm" -D "$lib" | grep -F 'Java_ai_twolab_relay_IcmpEcho_probe'
    "$bin/llvm-nm" -D "$lib" | grep -F 'Java_ai_twolab_relay_UploadReceipt_confirmed'
    echo "Built $abi"
done
