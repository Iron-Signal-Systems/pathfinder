#!/bin/sh
# Stage a trusted, source-pinned package. No stop, start, enable or removal.
set -eu
umask 077
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = aarch64 ]
[ "$#" = 2 ] || { echo "usage: sudo sh stage-wireless.sh PACKAGE_DIRECTORY EXACT_SHA" >&2; exit 1; }
pkg=$(CDPATH= cd -- "$1" && pwd -P)
want=$2
case "$want" in *[!0-9a-f]*|'') exit 1;; esac
[ "${#want}" = 40 ]
root=/var/lib/pathfinder-pi-wireless
exec 9>/run/pathfinder-pi-wireless-cutover.lock
flock -n 9
[ ! -e "$root" ] && [ ! -L "$root" ] || { echo 'Candidate already exists; no overwrite permitted' >&2; exit 1; }
for n in sensor sender; do
 u=/etc/systemd/system/pathfinder-pi-wireless-$n.service
 [ ! -e "$u" ] && [ ! -L "$u" ]
done
stage=$(mktemp -d /var/lib/.pathfinder-pi-wireless.XXXXXX)
trap 'rm -rf -- "$stage"' EXIT
mkdir "$stage/bin" "$stage/config" "$stage/units" "$stage/pki-state" "$stage/custody"
# Copy a fixed roster; do not run a checksum manifest with arbitrary paths.
files='BUILD-INFO WIRELESS-CANDIDATE-ACCEPTANCE.md bin/pathfinder-sensor bin/pathfinder-sender config/producer-wireless.example.json config/sender-wireless.example.json units/pathfinder-pi-wireless-sensor.service units/pathfinder-pi-wireless-sender.service prepare-wireless-config.py stage-wireless.sh wait-wireless-ready.sh inspect-managed-wireless.sh wireless-drain.py cutover-wireless.sh activate-wireless-boot.sh rollback-wireless.sh archive-inactive-candidate.sh BACKEND-CONTRACT-RECONCILIATION.md C220-CACHE-READ-CONTRACT.md CONTRACT-INFO'
for f in $files SHA256SUMS; do
 [ -f "$pkg/$f" ] && [ ! -L "$pkg/$f" ]
 install -m 0600 "$pkg/$f" "$stage/$f"
done
(cd "$stage"; python3 - "$files" <<'PY'
import re,sys
from pathlib import Path
expected=set(sys.argv[1].split())
seen=[]
for line in Path("SHA256SUMS").read_text().splitlines():
    match=re.fullmatch(r"[0-9a-f]{64} [ *](.+)",line)
    if not match or match[1] not in expected: raise SystemExit("invalid manifest path")
    seen.append(match[1])
if len(seen)!=len(expected) or set(seen)!=expected: raise SystemExit("invalid manifest roster")
PY
sha256sum -c SHA256SUMS)
grep -Fx "SOURCE_COMMIT=$want" "$stage/BUILD-INFO"
grep -Fx 'TARGET=linux/arm64' "$stage/BUILD-INFO"
grep -Fx 'ACTIVATION=false' "$stage/BUILD-INFO"
chmod 0700 "$stage/bin/"* "$stage/"*.sh
python3 "$stage/prepare-wireless-config.py" "$stage"
# Move only the newly staged candidate into its final private root.
mv -T -- "$stage" "$root"
trap - EXIT
"$root/bin/pathfinder-sensor" observe-managed --config "$root/config/producer.json" --expected-root "$root/custody" --candidate-local-only --enable-wireless-bulk --check-config
"$root/bin/pathfinder-sender" --config "$root/config/sender.json" --producer-config "$root/config/producer.json" --expected-root "$root/custody" --enable-v7-bulk --enable-wireless-bulk --check-config
# No overwrite, even if another operator staged concurrently.
for n in sensor sender; do
 u=pathfinder-pi-wireless-$n.service
 (set -C; cat "$root/units/$u" > "/etc/systemd/system/$u")
 chmod 0644 "/etc/systemd/system/$u"
done
systemctl daemon-reload
systemd-analyze verify "$root/units/pathfinder-pi-wireless-sensor.service" "$root/units/pathfinder-pi-wireless-sender.service"
echo "PATHFINDER_WIRELESS_STAGE_PASS source=$want activation=false"
