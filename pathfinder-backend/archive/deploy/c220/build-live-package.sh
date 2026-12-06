#!/bin/sh
set -eu
umask 022
[ "$#" = 2 ]
want=$1; out=$2
case "$out" in /*) ;; *) exit 1;; esac
[ ! -e "$out" ] && [ ! -L "$out" ]
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$root"
[ "$(git rev-parse HEAD)" = "$want" ]
[ -z "$(git status --porcelain --untracked-files=normal)" ]
mkdir "$out"; mkdir "$out/bin" "$out/sql" "$out/rc.d"
(cd pathfinder-backend/archive/go && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$out/bin/pathfinder-archive" ./cmd/pathfinder-archive)
(cd pathfinder-backend/receiver/go && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$out/bin/sensor-receiver" ./cmd/sensor-receiver)
cp pathfinder-backend/archive/sql/0001-catalog.sql pathfinder-backend/archive/sql/0002-ingester-role.sql "$out/sql/"
cp pathfinder-backend/archive/deploy/rc.d/pathfinder_archive_* "$out/rc.d/"
cp pathfinder-backend/archive/deploy/c220/integrate-live.sh "$out/"
chmod 0555 "$out/bin/"* "$out/rc.d/"* "$out/"*.sh
printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSTATUS=development-live-archive\n' "$want" > "$out/BUILD-INFO"
(cd "$out"; for f in BUILD-INFO bin/* sql/* rc.d/* integrate-live.sh; do if command -v sha256 >/dev/null 2>&1; then h=$(sha256 -q "$f"); else h=$(sha256sum "$f" | cut -d ' ' -f1); fi; printf '%s  %s\n' "$h" "$f"; done > SHA256SUMS
if command -v sha256 >/dev/null 2>&1; then h=$(sha256 -q SHA256SUMS); else h=$(sha256sum SHA256SUMS | cut -d ' ' -f1); fi
echo "ARCHIVE_LIVE_MANIFEST_SHA256=$h")
echo "ARCHIVE_LIVE_PACKAGE_PASS source=$want"
