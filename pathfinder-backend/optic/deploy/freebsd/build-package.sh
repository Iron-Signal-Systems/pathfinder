#!/bin/sh
# Build a clean, pinned FreeBSD package; never install or start services.
set -eu
umask 022
fail(){ echo "OPTIC_BUILD_FAILED: $*" >&2; exit 1; }
[ "$#" = 2 ] || fail "usage: build-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY"
want=$1; out=$2
case "$out" in /*) ;; *) fail "absolute output required";; esac
[ ! -e "$out" ] && [ ! -L "$out" ] || fail "output exists"
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$root"
[ "$(git rev-parse HEAD)" = "$want" ] || fail "source SHA mismatch"
[ -z "$(git status --porcelain --untracked-files=normal)" ] || fail "dirty checkout"
base="$root/pathfinder-backend/optic"
mkdir "$out"
mkdir "$out/bin" "$out/rc.d" "$out/sql" "$out/examples"
for n in pathfinder-optic pathfinder-optic-hostsample pathfinder-opticctl; do
 (cd "$base/go"; GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -o "$out/bin/$n" "./cmd/$n")
done
cp "$base/go/internal/migrations/"[0-9][0-9][0-9][0-9]-*.sql "$out/sql/"
cp "$base/deploy/sql/runtime-grants.sql" "$base/deploy/sql/retired-custody-inventory.sql" "$out/sql/"
for n in pathfinder_optic pathfinder_optic_db pathfinder_optic_hostsample; do
 cp "$base/deploy/freebsd/rc.d/$n" "$out/rc.d/"
done
cp "$base/docs/examples/optic-foundation.json" "$base/docs/examples/optic-runtime.json" "$out/examples/"
cp "$base/deploy/freebsd/INSTALL.md" "$base/deploy/freebsd/"*.sh "$out/"
# The package is not a source checkout; the builder is not needed there.
rm "$out/build-package.sh" "$out/prepare-publisher-mounts.sh" "$out/verify-publisher-mounts.sh"
chmod 0555 "$out/bin/"* "$out/rc.d/"* "$out/"*.sh
printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSCHEMA_REVISION=29\nACTIVATION=false\n' "$want" > "$out/BUILD-INFO"
(cd "$out"; sh package-manifest.sh > SHA256SUMS; sh verify-package.sh "$want")
echo "OPTIC_PACKAGE_PASS source=$want activation=false"
