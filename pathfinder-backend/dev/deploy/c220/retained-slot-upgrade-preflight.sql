-- Read-only gate immediately after additive migration, before activation.
-- Invoke with exact independently approved DB OID and retained contract.
-- This is NOT the fresh-schema preflight and never requires an empty
-- legacy evidence database.
BEGIN READ ONLY;
SET LOCAL search_path=pg_catalog,pg_temp;
\if :{?PF_NATIVE_ONLY}
 SELECT set_config('pathfinder.native_only', :'PF_NATIVE_ONLY',true);
\else
 SELECT set_config('pathfinder.native_only','no',true);
\endif
SELECT set_config('pathfinder.slot_expected_oid', :'PF_SLOT_DB_OID',true),
 set_config('pathfinder.slot_expected_contract', :'PF_SLOT_CONTRACT',true);
DO $gate$
DECLARE r record; ns text; physical_count integer;
BEGIN
 IF current_user<>'postgres' OR current_database()<>'pathfinder_c1_clone'
 OR current_setting('server_version_num')::integer NOT BETWEEN 180000 AND 189999
 OR (SELECT oid::text FROM pg_database WHERE datname=current_database())<>current_setting('pathfinder.slot_expected_oid')
 OR pathfinder_c_retained.retained_contract()<>current_setting('pathfinder.slot_expected_contract')
 OR EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND backend_type='client backend')
 THEN RAISE EXCEPTION 'slot activation identity or quiescence mismatch'; END IF;
 IF (SELECT count(*) FROM pathfinder_slot_lab.roster)<>55
 OR (SELECT count(*) FROM pathfinder_slot_lab.slot)<>16
 OR (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled)<>8
 OR EXISTS(SELECT 1 FROM pathfinder_slot_lab.slot WHERE state<>'free' OR generation<>1 OR source_records<>0 OR source_bytes<>0 OR opened_at IS NOT NULL)
 OR EXISTS(SELECT 1 FROM pathfinder_slot_lab.member)
 THEN RAISE EXCEPTION 'initial slot allocation mismatch'; END IF;
 IF current_setting('pathfinder.native_only')='yes' AND (EXISTS(SELECT 1 FROM pathfinder.sensor_batch) OR EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion) OR EXISTS(SELECT 1 FROM pathfinder_c_retained.batch_completion) OR has_function_privilege('pf_retained_reclaim','pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint)','EXECUTE')) THEN RAISE EXCEPTION 'native-only fresh epoch or ACL mismatch'; END IF;
 FOR r IN SELECT id FROM pathfinder_slot_lab.slot ORDER BY id LOOP
  ns:='pathfinder_slot_lab_'||r.id;
  SELECT count(*) INTO physical_count FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
  WHERE n.nspname=ns AND c.relkind='r' AND c.relpersistence='p';
  IF physical_count<>55 OR EXISTS(
   SELECT 1 FROM pathfinder_slot_lab.roster t WHERE to_regclass(format('%I.%I',ns,t.table_name)) IS NULL)
  THEN RAISE EXCEPTION 'slot % physical roster mismatch',r.id; END IF;
  IF EXISTS(
   SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
   CROSS JOIN pg_roles p WHERE n.nspname=ns AND c.relkind='r'
   AND p.rolname IN('pf_retained_a','pf_retained_b','pf_retained_c','pf_retained_reclaim')
   AND (has_table_privilege(p.oid,c.oid,'DELETE,TRUNCATE,UPDATE')
    OR has_schema_privilege(p.oid,n.oid,'CREATE')
    OR (has_table_privilege(p.oid,c.oid,'INSERT')<>(p.rolname='pf_retained_a'))))
  THEN RAISE EXCEPTION 'slot % runtime ACL mismatch',r.id; END IF;
 END LOOP;
 IF EXISTS(SELECT 1 FROM pg_roles p WHERE p.rolname IN('pf_retained_a','pf_retained_b','pf_retained_c','pf_retained_reclaim')
  AND (has_table_privilege(p.oid,'pathfinder_slot_lab.member','INSERT,UPDATE,DELETE,TRUNCATE')
   OR has_table_privilege(p.oid,'pathfinder_slot_lab.slot','INSERT,UPDATE,DELETE,TRUNCATE')
   OR has_schema_privilege(p.oid,'pathfinder_slot_lab','CREATE')
   OR has_function_privilege(p.oid,'pathfinder_slot_lab.provision(integer)','EXECUTE')
   OR has_function_privilege(p.oid,'pathfinder_slot_lab.manage(integer,bigint,bigint,interval,bigint,bigint)','EXECUTE')
   OR (has_function_privilege(p.oid,'pathfinder_slot_lab.reserve_native(uuid,text,bigint)','EXECUTE')<>(p.rolname='pf_retained_a'))
   OR (has_function_privilege(p.oid,'pathfinder_slot_lab.reclaim(integer,bigint)','EXECUTE')<>(p.rolname='pf_retained_reclaim'))
   OR (has_function_privilege(p.oid,'pathfinder_slot_lab.authorize(uuid,integer,bigint,text)','EXECUTE')<>(p.rolname='pf_retained_reclaim'))
   OR (has_function_privilege(p.oid,'pathfinder_slot_lab.manage_native(bigint,bigint)','EXECUTE')<>(p.rolname IN('pf_retained_a','pf_retained_reclaim')))))
 THEN RAISE EXCEPTION 'slot management ACL mismatch'; END IF;
END $gate$;
SELECT current_database() database,(SELECT oid FROM pg_database WHERE datname=current_database()) database_oid,
 pathfinder_c_retained.retained_contract() retained_contract,
 (SELECT count(*) FROM pathfinder_slot_lab.slot) physical_slots,
 (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled) active_slots,
 (SELECT count(*) FROM pathfinder_a_stage.batch_completion WHERE reclaimed_at IS NULL) pending_legacy_batches;
SELECT 'PATHFINDER_SLOT_UPGRADE_PREFLIGHT_PASS' result;
ROLLBACK;
