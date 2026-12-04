#!/bin/sh
# Finite concurrent native local replay; no resets, service or mount changes.
# Must be run after the explicitly approved local preparation gate.
set -eu
umask 077
fail(){ echo "PATHFINDER_C1_LOCAL_RUN_FAIL $*" >&2; exit 1; }
[ "$(id -u)" = 0 ] && [ "$(hostname -s)" = c220 ] || fail "run as root on C220"
[ "$#" = 3 ] || fail "usage: sh $0 HOST_STAGE EXACT_SOURCE_SHA ROSTER_SHA256"
stage=$1; sha=$2; roster_sha=$3
bulk=${PATHFINDER_C1_BULK_GROUP_RECORDS:-0}
# Preserve the preceding benchmark defaults unless the operator explicitly
# selects different ceilings. Pools remain adaptive, starting at one.
receiver_workers=${PATHFINDER_C1_RECEIVER_WORKERS:-8}
writer_readers=${PATHFINDER_C1_WRITER_READERS:-16}
writer_prepare=${PATHFINDER_C1_WRITER_PREPARE:-16}
writer_sql=${PATHFINDER_C1_WRITER_SQL:-16}
b_readers=${PATHFINDER_C1_B_READERS:-16}
b_prepare=${PATHFINDER_C1_B_PREPARE:-16}
b_sql=${PATHFINDER_C1_B_SQL:-16}
for n in "$receiver_workers" "$writer_readers" "$writer_prepare" "$writer_sql" "$b_readers" "$b_prepare" "$b_sql"; do
    case "$n" in [1-9]|[12][0-9]|3[012]) ;; *) fail "worker ceilings must be integers 1..32";; esac
