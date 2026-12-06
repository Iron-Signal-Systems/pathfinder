#!/bin/sh
# Staging only. No device or service changes.
set -eu
umask 077
[ "$#" -eq 1 ] || { echo "usage: sh build-package.sh ABSOLUTE_NEW_DIRECTORY" >&2; exit 1; }
out=$1
case "$out" in /*) ;; *) exit 1;; esac
[ ! -e "$out" ] && [ ! -L "$out" ]
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
repo=$(git -C "$here" rev-parse --show-toplevel)
[ -z "$(git -C "$repo" status --porcelain --untracked-files=normal)" ] || { echo "clean source checkout required" >&2; exit 1; }
sha=$(git -C "$repo" rev-parse HEAD)
mkdir "$out"
mkdir "$out/bin" "$out/config" "$out/units"
for name in pathfinder-sensor pathfinder-sender; do
 (cd "$repo/pathfinder-sensors/unifi/udm-pro/go" && GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=true -o "$out/bin/$name" "./cmd/$name")
done
cp "$here"/producer-v6.example.json "$here"/producer-v7.example.json "$here"/sender-v6.example.json "$here"/sender-v7.example.json "$out/config/"
cp "$here"/pathfinder-pi-v6-sensor.service "$here"/pathfinder-pi-v7-sensor.service "$here"/pathfinder-pi-v6-sender.service "$here"/pathfinder-pi-v7-sender.service "$out/units/"
cp "$here"/ACCEPTANCE.md "$here"/inspect-target.sh "$out/"
printf 'SOURCE_COMMIT=%s\nTARGET=linux/arm64\nPROFILE=pi-zero2w-candidate\nGO_VERSION=%s\n' "$sha" "$(go version)" > "$out/BUILD-INFO"
(cd "$out"; sha256sum BUILD-INFO ACCEPTANCE.md inspect-target.sh bin/pathfinder-sensor bin/pathfinder-sender config/producer-v6.example.json config/producer-v7.example.json config/sender-v6.example.json config/sender-v7.example.json units/pathfinder-pi-v6-sensor.service units/pathfinder-pi-v7-sensor.service units/pathfinder-pi-v6-sender.service units/pathfinder-pi-v7-sender.service > SHA256SUMS; sha256sum -c SHA256SUMS)
printf 'PATHFINDER_PI_PACKAGE_PASS source=%s activation=false\n' "$sha"
