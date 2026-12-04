#!/bin/sh
# C220 local preparation. Preserve both previous databases; empty only a
# NEW disposable copy of the independently accepted source. No services start.
set -eu
umask 077
fail(){ echo "PATHFINDER_C1_LOCAL_PREP_FAIL $*" >&2; exit 1; }
[ "$(id -u)" = 0 ] || fail "run on C220 host as root"
[ "$#" = 2 ] || fail "usage: sh $0 HOST_STAGE EXACT_SOURCE_SHA"
stage=$1; sha=$2
case "$stage" in /*) ;; *) fail "absolute stage required";; esac
case "$sha" in ''|*[!0-9a-f]*) fail "invalid source SHA";; esac
[ "$(printf %s "$sha" | wc -c | tr -d ' ')" = 40 ] || fail "exact source SHA required"
[ "$(hostname -s)" = c220 ] || fail "wrong host"
root=/fast/jails/roots/pathfinder-sor
jail=pathfinder-sor
[ "$(jls -j "$jail" path)" = "$root" ] || fail "unexpected SoR jail root"
archive=/mnt/udm-pro-20261120-0500EST
source=/work/pathfinder/udm-pro-20261120-0500EST
profile=${PATHFINDER_C1_TEST_PROFILE:-small}
accepted=pathfinder_c1_accepted_20261124
candidate=pathfinder_c1_roster_export
partial=pathfinder_c1_partial_20261203
clone=pathfinder_c1_clone
case "$profile" in
    small) ;;
    5m)
        source=$(mount -p | awk -v root="$root" '$3=="nullfs" && index($1,"/work/pathfinder/udm-pro-20261203-5m.")==1 {n=split($1,p,"/");if ($2==root "/mnt/" p[n] && index("," $4 ",", ",ro,")>0){print $1;found++}} END {exit found!=1}') || fail "missing unique 5m source mount"
        archive="/mnt/$(basename "$source")"
        partial=${PATHFINDER_C1_PRESERVE_AS:-pathfinder_c1_bench8_20261203}
        printf '%s\n' "$partial" | grep -Eq '^pathfinder_c1_bench[0-9]+_202612(03|04)$' || fail "invalid preservation name"
        ;;
    full)
        source=/work/pathfinder/udm-pro-20261203-full/sealed
        archive=/mnt/udm-pro-20261203-full-sealed
        partial=${PATHFINDER_C1_PRESERVE_AS:-pathfinder_c1_bench14_20261203}
        printf '%s\n' "$partial" | grep -Eq '^pathfinder_c1_bench[0-9]+_202612(03|04)$' || fail "invalid preservation name"
        [ -d "$source" ] && [ ! -L "$source" ] || fail "full sealed source missing"
        [ "${PATHFINDER_C1_SOURCE_MODE:-}" = receiver ] || fail "full archive requires receiver mode"
        ;;
    *) fail "unsupported test profile";;
esac
runtime=/usr/local/libexec/pathfinder-c1-local-"$(printf %.12s "$sha")"
[ ! -e "$root$runtime" ] && [ ! -L "$root$runtime" ] || fail "runtime exists; reconcile, do not overwrite"
sh "$stage/tools/pathfinder_c1_verify_stage.sh" "$stage"
grep -Fx "source_commit=$sha" "$stage/BUILD-INFO" >/dev/null || fail "wrong stage SHA"
roster_root="$root$archive"
if [ "$profile" = full ]; then
    roster_root="$source"
    # The host reads the sealed inventory only; it is never mounted into SoR.
    if mount -p | awk -v src="$source" -v root="$root/" '$1==src && index($2,root)==1 {found=1} END{exit !found}'; then fail "full source already mounted in SoR"; fi
else
    mount -p | awk -v dst="$root$archive" -v src="$source" '$2==dst && $1==src && $3=="nullfs" && (","$4",") ~ /,ro,/ {n++} END {exit n!=1}' || fail "source mount not exact read-only nullfs"
fi
if ps axww -o command | awk '$1 ~ /(^|\/)pathfinder-c1-(ingest|sor|verifier|local)-dev$/ {found=1} END {exit !found}'; then
    fail "native C1 worker still active"
fi
admin(){ jexec -U postgres "$jail" /usr/local/bin/psql -XqAt -v ON_ERROR_STOP=1 -h /tmp -U postgres -d "$1"; }
sql(){ db=$1; shift; printf '%s\n' "$*" | admin "$db"; }
[ "$(sql postgres "SELECT count(*) FROM pg_database WHERE datname IN ('$accepted','$clone') AND pg_get_userbyid(datdba)='postgres';")" = 2 ] || fail "expected postgres-owned databases"
[ "$(sql postgres "SELECT count(*) FROM pg_database WHERE datname IN ('$candidate','$partial');")" = 0 ] || fail "candidate or preservation name exists"
[ "$(sql postgres "SELECT NOT datallowconn FROM pg_database WHERE datname='$accepted';")" = t ] || fail "accepted database must remain locked"
[ "$(sql postgres "SELECT datallowconn FROM pg_database WHERE datname='$clone';")" = t ] || fail "current clone not connectable"
clone_oid=$(sql postgres "SELECT oid FROM pg_database WHERE datname='$clone';")
case "$clone_oid" in ''|*[!0-9]*) fail "invalid clone OID";; esac
[ "$(sql postgres "SELECT count(*) FROM pg_stat_activity WHERE datname='$accepted' OR (datid=$clone_oid AND backend_type IS DISTINCT FROM 'autovacuum worker');")" = 0 ] || fail "unexpected active database sessions"
# Autovacuum may legitimately be working on a large interrupted clone.
# Do not terminate it before approval or repeatedly race its launcher.
echo "PRESERVATION_CLONE_OID=$clone_oid"
[ "$(sql postgres "SELECT count(*) FROM pg_roles WHERE rolname IN ('pf-c1-sor','pf-c1-verifier') AND rolcanlogin AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls);")" = 2 ] || fail "unsafe roles"
[ "$(sql postgres "SELECT count(*) FROM pg_database WHERE datname='pathfinder' AND NOT has_database_privilege('pf-c1-sor',oid,'CONNECT') AND NOT has_database_privilege('pf-c1-verifier',oid,'CONNECT');")" = 1 ] || fail "canonical isolation not proven"
for role in pf-c1-sor pf-c1-verifier; do
    jexec -U "$role" "$jail" /usr/bin/id -un | grep -Fx "$role" >/dev/null || fail "unexpected OS identity"
done
if [ "$profile" = full ]; then
    ingest=pathfinder-ingest
    ingest_root=/fast/jails/roots/pathfinder-ingest
    [ "$(jls -j "$ingest" path)" = "$ingest_root" ] || fail "unexpected ingest jail root"
    pgdata=$(sql postgres "SHOW data_directory;")
    case "$pgdata" in /*) ;; *) fail "invalid PostgreSQL data directory";; esac
    avail=$(df -Pk "$ingest_root/var/db" | awk 'NR==2{print $4}')
    pgavail=$(df -Pk "$root$pgdata" | awk 'NR==2{print $4}')
    # Check before CREATE DATABASE, not only after preparing a clone.
    echo "FULL_PREPARATION_STORAGE_PREFLIGHT receiver_available_KiB=$avail postgres_available_KiB=$pgavail"
    [ "$avail" -ge 230686720 ] && [ "$pgavail" -ge 230686720 ] || fail "full run needs conservative 220 GiB free headroom on receiver and PostgreSQL filesystems before preparation"
fi
echo "===== EXISTING DATABASES (NO MUTATION YET) ====="
sql postgres "SELECT datname,datallowconn,pg_size_pretty(pg_database_size(datname)) FROM pg_database WHERE datname IN ('pathfinder','$accepted','$clone') ORDER BY datname;"
sql "$clone" "SELECT count(*),coalesce(sum(indexed_record_count),0) FROM pathfinder.sensor_batch_index_completion;"
run=$(mktemp -d /var/tmp/pathfinder-c1-local-prep.XXXXXXXX)
echo "PREPARATION_LOG_DIR=$run"
if { [ "$profile" = 5m ] || [ "$profile" = full ]; } && [ -n "${PATHFINDER_C1_REUSE_ROSTER_SHA:-}" ]; then
    old_sha=$PATHFINDER_C1_REUSE_ROSTER_SHA
    old_source=${PATHFINDER_C1_REUSE_SOURCE_COMMIT:-}
    printf '%s\n' "$old_sha" | grep -Eq '^[0-9a-f]{64}$' || fail "invalid prior roster hash"
    printf '%s\n' "$old_source" | grep -Eq '^[0-9a-f]{40}$' || fail "invalid prior runtime commit"
    old="$root/usr/local/libexec/pathfinder-c1-local-$(printf %.12s "$old_source")"
    for file in accepted-roster.json development-pin; do
        [ -f "$old/$file" ] && [ ! -L "$old/$file" ] && [ "$(stat -f '%u:%Lp' "$old/$file")" = "0:444" ] || fail "unsafe prior roster artifact"
    done
    [ "$(sha256 -q "$old/accepted-roster.json")" = "$old_sha" ] || fail "prior roster hash mismatch"
    awk 'NF==2 && $1~/^[1-9][0-9]*$/ && $1<=100000 && length($2)==64 && $2!~/[^0-9a-f]/ {ok++} END {exit ok!=1 || NR!=1}' "$old/development-pin" || fail "invalid prior development pin"
    cp "$old/accepted-roster.json" "$run/accepted-roster.json"
    cp "$old/development-pin" "$run/development-pin"
    [ "$(sha256 -q "$run/accepted-roster.json")" = "$old_sha" ] || fail "copied roster hash mismatch"
    if [ "$profile" = full ]; then
        [ "$(cat "$run/development-pin")" = "16706 0f7e96e580178056b60dd20ff3788f6b9f2e53ef11894ac6766893ae3a358245" ] || fail "full source pin differs from benchmark 15 inventory"
    fi
    echo "===== REUSE PINNED $profile SOURCE ROSTER ====="
    cat "$run/development-pin"
    echo "ROSTER_SHA256=$old_sha"
elif [ "$profile" = 5m ] || [ "$profile" = full ]; then
    if [ "$profile" = 5m ]; then
    [ "$(sql "$clone" "SELECT count(*),coalesce(sum(indexed_record_count),0) FROM pathfinder.sensor_batch_index_completion;")" = '281|685218' ] || fail "benchmark 8 not complete"
    expected_files=8; expected_records=5008675
    else
        expected_files=77; expected_records=41651490
    fi
    echo "===== PIN $profile SEALED DEVELOPMENT ARCHIVE ====="
    "$stage/bin/pathfinder-c1-frozen-check" -development-roster -roster-workers 8 \
        -root "$roster_root" -sensor-id Gateway -sensor-uuid 01a20308-5a77-7af7-8d07-79c7b1b34f6b \
        -expect-files "$expected_files" -expect-records "$expected_records" > "$run/accepted-roster.json" 2> "$run/roster-progress.log" &
    rp=$!
    trap 'kill -TERM "$rp" 2>/dev/null || :; wait "$rp" 2>/dev/null || :' INT HUP TERM
    while kill -0 "$rp" 2>/dev/null; do
        tail -n 1 "$run/roster-progress.log"
        sleep 2
    done
    wait "$rp" || { cat "$run/roster-progress.log"; fail "development roster failed"; }
    trap - INT HUP TERM
    cat "$run/roster-progress.log"
    awk '/^C1_DEVELOPMENT_ROSTER_PASS /{
        for(i=1;i<=NF;i++){split($i,a,"=");if(a[1]=="batches")b=a[2];if(a[1]=="manifest")m=a[2]}
        if(b~/^[1-9][0-9]*$/&&length(m)==64&&m!~/[^0-9a-f]/)print b,m
    }' "$run/roster-progress.log" > "$run/development-pin"
    [ "$(wc -l < "$run/development-pin" | tr -d ' ')" = 1 ] || fail "invalid development pin"
    echo "Source-only roster; independent B required, not historical acceptance."
fi
# Both newly generated and reused full rosters must match the same
# independently established inventory. No alternate dataset can silently
# become the full performance baseline merely by matching record counts.
if [ "$profile" = full ]; then
    [ "$(cat "$run/development-pin")" = "16706 0f7e96e580178056b60dd20ff3788f6b9f2e53ef11894ac6766893ae3a358245" ] || fail "full source pin differs from benchmark 15 inventory"
fi
echo "Create isolated copy of $accepted; empty ONLY that copy; preserve and lock $clone as $partial (profile=$profile)."
printf 'Type PREPARE_LOCAL_C1 to approve: '
IFS= read -r answer
[ "$answer" = PREPARE_LOCAL_C1 ] || fail "operator approval absent"
sql postgres "CREATE DATABASE $candidate WITH TEMPLATE $accepted OWNER postgres ALLOW_CONNECTIONS false;"
sql postgres "REVOKE ALL ON DATABASE $candidate FROM PUBLIC; ALTER DATABASE $candidate ALLOW_CONNECTIONS true;"
if [ "$profile" = small ]; then
    admin "$candidate" < "$stage/tools/pathfinder_c1_export_accepted_roster.sql" > "$run/accepted-roster.json"
fi
[ -s "$run/accepted-roster.json" ] || fail "empty accepted roster"
[ "$(wc -l < "$run/accepted-roster.json" | tr -d ' ')" = 1 ] || fail "unexpected roster output"
roster_sha=$(sha256 -q "$run/accepted-roster.json")
# No CASCADE; exact evidence relations only. Sensor registration remains.
admin "$candidate" <<'SQL'
BEGIN;
TRUNCATE pathfinder.sensor_connection_observation_evidence,
 pathfinder.sensor_connection_conntrack_evidence, pathfinder.sensor_connection,
 pathfinder.sensor_dns_question, pathfinder.sensor_dns_record,
 pathfinder.sensor_identity_endpoint, pathfinder.sensor_observation,
 pathfinder.sensor_conntrack_event, pathfinder.sensor_identity_snapshot,
 pathfinder.sensor_health, pathfinder.sensor_batch_index_completion,
 pathfinder.sensor_batch, pathfinder.sensor_segment;
COMMIT;
SQL
[ "$(sql "$candidate" "SELECT (SELECT count(*) FROM pathfinder.sensor_batch),(SELECT count(*) FROM pathfinder.sensor_batch_index_completion),(SELECT count(*) FROM pathfinder.sensor_observation),(SELECT count(*) FROM pathfinder.sensor_conntrack_event),(SELECT count(*) FROM pathfinder.sensor_identity_snapshot),(SELECT count(*) FROM pathfinder.sensor_health),(SELECT count(*) FROM pathfinder.sensor_dns_question),(SELECT count(*) FROM pathfinder.sensor_dns_record),(SELECT count(*) FROM pathfinder.sensor_identity_endpoint),(SELECT count(*) FROM pathfinder.sensor_segment);")" = '0|0|0|0|0|0|0|0|0|0' ] || fail "candidate not empty"
[ "$(sql "$candidate" "SELECT count(*) FROM pathfinder.sensor WHERE sensor_id='01a20308-5a77-7af7-8d07-79c7b1b34f6b' AND sensor_key='Gateway';")" = 1 ] || fail "sensor identity missing"
sql postgres "ALTER ROLE \"pf-c1-sor\" IN DATABASE $candidate SET default_transaction_read_only=off; ALTER ROLE \"pf-c1-verifier\" IN DATABASE $candidate SET default_transaction_read_only=on;"
install -d -o root -g wheel -m 0755 "$root$runtime"
install -o root -g wheel -m 0555 "$stage/bin/pathfinder-c1-local-dev" "$root$runtime/pathfinder-c1-local-dev"
install -o root -g wheel -m 0444 "$run/accepted-roster.json" "$root$runtime/accepted-roster.json"
if [ "$profile" = 5m ] || [ "$profile" = full ]; then
    install -o root -g wheel -m 0444 "$run/development-pin" "$root$runtime/development-pin"
fi
[ "$(sha256 -q "$root$runtime/pathfinder-c1-local-dev")" = "$(sha256 -q "$stage/bin/pathfinder-c1-local-dev")" ] || fail "installed binary mismatch"
[ "$(sha256 -q "$root$runtime/accepted-roster.json")" = "$roster_sha" ] || fail "installed roster mismatch"
# Fence both databases before renaming; autovacuum cannot reconnect after
# ALLOW_CONNECTIONS false. No client connections are forcibly terminated.
candidate_oid=$(sql postgres "SELECT oid FROM pg_database WHERE datname='$candidate';")
case "$candidate_oid" in ''|*[!0-9]*) fail "invalid candidate OID";; esac
fence_database(){
    name=$1; oid=$2
    [ "$(sql postgres "SELECT oid FROM pg_database WHERE datname='$name';")" = "$oid" ] || fail "database identity drift: $name"
    [ "$(sql postgres "SELECT count(*) FROM pg_stat_activity WHERE datid=$oid AND backend_type IS DISTINCT FROM 'autovacuum worker';")" = 0 ] || fail "unexpected client sessions: $name"
    sql postgres "ALTER DATABASE $name ALLOW_CONNECTIONS false;"
    sql postgres "SELECT pid,pg_terminate_backend(pid,5000) FROM pg_stat_activity WHERE datid=$oid AND backend_type='autovacuum worker';"
    [ "$(sql postgres "SELECT count(*) FROM pg_stat_activity WHERE datid=$oid;")" = 0 ] || fail "database fence incomplete: $name (left locked for reconciliation)"
    echo "DATABASE_FENCE_PASS name=$name oid=$oid"
}
fence_database "$clone" "$clone_oid"
fence_database "$candidate" "$candidate_oid"
[ "$(sql postgres "SELECT count(*) FROM pg_stat_activity WHERE datname IN ('$accepted','$clone','$candidate');")" = 0 ] || fail "active session before cutover"
sql postgres "ALTER DATABASE $clone RENAME TO $partial;"
sql postgres "ALTER DATABASE $candidate RENAME TO $clone;"
sql postgres "ALTER DATABASE $clone ALLOW_CONNECTIONS true;"
sql postgres "GRANT CONNECT ON DATABASE $clone TO \"pf-c1-sor\",\"pf-c1-verifier\";"
for role in pf-c1-sor pf-c1-verifier; do
    expected=off; [ "$role" = pf-c1-sor ] || expected=on
    got=$(jexec -U "$role" "$jail" /usr/local/bin/psql -XqAt -v ON_ERROR_STOP=1 -h /tmp -U "$role" -d "$clone" -c "SELECT current_database(),current_user,current_setting('default_transaction_read_only');")
    [ "$got" = "$clone|$role|$expected" ] || fail "role preflight mismatch $got"
done
[ "$(sql postgres "SELECT count(*) FROM pg_database WHERE datname IN ('$accepted','$partial') AND NOT datallowconn;")" = 2 ] || fail "preservation lock mismatch"
echo "PATHFINDER_C1_LOCAL_PREP_PASS source=$sha runtime=$runtime roster_sha256=$roster_sha accepted_locked=true partial_locked=true services_started=0"
