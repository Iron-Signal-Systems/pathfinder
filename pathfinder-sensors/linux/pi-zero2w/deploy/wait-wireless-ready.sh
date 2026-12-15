#!/bin/sh
set -eu
root=/var/lib/pathfinder-pi-wireless/custody
i=0
while [ "$i" -lt 45 ]; do
 if [ -S /run/pathfinder-pi-wireless/upload.sock ] &&
    [ -d "$root/volume" ] && [ -d "$root/active" ] && [ -d "$root/release" ]; then
  ready=1
  for stream in observations health wifi bluetooth_classic bluetooth_le; do
   [ -d "$root/active/$stream" ] && [ -d "$root/release/$stream" ] || ready=0
  done
  [ "$ready" = 0 ] || exit 0
 fi
 i=$((i+1))
 sleep 1
done
echo 'PATHFINDER_WIRELESS_STARTUP_NOT_READY' >&2
exit 1
