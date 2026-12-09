#!/bin/sh
# Additive staging only in expressly named isolated jails. No DB, config,
# mount, ownership of existing files, service enablement or activation.
set -eu
umask 022
fail(){ echo "PATHFINDER_RETAINED_STAGE_FAILED: $*" >&2; exit 1; }
[ "$#" = 6 ] || fail "usage: stage-retained-files.sh PACKAGE SOURCE_SHA TRUSTED_MANIFEST_SHA256 RECEIVER_JAIL SOR_JAIL I_APPROVE_ISOLATED_RETAINED_FILE_STAGING"
pkg=$1; source=$2; digest=$3; receiver=$4; sor=$5
[ "$6" = I_APPROVE_ISOLATED_RETAINED_FILE_STAGING ] || fail "explicit approval required"
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] || fail "FreeBSD host root required"
for jail in "$receiver" "$sor"; do
 case "$jail" in pathfinder-retained-*) ;; *) fail "dedicated retained jail name required";; esac
 case "$jail" in *[!a-zA-Z0-9_-]*) fail "invalid jail name";; esac
done
[ "$receiver" != "$sor" ] || fail "separate jail identities required"
trusted=$(dirname "$(realpath "$0")")
sh "$trusted/verify-retained-package.sh" "$pkg" "$source" "$digest"
# Require trusted ownership of the entire canonical package ancestry.
checkroot(){
 [ ! -L "$1" ] && [ "$(stat -f %u "$1")" = 0 ] || fail "unsafe owner or symlink $1"
 mode=$(stat -f %Lp "$1")
 [ "$((0$mode & 022))" = 0 ] || fail "unsafe write permissions $1"
}
parent=$pkg
while :; do checkroot "$parent"; [ "$parent" != / ] || break; parent=$(dirname "$parent"); done
find "$pkg" -print | while IFS= read -r entry; do checkroot "$entry"; done
ing=$(jls -j "$receiver" -h path | awk 'NR==2{print $1}')
store=$(jls -j "$sor" -h path | awk 'NR==2{print $1}')
# Explicitly prohibit legacy roots even under renamed jail identities.
for root in "$ing" "$store"; do
 case "$root" in /fast/jails/roots/pathfinder-retained-*) ;; *) fail "dedicated retained jail root required";; esac
 case "$root" in *[!a-zA-Z0-9_./-]*) fail "invalid jail root";; esac
 [ "$(realpath "$root")" = "$root" ] || fail "noncanonical jail root"
 for parent in "$root" "$root/usr" "$root/usr/local" "$root/usr/local/libexec" "$root/usr/local/etc" "$root/usr/local/etc/rc.d"; do
  [ -d "$parent" ] && [ "$(realpath "$parent")" = "$parent" ] || fail "unsafe jail parent $parent"
  checkroot "$parent"
 done
done
[ "$ing" != "$store" ] || fail "aliased jail roots"
case "$ing/" in "$store/"*) fail "nested jail roots";; esac
case "$store/" in "$ing/"*) fail "nested jail roots";; esac
runtime="/usr/local/libexec/pathfinder-retained-$source"
# All destinations must be absent before creating anything.
for root in "$ing" "$store"; do
 [ ! -e "$root$runtime" ] && [ ! -L "$root$runtime" ] || fail "runtime already exists: reconcile, never overwrite"
done
for side in receiver a b c reclaim maintenance; do
 root=$store; [ "$side" != receiver ] || root=$ing
 target="$root/usr/local/etc/rc.d/pathfinder_retained_$side"
 [ ! -e "$target" ] && [ ! -L "$target" ] || fail "existing service definition $target"
 # Even an absent script must not have a pre-existing enable override.
 [ "$(jexec "$( [ "$side" = receiver ] && printf %s "$receiver" || printf %s "$sor" )" sysrc -n "pathfinder_retained_${side}_enable" 2>/dev/null || true)" != YES ] || fail "service already enabled $side"
done
mkdir -m 0755 "$ing$runtime" "$store$runtime"
install -o root -g wheel -m 0555 "$pkg/bin/sensor-receiver" "$ing$runtime/sensor-receiver"
for name in sensor-retained-stage sensor-retained-maintenance; do install -o root -g wheel -m 0555 "$pkg/bin/$name" "$store$runtime/$name"; done
for side in receiver a b c reclaim maintenance; do
 root=$store; [ "$side" != receiver ] || root=$ing
 name="pathfinder_retained_$side"
 install -o root -g wheel -m 0555 "$pkg/rc.d/$name" "$root/usr/local/etc/rc.d/$name"
 [ "$(sha256 -q "$pkg/rc.d/$name")" = "$(sha256 -q "$root/usr/local/etc/rc.d/$name")" ] || fail "staged service digest mismatch"
done
for name in sensor-receiver sensor-retained-stage sensor-retained-maintenance; do
 root=$store; [ "$name" != sensor-receiver ] || root=$ing
 [ "$(sha256 -q "$pkg/bin/$name")" = "$(sha256 -q "$root$runtime/$name")" ] || fail "staged executable digest mismatch"
done
echo "PATHFINDER_RETAINED_FILES_STAGED runtime=$runtime services_started=0 database_writes=0"
