#!/bin/sh
set -eu
fail(){ echo "PATHFINDER_RETAINED_VERIFY_FAILED: $*" >&2; exit 1; }
[ "$#" = 3 ] || fail "usage: verify-retained-package.sh PACKAGE EXACT_SHA TRUSTED_MANIFEST_SHA256"
dir=$1; source=$2; digest=$3
case "$dir" in /*) ;; *) fail "absolute package required";; esac
printf '%s\n' "$source" | grep -Eq '^[0-9a-f]{40}$' || fail "source SHA"
printf '%s\n' "$digest" | grep -Eq '^[0-9a-f]{64}$' || fail "manifest SHA"
[ "$(realpath "$dir")" = "$dir" ] || fail "noncanonical package directory"
cd "$dir"
hash(){ if command -v sha256 >/dev/null 2>&1; then sha256 -q "$1"; else sha256sum "$1" | cut -d ' ' -f 1; fi; }
[ -f SHA256SUMS ] && [ ! -L SHA256SUMS ] || fail "unsafe manifest"
[ "$(hash SHA256SUMS)" = "$digest" ] || fail "manifest digest mismatch"
expected='BUILD-INFO SQL-ORDER RETAINED-DEPLOYMENT.md verify-retained-package.sh stage-retained-files.sh preflight-retained-files.sh preflight-retained-peer.sh retained-preflight.sql bin/sensor-receiver bin/sensor-retained-stage bin/sensor-retained-maintenance rc.d/pathfinder_retained_receiver rc.d/pathfinder_retained_a rc.d/pathfinder_retained_b rc.d/pathfinder_retained_c rc.d/pathfinder_retained_reclaim rc.d/pathfinder_retained_maintenance config/retained-a.example.json config/retained-b.example.json config/retained-c.example.json config/retained-reclaim.example.json config/retained-maintenance.example.json sql/0008-sensor-observation-sor.sql sql/0009-sensor-batch-replay-indexes.sql sql/0010-sensor-wire-v6.sql sql/0011-sensor-relational-only.sql sql/0012-sensor-ingest-indexes.sql sql/0013-sensor-large-managed-batches.sql sql/retention-admission-fence.sql sql/0015-sensor-control-protocol-evidence.sql sql/0016-sensor-dhcp-v6-evidence.sql sql/relational-a-stage.sql sql/wireless-v1-stage.sql sql/wireless-v1-retention-fence.sql sql/relational-a-wireless-stage.sql sql/relational-a-completion.sql sql/relational-c-observation-storage.sql sql/relational-c-v7.sql sql/relational-c-individual.sql sql/relational-c-wireless.sql sql/relational-a-reclaim.sql sql/relational-c-expiration.sql sql/relational-c-dictionary-gc.sql sql/relational-runtime-roles.sql sql/relational-maintenance-role.sql sql/relational-retained-admission.sql sql/relational-wifi-cache-read.sql sql/relational-a-slot-upgrade.sql retained-slot-upgrade-preflight.sql'
[ "$(wc -l < SHA256SUMS | tr -d ' ')" = 49 ] || fail "manifest count"
for d in bin sql rc.d config; do [ -d "$d" ] && [ ! -L "$d" ] || fail "unsafe directory $d"; done
for f in $expected; do
 [ -f "$f" ] && [ ! -L "$f" ] && [ "$(realpath "$f")" = "$dir/$f" ] || fail "unsafe file $f"
 want=$(awk -v f="$f" 'NF==2 && $2==f {print $1;n++} END{if(n!=1)exit 1}' SHA256SUMS) || fail "manifest entry $f"
 [ "$(hash "$f")" = "$want" ] || fail "hash mismatch $f"
done
# Exact membership including hidden files; reject unknown directories,
# symlinks and extra files rather than installing via wildcard.
actual=$(LC_ALL=C find . -mindepth 1 -print | LC_ALL=C sort)
want=$(for f in $expected SHA256SUMS bin sql rc.d config; do printf './%s\n' "$f"; done | LC_ALL=C sort)
[ "$actual" = "$want" ] || fail "unexpected package membership"
grep -Fx "SOURCE_COMMIT=$source" BUILD-INFO >/dev/null || fail "source mismatch"
grep -Fx 'TARGET=freebsd/amd64' BUILD-INFO >/dev/null || fail "target mismatch"
grep -Fx 'STATUS=isolated-acceptance-required' BUILD-INFO >/dev/null || fail "status mismatch"
echo "PATHFINDER_RETAINED_PACKAGE_VERIFIED source=$source"
