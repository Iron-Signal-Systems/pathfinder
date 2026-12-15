#!/bin/sh
# Source-pinned staging only. Run on Mac or Linux, never on the Pi.
set -eu
umask 077
[ "$#" = 2 ] || { echo 'usage: sh build-wireless-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY' >&2; exit 1; }
want=$1; out=$2
case "$out" in /*) ;; *) exit 1;; esac
[ ! -e "$out" ] && [ ! -L "$out" ]
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
repo=$(git -C "$here" rev-parse --show-toplevel)
[ "$(git -C "$repo" rev-parse HEAD)" = "$want" ]
[ -z "$(git -C "$repo" status --porcelain --untracked-files=normal)" ]
mkdir "$out" "$out/bin" "$out/config" "$out/units"
for n in pathfinder-sensor pathfinder-sender; do
 (cd "$repo/pathfinder-sensors/unifi/udm-pro/go" && GOTOOLCHAIN=go1.27.4 GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=true -o "$out/bin/$n" "./cmd/$n")
 go version -m "$out/bin/$n" | grep -F "vcs.revision=$want"
done
cp "$here/producer-wireless.example.json" "$here/sender-wireless.example.json" "$out/config/"
cp "$here/pathfinder-pi-wireless-sensor.service" "$here/pathfinder-pi-wireless-sender.service" "$out/units/"
cp "$here/WIRELESS-CANDIDATE-ACCEPTANCE.md" "$here/prepare-wireless-config.py" "$here/stage-wireless.sh" "$here/wait-wireless-ready.sh" "$here/inspect-managed-wireless.sh" "$here/wireless-drain.py" "$here/cutover-wireless.sh" "$here/activate-wireless-boot.sh" "$here/rollback-wireless.sh" "$here/archive-inactive-candidate.sh" "$here/BACKEND-CONTRACT-RECONCILIATION.md" "$here/C220-CACHE-READ-CONTRACT.md" "$out/"
printf 'SOURCE_COMMIT=%s\nTARGET=linux/arm64\nPROFILE=pi-wireless-isolated\nACTIVATION=false\n' "$want" > "$out/BUILD-INFO"
validator="$repo/pathfinder-framework/go/wire/wirelessv1/validate.go"
if command -v sha256sum >/dev/null 2>&1; then contract=$(sha256sum "$validator" | cut -d ' ' -f 1); else contract=$(shasum -a 256 "$validator" | cut -d ' ' -f 1); fi
printf 'BACKEND_BASE=3763742d1870fa0d0c9837c2833f7252900e1704\nWIRELESS_VALIDATOR_SHA256=%s\nWIRELESS_STREAMS=wifi,bluetooth_classic,bluetooth_le\n' "$contract" > "$out/CONTRACT-INFO"
(cd "$out"; if command -v sha256sum >/dev/null 2>&1; then
 sha256sum BUILD-INFO WIRELESS-CANDIDATE-ACCEPTANCE.md bin/* config/* units/* prepare-wireless-config.py stage-wireless.sh wait-wireless-ready.sh inspect-managed-wireless.sh wireless-drain.py cutover-wireless.sh activate-wireless-boot.sh rollback-wireless.sh archive-inactive-candidate.sh BACKEND-CONTRACT-RECONCILIATION.md C220-CACHE-READ-CONTRACT.md CONTRACT-INFO > SHA256SUMS
 sha256sum -c SHA256SUMS
 else
 shasum -a 256 BUILD-INFO WIRELESS-CANDIDATE-ACCEPTANCE.md bin/* config/* units/* prepare-wireless-config.py stage-wireless.sh wait-wireless-ready.sh inspect-managed-wireless.sh wireless-drain.py cutover-wireless.sh activate-wireless-boot.sh rollback-wireless.sh archive-inactive-candidate.sh BACKEND-CONTRACT-RECONCILIATION.md C220-CACHE-READ-CONTRACT.md CONTRACT-INFO > SHA256SUMS
 shasum -a 256 -c SHA256SUMS
 fi)
echo "PATHFINDER_PI_WIRELESS_PACKAGE_PASS source=$want activation=false"
