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
    5m)
        files=8; records=5008675; deadline=1800
        [ "$bulk" = 250000 ] || fail "5m requires 250K bulk mode"
        IFS=" " read -r batches manifest extra < "$root$runtime/development-pin"
        [ -z "$extra" ] || fail "unexpected development pin fields"
        case "$batches" in ""|*[!0-9]*) fail "invalid batch count";; esac
        [ "$batches" -gt 0 ] && [ "$batches" -le 100000 ] || fail "batch count out of range"
        case "$manifest" in ""|*[!0-9a-f]*) fail "invalid manifest";; esac
        [ "${#manifest}" = 64 ] || fail "invalid manifest length"
        ;;
    *) fail "unsupported test profile";;
esac
expected_completion="$batches|$records"
sh "$stage/tools/pathfinder_c1_verify_stage.sh" "$stage"
grep -Fx "source_commit=$sha" "$stage/BUILD-INFO" >/dev/null || fail "wrong stage SHA"
[ "$(sha256 -q "$root$bin")" = "$(sha256 -q "$stage/bin/pathfinder-c1-local-dev")" ] || fail "installed binary mismatch"
[ "$(sha256 -q "$root$roster")" = "$roster_sha" ] || fail "roster pin mismatch"
mount -p | awk -v dst="$root$archive" -v src="$source" '$2==dst && $1==src && $3=="nullfs" && (","$4",") ~ /,ro,/ {n++} END {exit n!=1}' || fail "source mount not exact read-only nullfs"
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
echo "writer_readers=1..32 writer_prepare=1..32 writer_sql=1..32 queue_per_family=4"
if [ "$b_proof" = relational ]; then
    echo "verifier_proof=relational verifier_readers=0 verifier_prepare=0 verifier_sql=2..8 verifier_coordinator=1 exact_field_audit=false"
else
    echo "verifier_proof=exact verifier_readers=1..8 verifier_prepare=1..8 verifier_sql=2..8"
