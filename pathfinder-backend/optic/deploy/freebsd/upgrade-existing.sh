#!/bin/sh
# Upgrade ONLY an existing dedicated OPTIC jail. Never recreate the database,
# remove artifacts, change provider config, restart a service or touch SoR.
set -eu
umask 077
fail(){ echo "OPTIC_UPGRADE_FAILED: $*" >&2; exit 1; }
[ "$#" = 4 ] || fail "usage: upgrade-existing.sh plan|apply EXPECTED_SHA EXPECTED_INSTALLED_REVISION NEW_BACKUP_DIR"
action=$1; sha=$2; expected=$3; backup=$4
case "$action" in plan|apply) ;; *) fail "plan or apply required";; esac
case "$expected" in 12|13|14|15|16|17|18|19|20|21|22|23|24|25|26|27|28|29) ;; *) fail "unsupported installed revision";; esac
[ "$(uname -s)" = FreeBSD ] && [ "$(uname -m)" = amd64 ] && [ "$(id -u)" = 0 ] && [ "$(sysctl -n security.jail.jailed)" = 1 ] && [ "$(hostname)" = pathfinder-optic ] || fail "dedicated FreeBSD OPTIC jail root required"
cd "$(dirname "$0")"; pkg=$(pwd -P)
sh verify-package.sh "$sha"
case "$pkg" in *[!A-Za-z0-9_./-]*) fail "unsupported package path";; esac
case "$backup" in /*) ;; *) fail "absolute backup destination required";; esac
case "$backup" in /|*[!A-Za-z0-9_./-]*) fail "invalid backup path";; esac
parent=$(dirname "$backup")
[ -d "$parent" ] && [ "$(realpath "$parent")/$(basename "$backup")" = "$backup" ] || fail "noncanonical backup destination"
[ ! -e "$backup" ] && [ ! -L "$backup" ] || fail "backup destination exists"
case "$backup" in /var/db/optic|/var/db/optic/*|/usr/local/etc/pathfinder-optic|/usr/local/etc/pathfinder-optic/*|"$pkg"|"$pkg"/*) fail "backup must be outside operational custody and package";; esac
data=/var/db/optic/database
sock=/var/run/pathfinder-optic-pg
conf=/usr/local/etc/pathfinder-optic
[ -f "$data/PG_VERSION" ] && [ "$(cat "$data/PG_VERSION")" = 18 ] && [ -S "$sock/.s.PGSQL.5432" ] || fail "existing PostgreSQL 18 service required"
for bin in psql pg_dump pg_restore pg_ctl; do [ -x "/usr/local/bin/$bin" ] || fail "missing $bin"; done
id pathfinder_optic >/dev/null || fail "existing runtime identity missing"
for f in "$conf/foundation.json" "$conf/runtime.json" /usr/local/bin/pathfinder-optic /usr/local/bin/pathfinder-opticctl /usr/local/etc/rc.d/pathfinder_optic /usr/local/etc/rc.d/pathfinder_optic_db; do
 [ -f "$f" ] && [ ! -L "$f" ] || fail "unexpected installed path: $f"
done
pg(){ su -m postgres -c "/usr/local/bin/psql -XqAt -v ON_ERROR_STOP=1 -h $sock -p 5432 -d pathfinder_optic"; }
query(){ printf '%s\n' "$1" | pg; }
identity=$(query "SELECT current_database()||':'||current_user||':'||current_setting('server_version_num')||':'||current_setting('data_directory')")
case "$identity" in pathfinder_optic:postgres:18????:/var/db/optic/database|pathfinder_optic:postgres:18?????:/var/db/optic/database) ;; *) fail "unexpected dedicated database identity: $identity";; esac
revision=$(query 'SELECT max(revision) FROM optic_runtime.schema_revision')
[ "$revision" = "$expected" ] || fail "installed revision $revision differs from expected $expected"
[ "$(query 'SELECT count(*) FROM optic_runtime.schema_revision')" = "$revision" ] || fail "incomplete migration history"
active=$(query 'SELECT count(*) FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL')
dispatch=$(query 'SELECT count(*) FROM optic_runtime.processing_dispatch WHERE terminal IS NULL')
clients=$(query "SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND backend_type='client backend'")
echo "OPTIC_UPGRADE_PLAN source=$sha installed_revision=$revision target_revision=29 active_acquisitions=$active active_dispatches=$dispatch other_clients=$clients"
query "SELECT 'provider='||provider_key||'/'||collection_key||' ready='||ready||' approved='||approved FROM optic_runtime.provider_status ORDER BY provider_key,collection_key"
query "SELECT 'database_bytes='||pg_database_size(current_database())"
df -k "$parent" "$data"
for f in "$pkg"/sql/[0-9][0-9][0-9][0-9]-*.sql; do
 name=${f##*/}; number=${name%%-*}; number=$(printf '%s' "$number" | sed 's/^0*//')
 [ "$number" -le "$revision" ] || echo "PENDING_MIGRATION $name"
