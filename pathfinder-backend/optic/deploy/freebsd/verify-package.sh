#!/bin/sh
set -eu
[ "$#" = 1 ] || { echo "usage: verify-package.sh EXPECTED_SOURCE_SHA" >&2; exit 1; }
cd "$(dirname "$0")"
grep -Fx "SOURCE_COMMIT=$1" BUILD-INFO >/dev/null
grep -Fx 'TARGET=freebsd/amd64' BUILD-INFO >/dev/null
grep -Fx 'SCHEMA_REVISION=25' BUILD-INFO >/dev/null
grep -Fx 'ACTIVATION=false' BUILD-INFO >/dev/null
[ -f SHA256SUMS ] && [ ! -L SHA256SUMS ] || exit 1
expected=$(cat SHA256SUMS) || exit 1
actual=$(sh package-manifest.sh) || exit 1
[ -n "$expected" ] && [ "$actual" = "$expected" ] || {
 echo "OPTIC_PACKAGE_CHECKSUM_MISMATCH" >&2
 exit 1
}
echo OPTIC_PACKAGE_VERIFIED
