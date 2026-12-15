#!/bin/sh
# Explicit development start, not boot activation.
set -eu
[ "$#" = 1 ] || { echo "usage: start-jail.sh EXPECTED_SHA" >&2; exit 1; }
cd "$(dirname "$0")"
sh verify-package.sh "$1"
[ "$(id -u)" = 0 ] && [ "$(sysctl -n security.jail.jailed)" = 0 ] || exit 1
conf=/usr/local/etc/pathfinder-optic
[ -f "$conf/jail.conf" ] && [ -f "$conf/limits" ] && [ -f "$conf/require-racct" ] || exit 1
require=$(cat "$conf/require-racct")
case "$require" in true) [ "$(sysctl -n kern.racct.enable)" = 1 ];; false) [ ! -s "$conf/limits" ];; *) exit 1;; esac
if jls -j pathfinder-optic jid >/dev/null 2>&1; then echo "jail already running" >&2; exit 1; fi
# Apply only the dedicated named jail rules. No global rule replacement.
jail -f "$conf/jail.conf" -c pathfinder-optic
if [ "$require" = true ]; then
if ! (while IFS= read -r rule; do case "$rule" in jail:pathfinder-optic:pcpu:deny=*|jail:pathfinder-optic:memoryuse:deny=*) rctl -a "$rule" || exit 1;; *) exit 1;; esac; done < "$conf/limits"); then
 jail -f "$conf/jail.conf" -r pathfinder-optic
 echo "OPTIC resource rule setup failed; jail stopped" >&2; exit 1
fi
rctl jail:pathfinder-optic
fi
jls -j pathfinder-optic
echo "OPTIC_JAIL_STARTED services_not_enabled=true require_racct=$require"
