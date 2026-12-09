#!/bin/sh
# Build a source-pinned FreeBSD backend upgrade candidate; never install.
set -eu
umask 022
[ "$#" = 2 ] || { echo 'usage: sh build-wireless-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY' >&2; exit 1; }
want=$1; out=$2
case "$out" in /*) ;; *) exit 1;; esac
[ ! -e "$out" ] && [ ! -L "$out" ]
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$root"
[ "$(git rev-parse HEAD)" = "$want" ]
[ -z "$(git status --porcelain --untracked-files=normal)" ]
mkdir "$out" "$out/bin" "$out/sql"
for name in sensor-receiver sensor-c1-live sensor-retention; do
 case "$name" in sensor-receiver) module=pathfinder-backend/receiver/go;; *) module=pathfinder-backend/sor/go;; esac
 (cd "$module" && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$out/bin/$name" "./cmd/$name")
done
for name in retention-fence stage extract merge cache-read-admission runtime-admission; do
 cp "pathfinder-backend/sor/sql/wireless-v1-$name.sql" "$out/sql/"
done
cp pathfinder-backend/dev/deploy/c220/wireless-preflight.sql "$out/sql/"
cp pathfinder-backend/dev/deploy/c220/WIRELESS-UPGRADE.md "$out/"
cp pathfinder-backend/dev/deploy/c220/verify-wireless-package.sh pathfinder-backend/dev/deploy/c220/stage-wireless-files.sh "$out/"
printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSTATUS=isolated-acceptance-required\n' "$want" > "$out/BUILD-INFO"
(cd "$out"; if command -v sha256sum >/dev/null 2>&1; then
 LC_ALL=C sha256sum BUILD-INFO WIRELESS-UPGRADE.md verify-wireless-package.sh stage-wireless-files.sh bin/* sql/* > SHA256SUMS
 sha256sum -c SHA256SUMS
 else
 for f in BUILD-INFO WIRELESS-UPGRADE.md verify-wireless-package.sh stage-wireless-files.sh bin/* sql/*; do printf '%s  %s\n' "$(sha256 -q "$f")" "$f"; done > SHA256SUMS
 fi)
if command -v sha256sum >/dev/null 2>&1; then digest=$(sha256sum "$out/SHA256SUMS" | cut -d ' ' -f 1); else digest=$(sha256 -q "$out/SHA256SUMS"); fi
sh "$root/pathfinder-backend/dev/deploy/c220/verify-wireless-package.sh" "$out" "$want" "$digest"
echo "PATHFINDER_WIRELESS_STAGE_PASS source=$want manifest_sha256=$digest activation=false"
