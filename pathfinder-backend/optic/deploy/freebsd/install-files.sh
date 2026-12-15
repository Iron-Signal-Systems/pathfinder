#!/bin/sh
# Install binaries and rc.d only. Never create a jail, alter ZFS/PF, run SQL,
# overwrite existing files or start services.
set -eu
fail(){ echo "OPTIC_INSTALL_FAILED: $*" >&2; exit 1; }
[ "$#" = 2 ] || fail "usage: install-files.sh host|jail|publisher EXPECTED_SOURCE_SHA"
role=$1; sha=$2
[ "$(uname -s)" = FreeBSD ] && [ "$(uname -m)" = amd64 ] || fail "FreeBSD amd64 required"
[ "$(id -u)" = 0 ] || fail "root required"
cd "$(dirname "$0")"
sh ./verify-package.sh "$sha"
jailed=$(sysctl -n security.jail.jailed)
case "$role:$jailed" in
 host:0) names='pathfinder-optic-hostsample'; services=pathfinder_optic_hostsample;;
 jail:1) [ "$(hostname)" = pathfinder-optic ] || fail "wrong jail identity"; names='pathfinder-optic pathfinder-opticctl'; services='pathfinder_optic pathfinder_optic_db';;
 publisher:0|publisher:1) [ "$(hostname)" != pathfinder-optic ] || fail "publisher cannot run in OPTIC jail"; names='pathfinder-optic-publisher'; services=pathfinder_optic_publisher;;
 *) fail "wrong installation boundary";;
esac
[ -d /usr/local/bin ] && [ -d /usr/local/etc/rc.d ] || fail "standard install directories missing"
for n in $names; do
 [ ! -e "/usr/local/bin/$n" ] && [ ! -L "/usr/local/bin/$n" ] || fail "binary exists: $n"
done
for service in $services; do
 [ ! -e "/usr/local/etc/rc.d/$service" ] && [ ! -L "/usr/local/etc/rc.d/$service" ] || fail "service definition exists"
done
for n in $names; do install -o root -g wheel -m 0555 "bin/$n" "/usr/local/bin/$n"; done
for service in $services; do install -o root -g wheel -m 0555 "rc.d/$service" "/usr/local/etc/rc.d/$service"; done
echo "OPTIC_FILES_INSTALLED role=$role activation=false"