fi
echo "bulk_group_records=$bulk (zero selects original path; bulk uses shared credits, not family slots)"
echo "Target 50k source records/sec; stretch 100k; final B lag <=60s (preferred <=30s)."
bp=; wp=
cleanup(){
    [ -z "$wp" ] || kill -TERM "$wp" 2>/dev/null || :
    [ -z "$bp" ] || kill -TERM "$bp" 2>/dev/null || :
    [ -z "$wp" ] || wait "$wp" 2>/dev/null || :
    [ -z "$bp" ] || wait "$bp" 2>/dev/null || :
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' HUP TERM
set -- -frozen-root "$archive" -roster "$roster" -roster-sha256 "$roster_sha" \
    -expect-manifest-sha256 "$manifest" -sensor-id Gateway \
    -sensor-uuid 01a20308-5a77-7af7-8d07-79c7b1b34f6b \
    -expect-files "$files" -expect-batches "$batches" -expect-records "$records" -postgres-socket /tmp
# Read-only clone-specific statistics. WAL counters are cluster-wide, so
# report their scope explicitly; other services can contribute.
stats_snapshot(){
    dest=$1
    query "$clone" "SELECT json_build_object('captured_at',clock_timestamp(),'database',current_database(),'database_stats',(SELECT row_to_json(d) FROM pg_stat_database d WHERE datname=current_database()),'cluster_wal',(SELECT row_to_json(w) FROM pg_stat_wal w),'relation_indexes',(SELECT coalesce(json_agg(row_to_json(i) ORDER BY i.indexrelname),'[]'::json) FROM pg_stat_user_indexes i WHERE i.schemaname='pathfinder'));"
}
stats_snapshot before > "$run/pg-before.json"
# Retain the exact index definitions, uniqueness and constraint ownership;
# no index is dropped merely because this finite test does not query it.
query "$clone" "SELECT n.nspname,c.relname,i.relname,x.indisprimary,x.indisunique,EXISTS(SELECT 1 FROM pg_constraint k WHERE k.conindid=i.oid),pg_relation_size(i.oid),pg_get_indexdef(i.oid) FROM pg_index x JOIN pg_class c ON c.oid=x.indrelid JOIN pg_class i ON i.oid=x.indexrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder' ORDER BY c.relname,i.relname;" > "$run/pg-index-contract.tsv"
start=$(date +%s)
jexec -U pf-c1-verifier "$jail" /usr/bin/env -u PATHFINDER_C1_SQL_CLONE_APPROVED PATHFINDER_C1_B_EXPLAIN=1 \
    "$bin" -mode verifier -b-proof "$b_proof" -postgres-role pf-c1-verifier -reader-workers 8 -preparation-workers 8 -sql-workers-min 2 -sql-workers 8 \
    -poll 100ms -max-wait-per-batch 15m "$@" > "$run/verifier.log" 2>&1 &
bp=$!
jexec -U pf-c1-sor "$jail" /usr/bin/env \
    PATHFINDER_C1_SQL_CLONE_APPROVED=I_VERIFIED_AN_ISOLATED_PATHFINDER_C1_CLONE \
    "$bin" -mode writer -postgres-role pf-c1-sor -reader-workers 32 -preparation-workers 32 -sql-workers-min 1 \
    -sql-workers 32 -queue-per-family 4 -bulk-group-records "$bulk" "$@" > "$run/writer.log" 2>&1 &
wp=$!
sql_done=; writer_done=; b_done=
while :; do
    counts=$(query "$clone" "$completion")
    now=$(date +%s)
    elapsed=$((now-start))
    [ "$elapsed" -le "$deadline" ] || fail "${deadline}s acceptance deadline; evidence retained in $run"
    if [ "$counts" = "$expected_completion" ] && [ -z "$sql_done" ]; then sql_done=$now; fi
    if [ $((elapsed % 5)) -eq 0 ]; then
        query "$clone" "SELECT coalesce(json_agg(row_to_json(s)),'[]'::json) FROM (SELECT application_name,state,wait_event_type,wait_event,count(*) AS sessions FROM pg_stat_activity WHERE datname=current_database() AND application_name LIKE 'pathfinder-c1-local-%' GROUP BY 1,2,3,4) s;" |
            awk -v t="$elapsed" '{print t "\t" $0}' >> "$run/pg-waits.tsv"
    fi
    verified=$(awk '/^PATHFINDER_C1_LOCAL_B_PROGRESS /{for(i=1;i<=NF;i++)if($i~/^verified_records=/){split($i,a,"=");v=a[2]}} END{print v+0}' "$run/verifier.log")
    committed=${counts#*|}
    # SQL sample precedes log sample: B may advance between samples.
    pending=$((committed-verified)); [ "$pending" -ge 0 ] || pending=0
    printf 'T+%ss SQL=%s B_VERIFIED=%s B_PENDING=%s\n' "$elapsed" "$counts" "$verified" "$pending" | tee -a "$run/progress.log"
    if [ -n "$wp" ] && ! kill -0 "$wp" 2>/dev/null; then
        if wait "$wp"; then wp=; writer_done=$now; else wp=; tail -n 20 "$run/writer.log"; fail "writer exited nonzero"; fi
    fi
    if [ -n "$bp" ] && ! kill -0 "$bp" 2>/dev/null; then
        if wait "$bp"; then bp=; b_done=$now; else bp=; tail -n 20 "$run/verifier.log"; fail "B exited nonzero"; fi
    fi
    [ -n "$wp" ] || [ -n "$bp" ] || break
    sleep 1
done
stats_snapshot after > "$run/pg-after.json"
echo "PG_DIAGNOSTICS=$run/pg-before.json,$run/pg-after.json,$run/pg-waits.tsv,$run/pg-index-contract.tsv (WAL cluster-wide)"
cat "$run/writer.log"
if [ "$bulk" = 250000 ]; then
    grep -Fx "PATHFINDER_C1_LOCAL_WRITER_BULK_CONFIG group_records=250000" "$run/writer.log" >/dev/null || fail "bulk mode not active"
    grep -E "^PATHFINDER_C1_LOCAL_BULK_CREDITS peak_records=[1-9][0-9]* " "$run/writer.log" >/dev/null || fail "bulk credit proof missing"
fi
tail -n 5 "$run/verifier.log"
if [ "$b_proof" = relational ]; then
    awk '/^PATHFINDER_C1_LOCAL_B_PLAN /{print}' "$run/verifier.log" > "$run/b-coverage-plans.jsonl"
    echo "B_COVERAGE_PLANS=$run/b-coverage-plans.jsonl (EXPLAIN without ANALYZE)"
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
    5m)
        printf '%s\n' "$family_counts" | awk -F '|' 'NF==7 && $1==4937740 && $2==70935 && $3==0 && $4==0 && $7==0 {ok=1} END{exit !ok}' || fail "final family mismatch"
        # B checks parent and child coverage; reconcile
        # the overall row count too, without inventing DNS child totals.
        expected_rows=$(awk '/^PATHFINDER_C1_LOCAL_WRITER_COMMITTED /{for(i=1;i<=NF;i++)if($i~/^evidence_rows=/){split($i,a,"=");print a[2]}}' "$run/writer.log")
        printf '%s\n' "$family_counts" | awk -F '|' -v want="$expected_rows" 'NF==7 {for(i=1;i<=NF;i++)s+=$i} END{exit !(want~/^[1-9][0-9]*$/ && s==want)}' || fail "projected evidence count mismatch"
        ;;
esac
[ "$(query "$clone" "SELECT (SELECT count(*) FROM pathfinder.sensor_segment),(SELECT count(*) FROM pathfinder.sensor_batch),(SELECT count(*) FROM pathfinder.sensor_connection),(SELECT count(*) FROM pathfinder.sensor_connection_observation_evidence),(SELECT count(*) FROM pathfinder.sensor_connection_conntrack_evidence);")" = "$files|$batches|0|0|0" ] || fail "final ledger mismatch"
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
    echo "PATHFINDER_C1_LOCAL_CONCURRENT_RELATIONAL_PASS records=$records batches=$batches canonical_accepted=false exact_field_audit=false log_dir=$run"
fi
