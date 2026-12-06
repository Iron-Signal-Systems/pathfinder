#!/bin/sh
set -eu
umask 022
[ "$#" = 2 ] || { echo "usage: build-test-package.sh EXACT_COMMIT ABSOLUTE_NEW_OUTPUT" >&2; exit 1; }
want=$1; out=$2
case "$out" in /*) ;; *) exit 1;; esac
[ ! -e "$out" ] && [ ! -L "$out" ]
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$root"
[ "$(git rev-parse HEAD)" = "$want" ]
[ -z "$(git status --porcelain --untracked-files=normal)" ]
mkdir "$out"; mkdir "$out/bin" "$out/sql"
for name in pathfinder-archive pathfinder-archive-fixture; do
 (cd pathfinder-backend/archive/go && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$out/bin/$name" "./cmd/$name")
done
cp pathfinder-backend/archive/sql/0001-catalog.sql pathfinder-backend/archive/sql/0002-ingester-role.sql "$out/sql/"
cp pathfinder-backend/archive/deploy/c220/acceptance.sh pathfinder-backend/archive/deploy/c220/TEST.md "$out/"
printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSTATUS=isolated-fixture-only\n' "$want" > "$out/BUILD-INFO"
(cd "$out"; if command -v sha256 >/dev/null 2>&1; then sha256 -r BUILD-INFO bin/* sql/* acceptance.sh TEST.md > SHA256SUMS; else sha256sum BUILD-INFO bin/* sql/* acceptance.sh TEST.md > SHA256SUMS; fi)
echo "ARCHIVE_TEST_PACKAGE_PASS source=$want output=$out"
