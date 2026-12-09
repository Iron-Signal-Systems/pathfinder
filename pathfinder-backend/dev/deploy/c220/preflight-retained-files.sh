#!/bin/sh
# Read-only checks of provisioned isolated topology. No creation, mount,
# service, peer-authentication configuration or permission mutation.
set -eu
fail(){ echo "PATHFINDER_RETAINED_FILES_PREFLIGHT_FAILED: $*" >&2; exit 1; }
[ "$#" = 5 ] || fail "usage: preflight-retained-files.sh RECEIVER_JAIL SOR_JAIL RECEIVER_READY SOR_B_ROOT SOR_C_ROOT"
receiver=$1; sor=$2; ready=$3; broot=$4; croot=$5
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] || fail "FreeBSD host root required"
for jail in "$receiver" "$sor"; do
 case "$jail" in pathfinder-retained-*) ;; *) fail "dedicated retained jail required";; esac
 case "$jail" in *[!a-zA-Z0-9_-]*) fail "invalid jail";; esac
done
[ "$receiver" != "$sor" ] || fail "separate jails required"
ing=$(jls -j "$receiver" -h path | awk 'NR==2{print $1}')
store=$(jls -j "$sor" -h path | awk 'NR==2{print $1}')
for root in "$ing" "$store"; do
 case "$root" in /fast/jails/roots/pathfinder-retained-*) ;; *) fail "dedicated retained jail root required";; esac
 [ "$(realpath "$root")" = "$root" ] || fail "noncanonical jail root"
done
[ "$ing" != "$store" ] || fail "aliased jails"
case "$ing/" in "$store/"*) fail "nested jail roots";; esac
case "$store/" in "$ing/"*) fail "nested jail roots";; esac
for path in "$ready" "$broot" "$croot"; do
 case "$path" in /var/db/pathfinder-retained/*) ;; *) fail "dedicated retained evidence path required";; esac
 case "$path" in *[!a-zA-Z0-9_./-]*) fail "invalid evidence path";; esac
done
# The cross-jail target paths match the stage example configurations.
ready_view=/mnt/pathfinder-retained-ready
b_view=/mnt/pathfinder-retained-b
c_view=/mnt/pathfinder-retained-c
checkdir(){
 jail=$1; owner=$2; path=$3
 [ "$(jexec "$jail" realpath "$path")" = "$path" ] || fail "unsafe path $jail:$path"
 uid=$(jexec "$jail" id -u "$owner")
 [ "$uid" -gt 0 ] || fail "root identity $owner"
 [ "$(jexec "$jail" stat -f '%u:%Lp' "$path")" = "$uid:750" ] || fail "owner/mode mismatch $jail:$path"
}
checkdir "$receiver" pf_retained_receiver "$ready"
checkdir "$sor" pf_retained_b "$broot"
checkdir "$sor" pf_retained_c "$croot"
checkmount(){
 src=$1; dest=$2
 [ "$(realpath "$src")" = "$src" ] && [ "$(realpath "$dest")" = "$dest" ] || fail "noncanonical mount paths"
 mount -p | awk -v src="$src" -v dst="$dest" '$2==dst{n++; if($1==src && $3=="nullfs" && $4 ~ /(^|,)ro(,|$)/) good++} END{exit !(n==1 && good==1)}' || fail "missing exact read-only nullfs $src -> $dest"
}
checkmount "$ing$ready" "$store$ready_view"
checkmount "$store$broot" "$ing$b_view"
checkmount "$store$croot" "$ing$c_view"
access(){
 jail=$1; user=$2; path=$3; write=$4
 [ "$(jexec "$jail" id -u "$user")" -gt 0 ] || fail "root identity"
 jexec -U "$user" "$jail" /bin/test -r "$path" && jexec -U "$user" "$jail" /bin/test -x "$path" || fail "cannot read $jail:$user:$path"
 if [ "$write" = yes ]; then
  jexec -U "$user" "$jail" /bin/test -w "$path" || fail "owner cannot write $path"
 else
  if jexec -U "$user" "$jail" /bin/test -w "$path"; then fail "unexpected write permission $user:$path"; fi
 fi
}
access "$receiver" pf_retained_receiver "$ready" yes
access "$receiver" pf_retained_receiver "$b_view" no
access "$receiver" pf_retained_receiver "$c_view" no
for side in a b c reclaim; do
 user=pf_retained_$side
 access "$sor" "$user" "$ready_view" no
 bw=no; cw=no; [ "$side" != b ] || bw=yes; [ "$side" != c ] || cw=yes
 access "$sor" "$user" "$broot" "$bw"
 access "$sor" "$user" "$croot" "$cw"
 state="/var/db/pathfinder-retained/$side"
 uid=$(jexec "$sor" id -u "$user")
 [ "$(jexec "$sor" realpath "$state")" = "$state" ] && [ "$(jexec "$sor" stat -f '%u:%Lp' "$state")" = "$uid:700" ] || fail "private state mismatch $side"
 for other in a b c reclaim; do
  [ "$other" != "$side" ] || continue
  if jexec -U "$user" "$sor" /bin/test -x "/var/db/pathfinder-retained/$other"; then fail "state isolation failure"; fi
 done
done
# No retained evidence or state mount is required by the maintenance role.
[ "$(jexec "$sor" id -u pf_retained_maintenance)" -gt 0 ] || fail "maintenance identity"
echo "PATHFINDER_RETAINED_FILES_PREFLIGHT_PASS writes=0 activation=false"
