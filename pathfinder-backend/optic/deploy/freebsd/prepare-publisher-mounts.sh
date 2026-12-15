#!/bin/sh
# Emit owner-reviewed persistent jail fstab fragments, never mount or edit
# existing jail configuration. Arguments are host-visible absolute roots.
set -eu
umask 077
fail(){ echo "OPTIC_PUBLISHER_MOUNT_PLAN_FAILED: $*" >&2; exit 1; }
[ "$#" = 7 ] || fail "usage: prepare-publisher-mounts.sh NEW_OUTPUT_DIR RETIRED_SOURCE PUBLISHER_RETIRED PENDING_SOURCE OPTIC_PENDING ACK_SOURCE PUBLISHER_ACK"
out=$1; shift
[ "$(uname -s)" = FreeBSD ] && [ "$(sysctl -n security.jail.jailed)" = 0 ] && [ "$(id -u)" = 0 ] || fail "FreeBSD host root required"
case "$out" in /*) ;; *) fail "absolute output required";; esac
case "$out" in /|*[!A-Za-z0-9_./-]*) fail "invalid output path";; esac
parent=$(dirname "$out")
[ "$(realpath "$parent")/$(basename "$out")" = "$out" ] || fail "noncanonical output path"
[ ! -e "$out" ] && [ ! -L "$out" ] || fail "output exists"
for p in "$@"; do
 case "$p" in /*) ;; *) fail "absolute mount path required";; esac
 case "$p" in /|*[!A-Za-z0-9_./-]*) fail "invalid mount path";; esac
 [ -d "$p" ] && [ ! -L "$p" ] && [ "$(realpath "$p")" = "$p" ] || fail "noncanonical mount root"
 case "$out" in "$p"|"$p"/*) fail "output overlaps custody";; esac
 case "$p" in "$out"/*) fail "output overlaps custody";; esac
done
for a in "$@"; do
 n=0
 for b in "$@"; do
  [ "$a" = "$b" ] && n=$((n+1))
  case "$a" in "$b"/*) fail "nested custody roots";; esac
 done
 [ "$n" = 1 ] || fail "duplicate custody root"
done
[ "${1##*/}" = retired ] && [ "${2##*/}" = retired ] || fail "receiver retired custody required"
for dst in "$2" "$4" "$6"; do
 if mount -p | awk -v dst="$dst" '$2==dst||index($2,dst"/")==1{found=1} END{exit !found}'; then fail "destination already mounted: $dst"; fi
 [ -z "$(ls -A "$dst")" ] || fail "destination not empty: $dst"
done
mkdir -m 0700 "$out"
printf '%s %s nullfs ro 0 0\n' "$1" "$2" "$5" "$6" > "$out/publisher.fstab"
printf '%s %s nullfs ro 0 0\n' "$3" "$4" > "$out/optic.fstab"
chmod 0600 "$out/publisher.fstab" "$out/optic.fstab"
echo "OPTIC_PUBLISHER_MOUNT_PLAN_PASS output=$out activation=false"
echo "Review each fragment against the intended jail roots and merge into only its approved persistent mount configuration."
