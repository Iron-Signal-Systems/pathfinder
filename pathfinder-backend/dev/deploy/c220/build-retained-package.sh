#!/bin/sh
# Build only. Exact clean source; no install, database or service operations.
set -eu
umask 022
[ "$#" = 2 ] || { echo 'usage: build-retained-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY' >&2; exit 1; }
want=$1; out=$2
printf '%s\n' "$want" | grep -Eq '^[0-9a-f]{40}$'
case "$out" in /*) ;; *) exit 1;; esac
[ ! -e "$out" ] && [ ! -L "$out" ]
[ "$(realpath "$(dirname "$out")")/$(basename "$out")" = "$out" ]
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$root"
[ "$(git rev-parse HEAD)" = "$want" ]
[ -z "$(git status --porcelain --untracked-files=normal)" ]
mkdir "$out" "$out/bin" "$out/sql" "$out/rc.d" "$out/config"
for name in sensor-receiver sensor-retained-stage sensor-retained-maintenance; do
 case "$name" in sensor-receiver) module=pathfinder-backend/receiver/go;; *) module=pathfinder-backend/sor/go;; esac
 (cd "$module" && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$out/bin/$name" "./cmd/$name")
done
for name in 0008-sensor-observation-sor.sql 0009-sensor-batch-replay-indexes.sql 0010-sensor-wire-v6.sql 0011-sensor-relational-only.sql 0012-sensor-ingest-indexes.sql 0013-sensor-large-managed-batches.sql 0015-sensor-control-protocol-evidence.sql 0016-sensor-dhcp-v6-evidence.sql; do cp "pathfinder-backend/platform/go/cmd/pathfinder/migrations/$name" "$out/sql/"; done
for name in retention-admission-fence.sql relational-a-stage.sql wireless-v1-stage.sql wireless-v1-retention-fence.sql relational-a-wireless-stage.sql relational-a-completion.sql relational-c-observation-storage.sql relational-c-v7.sql relational-c-individual.sql relational-c-wireless.sql relational-a-reclaim.sql relational-c-expiration.sql relational-c-dictionary-gc.sql relational-runtime-roles.sql relational-maintenance-role.sql relational-retained-admission.sql relational-wifi-cache-read.sql; do cp "pathfinder-backend/sor/sql/$name" "$out/sql/"; done
# Native provisioning follows the base SQL-ORDER. It requires separate
# explicit identity pins and an operator-approved preflight; never autoapply.
cp pathfinder-backend/sor/sql/relational-a-slot-prototype.sql "$out/sql/relational-a-slot-upgrade.sql"
cp pathfinder-backend/dev/deploy/c220/retained-slot-upgrade-preflight.sql "$out/"
cp pathfinder-backend/receiver/deploy/rc.d/pathfinder_retained_receiver "$out/rc.d/"
cp pathfinder-backend/sor/deploy/rc.d/pathfinder_retained_a "$out/rc.d/"
cp pathfinder-backend/sor/deploy/rc.d/pathfinder_retained_b "$out/rc.d/"
cp pathfinder-backend/sor/deploy/rc.d/pathfinder_retained_c "$out/rc.d/"
cp pathfinder-backend/sor/deploy/rc.d/pathfinder_retained_reclaim "$out/rc.d/"
cp pathfinder-backend/sor/deploy/rc.d/pathfinder_retained_maintenance "$out/rc.d/"
cp pathfinder-backend/dev/deploy/c220/retained-a.example.json "$out/config/"
cp pathfinder-backend/dev/deploy/c220/retained-b.example.json "$out/config/"
cp pathfinder-backend/dev/deploy/c220/retained-c.example.json "$out/config/"
cp pathfinder-backend/dev/deploy/c220/retained-reclaim.example.json "$out/config/"
cp pathfinder-backend/dev/deploy/c220/retained-maintenance.example.json "$out/config/"
for name in RETAINED-DEPLOYMENT.md verify-retained-package.sh stage-retained-files.sh preflight-retained-files.sh preflight-retained-peer.sh retained-preflight.sql; do cp "pathfinder-backend/dev/deploy/c220/$name" "$out/"; done
printf '%s\n' '0008-sensor-observation-sor.sql' '0009-sensor-batch-replay-indexes.sql' '0010-sensor-wire-v6.sql' '0011-sensor-relational-only.sql' '0012-sensor-ingest-indexes.sql' '0013-sensor-large-managed-batches.sql' 'retention-admission-fence.sql' '0015-sensor-control-protocol-evidence.sql' '0016-sensor-dhcp-v6-evidence.sql' 'relational-a-stage.sql' 'wireless-v1-stage.sql' 'wireless-v1-retention-fence.sql' 'relational-a-wireless-stage.sql' 'relational-a-completion.sql' 'relational-c-observation-storage.sql' 'relational-c-v7.sql' 'relational-c-individual.sql' 'relational-c-wireless.sql' 'relational-a-reclaim.sql' 'relational-c-expiration.sql' 'relational-c-dictionary-gc.sql' 'relational-runtime-roles.sql' 'relational-maintenance-role.sql' 'relational-retained-admission.sql' 'relational-wifi-cache-read.sql' > "$out/SQL-ORDER"
printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSTATUS=isolated-acceptance-required\n' "$want" > "$out/BUILD-INFO"
hash(){ if command -v sha256 >/dev/null 2>&1; then sha256 -q "$1"; else sha256sum "$1" | cut -d ' ' -f 1; fi; }
(cd "$out"; for f in BUILD-INFO SQL-ORDER RETAINED-DEPLOYMENT.md verify-retained-package.sh stage-retained-files.sh preflight-retained-files.sh preflight-retained-peer.sh retained-preflight.sql bin/sensor-receiver bin/sensor-retained-stage bin/sensor-retained-maintenance rc.d/pathfinder_retained_receiver rc.d/pathfinder_retained_a rc.d/pathfinder_retained_b rc.d/pathfinder_retained_c rc.d/pathfinder_retained_reclaim rc.d/pathfinder_retained_maintenance config/retained-a.example.json config/retained-b.example.json config/retained-c.example.json config/retained-reclaim.example.json config/retained-maintenance.example.json sql/0008-sensor-observation-sor.sql sql/0009-sensor-batch-replay-indexes.sql sql/0010-sensor-wire-v6.sql sql/0011-sensor-relational-only.sql sql/0012-sensor-ingest-indexes.sql sql/0013-sensor-large-managed-batches.sql sql/retention-admission-fence.sql sql/0015-sensor-control-protocol-evidence.sql sql/0016-sensor-dhcp-v6-evidence.sql sql/relational-a-stage.sql sql/wireless-v1-stage.sql sql/wireless-v1-retention-fence.sql sql/relational-a-wireless-stage.sql sql/relational-a-completion.sql sql/relational-c-observation-storage.sql sql/relational-c-v7.sql sql/relational-c-individual.sql sql/relational-c-wireless.sql sql/relational-a-reclaim.sql sql/relational-c-expiration.sql sql/relational-c-dictionary-gc.sql sql/relational-runtime-roles.sql sql/relational-maintenance-role.sql sql/relational-retained-admission.sql sql/relational-wifi-cache-read.sql sql/relational-a-slot-upgrade.sql retained-slot-upgrade-preflight.sql; do printf '%s  %s\n' "$(hash "$f")" "$f"; done > SHA256SUMS)
digest=$(hash "$out/SHA256SUMS")
sh "$root/pathfinder-backend/dev/deploy/c220/verify-retained-package.sh" "$out" "$want" "$digest"
echo "PATHFINDER_RETAINED_PACKAGE_BUILT source=$want manifest_sha256=$digest activation=false"