done
case "$bulk" in 0|250000) ;; *) fail "bulk mode requires explicit 250000 or 0";; esac
case "$stage" in /*) ;; *) fail "absolute stage required";; esac
case "$sha$roster_sha" in *[!0-9a-f]*|'') fail "invalid SHA";; esac
[ "$(printf %s "$sha" | wc -c | tr -d ' ')" = 40 ] && [ "$(printf %s "$roster_sha" | wc -c | tr -d ' ')" = 64 ] || fail "exact SHA lengths required"
jail=pathfinder-sor
root=/fast/jails/roots/pathfinder-sor
[ "$(jls -j "$jail" path)" = "$root" ] || fail "unexpected jail root"
runtime=/usr/local/libexec/pathfinder-c1-local-"$(printf %.12s "$sha")"
bin=$runtime/pathfinder-c1-local-dev
roster=$runtime/accepted-roster.json
archive=/mnt/udm-pro-20261120-0500EST
source=/work/pathfinder/udm-pro-20261120-0500EST
profile=${PATHFINDER_C1_TEST_PROFILE:-small}
b_proof=${PATHFINDER_C1_B_PROOF:-exact}
source_mode=${PATHFINDER_C1_SOURCE_MODE:-archive}
case "$source_mode" in archive|receiver) ;; *) fail "invalid source mode";; esac
ingest=pathfinder-ingest
ingest_root=/fast/jails/roots/pathfinder-ingest
if [ "$source_mode" = receiver ]; then
    { [ "$profile" = 5m ] || [ "$profile" = full ]; } && [ "$b_proof" = relational ] && [ "$bulk" = 250000 ] || fail "receiver mode requires pinned 5m or full relational bulk test"
    [ "$(jls -j "$ingest" path)" = "$ingest_root" ] || fail "unexpected ingest jail root"
fi
case "$b_proof" in exact|relational) ;; *) fail "invalid B proof mode";; esac
[ "$b_proof" = exact ] || [ "$bulk" = 250000 ] || fail "relational B requires bulk writer"
if [ "$profile" = 5m ]; then
    source=$(mount -p | awk -v root="$root" '$3=="nullfs" && index($1,"/work/pathfinder/udm-pro-20261203-5m.")==1 {n=split($1,p,"/");if ($2==root "/mnt/" p[n] && index("," $4 ",", ",ro,")>0){print $1;found++}} END {exit found!=1}') || fail "missing unique 5m source mount"
    archive="/mnt/$(basename "$source")"
fi
files=9; batches=281; records=685218; deadline=900
manifest=f3e796d8230215a28072d28d5a4afd329ea2dbc0b997e3cea11efd899c758c8d
clone=pathfinder_c1_clone
case "$profile" in
    small) ;;
    5m|full)
        if [ "$profile" = full ]; then
            [ "$source_mode" = receiver ] || fail "full archive requires receiver mode"
            source=/work/pathfinder/udm-pro-20261203-full/sealed
            archive=/mnt/udm-pro-20261203-full-sealed
            files=77; records=41651490; deadline=7200
            [ -d "$source" ] && [ ! -L "$source" ] || fail "full sealed source missing"
        else
            files=8; records=5008675; deadline=1800
        fi
        [ "$bulk" = 250000 ] || fail "development archive requires 250K bulk mode"
        IFS=" " read -r batches manifest extra < "$root$runtime/development-pin"
        [ -z "$extra" ] || fail "unexpected development pin fields"
        case "$batches" in ""|*[!0-9]*) fail "invalid batch count";; esac
        [ "$batches" -gt 0 ] && [ "$batches" -le 100000 ] || fail "batch count out of range"
        case "$manifest" in ""|*[!0-9a-f]*) fail "invalid manifest";; esac
        [ "${#manifest}" = 64 ] || fail "invalid manifest length"
        if [ "$profile" = full ]; then
            [ "$batches $manifest" = "16706 0f7e96e580178056b60dd20ff3788f6b9f2e53ef11894ac6766893ae3a358245" ] || fail "full source pin differs from benchmark 15 inventory"
        fi
        ;;
    *) fail "unsupported test profile";;
esac
expected_completion="$batches|$records"
sh "$stage/tools/pathfinder_c1_verify_stage.sh" "$stage"
grep -Fx "source_commit=$sha" "$stage/BUILD-INFO" >/dev/null || fail "wrong stage SHA"
[ "$(sha256 -q "$root$bin")" = "$(sha256 -q "$stage/bin/pathfinder-c1-local-dev")" ] || fail "installed binary mismatch"
[ "$(sha256 -q "$root$roster")" = "$roster_sha" ] || fail "roster pin mismatch"
if [ "$profile" = full ]; then
    if mount -p | awk -v src="$source" -v root="$root/" '$1==src && index($2,root)==1 {found=1} END{exit !found}'; then fail "full source already mounted in SoR"; fi
else
    mount -p | awk -v dst="$root$archive" -v src="$source" '$2==dst && $1==src && $3=="nullfs" && (","$4",") ~ /,ro,/ {n++} END {exit n!=1}' || fail "source mount not exact read-only nullfs"
fi
if ps axww -o command | awk '$1 ~ /(^|\/)pathfinder-c1-(ingest|sor|verifier|local)-dev$/ {found=1} END {exit !found}'; then fail "existing C1 workers"; fi
query(){ jexec -U postgres "$jail" /usr/bin/env PGOPTIONS=-cjit=off /usr/local/bin/psql -XqAt -v ON_ERROR_STOP=1 -h /tmp -U postgres -d "$1" -c "$2"; }
[ "$(query postgres "SELECT count(*) FROM pg_database WHERE datname IN ('pathfinder_c1_accepted_20261124','pathfinder_c1_partial_20261203') AND NOT datallowconn;")" = 2 ] || fail "preserved databases not locked"
[ "$(query postgres "SELECT count(*) FROM pg_database WHERE datname='pathfinder' AND NOT has_database_privilege('pf-c1-sor',oid,'CONNECT') AND NOT has_database_privilege('pf-c1-verifier',oid,'CONNECT');")" = 1 ] || fail "canonical isolation not proven"
[ "$(query postgres "SELECT count(*) FROM pg_stat_activity WHERE datname='$clone';")" = 0 ] || fail "unexpected clone session"
families="SELECT (SELECT count(*) FROM pathfinder.sensor_observation),(SELECT count(*) FROM pathfinder.sensor_conntrack_event),(SELECT count(*) FROM pathfinder.sensor_identity_snapshot),(SELECT count(*) FROM pathfinder.sensor_health),(SELECT count(*) FROM pathfinder.sensor_dns_question),(SELECT count(*) FROM pathfinder.sensor_dns_record),(SELECT count(*) FROM pathfinder.sensor_identity_endpoint);"
completion="SELECT count(*),coalesce(sum(indexed_record_count),0) FROM pathfinder.sensor_batch_index_completion;"
[ "$(query "$clone" "$completion")" = '0|0' ] || fail "clone already contains completions"
[ "$(query "$clone" "$families")" = '0|0|0|0|0|0|0' ] || fail "clone already contains evidence"
[ "$(query "$clone" "SELECT (SELECT count(*) FROM pathfinder.sensor_segment),(SELECT count(*) FROM pathfinder.sensor_batch),(SELECT count(*) FROM pathfinder.sensor_connection),(SELECT count(*) FROM pathfinder.sensor_connection_observation_evidence),(SELECT count(*) FROM pathfinder.sensor_connection_conntrack_evidence);")" = '0|0|0|0|0' ] || fail "clone contains source or derived ledger rows"
# Recheck both roles using real local peer connections.
for role in pf-c1-sor pf-c1-verifier; do
    expected=off; [ "$role" = pf-c1-sor ] || expected=on
    got=$(jexec -U "$role" "$jail" /usr/local/bin/psql -XqAt -v ON_ERROR_STOP=1 -h /tmp -U "$role" -d "$clone" -c "SELECT current_database(),current_user,current_setting('default_transaction_read_only');")
    [ "$got" = "$clone|$role|$expected" ] || fail "role preflight mismatch $got"
done
run=$(mktemp -d /var/tmp/pathfinder-c1-local-concurrent.XXXXXXXX)
echo "RUN_LOG_DIR=$run"
echo "===== C1 LOCAL CONCURRENT TEST ====="
echo "profile=$profile files=$files batches=$batches records=$records deadline_seconds=$deadline"
if [ "$source_mode" = receiver ]; then
    echo "receiver_readers=1..$receiver_workers writer_archive_readers=0 writer_prepare=0 writer_unified=1..$writer_sql identity_scheduler=true"
else
    echo "writer_readers=1..$writer_readers writer_prepare=1..$writer_prepare writer_sql=1..$writer_sql queue_per_family=4"
fi
if [ "$b_proof" = relational ]; then
    echo "verifier_proof=relational verifier_readers=0 verifier_prepare=0 verifier_sql=1..$b_sql verifier_coordinator=1 exact_field_audit=false"
else
    echo "verifier_proof=exact verifier_readers=1..$b_readers verifier_prepare=1..$b_prepare verifier_sql=1..$b_sql"
fi
echo "bulk_group_records=$bulk (zero selects original path; bulk uses shared credits, not family slots)"
echo "Target 50k source records/sec; stretch 100k; final B lag <=60s (preferred <=30s)."
bp=; wp=; rp=; ready_mounted=0; ingest_archive_mounted=0; sor_archive_removed=0
cleanup(){
    [ -z "$rp" ] || kill -TERM "$rp" 2>/dev/null || :
    [ -z "$wp" ] || kill -TERM "$wp" 2>/dev/null || :
    [ -z "$bp" ] || kill -TERM "$bp" 2>/dev/null || :
    [ -z "$wp" ] || wait "$wp" 2>/dev/null || :
    [ -z "$bp" ] || wait "$bp" 2>/dev/null || :
    [ -z "$rp" ] || wait "$rp" 2>/dev/null || :
    if [ "$ready_mounted" = 1 ]; then
        umount "$root$ready_path" || echo "CLEANUP_REQUIRED ready mount $root$ready_path" >&2
    fi
    # Restore the pre-test archive mount only after A/B have exited.
    if [ "$sor_archive_removed" = 1 ]; then
        mount -t nullfs -o ro "$source" "$root$archive" || echo "CLEANUP_REQUIRED restore archive $root$archive" >&2
    fi
    if [ "$ingest_archive_mounted" = 1 ]; then
        umount "$ingest_root$archive" || echo "CLEANUP_REQUIRED archive mount $ingest_root$archive" >&2
    fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' HUP TERM
set -- -roster "$roster" -roster-sha256 "$roster_sha" \
    -expect-manifest-sha256 "$manifest" -sensor-id Gateway \
    -sensor-uuid 01a20308-5a77-7af7-8d07-79c7b1b34f6b \
    -expect-files "$files" -expect-batches "$batches" -expect-records "$records"
if [ "$source_mode" = receiver ]; then
    # Explicitly scoped, ephemeral mounts; custody stays on durable receiver
    # storage after exit. Never reuse a previous READY directory.
    short=$(printf %.12s "$sha")
    ready_path=/mnt/pf-c1-ready-$short
    custody_path=/var/db/pathfinder-c1-ready-$short
    receiver_user=pf-c1-receiver
    reader_group=pf-c1-ready
    # An operator approves the isolated filesystem/account changes separately
    # from the already-approved database clone. No live service config changes.
    [ "${PATHFINDER_C1_RECEIVER_TEST_APPROVED:-}" = I_APPROVE_ISOLATED_RECEIVER_HANDOFF ] || fail "explicit receiver test approval required"
    [ ! -e "$ingest_root$custody_path" ] && [ ! -L "$ingest_root$custody_path" ] || fail "receiver custody already exists; preserve it"
    [ ! -e "$ingest_root$runtime" ] && [ ! -L "$ingest_root$runtime" ] || fail "receiver test runtime exists"
    [ ! -e "$root$ready_path" ] && [ ! -L "$root$ready_path" ] || fail "READY mount target exists"
    [ "$(query postgres "SELECT count(*) FROM pg_roles WHERE rolname='$receiver_user';")" = 0 ] || fail "receiver must not have SQL role"
    # A matching dedicated group in both jails gives A/B only read access.
    # Never reuse a numeric group belonging to an unrelated account.
    ig=$(jexec "$ingest" pw groupshow -n "$reader_group" 2>/dev/null || :)
    sg=$(jexec "$jail" pw groupshow -n "$reader_group" 2>/dev/null || :)
    if [ -z "$ig" ] && [ -z "$sg" ]; then
        gid=49100
        while jexec "$ingest" pw groupshow -g "$gid" >/dev/null 2>&1 || jexec "$jail" pw groupshow -g "$gid" >/dev/null 2>&1; do
            gid=$((gid+1)); [ "$gid" -le 49199 ] || fail "no free dedicated shared group"
        done
        jexec "$ingest" pw groupadd -n "$reader_group" -g "$gid"
        jexec "$jail" pw groupadd -n "$reader_group" -g "$gid"
    else
        [ -n "$ig" ] && [ -n "$sg" ] || fail "partially provisioned shared group; reconcile"
        gid=$(printf '%s\n' "$ig" | cut -d: -f3)
        [ "$gid" = "$(printf '%s\n' "$sg" | cut -d: -f3)" ] || fail "shared GID mismatch"
        [ "$gid" -ge 49100 ] && [ "$gid" -le 49199 ] || fail "unexpected shared group ID"
    fi
    # Jail-local automatic UID allocation can collide with SoR ownership.
    # Select a free numeric UID in both participating jails before creation.
    if ! jexec "$ingest" pw usershow -n "$receiver_user" >/dev/null 2>&1; then
        receiver_uid=49100
        while jexec "$ingest" pw usershow -u "$receiver_uid" >/dev/null 2>&1 || jexec "$jail" pw usershow -u "$receiver_uid" >/dev/null 2>&1; do
            receiver_uid=$((receiver_uid+1))
            [ "$receiver_uid" -le 49199 ] || fail "no free isolated receiver UID"
        done
        jexec "$ingest" pw useradd -n "$receiver_user" -u "$receiver_uid" -g "$reader_group" -d /nonexistent -s /usr/sbin/nologin -w no
    fi
    uid=$(jexec -U "$receiver_user" "$ingest" id -u)
    [ "$uid" -gt 0 ] && [ "$(jexec -U "$receiver_user" "$ingest" id -g)" = "$gid" ] || fail "unsafe receiver identity"
    jexec "$jail" pw groupmod -n "$reader_group" -m pf-c1-sor,pf-c1-verifier
    for role in pf-c1-sor pf-c1-verifier; do
        [ "$(jexec -U "$role" "$jail" id -u)" != "$uid" ] || fail "receiver and consumer UID overlap"
        case " $(jexec -U "$role" "$jail" id -G) " in *" $gid "*) ;; *) fail "missing consumer group";; esac
    done
    # The source archive is already on read-only storage. Move its jail
    # visibility, without copying or modifying original compressed files.
    if mount -p | awk -v dst="$ingest_root$archive" '$2==dst{found=1} END{exit !found}'; then fail "ingest archive mount already exists"; fi
    [ ! -L "$ingest_root$archive" ] || fail "unsafe ingest archive target"
    install -d -o root -g wheel -m 0755 "$ingest_root$archive"
    [ -z "$(ls -A "$ingest_root$archive")" ] || fail "nonempty ingest archive target"
    mount -t nullfs -o ro "$source" "$ingest_root$archive"
    ingest_archive_mounted=1
    if ! jexec -U "$receiver_user" "$ingest" test -r "$archive" ||
       ! jexec -U "$receiver_user" "$ingest" test -x "$archive"; then
        echo "RECEIVER_ARCHIVE_ACCESS_DIAGNOSTIC source=$source mounted=$archive uid=$uid gid=$gid" >&2
        jexec -U "$receiver_user" "$ingest" id >&2 || :
        jexec "$ingest" stat -f '%Su:%Sg %Lp %N' /mnt "$archive" >&2 || :
        stat -f '%Su:%Sg %Lp %N' "$source" >&2 || :
        fail "receiver archive inaccessible; preserve source permissions, inspect custody access before retry"
    fi
    if [ "$profile" != full ]; then
        umount "$root$archive"
        sor_archive_removed=1
        [ -z "$(ls -A "$root$archive")" ] || fail "unexpected underlying SoR archive files"
    else
        [ ! -e "$root$archive" ] && [ ! -L "$root$archive" ] || fail "unexpected full archive path in SoR"
    fi
    # Reserve adequate disk space before the receiver starts; raw custody
    # is durable evidence, not the 4 GiB outstanding verification budget.
    avail=$(df -Pk "$ingest_root/var/db" | awk 'NR==2{print $4}')
    if [ "$profile" = full ]; then
        # Allow the full raw custody and expanded relational clone, including
        # WAL and index growth. Conservative shared-pool headroom gate.
        pgdata=$(query postgres "SHOW data_directory;")
        case "$pgdata" in /*) ;; *) fail "invalid PostgreSQL data directory";; esac
        pgavail=$(df -Pk "$root$pgdata" | awk 'NR==2{print $4}')
        echo "FULL_STORAGE_PREFLIGHT receiver_available_KiB=$avail postgres_available_KiB=$pgavail"
        [ "$avail" -ge 230686720 ] && [ "$pgavail" -ge 230686720 ] || fail "full run needs conservative 220 GiB free headroom on receiver and PostgreSQL filesystems"
    else
        [ "$avail" -ge 20971520 ] || fail "need 20 GiB free receiver custody filesystem space"
    fi
    install -d -o "$uid" -g "$gid" -m 0750 "$ingest_root$custody_path"
    install -d -o root -g wheel -m 0755 "$root$ready_path"
    mount -t nullfs -o ro "$ingest_root$custody_path" "$root$ready_path"
    ready_mounted=1
    install -d -o root -g wheel -m 0755 "$ingest_root$runtime"
    install -o root -g wheel -m 0555 "$stage/bin/pathfinder-c1-local-dev" "$ingest_root$bin"
    install -o root -g wheel -m 0444 "$root$roster" "$ingest_root$roster"
    [ "$(sha256 -q "$ingest_root$bin")" = "$(sha256 -q "$root$bin")" ] || fail "receiver executable mismatch"
    [ "$(sha256 -q "$ingest_root$roster")" = "$roster_sha" ] || fail "receiver roster mismatch"
    jexec -U "$receiver_user" "$ingest" test -w "$custody_path" || fail "receiver cannot write custody"
    # Confirm the mode and group of an actual receiver-created file.
    jexec -U "$receiver_user" "$ingest" touch "$custody_path/.permission-probe"
    jexec -U "$receiver_user" "$ingest" chmod 0440 "$custody_path/.permission-probe"
    [ "$(stat -f '%u:%g:%Lp' "$ingest_root$custody_path/.permission-probe")" = "$uid:$gid:440" ] || fail "receiver file permission mismatch"
    for role in pf-c1-sor pf-c1-verifier; do
        jexec -U "$role" "$jail" test -r "$ready_path" || fail "consumer cannot read READY"
        if jexec -U "$role" "$jail" test -w "$ready_path"; then fail "consumer can write READY"; fi
        jexec -U "$role" "$jail" test -r "$ready_path/.permission-probe" || fail "consumer cannot read receiver file"
        if jexec -U "$role" "$jail" test -w "$ready_path/.permission-probe"; then fail "consumer can mutate custody file"; fi
    done
    jexec -U "$receiver_user" "$ingest" rm "$custody_path/.permission-probe"
    echo "RECEIVER_HANDOFF_PREFLIGHT_PASS receiver=$ingest custody=$ingest_root$custody_path A_B_READY=ro archive_in_sor=false"
    # Preserve receiver arguments without any PostgreSQL role/socket.
    # Writer and B receive a READY path instead of an archive path.
fi
# Read-only clone-specific statistics. WAL counters are cluster-wide, so
# report their scope explicitly; other services can contribute.
stats_snapshot(){
    dest=$1
    query "$clone" "SELECT json_build_object('captured_at',clock_timestamp(),'database',current_database(),'database_stats',(SELECT row_to_json(d) FROM pg_stat_database d WHERE datname=current_database()),'cluster_wal',(SELECT row_to_json(w) FROM pg_stat_wal w),'relation_indexes',(SELECT coalesce(json_agg(row_to_json(i) ORDER BY i.indexrelname),'[]'::json) FROM pg_stat_user_indexes i WHERE i.schemaname='pathfinder'),'cluster_io',(SELECT coalesce(json_agg(row_to_json(io)),'[]'::json) FROM pg_stat_io io),'relation_sizes',(SELECT coalesce(json_agg(row_to_json(s) ORDER BY s.relname),'[]'::json) FROM (SELECT c.relname,c.relkind,pg_relation_size(c.oid) AS relation_bytes,CASE WHEN c.relkind='r' THEN pg_total_relation_size(c.oid) ELSE pg_relation_size(c.oid) END AS total_bytes FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder' AND c.relkind IN ('r','i')) s));"
}
stats_snapshot before > "$run/pg-before.json"
# Keep raw host counters, not a misleading process-only CPU percentage.
# Samples are cumulative and host-wide; derive deltas after the run.
host_sample(){
    t=$1
    cpu=$(sysctl -n kern.cp_time 2>/dev/null) || cpu=unavailable
    printf '%s\t%s\n' "$t" "$cpu" >> "$run/host-cpu.tsv"
}

# Retain the exact index definitions, uniqueness and constraint ownership;
# no index is dropped merely because this finite test does not query it.
query "$clone" "SELECT n.nspname,c.relname,i.relname,x.indisprimary,x.indisunique,EXISTS(SELECT 1 FROM pg_constraint k WHERE k.conindid=i.oid),pg_relation_size(i.oid),pg_get_indexdef(i.oid) FROM pg_index x JOIN pg_class c ON c.oid=x.indrelid JOIN pg_class i ON i.oid=x.indexrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder' ORDER BY c.relname,i.relname;" > "$run/pg-index-contract.tsv"
start=$(date +%s)
host_sample 0
if [ "$source_mode" = receiver ]; then
    # Start consumers before the receiver so the measurement includes the
    # complete concurrent path, including initial custody publication.
    source_flag=-ready-dir; source_arg=$ready_path
else
    source_flag=-frozen-root; source_arg=$archive
fi
jexec -U pf-c1-verifier "$jail" /usr/bin/env -u PATHFINDER_C1_SQL_CLONE_APPROVED PATHFINDER_C1_B_EXPLAIN=1 \
    "$bin" -mode verifier -b-proof "$b_proof" -postgres-role pf-c1-verifier -reader-workers "$b_readers" -preparation-workers "$b_prepare" -sql-workers-min 1 -sql-workers "$b_sql" \
    -poll 100ms -max-wait-per-batch 15m -postgres-socket /tmp "$source_flag" "$source_arg" "$@" > "$run/verifier.log" 2>&1 &
bp=$!
jexec -U pf-c1-sor "$jail" /usr/bin/env \
    PATHFINDER_C1_SQL_CLONE_APPROVED=I_VERIFIED_AN_ISOLATED_PATHFINDER_C1_CLONE \
    "$bin" -mode writer -postgres-role pf-c1-sor -reader-workers "$writer_readers" -preparation-workers "$writer_prepare" -sql-workers-min 1 \
    -sql-workers "$writer_sql" -queue-per-family 4 -bulk-group-records "$bulk" -postgres-socket /tmp "$source_flag" "$source_arg" "$@" > "$run/writer.log" 2>&1 &
wp=$!
if [ "$source_mode" = receiver ]; then
    feedback_path="$runtime/admission-feedback"
    # Advisory only: reuse existing progress samples. Root writes in its
    # own runtime directory, never in receiver custody or SQL evidence.
    publish_feedback(){
        if (printf "%s %s %s\n" "$(date +%s)" "$1" "$2" > "$ingest_root$feedback_path.tmp" &&
            chmod 0444 "$ingest_root$feedback_path.tmp" &&
            mv -f "$ingest_root$feedback_path.tmp" "$ingest_root$feedback_path"); then :; else
            echo "RECEIVER_ADMISSION_FEEDBACK_UNAVAILABLE" >&2
        fi
    }
    publish_feedback 0 0
    jexec -U "$receiver_user" "$ingest" /usr/bin/env -u PATHFINDER_C1_SQL_CLONE_APPROVED \
        "$bin" -mode receiver-replay -receiver-feedback "$feedback_path" -frozen-root "$archive" -ready-dir "$custody_path" -reader-workers "$receiver_workers" "$@" > "$run/receiver.log" 2>&1 &
    rp=$!
fi
sql_done=; writer_done=; b_done=; receiver_done=
last_wait_sample=0
verified=0; ready_count=0
while :; do
    # Completion ledger is append-only for the approved isolated writer.
    # Once all pinned originals are present, stop counting it each second.
    # The existing independent final SQL reconciliation still runs.
    if [ -z "$sql_done" ]; then
        counts=$(query "$clone" "$completion")
    fi
    now=$(date +%s)
    elapsed=$((now-start))
    [ "$elapsed" -le "$deadline" ] || fail "${deadline}s acceptance deadline; evidence retained in $run"
    if [ "$counts" = "$expected_completion" ] && [ -z "$sql_done" ]; then sql_done=$now; fi
    if [ $((elapsed-last_wait_sample)) -ge 5 ]; then
        last_wait_sample=$elapsed
        host_sample "$elapsed"
        query "$clone" "SELECT coalesce(json_agg(row_to_json(s)),'[]'::json) FROM (SELECT application_name,state,wait_event_type,wait_event,count(*) AS sessions FROM pg_stat_activity WHERE datname=current_database() AND application_name LIKE 'pathfinder-c1-local-%' GROUP BY 1,2,3,4) s;" |
            awk -v t="$elapsed" '{print t "\t" $0}' >> "$run/pg-waits.tsv"
    fi
    sample=$(tail -n 128 "$run/verifier.log" | awk '/^PATHFINDER_C1_LOCAL_B_PROGRESS /{for(i=1;i<=NF;i++)if($i~/^verified_records=/){split($i,a,"=");v=a[2]}} END{if(v!="")print v}')
    [ -z "$sample" ] || verified=$sample
    committed=${counts#*|}
    # SQL sample precedes log sample: B may advance between samples.
    pending=$((committed-verified)); [ "$pending" -ge 0 ] || pending=0
    printf 'T+%ss SQL=%s B_VERIFIED=%s B_PENDING=%s\n' "$elapsed" "$counts" "$verified" "$pending" | tee -a "$run/progress.log"
    if [ "$source_mode" = receiver ]; then
        sample=$(tail -n 128 "$run/receiver.log" | awk '/^PATHFINDER_C1_RECEIVER_READY_PROGRESS /{for(i=1;i<=NF;i++)if($i~/^records=/){split($i,a,"=");v=a[2]}} END{if(v!="")print v}')
        [ -z "$sample" ] || ready_count=$sample
        echo "T+${elapsed}s RECEIVER_READY=$ready_count SQL_COMMITTED=$committed B_VERIFIED=$verified" | tee -a "$run/progress.log"
        if [ -n "$rp" ]; then publish_feedback "$ready_count" "$committed"; fi
        if [ -n "$rp" ] && ! kill -0 "$rp" 2>/dev/null; then
            if wait "$rp"; then rp=; receiver_done=$now; else rp=; tail -n 20 "$run/receiver.log"; fail "receiver exited nonzero"; fi
        fi
    fi
    if [ -n "$wp" ] && ! kill -0 "$wp" 2>/dev/null; then
        if wait "$wp"; then wp=; writer_done=$now; else wp=; tail -n 20 "$run/writer.log"; fail "writer exited nonzero"; fi
    fi
    if [ -n "$bp" ] && ! kill -0 "$bp" 2>/dev/null; then
        if wait "$bp"; then bp=; b_done=$now; else bp=; tail -n 20 "$run/verifier.log"; fail "B exited nonzero"; fi
    fi
    [ -n "$wp" ] || [ -n "$bp" ] || [ -n "$rp" ] || break
    sleep 1
done
host_sample "$(( $(date +%s)-start ))"
stats_snapshot after > "$run/pg-after.json"
echo "PG_DIAGNOSTICS=$run/pg-before.json,$run/pg-after.json,$run/pg-waits.tsv,$run/pg-index-contract.tsv (WAL cluster-wide)"
echo "HOST_CPU_DIAGNOSTICS=$run/host-cpu.tsv (elapsed seconds; cumulative user,nice,system,interrupt,idle ticks; host-wide)"
cat "$run/writer.log"
if [ "$bulk" = 250000 ]; then
    grep -Fx "PATHFINDER_C1_LOCAL_WRITER_BULK_CONFIG group_records=250000" "$run/writer.log" >/dev/null || fail "bulk mode not active"
    grep -E "^PATHFINDER_C1_LOCAL_BULK_CREDITS peak_records=[1-9][0-9]* " "$run/writer.log" >/dev/null || fail "bulk credit proof missing"
fi
tail -n 5 "$run/verifier.log"
if [ "$b_proof" = relational ]; then
    awk '/^PATHFINDER_C1_LOCAL_B_PLAN /{print}' "$run/verifier.log" > "$run/b-coverage-plans.jsonl"
    awk '/^PATHFINDER_C1_B_COVERAGE_TIMING /{print}' "$run/verifier.log" > "$run/b-coverage-timings.log"
    echo "B_COVERAGE_PLANS=$run/b-coverage-plans.jsonl (EXPLAIN without ANALYZE)"
    echo "B_COVERAGE_TIMINGS=$run/b-coverage-timings.log (actual independent proof latency)"
    [ -s "$run/b-coverage-plans.jsonl" ] || fail "missing relational B plan evidence"
fi
[ -n "$sql_done" ] && [ -n "$writer_done" ] && [ -n "$b_done" ] || fail "completion clock missing"
grep -E "^PATHFINDER_C1_LOCAL_WRITER_COMMITTED files=$files batches=$batches records=$records new_records=$records replayed_records=0 " "$run/writer.log" >/dev/null || fail "writer fresh replay proof missing"
case "$b_proof" in
    exact) grep -E "^PATHFINDER_C1_LOCAL_B_VERIFIED files=$files batches=$batches records=$records .*writes=0 canonical_accepted=false$" "$run/verifier.log" >/dev/null || fail "independent exact B proof missing";;
    relational) grep -E "^PATHFINDER_C1_LOCAL_B_RELATIONAL_PASS files=$files batches=$batches records=$records .*writes=0 canonical_accepted=false exact_field_audit=false$" "$run/verifier.log" >/dev/null || fail "independent relational B proof missing";;
esac
[ "$(query "$clone" "$completion")" = "$expected_completion" ] || fail "final completion mismatch"
family_counts=$(query "$clone" "$families")
echo "FINAL_FAMILY_COUNTS=$family_counts"
case "$profile" in
    small) [ "$family_counts" = '569671|111842|2446|1259|6592|11860|48947' ] || fail "final family mismatch";;
    5m|full)
        if [ "$profile" = 5m ]; then
            printf '%s\n' "$family_counts" | awk -F '|' 'NF==7 && $1==4937740 && $2==70935 && $3==0 && $4==0 && $7==0 {ok=1} END{exit !ok}' || fail "final family mismatch"
        else
            printf '%s\n' "$family_counts" | awk -F '|' -v want="$records" 'NF==7 && $1+$2==want && $3==0 && $4==0 && $7==0 {ok=1} END{exit !ok}' || fail "full archive parent family mismatch"
        fi
        # B checks parent and child coverage; reconcile
        # the overall row count too, without inventing DNS child totals.
        expected_rows=$(awk '/^PATHFINDER_C1_LOCAL_WRITER_COMMITTED /{for(i=1;i<=NF;i++)if($i~/^evidence_rows=/){split($i,a,"=");print a[2]}}' "$run/writer.log")
        printf '%s\n' "$family_counts" | awk -F '|' -v want="$expected_rows" 'NF==7 {for(i=1;i<=NF;i++)s+=$i} END{exit !(want~/^[1-9][0-9]*$/ && s==want)}' || fail "projected evidence count mismatch"
        ;;
esac
[ "$(query "$clone" "SELECT (SELECT count(*) FROM pathfinder.sensor_segment),(SELECT count(*) FROM pathfinder.sensor_batch),(SELECT count(*) FROM pathfinder.sensor_connection),(SELECT count(*) FROM pathfinder.sensor_connection_observation_evidence),(SELECT count(*) FROM pathfinder.sensor_connection_conntrack_evidence);")" = "$files|$batches|0|0|0" ] || fail "final ledger mismatch"
if [ "$source_mode" = receiver ]; then
    [ -n "$receiver_done" ] || fail "receiver completion clock missing"
    grep -E "^PATHFINDER_C1_RECEIVER_READY_PASS files=$files batches=$batches records=$records .*SQL_writes=0 canonical_accepted=false$" "$run/receiver.log" || fail "receiver reconciliation missing"
    grep -Fx "PATHFINDER_C1_LOCAL_WRITER_SOURCE mode=receiver_ready decompression=0" "$run/writer.log" || fail "receiver-only writer source missing"
    grep -Fx "PATHFINDER_C1_LOCAL_A_UNIFIED workers=1..$writer_sql preparation_pool=0 projected_handoff=0" "$run/writer.log" || fail "unified A runtime proof missing"
    finished=$((receiver_done>writer_done?receiver_done:writer_done))
    finished=$((finished>b_done?finished:b_done))
    echo "RECEIVER_EXIT_OBSERVED_SECONDS=$((receiver_done-start))"
    echo "RECEIVER_TO_B_WALL_SECONDS=$((finished-start))"
    awk -v n="$records" -v s="$((finished-start))" 'BEGIN{
        if(s<=0){print "RECEIVER_TO_B_TARGET_UNMEASURABLE";exit}
        r=n/s
        printf "RECEIVER_TO_B_RECORDS_PER_SECOND=%.2f\n",r
        if(r>=100000)print "RECEIVER_TO_B_STRETCH_TARGET_PASS"
        else if(r>=50000)print "RECEIVER_TO_B_INITIAL_TARGET_PASS"
        else print "RECEIVER_TO_B_INITIAL_TARGET_MISSED"
    }'
    echo "RECEIVER_CUSTODY_RETAINED=$ingest_root$custody_path"
fi
lag=$((b_done-sql_done))
echo "SQL_COMPLETION_OBSERVED_SECONDS=$((sql_done-start))"
echo "WRITER_EXIT_OBSERVED_SECONDS=$((writer_done-start))"
echo "B_EXIT_OBSERVED_SECONDS=$((b_done-start))"
echo "OBSERVED_B_LAG_SECONDS=$lag (1s polling plus SQL query overhead)"
[ "$lag" -le 60 ] && echo "VERIFIER_LAG_TARGET_PASS" || echo "VERIFIER_LAG_TARGET_MISSED"
rate=$(awk '/^PATHFINDER_C1_LOCAL_WRITER_COMMITTED /{for(i=1;i<=NF;i++)if($i~/^new_records_per_second=/){split($i,a,"=");print a[2]}}' "$run/writer.log")
awk -v r="$rate" 'BEGIN {if(r+0>=100000) print "WRITER_STRETCH_TARGET_PASS"; else if(r+0>=50000) print "WRITER_INITIAL_TARGET_PASS"; else print "WRITER_INITIAL_TARGET_MISSED"}'
if [ "$b_proof" = exact ]; then
    echo "PATHFINDER_C1_LOCAL_CONCURRENT_INTEGRITY_PASS records=$records batches=$batches canonical_accepted=false log_dir=$run"
else
    if [ "$source_mode" = receiver ]; then
        echo "PATHFINDER_C1_RECEIVER_CONCURRENT_RELATIONAL_PASS records=$records batches=$batches canonical_accepted=false exact_field_audit=false log_dir=$run"
    else
        echo "PATHFINDER_C1_LOCAL_CONCURRENT_RELATIONAL_PASS records=$records batches=$batches canonical_accepted=false exact_field_audit=false log_dir=$run"
    fi
fi
