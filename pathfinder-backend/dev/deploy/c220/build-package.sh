#!/bin/sh
# Build a fresh stage, never install or touch a database.
set -eu
umask 022
fail(){ echo "PATHFINDER_V6_STAGE_FAILED: $*" >&2; exit 1; }
[ "$#" = 2 ] || fail "usage: build-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY"
want=$1; out=$2
case "$out" in /*) ;; *) fail "absolute output required";; esac
[ ! -e "$out" ] && [ ! -L "$out" ] || fail "output exists"
root=$(git -C "$(dirname -- "$0")" rev-parse --show-toplevel)
cd "$root"
[ "$(git rev-parse HEAD)" = "$want" ] || fail "source SHA mismatch"
[ -z "$(git status --porcelain --untracked-files=normal)" ] || fail "dirty checkout"
mkdir "$out"
mkdir "$out/bin" "$out/rc.d" "$out/sql"
for name in sensor-receiver sensor-c1-live; do
 case "$name" in sensor-receiver) module="pathfinder-backend/receiver/go";; sensor-c1-live) module="pathfinder-backend/sor/go";; esac
 (cd "$module" && GOWORK=off GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o "$out/bin/$name" "./cmd/$name")
done
for name in pathfinder_v6_receiver pathfinder_v6_a pathfinder_v6_b; do
 case "$name" in *_receiver) component="pathfinder-backend/receiver";; *) component="pathfinder-backend/sor";; esac
 cp "$component/deploy/rc.d/$name" "$out/rc.d/$name"
 chmod 0555 "$out/rc.d/$name"
done
cp pathfinder-backend/platform/go/cmd/pathfinder/migrations/0010-sensor-wire-v6.sql pathfinder-backend/platform/go/cmd/pathfinder/migrations/0011-sensor-relational-only.sql pathfinder-backend/platform/go/cmd/pathfinder/migrations/0012-sensor-ingest-indexes.sql pathfinder-backend/platform/go/cmd/pathfinder/migrations/0013-sensor-large-managed-batches.sql pathfinder-backend/platform/go/cmd/pathfinder/migrations/0014-sensor-evidence-only-observation.sql "$out/sql/"
cp pathfinder-backend/dev/deploy/c220/INSTALL.md pathfinder-backend/dev/deploy/c220/verify-package.sh pathfinder-backend/dev/deploy/c220/install-files.sh "$out/"
chmod 0555 "$out/verify-package.sh" "$out/install-files.sh"
printf 'SOURCE_COMMIT=%s\nTARGET=freebsd/amd64\nSTATUS=isolated-development-only\n' "$want" > "$out/BUILD-INFO"
(cd "$out"; LC_ALL=C sha256sum BUILD-INFO INSTALL.md verify-package.sh install-files.sh bin/sensor-receiver bin/sensor-c1-live rc.d/pathfinder_v6_receiver rc.d/pathfinder_v6_a rc.d/pathfinder_v6_b sql/0010-sensor-wire-v6.sql sql/0011-sensor-relational-only.sql sql/0012-sensor-ingest-indexes.sql sql/0013-sensor-large-managed-batches.sql sql/0014-sensor-evidence-only-observation.sql > SHA256SUMS; sha256sum -c SHA256SUMS)
echo "PATHFINDER_V6_C220_STAGE_PASS source=$want activation=false"
