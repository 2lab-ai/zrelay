#!/bin/sh
set -eu
unset CDPATH
cd -P -- "${0%/*}"
exec "$PWD/zRelay-Connect" -lang ko -mac-primary
