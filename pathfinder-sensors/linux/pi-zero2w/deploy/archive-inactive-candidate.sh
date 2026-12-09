#!/bin/sh
# Archive only the exact unused incompatible staging; no deletion.
set -eu
umask 077
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = aarch64 ]
[ "$#" = 1 ] && [ "$1" = 3c86e484fdb9dfc82eb01f5216b86dd67e753fac ]
root=/var/lib/pathfinder-pi-wireless
exec 9>/run/pathfinder-pi-wireless-cutover.lock
flock -n 9
systemctl is-active --quiet pathfinder-pi-v7-sensor.service
systemctl is-active --quiet pathfinder-pi-v7-sender.service
[ -d "$root" ] && [ ! -L "$root" ]
grep -Fx "SOURCE_COMMIT=$1" "$root/BUILD-INFO"
grep -Fx 'ACTIVATION=false' "$root/BUILD-INFO"
[ -d "$root/custody" ] && [ ! -L "$root/custody" ] && [ -z "$(find "$root/custody" -mindepth 1 -print -quit)" ]
[ ! -e "$root/backend-acceptance" ] && [ ! -L "$root/backend-acceptance" ]
for n in sensor sender; do
 u=pathfinder-pi-wireless-$n.service
 [ "$(systemctl show "$u" -p ActiveState --value)" = inactive ]
 [ "$(systemctl show "$u" -p MainPID --value)" = 0 ]
 [ "$(systemctl show "$u" -p UnitFileState --value)" = static ]
 [ -f "/etc/systemd/system/$u" ] && [ ! -L "/etc/systemd/system/$u" ]
 cmp "/etc/systemd/system/$u" "$root/units/$u"
 [ "$(systemctl show "$u" -p ExecMainStartTimestampMonotonic --value)" = 0 ]
done
archive=$(mktemp -d /var/lib/pathfinder-pi-wireless-inactive.XXXXXX)
mkdir "$archive/systemd"
# Preserve both installed units and the complete inactive root.
# Any interruption is fail-closed; never start candidate services here.
for n in sensor sender; do
 u=pathfinder-pi-wireless-$n.service
 mv -- "/etc/systemd/system/$u" "$archive/systemd/$u"
done
mv -T -- "$root" "$archive/installation"
systemctl daemon-reload
systemctl is-active --quiet pathfinder-pi-v7-sensor.service
systemctl is-active --quiet pathfinder-pi-v7-sender.service
printf 'PATHFINDER_INACTIVE_CANDIDATE_ARCHIVED path=%s custody_deleted=false v7_active=true\n' "$archive"
