#!/bin/sh
# Native lab diagnostic, no service changes or evidence upload.
# Active Bluetooth discovery and passive Wi-Fi scans are explicitly requested.
set -eu
[ "$#" -ge 1 ] && [ "$#" -le 2 ] || { echo "usage: sh test-wireless-coexistence.sh /absolute/package-directory [wifi-interface]" >&2; exit 2; }
pkg=$1
iface=${2:-wlan0}
case "$pkg" in /*) ;; *) exit 2;; esac
[ "$(id -u)" -eq 0 ] && [ "$(uname -m)" = aarch64 ]
for cmd in sha256sum timeout systemctl journalctl bluetoothctl ip iw python3 date mktemp; do command -v "$cmd" >/dev/null; done
(cd "$pkg"; sha256sum -c SHA256SUMS; grep -Fx TARGET=linux/arm64 BUILD-INFO; grep -Fx DIAGNOSTIC_ONLY=true BUILD-INFO)
[ -x "$pkg/pathfinder-wifi-probe" ] && [ -x "$pkg/pathfinder-bluetooth-session-probe" ]
umask 077
tmp=$(mktemp -d)
wp= bp=
cleanup(){
 for p in "$wp" "$bp"; do if [ -n "$p" ]; then kill "$p" 2>/dev/null || :; wait "$p" 2>/dev/null || :; fi; done
 rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
sensor=pathfinder-pi-v7-sensor.service
sender=pathfinder-pi-v7-sender.service
systemctl is-active "$sensor" "$sender"
sensor_pid=$(systemctl show -p MainPID --value "$sensor")
sender_pid=$(systemctl show -p MainPID --value "$sender")
[ "$sensor_pid" -gt 0 ] && [ "$sender_pid" -gt 0 ]
bluetoothctl show | grep -E 'Powered:|Discoverable:|Pairable:|Discovering:'
bluetoothctl show | grep -q 'Powered: yes'
bluetoothctl show | grep -q 'Discovering: no'
iw dev "$iface" link | grep -q '^Connected to '
snapshot(){
 python3 - "$sensor_pid" "$sender_pid" "$iface" <<'PY'
import json,sys,pathlib
p=pathlib.Path
out={"memory":{},"processes":{},"interfaces":{}}
for line in p("/proc/meminfo").read_text().splitlines():
    k,v=line.split(":",1)
    if k in ("MemAvailable","SwapFree","SwapTotal"):out["memory"][k]=v.strip()
for label,pid in zip(("sensor","sender"),sys.argv[1:3]):
    fields=p("/proc/"+pid+"/stat").read_text().rsplit(")",1)[1].split()
    out["processes"][label]={"pid":int(pid),"user_ticks":int(fields[11]),"system_ticks":int(fields[12]),"start_ticks":int(fields[19])}
for name in dict.fromkeys(("eth0",sys.argv[3])):
    d=p("/sys/class/net")/name/"statistics"
    if d.is_dir():
        out["interfaces"][name]={k:int((d/k).read_text()) for k in ("rx_packets","tx_packets","rx_dropped","tx_dropped","rx_errors","tx_errors")}
print(json.dumps(out,sort_keys=True))
PY
}
echo "===== BASELINE ====="
start=$(date +%s)
snapshot
# Ten minutes covers two nominal five-minute publication intervals.
GOMEMLIMIT=32MiB GOMAXPROCS=1 timeout -k 15 625 "$pkg/pathfinder-bluetooth-session-probe" -seconds 600 -le-seconds 90 -classic-seconds 30 >"$tmp/bt" 2>&1 &
bp=$!
GOMEMLIMIT=32MiB GOMAXPROCS=1 timeout -k 15 625 "$pkg/pathfinder-wifi-probe" -interface "$iface" -passive-scan -seconds 25 -cycles 8 -interval-seconds 60 >"$tmp/wifi" 2>&1 &
wp=$!
br=0; wr=0
wait "$bp" || br=$?
bp=
wait "$wp" || wr=$?
wp=
echo "===== BLUETOOTH ====="
cat "$tmp/bt"
echo "BLUETOOTH_EXIT=$br"
echo "===== WIFI ====="
cat "$tmp/wifi"
echo "WIFI_EXIT=$wr"
echo "===== FINAL ====="
snapshot
systemctl is-active "$sensor" "$sender"
[ "$sensor_pid" = "$(systemctl show -p MainPID --value "$sensor")" ]
[ "$sender_pid" = "$(systemctl show -p MainPID --value "$sender")" ]
iw dev "$iface" link | grep -q '^Connected to '
bluetoothctl show | grep -E 'Powered:|Discoverable:|Pairable:|Discovering:'
bluetoothctl show | grep -q 'Discovering: no'
echo "===== SENSOR QUEUE AND EXCLUSION COUNTERS ====="
journalctl -u "$sensor" --since "@$start" --no-pager -o cat | grep -E '^PATHFINDER_CAPTURE_(QUEUE|SELF_EXCLUSION|WRITES) ' || :
echo "===== SENDER COUNTERS (allowlisted) ====="
journalctl -u "$sender" --since "@$start" --no-pager -o cat | python3 -c '
import json,sys
for line in sys.stdin:
    try:d=json.loads(line)
    except ValueError:continue
    if not isinstance(d,dict) or "lanes" not in d:continue
    out={"observed_at":d.get("observed_at"),"lanes":[]}
    for lane in d["lanes"]:
        out["lanes"].append({k:lane.get(k) for k in ("stream","pending_batches","pending_records","delivery_settled","delivery_records","delivery_failures","handoff_failures")})
    out["containers"]={k:d.get("containers",{}).get(k) for k in ("pending","settled","transfer_failures")}
    print(json.dumps(out))
'
[ "$br" -eq 0 ] && [ "$wr" -eq 0 ]
echo "PATHFINDER_WIRELESS_COEXISTENCE_COMPLETE review_required=true"
