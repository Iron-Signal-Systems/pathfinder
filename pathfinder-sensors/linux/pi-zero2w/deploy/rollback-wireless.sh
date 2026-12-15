#!/bin/sh
# Preserve both custody roots. Candidate sender is stopped after bounded
# drain, or after explicit operator review of preserved undelivered custody.
set -eu
[ "$(id -u)" = 0 ] && [ "${1:-}" = I_APPROVE_WIRELESS_ROLLBACK ] && [ "$#" = 1 ] || exit 1
exec 9>/run/pathfinder-pi-wireless-cutover.lock
flock -n 9
root=/var/lib/pathfinder-pi-wireless
old=/var/lib/pathfinder-pi-v7
for u in pathfinder-pi-v7-sensor.service pathfinder-pi-v7-sender.service; do
 [ "$(systemctl show "$u" -p MainPID --value)" = 0 ]
 ! systemctl is-active --quiet "$u"
done
systemctl stop pathfinder-pi-wireless-sender.service pathfinder-pi-wireless-sensor.service
for u in pathfinder-pi-wireless-sensor.service pathfinder-pi-wireless-sender.service; do
 [ "$(systemctl show "$u" -p MainPID --value)" = 0 ]
done
# Use new binary's authenticated monotonic import against OLD settings.
# Never overwrite the old checkpoint with an unchecked file.
"$root/bin/pathfinder-sender" --config "$old/config/sender.json" --producer-config "$old/config/producer.json" --expected-root "$old/custody" --enable-v7-bulk --import-crl-checkpoint "$root/pki-state/receiver-crl.checkpoint.pem"
systemctl disable pathfinder-pi-wireless-sensor.service pathfinder-pi-wireless-sender.service
systemctl enable pathfinder-pi-v7-sensor.service pathfinder-pi-v7-sender.service
systemctl start pathfinder-pi-v7-sensor.service
systemctl start pathfinder-pi-v7-sender.service
systemctl is-active --quiet pathfinder-pi-v7-sensor.service
systemctl is-active --quiet pathfinder-pi-v7-sender.service
echo 'PATHFINDER_WIRELESS_ROLLBACK_PASS candidate_custody_retained=true'
