#!/bin/sh
# FreeBSD native checksum validation; trusted expected manifest hash required.
set -eu
fail(){ echo "PATHFINDER_V6_VERIFY_FAILED: $*" >&2; exit 1; }
[ "$#" = 3 ] || fail "usage: verify-package.sh PACKAGE EXACT_SHA TRUSTED_MANIFEST_SHA256"
dir=$1; source=$2; digest=$3
case "$dir" in /*) ;; *) fail "absolute package required";; esac
printf '%s\n' "$source" | grep -Eq '^[0-9a-f]{40}$' || fail "source SHA"
printf '%s\n' "$digest" | grep -Eq '^[0-9a-f]{64}$' || fail "manifest SHA"
[ "$(realpath "$dir")" = "$dir" ] || fail "noncanonical package directory"
cd "$dir"
hash(){ if command -v sha256 >/dev/null 2>&1; then sha256 -q "$1"; else sha256sum "$1" | cut -d ' ' -f 1; fi; }
[ -f SHA256SUMS ] && [ ! -L SHA256SUMS ] || fail "unsafe manifest"
[ "$(hash SHA256SUMS)" = "$digest" ] || fail "manifest hash mismatch"
expected='BUILD-INFO INSTALL.md verify-package.sh install-files.sh bin/sensor-receiver bin/sensor-c1-live rc.d/pathfinder_v6_receiver rc.d/pathfinder_v6_a rc.d/pathfinder_v6_b sql/0010-sensor-wire-v6.sql sql/0011-sensor-relational-only.sql sql/0012-sensor-ingest-indexes.sql sql/0013-sensor-large-managed-batches.sql sql/0014-sensor-evidence-only-observation.sql'
[ "$(wc -l < SHA256SUMS | tr -d ' ')" = 14 ] || fail "manifest count"
for f in $expected; do
 [ -f "$f" ] && [ ! -L "$f" ] && [ "$(realpath "$f")" = "$dir/$f" ] || fail "unsafe file $f"
 want=$(awk -v f="$f" 'NF==2 && $2==f {print $1;n++} END{if(n!=1)exit 1}' SHA256SUMS) || fail "manifest entry $f"
 [ "$(hash "$f")" = "$want" ] || fail "hash mismatch $f"
done
grep -Fx "SOURCE_COMMIT=$source" BUILD-INFO >/dev/null || fail "source mismatch"
grep -Fx 'TARGET=freebsd/amd64' BUILD-INFO >/dev/null || fail "target mismatch"
grep -Fx 'STATUS=isolated-development-only' BUILD-INFO >/dev/null || fail "status mismatch"
echo "PATHFINDER_V6_PACKAGE_VERIFIED source=$source"
