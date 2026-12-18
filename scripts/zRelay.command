#!/bin/sh
set -eu
unset CDPATH
case "$0" in
    */*) cd -P -- "${0%/*}" ;;
    *) exit 1 ;;
esac
if [ "$#" -eq 0 ]; then set -- --wifi-setup; fi
exec "$PWD/zRelay-Connect" "$@"
