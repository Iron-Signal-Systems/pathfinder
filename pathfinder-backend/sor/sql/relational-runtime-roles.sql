-- Fresh isolated candidate only. No existing role reuse, password, login
-- activation, OS mapping or production schema mutation. Login roles are
-- enabled separately by the deployment authority after peer mapping.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 THEN RAISE EXCEPTION 'empty isolated role provisioning required'; END IF;
END $guard$;
\if :{?PF_REUSE_RETAINED_ROLES}
 SELECT set_config('pathfinder.reuse_retained_roles', :'PF_REUSE_RETAINED_ROLES',true);
\else
 SELECT set_config('pathfinder.reuse_retained_roles','no',true);
\endif
DO $roles$
DECLARE n text; p record;
BEGIN
 FOREACH n IN ARRAY ARRAY['pf_retained_a','pf_retained_b','pf_retained_c','pf_retained_reclaim','pf_retained_reclaim_executor'] LOOP
  SELECT * INTO p FROM pg_roles WHERE rolname=n;
  IF FOUND THEN
   IF current_setting('pathfinder.reuse_retained_roles')<>'I_APPROVE_EXISTING_RESTRICTED_ROLES'
    OR p.rolsuper OR p.rolcreatedb OR p.rolcreaterole OR p.rolreplication OR p.rolbypassrls
    OR (n='pf_retained_reclaim_executor' AND p.rolcanlogin)
    OR EXISTS(SELECT 1 FROM pg_auth_members WHERE member=p.oid)
   THEN RAISE EXCEPTION 'unsafe existing retained role: %',n; END IF;
  ELSE
   EXECUTE format('CREATE ROLE %I NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS',n);
  END IF;
 END LOOP;
END $roles$;
GRANT CONNECT ON DATABASE pathfinder_c1_clone TO pf_retained_a,pf_retained_b,pf_retained_c,pf_retained_reclaim;
GRANT TEMPORARY ON DATABASE pathfinder_c1_clone TO pf_retained_a,pf_retained_c;
GRANT USAGE ON SCHEMA pathfinder,pathfinder_a_stage TO pf_retained_a,pf_retained_b,pf_retained_c,pf_retained_reclaim,pf_retained_reclaim_executor;
GRANT USAGE ON SCHEMA pathfinder_c_retained TO pf_retained_c,pf_retained_reclaim,pf_retained_reclaim_executor;
GRANT SELECT ON pathfinder.sensor,pathfinder.sensor_segment,pathfinder.sensor_batch TO pf_retained_a,pf_retained_b,pf_retained_c,pf_retained_reclaim,pf_retained_reclaim_executor;
GRANT INSERT ON pathfinder.sensor_segment,pathfinder.sensor_batch TO pf_retained_a;
GRANT SELECT,INSERT ON ALL TABLES IN SCHEMA pathfinder_a_stage TO pf_retained_a;
GRANT SELECT ON ALL TABLES IN SCHEMA pathfinder_a_stage TO pf_retained_b,pf_retained_c;
GRANT SELECT ON pathfinder_a_stage.batch_completion TO pf_retained_reclaim;
-- C can create evidence but cannot delete it or change expiry metadata.
GRANT SELECT,INSERT ON ALL TABLES IN SCHEMA pathfinder_c_retained TO pf_retained_c;
REVOKE INSERT ON pathfinder_c_retained.expired_day,pathfinder_c_retained.dictionary_gc_cursor,pathfinder_c_retained.creation_floor FROM pf_retained_c;
GRANT UPDATE ON pathfinder_c_retained.observation_summary,pathfinder_c_retained.sensor_wifi_window,pathfinder_c_retained.sensor_bt_classic_window,pathfinder_c_retained.sensor_ble_window TO pf_retained_c;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA pathfinder_c_retained TO pf_retained_c;
-- The reclaimer invokes the exact checked operation, not arbitrary
-- DELETE on A or UPDATE on its completion pins. The function owner
-- cannot write C or metadata and is not a member of any login role.
GRANT SELECT,DELETE ON ALL TABLES IN SCHEMA pathfinder_a_stage TO pf_retained_reclaim_executor;
REVOKE DELETE ON pathfinder_a_stage.batch_completion FROM pf_retained_reclaim_executor;
GRANT UPDATE(reclaimed_at) ON pathfinder_a_stage.batch_completion TO pf_retained_reclaim_executor;
GRANT SELECT ON pathfinder_c_retained.batch_completion,pathfinder_c_retained.wireless_reports TO pf_retained_reclaim,pf_retained_reclaim_executor;
GRANT EXECUTE ON FUNCTION pathfinder_c_retained.retained_contract() TO pf_retained_reclaim,pf_retained_reclaim_executor;
GRANT CREATE ON SCHEMA pathfinder_a_stage TO pf_retained_reclaim_executor;
ALTER FUNCTION pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint) OWNER TO pf_retained_reclaim_executor;
REVOKE CREATE ON SCHEMA pathfinder_a_stage FROM pf_retained_reclaim_executor;
ALTER FUNCTION pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint) SECURITY DEFINER;
REVOKE ALL ON FUNCTION pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint) TO pf_retained_reclaim;
ALTER ROLE pf_retained_b SET default_transaction_read_only=on;
-- Explicitly deny access to the live DB when present; a PUBLIC grant
-- there must be removed by the separate deployment preflight.
DO $guard$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_database WHERE datname='pathfinder') THEN
  IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname IN('pf_retained_a','pf_retained_b','pf_retained_c','pf_retained_reclaim') AND has_database_privilege(rolname,'pathfinder','CONNECT'))
  THEN RAISE EXCEPTION 'retained roles must not connect to live pathfinder database'; END IF;
 END IF;
END $guard$;
