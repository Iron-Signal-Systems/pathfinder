#!/bin/sh
# Read-only native wireless inventory. Does not trigger scans, change radio
# state, stop services, install packages, read credentials or send evidence.
set -eu
export LC_ALL=C
command -v timeout >/dev/null || { echo "timeout is required" >&2; exit 1; }

run() {
    label=$1
    shift
    printf '\n===== %s =====\n' "$label"
    if ! command -v "$1" >/dev/null 2>&1; then
        printf 'UNAVAILABLE tool=%s\n' "$1"
        return 0
    fi
    status=0
    timeout 15 "$@" 2>&1 || status=$?
    printf 'DIAGNOSTIC_EXIT=%s\n' "$status"
}

printf 'PATHFINDER_WIRELESS_DISCOVERY_BEGIN mode=read-only fresh_scan=false\n'
run TARGET uname -srmo
run MEMORY free -m
run INTERFACES ip -details link show
run ADDRESSES ip -brief address show
run ROUTES_V4 ip route show
run ROUTES_V6 ip -6 route show
run RADIO_BLOCK_STATE rfkill list
run WIFI_INTERFACE_CAPABILITIES iw dev
run WIFI_PHY_CAPABILITIES iw phy
run WIFI_ASSOCIATION iw dev wlan0 link
run WIFI_CACHED_BSS_NOT_FRESH_SCAN iw dev wlan0 scan dump
run BLUETOOTH_CONTROLLER_CAPABILITIES btmgmt info
run BLUETOOTH_CONTROLLERS bluetoothctl list
run BLUETOOTH_CONTROLLER_STATE bluetoothctl show
run BLUETOOTH_KNOWN_DEVICES_NOT_FRESH_SCAN bluetoothctl devices
run BLUETOOTH_SERVICE systemctl is-active bluetooth.service
run PATHFINDER_SERVICES systemctl list-units 'pathfinder*' --all --no-pager
run RECEIVER_TCP_CONNECTIONS_DIAGNOSTIC ss -Htnp '( dport = :9443 or sport = :9443 )'
printf '\nPATHFINDER_WIRELESS_DISCOVERY_COMPLETE activation=false fresh_scan=false\n'
