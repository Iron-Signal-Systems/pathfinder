#!/bin/sh
# Read-only owner diagnostic for the independent threat intelligence jail.
set -eu
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] && [ "$(sysctl -n security.jail.jailed)" = 1 ] && [ "$(hostname)" = pathfinder-optic ] || { echo "dedicated OPTIC jail root required" >&2; exit 1; }
[ -S /var/run/pathfinder-optic-pg/.s.PGSQL.5432 ] || { echo "dedicated OPTIC socket missing" >&2; exit 1; }
su -m postgres -c "/usr/local/bin/psql -X -v ON_ERROR_STOP=1 -h /var/run/pathfinder-optic-pg -p 5432 -d pathfinder_optic" <<'SQL'
BEGIN READ ONLY;
SET LOCAL statement_timeout = '30s';
SET LOCAL lock_timeout = '3s';
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision)<>29 THEN RAISE EXCEPTION 'requires independent OPTIC revision 29'; END IF;
END $guard$;
SELECT clock_timestamp() AS report_at, current_database() AS database, pg_database_size(current_database()) AS database_bytes, optic_runtime.runtime_revision() AS revision;
SELECT provider_key,collection_key,ready,approved,next_due_at,last_attempt_at,last_attempt_outcome,last_successful_retrieval_at,last_accepted_job_id,accepted_at,released_at,latest_coverage_date,source_record_count,retrieval_freshness,release_freshness FROM optic_runtime.provider_status ORDER BY 1,2;
SELECT s.provider_key,s.collection_key,s.last_accepted_job_id,r.job_id IS NOT NULL AS latest_snapshot_reconciled,r.reconciled_at
 FROM optic_runtime.provider_status s LEFT JOIN optic_lifecycle.snapshot_receipt r ON r.job_id=s.last_accepted_job_id ORDER BY 1,2;
SELECT p.provider_key,c.collection_key,b.job_id,b.reason,b.blocked_at
 FROM optic_lifecycle.snapshot_block b JOIN optic_source.collection c USING(collection_id) JOIN optic_source.provider p USING(provider_id) ORDER BY 1,2;
SELECT count(*) AS active_acquisitions FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL;
SELECT count(*) AS active_dispatches FROM optic_runtime.processing_dispatch WHERE terminal IS NULL;
SELECT count(*) AS enabled_retired_bindings FROM optic_correlation.projection_binding WHERE enabled;
SELECT has_function_privilege('pathfinder_optic','optic_runtime.accept_verified_projection(bytea,bytea,bytea)','EXECUTE') AS projection_execution_allowed,
 has_function_privilege('pathfinder_optic','optic_runtime.correlate_incremental_network(text,text,uuid,integer,integer)','EXECUTE') AS correlation_execution_allowed,
 has_function_privilege('pathfinder_optic','optic_runtime.reconcile_next_snapshot(text[],integer)','EXECUTE') AS provider_lifecycle_allowed;
SELECT schemaname,relname,n_live_tup AS estimated_live_rows,pg_total_relation_size(relid) AS total_bytes
 FROM pg_stat_user_tables WHERE schemaname LIKE 'optic_%' ORDER BY total_bytes DESC LIMIT 30;
COMMIT;
SQL
