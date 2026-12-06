#!/bin/sh
set -eu
[ "$#" = 1 ] || { echo "usage: verify-package.sh EXPECTED_SOURCE_SHA" >&2; exit 1; }
cd "$(dirname "$0")"
grep -Fx "SOURCE_COMMIT=$1" BUILD-INFO >/dev/null
grep -Fx 'TARGET=freebsd/amd64' BUILD-INFO >/dev/null
grep -Fx 'SCHEMA_REVISION=12' BUILD-INFO >/dev/null
grep -Fx 'ACTIVATION=false' BUILD-INFO >/dev/null
sha256sum -c SHA256SUMS
echo OPTIC_PACKAGE_VERIFIED
