#!/bin/sh
# Bounded native probe test. No raw radio identifiers in output.
# Requires an explicitly authorized active discovery test on this lab host.
set -eu
[ "$#" -eq 1 ] || { echo "usage: sh test-bluetooth-probe.sh /absolute/path/to/probe" >&2; exit 2; }
probe=$1
case "$probe" in /*) ;; *) exit 2;; esac
[ -x "$probe" ] && [ "$(id -u)" -eq 0 ]
for x in bluetoothctl timeout systemctl mktemp; do command -v "$x" >/dev/null; done
umask 077
tmp=$(mktemp -d)
pid=
cleanup(){
 if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || :; wait "$pid" 2>/dev/null || :; fi
 rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
systemctl is-active pathfinder-pi-v7-sensor pathfinder-pi-v7-sender
"$probe" -seconds 90 -controller 0 >"$tmp/probe" 2>&1 &
pid=$!
i=0
while ! grep -q '^PATHFINDER_BLUETOOTH_PROBE_READY$' "$tmp/probe"; do
 if ! kill -0 "$pid" 2>/dev/null || [ "$i" -ge 10 ]; then cat "$tmp/probe"; exit 1; fi
 i=$((i+1))
 sleep 1
done
echo "===== BLE DISCOVERY (30 seconds) ====="
rc=0
timeout 35 bluetoothctl --timeout 30 scan le >/dev/null 2>&1 || rc=$?
echo "BLE_EXIT=$rc"
[ "$rc" -eq 0 ] || exit 1
echo "===== CLASSIC DISCOVERY (30 seconds) ====="
rc=0
timeout 35 bluetoothctl --timeout 30 scan bredr >/dev/null 2>&1 || rc=$?
echo "CLASSIC_EXIT=$rc"
[ "$rc" -eq 0 ] || exit 1
rc=0
wait "$pid" || rc=$?
pid=
cat "$tmp/probe"
systemctl is-active pathfinder-pi-v7-sensor pathfinder-pi-v7-sender
bluetoothctl show | grep -E 'Powered:|Discoverable:|Pairable:|Discovering:'
[ "$rc" -eq 0 ]
echo "PATHFINDER_BLUETOOTH_NATIVE_TEST_COMPLETE review_counts=true"
