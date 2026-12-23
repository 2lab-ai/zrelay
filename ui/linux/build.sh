#!/usr/bin/env bash
# build.sh OUTPUT_DIR            the app
# build.sh --render OUTPUT_DIR   a separate test build that can also capture every state
set -euo pipefail
here="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
extra=() suffix=
if [[ ${1:-} == --render ]]; then
    extra=(-DZRELAY_RENDER) suffix=-render
    shift
fi
out=${1:?usage: build.sh [--render] OUTPUT_DIR}
mkdir -p "$out"
case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64) arch=arm64 ;;
    *) echo 'Unsupported Linux architecture' >&2; exit 2 ;;
esac
pkg-config --atleast-version=3.24 gtk+-3.0
desktop-file-validate "$here/zrelay.desktop"
# Build on the matching Linux host, keeping GTK linked to the system theme.
cc -std=c11 -O2 -fstack-protector-strong -D_FORTIFY_SOURCE=2 -fPIE -pie \
    -Wall -Wextra -Werror -Wformat=2 -Wl,-z,relro,-z,now -s "${extra[@]}" \
    "$here"/{main,panel,status,reasons,checks}.c -o "$out/linux-$arch$suffix" \
    $(pkg-config --cflags --libs gtk+-3.0) -lm
