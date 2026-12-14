#!/bin/sh
# Additive file staging only. No service, configuration, or database writes.
set -eu
umask 022
fail(){ echo "PATHFINDER_WIRELESS_STAGE_FAILED: $*" >&2; exit 1; }
[ "$#" = 3 ] || fail "usage: stage-wireless-files.sh PACKAGE EXACT_SHA TRUSTED_MANIFEST_SHA256"
pkg=$1; source=$2; digest=$3
[ "$(id -u)" = 0 ] && [ "$(uname -s)" = FreeBSD ] && [ "$(hostname -s)" = c220 ] || fail "C220 root required"
# Invoke a trusted copy of this script; the manifest authenticates all
# package bytes. Refuse symlinks and non-root-writable staging inputs.
case "$pkg" in /*) ;; *) fail "absolute package required";; esac
[ "$(realpath "$pkg")" = "$pkg" ] || fail "noncanonical package"
# Do not execute a verifier taken from an unverified manifest. Use the
# sibling verifier from the trusted checkout where this script was invoked.
trusted=$(dirname "$(realpath "$0")")
sh "$trusted/verify-wireless-package.sh" "$pkg" "$source" "$digest"
for file in "$pkg" "$pkg/bin" "$pkg/sql" "$pkg/SHA256SUMS" "$pkg/bin/"* "$pkg/sql/"* "$pkg/BUILD-INFO" "$pkg/WIRELESS-UPGRADE.md" "$pkg/verify-wireless-package.sh" "$pkg/stage-wireless-files.sh"; do
 [ ! -L "$file" ] || fail "symlink $file"
 [ "$(stat -f %u "$file")" = 0 ] || fail "non-root owner $file"
 mode=$(stat -f %Lp "$file")
 [ "$((0$mode & 022))" = 0 ] || fail "writable by group/other $file"
done
ing=/fast/jails/roots/pathfinder-receiver
sor=/fast/jails/roots/pathfinder-sor
[ "$(jls -j pathfinder-receiver path)" = "$ing" ] && [ "$(jls -j pathfinder-sor path)" = "$sor" ] || fail "unexpected jail roots"
runtime=/usr/local/libexec/pathfinder-v6-$source
for root in "$ing" "$sor"; do
 [ "$(realpath "$root/usr/local/libexec")" = "$root/usr/local/libexec" ] || fail "unsafe runtime parent"
 [ "$(stat -f '%u:%g:%Lp' "$root/usr/local/libexec")" = "0:0:755" ] || fail "unsafe runtime parent permissions"
 [ ! -e "$root$runtime" ] && [ ! -L "$root$runtime" ] || fail "runtime exists; reconcile, never overwrite"
done
mkdir -m 0755 "$ing$runtime" "$sor$runtime"
install -o root -g wheel -m 0555 "$pkg/bin/sensor-receiver" "$ing$runtime/sensor-receiver"
install -o root -g wheel -m 0555 "$pkg/bin/sensor-c1-live" "$sor$runtime/sensor-c1-live"
install -o root -g wheel -m 0555 "$pkg/bin/sensor-retention" "$sor$runtime/sensor-retention"
for entry in "$ing:sensor-receiver" "$sor:sensor-c1-live" "$sor:sensor-retention"; do
 root=${entry%:*}; name=${entry##*:}
 [ "$(sha256 -q "$root$runtime/$name")" = "$(sha256 -q "$pkg/bin/$name")" ] || fail "staged hash mismatch $name"
done
echo "PATHFINDER_WIRELESS_FILES_STAGED runtime=$runtime services_started=0 database_writes=0"
