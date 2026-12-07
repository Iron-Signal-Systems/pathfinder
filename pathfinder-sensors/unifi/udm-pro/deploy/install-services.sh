#!/bin/sh
# Fresh registration only. Never stop, replace or delete a legacy service.
# All evidence, configs, binaries and PKI state survive rollback.
set -eu
umask 077
fail(){ printf '%s\n' "PATHFINDER_INSTALL_FAILED: $*" >&2; exit 1; }
[ "$#" -eq 3 ] || fail "usage: sh install-services.sh plan|probe|register|activate|rollback PACKAGE EXPECTED_SHA256SUMS_DIGEST"
action=$1
package=$2
expected=$3
case "$action" in plan|probe|register|activate|rollback) ;; *) fail "invalid action";; esac
case "$expected" in *[!0-9a-f]*) fail "invalid digest";; esac
[ "${#expected}" -eq 64 ] || fail "invalid digest length"
[ "$(id -u)" -eq 0 ] || fail "root required"
[ "$(uname -s)" = Linux ] && [ "$(uname -m)" = aarch64 ] || fail "Linux ARM64 target required"
for cmd in systemctl systemd-analyze sha256sum flock stat readlink cmp install mktemp findmnt ln awk wc tr grep sync; do
 command -v "$cmd" >/dev/null || fail "missing $cmd"
done
[ "$(cat /proc/1/comm)" = systemd ] || fail "systemd is not PID 1"
root=/data/pathfinder-managed
unitdir=/etc/systemd/system
sensor=pathfinder-managed-sensor.service
sender=pathfinder-managed-sender.service
private_dir(){
 [ -d "$1" ] && [ ! -L "$1" ] && [ "$(readlink -f "$1")" = "$1" ] &&
 [ "$(stat -c '%u:%a' "$1")" = 0:700 ] || fail "unsafe private directory $1"
}
regular(){
 [ -f "$1" ] && [ ! -L "$1" ] && [ "$(readlink -f "$1")" = "$1" ] || fail "unsafe file $1"
}
private_file(){
 regular "$1"
 [ "$(stat -c '%u:%a' "$1")" = 0:600 ] || fail "unsafe private file $1"
}
private_dir "$package"
regular "$package/SHA256SUMS"
actual=$(sha256sum "$package/SHA256SUMS")
[ "${actual%% *}" = "$expected" ] || fail "manifest digest mismatch"
# Exact manifest membership; never interpret arbitrary paths from manifest.
members='BUILD-INFO INSTALL.md install-services.sh discover-target.sh bin/pathfinder-sensor bin/pathfinder-sender config/producer.example.json config/sender.example.json units/pathfinder-managed-sensor.service units/pathfinder-managed-sender.service'
for member in $members; do regular "$package/$member"; done
count=$(wc -l < "$package/SHA256SUMS" | tr -d ' ')
[ "$count" = 10 ] || fail "unexpected manifest membership"
for member in $members; do
 [ "$(awk -v p="$member" '$2==p && length($1)==64 && $1 !~ /[^0-9a-f]/ {n++} END{print n+0}' "$package/SHA256SUMS")" = 1 ] || fail "manifest member mismatch: $member"
done
(cd "$package"; sha256sum -c --strict SHA256SUMS) || fail "package verification failed"
grep -Fx 'TARGET=linux/arm64' "$package/BUILD-INFO" >/dev/null || fail "wrong package target"
# Require prior operator-controlled staging. No adoption of unknown data.
for d in "$root" "$root/bin" "$root/config" "$root/pki" "$root/pki-state" "$root/custody"; do private_dir "$d"; done
mount_target=$(findmnt -n -o TARGET -T "$root") || fail "cannot resolve custody mount"
[ -n "$mount_target" ] && [ "$mount_target" != / ] || fail "dedicated persistent data mount required; verify target storage"
[ "$(findmnt -n -o TARGET -T "$root/custody")" = "$mount_target" ] || fail "custody must use the approved data mount"
for binary in pathfinder-sensor pathfinder-sender; do
 regular "$root/bin/$binary"
 [ "$(stat -c '%u:%a' "$root/bin/$binary")" = 0:700 ] || fail "unsafe installed binary permissions"
 cmp -s "$root/bin/$binary" "$package/bin/$binary" || fail "installed binary differs: $binary"
