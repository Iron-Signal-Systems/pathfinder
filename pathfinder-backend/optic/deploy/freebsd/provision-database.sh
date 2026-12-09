#!/bin/sh
# Run inside the fresh dedicated jail AFTER PostgreSQL 18 and zstd packages
# are installed from the approved package repository. No network requests.
set -eu
umask 077
fail(){ echo "OPTIC_DB_PROVISION_FAILED: $*" >&2; exit 1; }
[ "$#" = 1 ] || fail "usage: provision-database.sh EXPECTED_SHA"
cd "$(dirname "$0")"
sh verify-package.sh "$1"
[ "$(id -u)" = 0 ] && [ "$(sysctl -n security.jail.jailed)" = 1 ] && [ "$(hostname)" = pathfinder-optic ] || fail "dedicated jail root required"
for bin in initdb pg_ctl psql postgres zstd; do [ -x "/usr/local/bin/$bin" ] || fail "missing $bin"; done
/usr/local/bin/postgres --version | grep -E '^postgres \(PostgreSQL\) 18\.' >/dev/null || fail "PostgreSQL 18 required"
data=/var/db/optic/database
sock=/var/run/pathfinder-optic-pg
[ -d "$data" ] && [ -z "$(ls -A "$data")" ] || fail "database destination not empty"
[ ! -e "$sock" ] && [ ! -L "$sock" ] || fail "socket path exists"
[ ! -e /etc/rc.conf.d/pathfinder_optic_db ] || fail "database service config exists"
id postgres >/dev/null || fail "postgres OS identity missing"
# Check isolated IPC availability before any account or database mutation.
for option in m s q; do /usr/bin/ipcs "-$option" >/dev/null 2>&1 || fail "jail System V IPC unavailable; require sysvshm/sysvsem/sysvmsg=new"; done
if id pathfinder_optic >/dev/null 2>&1; then fail "runtime identity exists"; fi
pw useradd -n pathfinder_optic -d /nonexistent -s /usr/sbin/nologin -w no
for dir in lock receipts artifacts staging; do
 d="/var/db/optic/$dir"; [ -d "$d" ] && [ -z "$(ls -A "$d")" ] || fail "runtime directory unavailable $dir"
 chown pathfinder_optic:pathfinder_optic "$d"; chmod 0700 "$d"
done
chown postgres:postgres "$data"; chmod 0700 "$data"
install -d -o postgres -g postgres -m 0755 "$sock"
su -m postgres -c "/usr/local/bin/initdb -D $data --encoding=UTF8 --locale=C --auth-local=peer --auth-host=scram-sha-256"
cat >> "$data/postgresql.conf" <<EOF
listen_addresses = ''
port = 5432
unix_socket_directories = '$sock'
unix_socket_permissions = 0777
max_connections = 20
shared_buffers = '256MB'
EOF
cat > "$data/pg_hba.conf" <<'EOF'
local all postgres peer
local pathfinder_optic pathfinder_optic peer
local all all reject
EOF
install -d -m 0755 /etc/rc.conf.d
cat > /etc/rc.conf.d/pathfinder_optic_db <<EOF
pathfinder_optic_db_enable="NO"
EOF
# Never enable the package default PostgreSQL cluster.
sysrc postgresql_enable=NO
# Direct pg_ctl is used for this one-time initialization, then stopped.
su -m postgres -c "/usr/local/bin/pg_ctl -D $data -l $data/provision.log -w start"
trap 'su -m postgres -c "/usr/local/bin/pg_ctl -D /var/db/optic/database -m fast -w stop" || true' EXIT
pg(){ su -m postgres -c "/usr/local/bin/psql -X -v ON_ERROR_STOP=1 -h $sock -d ${1:-pathfinder_optic}"; }
pg postgres <<'EOF'
CREATE ROLE pathfinder_optic LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
CREATE DATABASE pathfinder_optic OWNER postgres;
EOF
for file in sql/[0-9][0-9][0-9][0-9]-*.sql; do pg < "$file"; done
pg < sql/runtime-grants.sql
pg <<'EOF'
SELECT optic_runtime.runtime_revision();
SELECT provider_key,collection_key,ready,approved FROM optic_runtime.provider_status ORDER BY 1,2;
EOF
su -m pathfinder_optic -c "/usr/local/bin/psql -X -v ON_ERROR_STOP=1 -h $sock -d pathfinder_optic -c 'SELECT optic_runtime.runtime_revision()'"
sh install-files.sh jail "$1"
su -m pathfinder_optic -c "/usr/local/bin/pathfinder-optic -foundation /usr/local/etc/pathfinder-optic/foundation.json -runtime /usr/local/etc/pathfinder-optic/runtime.json -check-config"
su -m pathfinder_optic -c "test -r /var/db/optic/resource/sample.json || test -x /var/db/optic/resource"
su -m postgres -c "/usr/local/bin/pg_ctl -D $data -m fast -w stop"
trap - EXIT
echo "OPTIC_DATABASE_PROVISIONED revision=28 services_disabled=true"