done
[ "$action" = apply ] || exit 0
# The operator must stop OPTIC gracefully and verify all acquisition and
# dispatch obligations are terminal. PostgreSQL itself stays running.
if pgrep -f '^/usr/local/bin/pathfinder-optic( |$)' >/dev/null 2>&1; then fail "stop OPTIC runtime before upgrade"; fi
[ "$active" = 0 ] && [ "$dispatch" = 0 ] && [ "$clients" = 0 ] || fail "quiesce existing runtime; never force terminal state"
# Validate candidate against existing configuration before any migration.
su -m pathfinder_optic -c "$pkg/bin/pathfinder-optic -foundation $conf/foundation.json -runtime $conf/runtime.json -check-config" || fail "candidate configuration rejected"
# Keep a logical database backup and original config/binaries. Operator
# must independently arrange verified full custody snapshot/backup first.
mkdir -m 0700 "$backup"
echo "$revision" > "$backup/INSTALLED_REVISION"
echo "$sha" > "$backup/TARGET_SOURCE"
cp -p "$conf/foundation.json" "$conf/runtime.json" /usr/local/bin/pathfinder-optic /usr/local/bin/pathfinder-opticctl /usr/local/etc/rc.d/pathfinder_optic /usr/local/etc/rc.d/pathfinder_optic_db "$backup/"
su -m postgres -c "/usr/local/bin/pg_dump -Fc -h $sock -p 5432 -d pathfinder_optic" > "$backup/pathfinder_optic.dump"
[ -s "$backup/pathfinder_optic.dump" ] || fail "empty logical backup"
/usr/local/bin/pg_restore -l "$backup/pathfinder_optic.dump" > "$backup/RESTORE-LIST"
[ -s "$backup/RESTORE-LIST" ] || fail "invalid logical backup inventory"
(cd "$backup"; sha256 -r INSTALLED_REVISION TARGET_SOURCE foundation.json runtime.json pathfinder-optic pathfinder-opticctl pathfinder_optic pathfinder_optic_db pathfinder_optic.dump RESTORE-LIST > SHA256SUMS)
sync
echo "OPTIC_UPGRADE_BACKUP_READY $backup"
# Stop at the first failure, retain the backup and leave runtime stopped.
# Each migration has its own guarded transaction; no downgrade or automatic
# restoration is attempted if an earlier migration has already committed.
for f in "$pkg"/sql/[0-9][0-9][0-9][0-9]-*.sql; do
 name=${f##*/}; number=${name%%-*}; number=$(printf '%s' "$number" | sed 's/^0*//')
 if [ "$number" -le "$revision" ]; then continue; fi
 [ "$number" -eq "$((revision+1))" ] || fail "migration sequence gap"
 echo "OPTIC_UPGRADE_MIGRATION $name"
 pg < "$f" || fail "migration failed at $name; preserve backup and leave runtime stopped"
 revision=$(query 'SELECT max(revision) FROM optic_runtime.schema_revision')
 [ "$revision" = "$number" ] || fail "migration revision mismatch"
done
[ "$revision" = 29 ] || fail "incomplete upgrade"
pg < "$pkg/sql/runtime-grants.sql"
# Stage and rename each approved executable in its own directory. Existing
# configuration and service enablement are preserved.
for n in pathfinder-optic pathfinder-opticctl; do
 dst="/usr/local/bin/$n"; tmp="$dst.optic-upgrade-new"
 [ ! -e "$tmp" ] && [ ! -L "$tmp" ] || fail "staged binary already exists"
 install -o root -g wheel -m 0555 "$pkg/bin/$n" "$tmp"
 mv -f "$tmp" "$dst"
done
for n in pathfinder_optic pathfinder_optic_db; do
 dst="/usr/local/etc/rc.d/$n"; tmp="$dst.optic-upgrade-new"
 [ ! -e "$tmp" ] && [ ! -L "$tmp" ] || fail "staged service already exists"
 install -o root -g wheel -m 0555 "$pkg/rc.d/$n" "$tmp"
 mv -f "$tmp" "$dst"
done
su -m pathfinder_optic -c "/usr/local/bin/pathfinder-optic -foundation $conf/foundation.json -runtime $conf/runtime.json -check-config"
actual=$(su -m pathfinder_optic -c "/usr/local/bin/psql -XqAt -v ON_ERROR_STOP=1 -h $sock -p 5432 -d pathfinder_optic -c 'SELECT optic_runtime.runtime_revision()'")
[ "$actual" = 29 ] || fail "runtime revision verification failed"
echo "OPTIC_UPGRADE_PASS revision=29 backup=$backup runtime_started=false"
