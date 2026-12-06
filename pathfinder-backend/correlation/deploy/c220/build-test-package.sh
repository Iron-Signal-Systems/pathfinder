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
mkdir "$out"; mkdir "$out/bin" "$out/sql" "$out/rc.d"
(cd pathfinder-backend/archive/go && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$out/bin/pathfinder-archive" ./cmd/pathfinder-archive)
for name in pathfinder-correlation pathfinder-correlation-fixture; do
 (cd pathfinder-backend/correlation/go && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$out/bin/$name" "./cmd/$name")
done
for f in pathfinder-backend/archive/sql/000[1-4]-*.sql; do cp "$f" "$out/sql/archive-$(basename "$f")"; done
for f in pathfinder-backend/correlation/sql/000[1-4]-*.sql; do cp "$f" "$out/sql/correlation-$(basename "$f")"; done
base=pathfinder-backend/correlation/deploy
cp "$base/c220/seed-archive.sh" "$base/c220/run-isolated.sh" "$base/c220/verify-test-package.sh" "$base/c220/reference.sql" "$base/PROVISIONING.md" "$out/"
cp "$base/rc.d/pathfinder_correlation" "$out/rc.d/"
chmod 0555 "$out/bin/"* "$out/rc.d/"* "$out/"*.sh
printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSTATUS=correlation-isolated-fixture-only\n' "$want" > "$out/BUILD-INFO"
(
 cd "$out"
 for f in BUILD-INFO PROVISIONING.md seed-archive.sh run-isolated.sh verify-test-package.sh reference.sql bin/* sql/* rc.d/*; do
  if command -v sha256 >/dev/null 2>&1; then h=$(sha256 -q "$f"); else h=$(sha256sum "$f" | cut -d ' ' -f1); fi
  printf '%s  %s\n' "$h" "$f"
 done > SHA256SUMS
 if command -v sha256 >/dev/null 2>&1; then h=$(sha256 -q SHA256SUMS); else h=$(sha256sum SHA256SUMS | cut -d ' ' -f1); fi
 /bin/sh verify-test-package.sh "$out" "$want" "$h"
 echo "CORRELATION_TEST_MANIFEST_SHA256=$h"
)
echo "CORRELATION_TEST_PACKAGE_PASS source=$want output=$out"
