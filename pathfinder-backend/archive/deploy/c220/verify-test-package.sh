#!/bin/sh
set -eu
fail(){ echo "ARCHIVE_PACKAGE_VERIFY_FAIL: $*" >&2; exit 1; }
[ "$#" = 3 ] || fail "usage: verify-test-package.sh PACKAGE EXACT_COMMIT TRUSTED_MANIFEST_SHA256"
p=$1; commit=$2; manifest=$3
hex(){ case "$1" in ''|*[!0-9a-f]*) return 1;; esac; [ "${#1}" -eq "$2" ]; }
hex "$commit" 40 && hex "$manifest" 64 || fail "invalid pin"
[ -d "$p" ] && [ ! -L "$p" ] || fail "package directory"
hash(){ if command -v sha256 >/dev/null 2>&1; then sha256 -q "$1"; else sha256sum "$1" | cut -d ' ' -f1; fi; }
cd "$p"
for d in bin sql rc.d; do [ -d "$d" ] && [ ! -L "$d" ] || fail "unsafe directory $d"; done
[ -f SHA256SUMS ] && [ ! -L SHA256SUMS ] || fail "unsafe manifest"
[ "$(hash SHA256SUMS)" = "$manifest" ] || fail "manifest hash mismatch"
expected='BUILD-INFO
TEST.md
acceptance.sh
run-isolated.sh
verify-test-package.sh
bin/pathfinder-archive
bin/pathfinder-archive-fixture
sql/0001-catalog.sql
sql/0002-ingester-role.sql
rc.d/pathfinder_archive_writer
rc.d/pathfinder_archive_verifier
rc.d/pathfinder_archive_catalog'
seen=''
while read -r digest name extra; do
 [ -z "$extra" ] && hex "$digest" 64 || fail "invalid manifest row"
 printf '%s\n' "$expected" | grep -Fxq "$name" || fail "unexpected file $name"
 if printf '%s\n' "$seen" | grep -Fxq "$name"; then fail "duplicate file $name"; fi
 [ -f "$name" ] && [ ! -L "$name" ] || fail "unsafe file $name"
 [ "$(hash "$name")" = "$digest" ] || fail "file hash mismatch $name"
 seen="$seen
$name"
done < SHA256SUMS
for name in $expected; do printf '%s\n' "$seen" | grep -Fxq "$name" || fail "missing file $name"; done
[ "$(cat BUILD-INFO)" = "$(printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSTATUS=isolated-fixture-only' "$commit")" ] || fail "build identity mismatch"
echo "ARCHIVE_TEST_PACKAGE_VERIFY_PASS source=$commit"