done
private_file "$root/config/producer.json"
private_file "$root/config/sender.json"
# Serialize mutations without creating a lock file inside evidence custody.
# flock a stable directory inode; the lock disappears on process exit.
exec 9<"$root"
flock -n -x 9 || fail "another managed installer is active"
unit_exact(){
 regular "$unitdir/$1"
 [ "$(stat -c '%u:%a' "$unitdir/$1")" = 0:644 ] || fail "unit ownership/mode differs: $1"
 cmp -s "$unitdir/$1" "$package/units/$1" || fail "unit differs: $1"
 [ "$(systemctl show -p FragmentPath --value "$1")" = "$unitdir/$1" ] || fail "unit fragment not authoritative: $1"
 [ -z "$(systemctl show -p DropInPaths --value "$1")" ] || fail "unexpected unit overrides: $1"
}
absent(){
 [ ! -e "$unitdir/$1" ] && [ ! -L "$unitdir/$1" ] || fail "unit exists: $1"
 [ "$(systemctl show -p LoadState --value "$1")" = not-found ] || fail "existing unit registration: $1"
}
inactive(){
 state=$(systemctl show -p ActiveState --value "$1")
 case "$state" in inactive|failed) ;; *) fail "unit not stopped: $1 ($state)";; esac
 [ "$(systemctl show -p MainPID --value "$1")" = 0 ] || fail "unit still has main process: $1"
}
preflight(){
 "$root/bin/pathfinder-sensor" observe-managed --config "$root/config/producer.json" --expected-root "$root/custody" --check-config --candidate-local-only
 "$root/bin/pathfinder-sender" --config "$root/config/sender.json" --producer-config "$root/config/producer.json" --expected-root "$root/custody" --check-config --enable-v7-bulk
 systemd-analyze verify "$package/units/$sensor" "$package/units/$sender"
}
disabled(){
 state=$(systemctl is-enabled "$1" 2>/dev/null || :)
 [ "$state" = disabled ] || fail "unit is not disabled: $1 ($state)"
}
approve(){
 printf '%s\n' "Approval required: $1" "Type $1 to continue:" >&2
 IFS= read -r answer </dev/tty || fail "interactive approval required"
 [ "$answer" = "$1" ] || fail "approval declined"
}
# Use only a private temporary sibling of custody on the same mount.
# Never create a producer identity, write evidence or alter existing files.
probe_storage(){
 probe=$(mktemp -d "$root/.storage-probe.XXXXXXXX") || fail "cannot create isolated storage probe"
 cleanup_probe(){
  rc=$?
  trap - EXIT HUP INT TERM
  # Remove only the known probe-owned files, never recursively delete.
  rm -f -- "$probe/active/source" "$probe/release/published" || rc=1
  rmdir -- "$probe/active" "$probe/release" "$probe" || rc=1
  exit "$rc"
 }
 trap cleanup_probe EXIT
 trap 'exit 1' HUP INT TERM
 mkdir "$probe/active" "$probe/release"
 printf '%s\n' 'PATHFINDER_ISOLATED_STORAGE_PROBE' > "$probe/active/source"
 sync "$probe/active/source" || fail "file synchronization failed"
 sync "$probe/active" || fail "active directory synchronization failed"
 ln -T "$probe/active/source" "$probe/release/published" || fail "hard-link publication failed"
 sync "$probe/release" || fail "release directory synchronization failed"
 [ "$(stat -c '%d:%i' "$probe/active/source")" = "$(stat -c '%d:%i' "$probe/release/published")" ] || fail "publication does not share an inode"
 [ "$(stat -c '%h' "$probe/release/published")" = 2 ] || fail "unexpected link count"
 cmp -s "$probe/active/source" "$probe/release/published" || fail "published bytes differ"
 rm -- "$probe/active/source"
 sync "$probe/active" || fail "source unlink synchronization failed"
 [ "$(stat -c '%h' "$probe/release/published")" = 1 ] || fail "published reference not retained"
 [ "$(cat "$probe/release/published")" = PATHFINDER_ISOLATED_STORAGE_PROBE ] || fail "published content changed"
 rm -- "$probe/release/published"
 rmdir -- "$probe/active" "$probe/release" "$probe"
 sync "$root" || fail "probe cleanup synchronization failed"
 trap - EXIT HUP INT TERM
 printf '%s\n' "PATHFINDER_STORAGE_PROBE_PASS same_inode=true source_unlink=true sync=true acceptance=false activation=false"
}
case "$action" in
 probe)
  absent "$sensor"; absent "$sender"; preflight
  approve PROBE_PATHFINDER_STORAGE
  absent "$sensor"; absent "$sender"
  probe_storage
  ;;
 plan)
  absent "$sensor"; absent "$sender"; preflight
  printf '%s\n' "PATHFINDER_INSTALL_PLAN_PASS registration=false activation=false"
  ;;
 register)
  absent "$sensor"; absent "$sender"; preflight
  approve REGISTER_PATHFINDER_SERVICES
  absent "$sensor"; absent "$sender"
  created_sensor=0; created_sender=0; tmp=''
  cleanup(){
   rc=$?
   trap - EXIT HUP INT TERM
   [ -z "$tmp" ] || rm -f -- "$tmp"
   if [ "$rc" -ne 0 ]; then
    if [ "$created_sender" = 1 ] && cmp -s "$unitdir/$sender" "$package/units/$sender"; then rm -f -- "$unitdir/$sender"; fi
    if [ "$created_sensor" = 1 ] && cmp -s "$unitdir/$sensor" "$package/units/$sensor"; then rm -f -- "$unitdir/$sensor"; fi
    systemctl daemon-reload || :
   fi
   exit "$rc"
  }
  trap cleanup EXIT
  trap 'exit 1' HUP INT TERM
  for unit in "$sensor" "$sender"; do
   tmp=$(mktemp "$unitdir/.pathfinder-unit.XXXXXXXX")
   install -o root -g root -m 0644 "$package/units/$unit" "$tmp"
   # Hard-link publication refuses to overwrite even after preflight.
   ln -T "$tmp" "$unitdir/$unit"
   if [ "$unit" = "$sensor" ]; then created_sensor=1; else created_sender=1; fi
   rm -f -- "$tmp"; tmp=''
  done
  systemctl daemon-reload
  unit_exact "$sensor"; unit_exact "$sender"
  inactive "$sensor"; inactive "$sender"; disabled "$sensor"; disabled "$sender"
  printf '%s\n' "PATHFINDER_REGISTRATION_PASS activation=false enabled=false"
  ;;
 activate)
  unit_exact "$sensor"; unit_exact "$sender"
  inactive "$sensor"; inactive "$sender"; disabled "$sensor"; disabled "$sender"; preflight
  printf '%s\n' "Operator must independently verify legacy collector stopped and observation scope is not duplicated." >&2
  approve ACTIVATE_ISOLATED_PATHFINDER_TEST
  unit_exact "$sensor"; unit_exact "$sender"; inactive "$sensor"; inactive "$sender"; disabled "$sensor"; disabled "$sender"
  # Never enable at boot here. Failure stops only the two verified units.
  systemctl start "$sensor" || { systemctl stop "$sensor"; fail "sensor start failed"; }
  if ! systemctl start "$sender"; then
   systemctl stop "$sender" "$sensor"
   fail "sender start failed; managed custody retained"
  fi
  systemctl is-active --quiet "$sensor" && systemctl is-active --quiet "$sender" || {
   systemctl stop "$sender" "$sensor"; fail "service process not active"
  }
  printf '%s\n' "PATHFINDER_ACTIVATION_PROCESS_PASS acceptance=false enabled=false"
  ;;
 rollback)
  unit_exact "$sensor"; unit_exact "$sender"
  approve ROLLBACK_PATHFINDER_SERVICES
  unit_exact "$sensor"; unit_exact "$sender"
  systemctl stop "$sender" "$sensor"
  inactive "$sender"; inactive "$sensor"
  # Disable only these exact verified managed units, never legacy units.
  systemctl disable "$sender" "$sensor"
  unit_exact "$sender"; unit_exact "$sensor"
  rm -- "$unitdir/$sender" "$unitdir/$sensor"
  systemctl daemon-reload
  absent "$sender"; absent "$sensor"
  printf '%s\n' "PATHFINDER_ROLLBACK_PASS custody_retained=true legacy_unchanged=true"
  ;;
esac
