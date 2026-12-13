-- Read-only verification, after explicit fresh-clone schema application.
BEGIN READ ONLY;
SET LOCAL search_path=pg_catalog,pg_temp;
\if :{?PF_REUSE_RETAINED_ROLES}
 SELECT set_config('pathfinder.reuse_retained_roles', :'PF_REUSE_RETAINED_ROLES',true);
\else
 SELECT set_config('pathfinder.reuse_retained_roles','no',true);
\endif
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR current_setting('server_version_num')::integer<180000 OR current_setting('server_version_num')::integer>=190000
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 OR EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion)
 OR EXISTS(SELECT 1 FROM pathfinder_c_retained.batch_completion)
 OR (SELECT count(*) FROM pathfinder.sensor_retention_floor WHERE admitted_from='-infinity'::timestamptz)<>7
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_retained_wire_check' AND convalidated)
 OR to_regprocedure('pathfinder_c_retained.commit_v6(uuid,text)') IS NOT NULL
 OR to_regprocedure('pathfinder_c_retained.commit_v7(uuid,text)') IS NULL
 OR to_regclass('pathfinder_c_retained.v6_event') IS NOT NULL
 OR to_regclass('pathfinder_c_retained.observation_event') IS NULL
 OR NOT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass AND tgname='sensor_batch_retention_admission' AND tgenabled IN('O','A'))
 OR NOT has_database_privilege('pf_retained_a',current_database(),'TEMPORARY')
 OR NOT has_database_privilege('pf_retained_c',current_database(),'TEMPORARY')
 OR has_database_privilege('pf_retained_b',current_database(),'TEMPORARY')
 OR has_database_privilege('pf_retained_reclaim',current_database(),'TEMPORARY')
 OR (SELECT count(*) FROM pg_roles WHERE rolname IN('pf_retained_a','pf_retained_b','pf_retained_c','pf_retained_reclaim','pf_retained_maintenance') AND NOT(rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR (rolcanlogin AND current_setting('pathfinder.reuse_retained_roles')<>'I_APPROVE_EXISTING_RESTRICTED_ROLES')))<>5
 THEN RAISE EXCEPTION 'fresh retained schema/disabled role preflight failed'; END IF;
END $guard$;
SELECT current_database() AS database, current_setting('server_version') AS server_version,
 pathfinder_c_retained.retained_contract() AS contract_sha256;
SELECT 'RETAINED_SCHEMA_PREFLIGHT_PASS' AS result;
ROLLBACK;
