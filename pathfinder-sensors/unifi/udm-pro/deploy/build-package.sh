#!/bin/sh
# Build a new, isolated ARM64 staging directory; never install or activate.
set -eu
umask 077
fail(){ printf '%s\n' "PATHFINDER_BUILD_FAILED: $*" >&2; exit 1; }
[ "$#" -eq 1 ] || fail "usage: sh deploy/build-package.sh ABSOLUTE_NEW_DIRECTORY"
out=$1
case "$out" in /*) ;; *) fail "absolute output path required";; esac
[ ! -e "$out" ] && [ ! -L "$out" ] || fail "output already exists"
here=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd -P)
cd "$here"
command -v go >/dev/null || fail "Go required"
command -v git >/dev/null || fail "git required"
command -v sha256sum >/dev/null || fail "sha256sum required"
[ -z "$(git status --porcelain --untracked-files=normal)" ] || fail "clean source checkout required"
sha=$(git rev-parse HEAD)
mkdir "$out"
mkdir "$out/bin" "$out/config" "$out/units"
for name in pathfinder-sensor pathfinder-sender; do
 (cd go && GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=true -o "$out/bin/$name" "./cmd/$name")
done
cp deploy/pathfinder-managed-sensor.service deploy/pathfinder-managed-sender.service "$out/units/"
cp deploy/producer.example.json deploy/sender.example.json "$out/config/"
cp deploy/INSTALL.md "$out/INSTALL.md"
cp deploy/install-services.sh "$out/install-services.sh"
cp deploy/discover-target.sh "$out/discover-target.sh"
chmod 0700 "$out/install-services.sh" "$out/discover-target.sh"
printf 'SOURCE_COMMIT=%s\nTARGET=linux/arm64\nGO_VERSION=%s\n' "$sha" "$(go version)" > "$out/BUILD-INFO"
(
 cd "$out"
 sha256sum BUILD-INFO INSTALL.md install-services.sh discover-target.sh bin/pathfinder-sensor bin/pathfinder-sender config/producer.example.json config/sender.example.json units/pathfinder-managed-sensor.service units/pathfinder-managed-sender.service > SHA256SUMS
 sha256sum -c SHA256SUMS
)
printf '%s\n' "PATHFINDER_PACKAGE_PASS source=$sha directory=$out activation=false"
