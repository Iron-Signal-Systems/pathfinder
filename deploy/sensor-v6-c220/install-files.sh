#!/bin/sh
# Stage only on the known C220. No mount, DB, config, or service mutations.
set -eu
umask 022
fail(){ echo "PATHFINDER_V6_INSTALL_FAILED: $*" >&2; exit 1; }
[ "$#" = 3 ] || fail "usage: install-files.sh PACKAGE EXACT_SHA TRUSTED_MANIFEST_SHA256"
pkg=$1; sha=$2; digest=$3
[ "$(id -u)" = 0 ] && [ "$(uname -s)" = FreeBSD ] && [ "$(hostname -s)" = c220 ] || fail "C220 root required"
# The invoked installer must itself be obtained from trusted source.
sh "$pkg/verify-package.sh" "$pkg" "$sha" "$digest"
ing=/fast/jails/roots/pathfinder-receiver
sor=/fast/jails/roots/pathfinder-sor
[ "$(jls -j pathfinder-receiver path)" = "$ing" ] && [ "$(jls -j pathfinder-sor path)" = "$sor" ] || fail "unexpected jail roots"
runtime=/usr/local/libexec/pathfinder-v6-$sha
for root in "$ing" "$sor"; do
 [ ! -e "$root$runtime" ] && [ ! -L "$root$runtime" ] || fail "runtime exists; reconcile, never overwrite"
done
for entry in "$ing:receiver" "$sor:a" "$sor:b"; do
 root=${entry%:*}; side=${entry##*:}
 dest="$root/usr/local/etc/rc.d/pathfinder_v6_$side"
 [ ! -e "$dest" ] && [ ! -L "$dest" ] || fail "service already installed: $dest"
done
printf 'Install immutable binaries and new disabled rc.d scripts only. Type STAGE_PATHFINDER_V6: '
IFS= read -r answer
[ "$answer" = STAGE_PATHFINDER_V6 ] || fail "approval absent"
# Minimal jails may not have a local rc.d directory yet.
for root in "$ing" "$sor"; do
 dir="$root/usr/local/etc/rc.d"
 [ ! -L "$dir" ] || fail "unsafe rc.d directory"
 if [ ! -e "$dir" ]; then
  install -d -o root -g wheel -m 0755 "$dir"
 fi
 [ -d "$dir" ] && [ "$(stat -f '%u:%g:%Lp' "$dir")" = "0:0:755" ] || fail "unsafe rc.d directory permissions"
done
for root in "$ing" "$sor"; do
 mkdir -m 0755 "$root$runtime"
done
install -o root -g wheel -m 0555 "$pkg/bin/sensor-receiver" "$ing$runtime/sensor-receiver"
install -o root -g wheel -m 0555 "$pkg/bin/sensor-c1-live" "$sor$runtime/sensor-c1-live"
[ "$(sha256 -q "$ing$runtime/sensor-receiver")" = "$(sha256 -q "$pkg/bin/sensor-receiver")" ] || fail "receiver copy differs"
[ "$(sha256 -q "$sor$runtime/sensor-c1-live")" = "$(sha256 -q "$pkg/bin/sensor-c1-live")" ] || fail "C1 copy differs"
for entry in "$ing:receiver" "$sor:a" "$sor:b"; do
 root=${entry%:*}; side=${entry##*:}
 name=pathfinder_v6_$side
 # Hard-link a verified temporary file into place, without overwriting.
 tmp=$(mktemp "$root/usr/local/etc/rc.d/.v6.XXXXXXXX")
 install -o root -g wheel -m 0555 "$pkg/rc.d/$name" "$tmp"
 if ! ln "$tmp" "$root/usr/local/etc/rc.d/$name"; then rm -f "$tmp"; fail "service publication failed"; fi
 rm -f "$tmp"
done
echo "PATHFINDER_V6_FILES_STAGED runtime=$runtime services_started=0 database_writes=0"
