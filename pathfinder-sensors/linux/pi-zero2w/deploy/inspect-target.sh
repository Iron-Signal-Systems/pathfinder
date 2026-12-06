#!/bin/sh
# Read-only target discovery. No capture, route changes, service starts,
# network probes or credential reads. Run before any staging.
set -eu
[ "$(uname -s)" = Linux ] && [ "$(uname -m)" = aarch64 ] || { echo "Linux ARM64 required" >&2; exit 1; }
[ "$(cat /proc/1/comm)" = systemd ] || { echo "systemd PID1 required" >&2; exit 1; }
for tool in ip findmnt df free systemctl stat; do command -v "$tool" >/dev/null; done
printf '===== TARGET =====\n'; uname -srmo; hostname
printf '===== MEMORY =====\n'; free -m
printf '===== STORAGE =====\n'; findmnt -T /var/lib; df -h /var/lib
printf '===== NETWORK =====\n'
for iface in eth0 wlan0; do
 [ -d "/sys/class/net/$iface" ] || { echo "missing $iface" >&2; exit 1; }
 ip -brief link show dev "$iface"; ip -brief address show dev "$iface"
done
ip route show; ip -6 route show
printf '===== EXISTING PATHFINDER UNITS =====\n'
systemctl list-unit-files 'pathfinder*' --no-pager
systemctl list-units 'pathfinder*' --all --no-pager
printf '===== EXISTING CANDIDATE ROOTS =====\n'
for root in /var/lib/pathfinder-pi-v6 /var/lib/pathfinder-pi-v7; do
 if [ -e "$root" ] || [ -L "$root" ]; then stat -c '%F %u:%a %n' "$root"; fi
done
printf 'PATHFINDER_PI_DISCOVERY_COMPLETE activation=false\n'
