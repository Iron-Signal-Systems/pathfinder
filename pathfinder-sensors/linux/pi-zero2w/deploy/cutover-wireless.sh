#!/bin/sh
# Root-only, explicit manual candidate cutover. No custody deletion.
set -eu
umask 077
[ "$(id -u)" = 0 ] && [ "${1:-}" = I_VERIFIED_WIRELESS_BACKEND_READY ] && [ "$#" = 1 ] || exit 1
root=/var/lib/pathfinder-pi-wireless
# The operator's root-owned acceptance record is an explicit attestation,
# not remote automatic proof. It must match the shipped canonical contract.
gate="$root/backend-acceptance"
[ -f "$gate" ] && [ ! -L "$gate" ] && [ "$(stat -c '%u:%a' "$gate")" = 0:600 ] || {
 echo 'PATHFINDER_WIRELESS_CUTOVER_BLOCKED: matching backend acceptance required' >&2; exit 1;
}
cmp "$root/CONTRACT-INFO" "$gate" || {
 echo 'PATHFINDER_WIRELESS_CUTOVER_BLOCKED: backend contract mismatch' >&2; exit 1;
}
old=/var/lib/pathfinder-pi-v7
os=pathfinder-pi-v7-sensor.service
od=pathfinder-pi-v7-sender.service
ns=pathfinder-pi-wireless-sensor.service
nd=pathfinder-pi-wireless-sender.service
exec 9>/run/pathfinder-pi-wireless-cutover.lock
flock -n 9
systemctl is-active --quiet "$os"
systemctl is-active --quiet "$od"
for u in "$ns" "$nd" pathfinder-pi-v6-sensor.service pathfinder-pi-v6-sender.service; do
 [ "$(systemctl show "$u" -p MainPID --value)" = 0 ]
 ! systemctl is-active --quiet "$u"
done
[ -f "$root/BUILD-INFO" ] && [ -d "$root/custody" ]
# Recheck both candidate configs without touching custody.
"$root/bin/pathfinder-sensor" observe-managed --config "$root/config/producer.json" --expected-root "$root/custody" --candidate-local-only --enable-wireless-bulk --check-config
"$root/bin/pathfinder-sender" --config "$root/config/sender.json" --producer-config "$root/config/producer.json" --expected-root "$root/custody" --enable-v7-bulk --enable-wireless-bulk --check-config
echo '===== STOP OLD COLLECTOR AND DRAIN OLD SENDER ====='
systemctl stop "$os"
[ "$(systemctl show "$os" -p Result --value)" = success ]
[ "$(systemctl show "$os" -p MainPID --value)" = 0 ]
after=$(date -u +%Y-%m-%dT%H:%M:%SZ)
inv=$(systemctl show "$od" -p InvocationID --value)
[ -n "$inv" ]
i=0
while :; do
 systemctl is-active --quiet "$od"
 [ "$(systemctl show "$od" -p InvocationID --value)" = "$inv" ]
 if journalctl "_SYSTEMD_INVOCATION_ID=$inv" --no-pager -o cat -n 100 | python3 "$root/wireless-drain.py" "$after" observations,health; then break; fi
 i=$((i+1))
 if [ "$i" -ge 120 ]; then
  echo 'Old sender not drained in 10 minutes; restart old collector manually or review backlog. Candidate not started.' >&2
  exit 1
 fi
 sleep 5
done
systemctl stop "$od"
[ "$(systemctl show "$od" -p Result --value)" = success ]
[ "$(systemctl show "$od" -p MainPID --value)" = 0 ]
journalctl "_SYSTEMD_INVOCATION_ID=$inv" --no-pager -o cat -n 100 | python3 "$root/wireless-drain.py" "$after" observations,health final
# Confirm no active or sealed payload remains after clean writer shutdown.
python3 - "$old/custody/active" <<'PY'
from pathlib import Path
import sys
root=Path(sys.argv[1])
if not root.is_dir(): raise SystemExit("missing old active custody")
for p in root.rglob("*"):
    if p.is_symlink(): raise SystemExit("unexpected symlink in active custody")
    if p.is_file() and p.name.endswith((".active",".active2",".sealed",".sealed2")):
        raise SystemExit("unpublished active custody remains")
PY
checkpoint=$(python3 - "$old/config/sender.json" <<'PY'
import json,sys
from pathlib import Path
print(json.loads(Path(sys.argv[1]).read_text())["crl_checkpoint"])
PY
)
[ -f "$checkpoint" ]
"$root/bin/pathfinder-sender" --config "$root/config/sender.json" --producer-config "$root/config/producer.json" --expected-root "$root/custody" --enable-v7-bulk --enable-wireless-bulk --import-crl-checkpoint "$checkpoint"
echo '===== START CANDIDATE ====='
systemctl start "$ns"
systemctl start "$nd"
systemctl is-active --quiet "$ns"
systemctl is-active --quiet "$nd"
echo 'PATHFINDER_WIRELESS_CUTOVER_STARTED native_acceptance_required=true boot_activation=false'
