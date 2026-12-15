#!/bin/sh
# Persistent startup is explicitly authorized only after native acceptance.
set -eu
[ "$(id -u)" = 0 ] && [ "${1:-}" = I_VERIFIED_PI_WIRELESS_END_TO_END ] && [ "$#" = 1 ] || exit 1
exec 9>/run/pathfinder-pi-wireless-cutover.lock
flock -n 9
for u in pathfinder-pi-v7-sensor.service pathfinder-pi-v7-sender.service pathfinder-pi-v6-sensor.service pathfinder-pi-v6-sender.service; do
 [ "$(systemctl show "$u" -p MainPID --value)" = 0 ]
 ! systemctl is-active --quiet "$u"
done
for u in pathfinder-pi-wireless-sensor.service pathfinder-pi-wireless-sender.service; do
 systemctl is-active --quiet "$u"
done
# Static candidate units are activated by explicit target wants only.
# Disable old boot entries first; never start competing collectors.
systemctl disable pathfinder-pi-v7-sensor.service pathfinder-pi-v7-sender.service
systemctl add-wants multi-user.target pathfinder-pi-wireless-sensor.service pathfinder-pi-wireless-sender.service
for u in pathfinder-pi-wireless-sensor.service pathfinder-pi-wireless-sender.service; do
 [ -L "/etc/systemd/system/multi-user.target.wants/$u" ]
done
for u in pathfinder-pi-v7-sensor.service pathfinder-pi-v7-sender.service; do
 [ ! -L "/etc/systemd/system/multi-user.target.wants/$u" ]
done
echo 'PATHFINDER_WIRELESS_BOOT_ACTIVATION_PASS reboot_not_performed=true'
