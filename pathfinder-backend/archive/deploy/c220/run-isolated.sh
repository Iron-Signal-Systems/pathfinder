#!/bin/sh
# C220 host only. Create an isolated finite test jail and three new datasets.
# Nothing is destroyed, no network/rc configuration is changed, no existing
# jail is stopped, and no live database connection is made.
set -eu
umask 022
fail(){ echo "ARCHIVE_C220_TEST_FAIL: $*" >&2; exit 1; }
[ "$#" = 4 ] || [ "$#" = 5 ] || fail "usage: run-isolated.sh PACKAGE SOURCE_SHA MANIFEST_SHA RUN_ID [TEMPLATE_SNAPSHOT]"
pkg=$1; commit=$2; manifest=$3; id=$4
template=${5:-fast/jails/templates/15.1-RELEASE@p6-20261114}
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] || fail "FreeBSD host root required"
case "$id" in ''|*[!a-z0-9_]*) fail "run ID must be lowercase letters, digits or underscore";; esac
[ "${#id}" -le 16 ] || fail "run ID too long"
case "$pkg" in /*) ;; *) fail "absolute package path required";; esac
case "$pkg" in *[!a-zA-Z0-9_./-]*) fail "unsafe package path";; esac
[ "$(realpath "$pkg")" = "$pkg" ] || fail "canonical package directory required"
# This script itself must be obtained from a trusted source pin. Verify the
# verifier before executing it. Pin is supplied independently by operator.
[ "$(sha256 -q "$pkg/SHA256SUMS")" = "$manifest" ] || fail "manifest hash mismatch"
vd=$(awk '$2=="verify-test-package.sh"{print $1}' "$pkg/SHA256SUMS")
[ "${#vd}" -eq 64 ] && [ "$(sha256 -q "$pkg/verify-test-package.sh")" = "$vd" ] || fail "verifier hash mismatch"
[ ! -L "$pkg/verify-test-package.sh" ] || fail "unsafe verifier"
/bin/sh "$pkg/verify-test-package.sh" "$pkg" "$commit" "$manifest"
jname="pathfinder-archive-test-$id"
db="pathfinder_archive_test_$id"
jds="fast/jails/roots/$jname"; jr="/fast/jails/roots/$jname"
fast="/fast/$jname"; warm="/work/$jname"; cold="/cold/$jname"
pgsrc="/fast/jails/roots/pathfinder-sor/usr/local"
case "$template" in fast/jails/templates/15.1-RELEASE@*) ;; *) fail "unexpected template";; esac
zfs list -H -t snapshot "$template" >/dev/null || fail "template snapshot missing"
for p in fast work cold; do
 [ "$(zpool list -H -o health "$p")" = ONLINE ] || fail "pool $p not ONLINE"
 [ "$(zfs get -Hp -o value available "$p")" -ge 12884901888 ] || fail "pool $p lacks test headroom"
 [ "$(zfs get -H -o value mountpoint "$p")" = "/$p" ] || fail "unexpected pool mountpoint $p"
done
for p in "$jr" "$fast" "$warm" "$cold"; do [ ! -e "$p" ] && [ ! -L "$p" ] || fail "test path exists $p"; done
for ds in "$jds" "fast/$jname" "work/$jname" "cold/$jname"; do
 if zfs list -H "$ds" >/dev/null 2>&1; then fail "dataset exists $ds"; fi
done
if jls -j "$jname" jid >/dev/null 2>&1; then fail "test jail exists"; fi
[ -x "$pgsrc/bin/initdb" ] && [ -x "$pgsrc/bin/pg_ctl" ] && [ -x "$pgsrc/bin/psql" ] || fail "existing PostgreSQL runtime missing"
for p in bin lib share libexec; do [ -d "$pgsrc/$p" ] || fail "PG runtime directory missing $p"; done
echo "ARCHIVE_C220_PREFLIGHT_PASS source=$commit jail=$jname"
# Dedicated quota-bounded test datasets. No global property changes.
zfs clone -o mountpoint="$jr" -o readonly=off -o sync=standard -o quota=2G "$template" "$jds"
zfs create -o mountpoint="$fast" -o sync=standard -o quota=8G -o atime=off -o compression=lz4 "fast/$jname"
zfs create -o mountpoint="$warm" -o sync=standard -o quota=8G -o atime=off -o compression=lz4 "work/$jname"
zfs create -o mountpoint="$cold" -o sync=standard -o quota=8G -o atime=off -o compression=off "cold/$jname"
mkdir -p "$jr/mnt/archive-fast" "$jr/mnt/archive-warm" "$jr/mnt/archive-cold" "$jr/opt/archive-test-package" "$jr/usr/local"
for p in bin lib share libexec; do mkdir -p "$jr/usr/local/$p"; done
# Mount package runtime directories only; never mount live pgdata, pgwal,
# PostgreSQL config, service secrets, or live receiver custody.
for p in bin lib share libexec; do mount -t nullfs -o ro "$pgsrc/$p" "$jr/usr/local/$p"; done
mount -t nullfs "$fast" "$jr/mnt/archive-fast"
mount -t nullfs "$warm" "$jr/mnt/archive-warm"
mount -t nullfs "$cold" "$jr/mnt/archive-cold"
dest="$jr/opt/archive-test-package"
mkdir "$dest/bin" "$dest/sql" "$dest/rc.d"
# Copy only the manifest-listed files; root-owned fresh destination.
for f in SHA256SUMS BUILD-INFO TEST.md acceptance.sh run-isolated.sh verify-test-package.sh bin/pathfinder-archive bin/pathfinder-archive-fixture sql/0001-catalog.sql sql/0002-ingester-role.sql rc.d/pathfinder_archive_writer rc.d/pathfinder_archive_verifier rc.d/pathfinder_archive_catalog; do install -o root -g wheel -m 0444 "$pkg/$f" "$dest/$f"; done
chmod 0555 "$dest/bin/"* "$dest/rc.d/"* "$dest/"*.sh
/bin/sh "$dest/verify-test-package.sh" "$dest" "$commit" "$manifest"
jail -c name="$jname" path="$jr" host.hostname="$jname" persist ip4=disable ip6=disable sysvshm=new sysvsem=new sysvmsg=new mount.devfs devfs_ruleset=4
# Deliberately no /etc/rc, no PF/epair changes, no boot enablement.
jexec "$jname" /sbin/ldconfig -m /usr/local/lib
jexec "$jname" /usr/local/bin/initdb --version | grep -Eq 'PostgreSQL\) 18\.' || fail "expected PostgreSQL 18"
jexec "$jname" /usr/bin/zstd --version
jexec "$jname" /usr/sbin/pw usermod root -s /bin/sh
jexec "$jname" /usr/sbin/pw groupadd pfarchtestread
for u in pfarchtestrecv pfarchtestwrite pfarchtestverify pfarchtestcat pfarchtestb; do
 jexec "$jname" /usr/sbin/pw useradd "$u" -g pfarchtestread -d /nonexistent -s /bin/sh -w no
done
if ! jexec "$jname" id postgres >/dev/null 2>&1; then
 jexec "$jname" /usr/sbin/pw groupadd postgres
 jexec "$jname" /usr/sbin/pw useradd postgres -g postgres -d /nonexistent -s /bin/sh -w no
fi
jexec "$jname" /usr/bin/install -d -o postgres -g postgres -m 0700 /mnt/archive-warm/pgdata
jexec "$jname" /usr/bin/install -d -o postgres -g postgres -m 0755 /mnt/archive-warm/socket
jexec "$jname" /usr/bin/install -o postgres -g postgres -m 0600 /dev/null /mnt/archive-warm/postgres.log
jexec -U postgres "$jname" /usr/local/bin/initdb --no-locale --encoding=UTF8 --auth-local=peer --auth-host=scram-sha-256 -D /mnt/archive-warm/pgdata
cat >> "$warm/pgdata/postgresql.conf" <<'PGCONF'
listen_addresses = ''
port = 55432
unix_socket_directories = '/mnt/archive-warm/socket'
fsync = on
synchronous_commit = on
full_page_writes = on
shared_buffers = '128MB'
max_connections = 10
PGCONF
cat > "$warm/pgdata/pg_hba.conf" <<PGHBA
local all postgres peer
local $db pathfinder_archive_ingester peer map=archive_fixture
PGHBA
printf 'archive_fixture pfarchtestcat pathfinder_archive_ingester\n' > "$warm/pgdata/pg_ident.conf"
jexec -U postgres "$jname" /usr/local/bin/pg_ctl -D /mnt/archive-warm/pgdata -l /mnt/archive-warm/postgres.log -w -t 60 start
psql_test(){
 jexec -U postgres "$jname" /usr/local/bin/psql -X -v ON_ERROR_STOP=1 -h /mnt/archive-warm/socket -p 55432 -U postgres "$@"
}
psql_test -d postgres <<SQL
CREATE ROLE pathfinder_archive_catalog_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_archive_ingester LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE DATABASE $db OWNER pathfinder_archive_catalog_owner;
REVOKE CONNECT ON DATABASE $db FROM PUBLIC;
GRANT CONNECT ON DATABASE $db TO pathfinder_archive_ingester;
SQL
psql_test -d "$db" -1 -c 'SET ROLE pathfinder_archive_catalog_owner' -f /opt/archive-test-package/sql/0001-catalog.sql
psql_test -d "$db" -c 'SET ROLE pathfinder_archive_catalog_owner' -f /opt/archive-test-package/sql/0002-ingester-role.sql
jexec "$jname" env PGHOST=/mnt/archive-warm/socket PGPORT=55432 PGDATABASE="$db" PGUSER=pathfinder_archive_ingester PGSSLMODE=disable /bin/sh /opt/archive-test-package/acceptance.sh /opt/archive-test-package/bin "/mnt/archive-fast/$jname" "/mnt/archive-cold/$jname" "$db"
psql_test -d "$db" -Atqc "SELECT count(*)||':'||sum(record_count) FROM archive_catalog.archive_original" | grep -qx '4:6' || fail "original counts"
psql_test -d "$db" -Atqc "SELECT sum(indexed_source_records)||':'||count(*) FROM archive_catalog.hourly_archive_inventory" | grep -qx '6:2' || fail "hourly counts"
psql_test -d "$db" -Atqc "SELECT count(*) FROM archive_catalog.original_lookup WHERE membership_complete AND archive_availability='verified'" | grep -qx 4 || fail "catalog completeness"
psql_test -d "$db" -Atqc "SELECT has_table_privilege('pathfinder_archive_ingester','archive_catalog.archive_original','DELETE')" | grep -qx f || fail "ingester delete permission"
echo "===== TEST STORAGE ====="
zfs list -o name,used,avail,mountpoint "$jds" "fast/$jname" "work/$jname" "cold/$jname"
echo "ARCHIVE_C220_FUNCTIONAL_PASS source=$commit jail=$jname database=$db"
echo "Fixture B is simulated; real A/B and sustained throughput are not asserted."
echo "Test jail/cluster and datasets retained; no boot enablement or live changes."
