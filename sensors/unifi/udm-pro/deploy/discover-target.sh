#!/bin/sh
# Read-only target discovery. No capture, network requests, writes or service changes.
set -eu
[ "$#" -eq 0 ] || { printf '%s\n' 'usage: sh discover-target.sh' >&2; exit 2; }
blocked=0
block(){ printf 'BLOCKER: %s\n' "$*"; blocked=1; }
section(){ printf '\n===== %s =====\n' "$1"; }
section PLATFORM
printf 'kernel=%s architecture=%s hostname=%s uid=%s\n' "$(uname -s)" "$(uname -m)" "$(hostname)" "$(id -u)"
[ "$(uname -s)" = Linux ] || block 'Linux required'
[ "$(uname -m)" = aarch64 ] || block 'ARM64 required'
[ "$(id -u)" = 0 ] || block 'root required for complete target discovery'
pid1=$(cat /proc/1/comm 2>/dev/null || :)
printf 'pid1=%s\n' "$pid1"
[ "$pid1" = systemd ] || block 'systemd PID 1 required'
for cmd in systemctl systemd-analyze sha256sum flock stat readlink cmp install mktemp findmnt ln awk wc tr grep sync; do
 command -v "$cmd" >/dev/null 2>&1 || block "required utility absent: $cmd"
done
if command -v systemctl >/dev/null 2>&1; then systemctl --version | head -n 1 || :; fi
section STORAGE
if [ ! -d /data ] || [ -L /data ]; then
 block '/data missing or symbolic link'
elif ! command -v findmnt >/dev/null 2>&1; then
 block 'cannot resolve data mount'
else
 mount_target=$(findmnt -n -o TARGET -T /data 2>/dev/null || :)
 mount_type=$(findmnt -n -o FSTYPE -T /data 2>/dev/null || :)
 mount_options=$(findmnt -n -o OPTIONS -T /data 2>/dev/null || :)
 printf 'data_mount=%s filesystem=%s\n' "$mount_target" "$mount_type"
 [ -n "$mount_target" ] && [ "$mount_target" != / ] || block 'dedicated data mount not confirmed'
 case ",$mount_options," in *,rw,*) printf 'mount_writable_option=true\n';; *) block 'read-write mount option not confirmed';; esac
 df -Pk /data || block 'cannot read available data capacity'
 printf '%s\n' 'hard_link_support=UNVERIFIED (requires approved write test)' 'reboot_persistence=UNVERIFIED'
fi
section MANAGED_PATHS
root=/data/pathfinder-managed
for path in "$root" "$root/bin" "$root/config" "$root/pki" "$root/pki-state" "$root/custody" "$root/custody/active" "$root/custody/release"; do
 if [ -e "$path" ] || [ -L "$path" ]; then
  if [ ! -d "$path" ] || [ -L "$path" ] || [ "$(readlink -f "$path" 2>/dev/null || :)" != "$path" ]; then
   block "unsafe existing path: $path"; continue
  fi
  owner_mode=$(stat -c '%u:%a' "$path" 2>/dev/null || :)
  printf '%s owner_mode=%s\n' "$path" "$owner_mode"
  [ "$owner_mode" = 0:700 ] || block "existing path is not root-owned mode 0700: $path"
  if command -v findmnt >/dev/null 2>&1; then
   target=$(findmnt -n -o TARGET -T "$path" 2>/dev/null || :)
   [ -n "$target" ] && [ "$target" = "${mount_target:-}" ] || block "managed path mount differs: $path"
  fi
 else printf '%s absent\n' "$path"; fi
done
section INTERFACES
for path in /sys/class/net/*; do
 [ -e "$path" ] || continue
 name=${path##*/}
 state=$(cat "$path/operstate" 2>/dev/null || printf unknown)
 mtu=$(cat "$path/mtu" 2>/dev/null || printf unknown)
 printf '%s state=%s mtu=%s\n' "$name" "$state" "$mtu"
done
printf '%s\n' 'interface_scope=OPERATOR_CONFIRMATION_REQUIRED'
section EXISTING_SERVICES
if [ "$pid1" = systemd ] && command -v systemctl >/dev/null 2>&1; then
 units=$(systemctl list-unit-files --type=service --no-legend --no-pager 2>/dev/null) || { units=''; block 'cannot enumerate service registrations'; }
 printf '%s\n' "$units" | awk 'tolower($1) ~ /pathfinder/ {print $1, $2}'
 for unit in pathfinder-managed-sensor.service pathfinder-managed-sender.service; do
  state=$(systemctl show -p LoadState --value "$unit" 2>/dev/null || :)
  printf '%s load_state=%s\n' "$unit" "$state"
  [ "$state" = not-found ] || block "managed unit absent state not confirmed: $unit"
 done
fi
section EXISTING_PROCESSES
# Only executable name/path, not command lines or environment variables.
# This is advisory; renamed binaries or wrappers may not be detected.
for proc in /proc/[0-9]*; do
 [ -d "$proc" ] || continue
 comm=$(cat "$proc/comm" 2>/dev/null || :)
 exe=$(readlink "$proc/exe" 2>/dev/null || :)
 case "$comm:$exe" in
  *pathfinder*|*Pathfinder*) printf 'pid=%s comm=%s executable=%s\n' "${proc##*/}" "$comm" "$exe";;
 esac
done
section LEASE_PATH_CANDIDATES
# Paths only, no lease contents or client information. Not an exhaustive search.
for path in /var/lib/misc/dnsmasq.leases /var/lib/dnsmasq/dnsmasq.leases /run/dnsmasq/dnsmasq.leases /var/run/dnsmasq.leases /run/dnsmasq*.leases /run/dnsmasq/*.leases /data/udapi-config/dnsmasq*.leases; do
 [ -f "$path" ] && printf '%s\n' "$path"
done
section RESULT
printf '%s\n' 'capture_scope=UNVERIFIED' 'pki_and_receiver=UNVERIFIED' 'legacy_shutdown=NOT_PERFORMED'
if [ "$blocked" -ne 0 ]; then
 printf '%s\n' 'PATHFINDER_TARGET_DISCOVERY_BLOCKED mutation=false activation=false'
 exit 1
fi
printf '%s\n' 'PATHFINDER_TARGET_DISCOVERY_PASS read_only=true staging_authorized=false activation=false'
