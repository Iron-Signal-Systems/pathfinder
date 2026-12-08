#!/bin/sh
# Source-pinned additive C220 upgrade stage, no live mutations.
set -eu
umask 022
[ "$#" = 2 ] || { echo 'usage: build-retention-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY' >&2; exit 1; }
want=$1; out=$2
case "$out" in /*) ;; *) exit 1;; esac
[ ! -e "$out" ] && [ ! -L "$out" ]
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$root"
[ "$(git rev-parse HEAD)" = "$want" ]
[ -z "$(git status --porcelain --untracked-files=normal)" ]
mkdir "$out"
mkdir "$out/bin" "$out/sql"
for name in sensor-receiver sensor-c1-live sensor-retention; do
 case "$name" in sensor-receiver) module=pathfinder-backend/receiver/go;; *) module=pathfinder-backend/sor/go;; esac
 (cd "$module" && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$out/bin/$name" "./cmd/$name")
done
for name in inventory prepare-observations prepare-cohorts copy-observation-day cutover-observations admission-fence correlation-schema mixed-admission; do
 cp "pathfinder-backend/sor/sql/retention-$name.sql" "$out/sql/"
done
# V7 candidate assets are staged only, never applied by packaging.
if [ -f pathfinder-backend/sor/sql/retention-v7-admission.sql ]; then
 cp pathfinder-backend/sor/sql/retention-v7-admission.sql "$out/sql/"
 cp pathfinder-backend/sor/sql/retention-v7-maintenance-gate.sql "$out/sql/"
 for version in 0015 0016 0017 0018; do
  set -- pathfinder-backend/platform/go/cmd/pathfinder/migrations/"$version"-*.sql
  [ "$#" = 1 ] && [ -f "$1" ]
  cp "$1" "$out/sql/"
 done
fi
if [ -f pathfinder-backend/sor/sql/wireless-candidate-admission.sql ]; then
 cp pathfinder-backend/sor/sql/wireless-candidate-admission.sql "$out/sql/"
 cp pathfinder-backend/sor/docs/WIRELESS-DATA-DICTIONARY.md "$out/"
fi
cp pathfinder-backend/dev/deploy/c220/RETENTION-UPGRADE.md "$out/"
cp pathfinder-backend/sor/deploy/rc.d/pathfinder_retention "$out/"
cp pathfinder-backend/dev/deploy/c220/retention-config.example.json "$out/"
printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSTATUS=isolated-development-only\n' "$want" > "$out/BUILD-INFO"
(cd "$out"; if command -v sha256sum >/dev/null 2>&1; then
 LC_ALL=C sha256sum BUILD-INFO *.md pathfinder_retention retention-config.example.json bin/* sql/* > SHA256SUMS
 sha256sum -c SHA256SUMS
 else
 for f in BUILD-INFO *.md pathfinder_retention retention-config.example.json bin/* sql/*; do printf '%s  %s\n' "$(sha256 -q "$f")" "$f"; done > SHA256SUMS
 fi)
echo "PATHFINDER_RETENTION_STAGE_PASS source=$want activation=false"
