#!/bin/sh
# Read-only inventory against the isolated OPTIC database; no export or deletion.
set -eu
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] && [ "$(sysctl -n security.jail.jailed)" = 1 ] && [ "$(hostname)" = pathfinder-optic ] || { echo "dedicated OPTIC jail root required" >&2; exit 1; }
[ -S /var/run/pathfinder-optic-pg/.s.PGSQL.5432 ] || { echo "dedicated OPTIC socket missing" >&2; exit 1; }
cd "$(dirname "$0")"
[ -f sql/retired-custody-inventory.sql ] && [ ! -L sql/retired-custody-inventory.sql ] || { echo "inventory SQL missing" >&2; exit 1; }
su -m postgres -c "/usr/local/bin/psql -X -v ON_ERROR_STOP=1 -h /var/run/pathfinder-optic-pg -p 5432 -d pathfinder_optic" < sql/retired-custody-inventory.sql
