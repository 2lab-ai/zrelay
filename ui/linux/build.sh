#!/usr/bin/env bash
set -euo pipefail
here="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
out=${1:?usage: build.sh OUTPUT_DIR}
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
    -Wall -Wextra -Werror -Wformat=2 -Wl,-z,relro,-z,now -s \
    "$here/main.c" -o "$out/linux-$arch" $(pkg-config --cflags --libs gtk+-3.0)
