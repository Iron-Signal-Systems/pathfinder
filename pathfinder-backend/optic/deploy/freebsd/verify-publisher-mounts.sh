#!/bin/sh
# Read-only host preflight. All paths are actual host-visible paths.
set -eu
fail(){ echo "OPTIC_PUBLISHER_MOUNT_FAILED: $*" >&2; exit 1; }
[ "$#" = 6 ] || fail "usage: verify-publisher-mounts.sh RETIRED_SOURCE PUBLISHER_RETIRED PENDING_SOURCE OPTIC_PENDING ACK_SOURCE PUBLISHER_ACK"
[ "$(uname -s)" = FreeBSD ] && [ "$(sysctl -n security.jail.jailed)" = 0 ] && [ "$(id -u)" = 0 ] || fail "FreeBSD host root required"
for p in "$@"; do
 case "$p" in /*) ;; *) fail "absolute path required";; esac
 case "$p" in /|*[!A-Za-z0-9_./-]*) fail "invalid mount path";; esac
 [ -d "$p" ] && [ ! -L "$p" ] && [ "$(realpath "$p")" = "$p" ] || fail "noncanonical mount root"
done
# All roots must be distinct and must not contain one another.
for a in "$@"; do
 n=0
 for b in "$@"; do
  [ "$a" = "$b" ] && n=$((n+1))
  case "$a" in "$b"/*) fail "nested custody roots";; esac
 done
 [ "$n" = 1 ] || fail "duplicate custody root"
done
[ "${1##*/}" = retired ] && [ "${2##*/}" = retired ] || fail "receiver retired custody required"
mounts=$(mount -p) || fail "mount inventory unavailable"
verify(){
 printf '%s\n' "$mounts" | awk -v src="$1" -v dst="$2" '
 $2==dst {n++; if($1==src && $3=="nullfs"){split($4,o,","); for(i in o){if(o[i]=="ro")ro=1;if(o[i]=="rw")rw=1} if(ro&&!rw)ok=1}}
 END{exit !(n==1&&ok==1)}' || fail "expected exact read-only nullfs mapping $1 -> $2"
 # Reject nested mounts on either side: they can escape the declared tree.
 printf '%s\n' "$mounts" | awk -v src="$1/" -v dst="$2/" '
 index($2,src)==1||index($2,dst)==1{bad=1} END{exit bad}' || fail "nested custody mount"
 echo "OPTIC_PUBLISHER_MOUNT_PASS source=$1 destination=$2"
}
verify "$1" "$2"
verify "$3" "$4"
verify "$5" "$6"
echo "OPTIC_PUBLISHER_MOUNTS_PASS activation=false"
