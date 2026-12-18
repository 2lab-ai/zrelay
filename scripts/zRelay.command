#!/bin/sh
set -eu
unset CDPATH
case "$0" in
    */*) cd -P -- "${0%/*}" ;;
    *) exit 1 ;;
esac
exec "$PWD/zRelay-Connect" "$@"
