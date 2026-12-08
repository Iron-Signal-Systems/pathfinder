#!/bin/sh
# Read-only operational checkpoint; no private key, raw radio data or config dump.
set -eu
echo '===== SERVICES ====='
for n in v7-sensor v7-sender wireless-sensor wireless-sender; do
 systemctl show "pathfinder-pi-$n.service" -p ActiveState -p SubState -p MainPID -p NRestarts -p Result
done
echo '===== INTERFACES ====='
ip -s link show
iw dev wlan0 link
echo '===== BLUETOOTH ====='
bluetoothctl show | grep -E 'Powered:|Discoverable:|Pairable:|Discovering:'
echo '===== MEMORY AND STORAGE ====='
grep -E 'MemAvailable:|SwapTotal:|SwapFree:' /proc/meminfo
df -h /var/lib/pathfinder-pi-wireless
echo '===== COLLECTOR ====='
journalctl -u pathfinder-pi-wireless-sensor.service -b --no-pager -o cat -n 100
echo '===== SHARED SENDER ====='
journalctl -u pathfinder-pi-wireless-sender.service -b --no-pager -o cat -n 20
echo '===== REVIEW REQUIRED ====='
