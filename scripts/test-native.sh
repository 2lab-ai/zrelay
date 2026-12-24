#!/usr/bin/env bash
# All test sockets are local. Emulation checks correctness only.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
src=app/src/main/cpp
cc -std=c11 -O2 -Wall -Wextra -Werror -pthread -I"$src" tests/native/echo_test.c -DZR_FAULT_TEST -Wl,--wrap=getsockname -o "$work/echo"
"$work/echo"
cc -std=c11 -D_GNU_SOURCE -O2 -Wall -Wextra -Werror -I"$src" tests/native/receipt_test.c "$src/receipt.c" -o "$work/receipt"
"$work/receipt"
args=(-std=c11 -O2 -Wall -Wextra -Werror -pthread -I"$src" tests/native/pump_test.c "$src/pump.c" "$src/pump_arm64.S")
flags=(-DZR_FAULT_TEST -Wl,--wrap=splice)
cc "${args[@]}" "${flags[@]}" -o "$work/host"
"$work/host"
if [[ $(uname -m) != aarch64 ]]; then
    if command -v aarch64-linux-gnu-gcc >/dev/null && command -v qemu-aarch64 >/dev/null; then
        aarch64-linux-gnu-gcc -static "${args[@]}" "${flags[@]}" -o "$work/arm64"
        qemu-aarch64 "$work/arm64"
    elif [[ ${ZRELAY_REQUIRE_ARM_TEST:-false} == true ]]; then
        echo "Install gcc-aarch64-linux-gnu, libc6-dev-arm64-cross and qemu-user" >&2
        exit 1
    else
        echo "ARM64 test skipped. See docs/BUILD.md."
    fi
fi
if [[ ${1:-} == --bench ]]; then
    cc "${args[@]}" -o "$work/bench"
    "$work/bench" --bench
fi
