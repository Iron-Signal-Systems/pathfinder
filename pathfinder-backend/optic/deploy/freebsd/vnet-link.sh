#!/bin/sh
# Host-only dedicated epair lifecycle. Never modify bridge settings or
# unrelated interfaces. No PF/NAT mutations.
set -eu
[ "$#" = 4 ] && [ "$(id -u)" = 0 ] && [ "$(sysctl -n security.jail.jailed)" = 0 ] || exit 1
action=$1; bridge=$2; epair=$3; mtu=$4
case "$bridge" in *[!A-Za-z0-9]*) exit 1;; esac
case "$epair" in *[!0-9]*) exit 1;; esac
printf '%s\n' "$bridge" | grep -Eq '^bridge(0|[1-9][0-9]{0,3})$'
printf '%s\n' "$epair" | grep -Eq '^(0|[1-9][0-9]{0,3})$'
case "$mtu" in ''|*[!0-9]*) exit 1;; esac
[ "$mtu" -ge 1500 ] && [ "$mtu" -le 9216 ] || exit 1
a="epair${epair}a"; b="epair${epair}b"
owned(){ ifconfig "$a" 2>/dev/null | grep -Eq '^[[:space:]]+description: jail:pathfinder-optic$'; }
case "$action" in
 attach)
  info=$(ifconfig "$bridge")
  printf '%s\n' "$info" | grep -q 'groups: bridge'
  actual=$(printf '%s\n' "$info" | awk 'NR==1{for(i=1;i<NF;i++)if($i=="mtu")print $(i+1)}')
  [ "$actual" = "$mtu" ] || { echo "OPTIC bridge MTU changed" >&2; exit 1; }
  if ifconfig "$a" >/dev/null 2>&1 || ifconfig "$b" >/dev/null 2>&1; then echo "OPTIC epair collision" >&2; exit 1; fi
  ifconfig "epair$epair" create
  # Only clean up the pair created by this invocation if a subsequent step fails.
  trap 'ifconfig "$a" destroy || true' EXIT
  ifconfig "$a" descr jail:pathfinder-optic mtu "$mtu" up
  ifconfig "$b" mtu "$mtu" up
  ifconfig "$bridge" addm "$a"
  trap - EXIT
  ;;
 detach)
  if ! ifconfig "$a" >/dev/null 2>&1; then exit 0; fi
  owned || { echo "OPTIC epair ownership mismatch; refusing removal" >&2; exit 1; }
  # Destroying an epair removes its bridge membership and peer.
  ifconfig "$a" destroy
  ;;
 *) exit 1;;
esac
