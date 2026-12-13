-- Fresh isolated retained C ownership. No LOGIN, OS identity, peer
-- mapping, or tablespace grant is activated by this migration.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 THEN RAISE EXCEPTION 'empty isolated maintenance role required'; END IF;
END $guard$;
\if :{?PF_REUSE_RETAINED_ROLES}
 SELECT set_config('pathfinder.reuse_retained_roles', :'PF_REUSE_RETAINED_ROLES',true);
\else
 SELECT set_config('pathfinder.reuse_retained_roles','no',true);
\endif
DO $roles$
DECLARE n text; p record;
BEGIN
 FOREACH n IN ARRAY ARRAY['pf_retained_maintenance'] LOOP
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
GRANT CONNECT ON DATABASE pathfinder_c1_clone TO pf_retained_maintenance;
GRANT USAGE ON SCHEMA pathfinder,pathfinder_a_stage TO pf_retained_maintenance;
GRANT SELECT ON pathfinder.sensor_batch,pathfinder_a_stage.batch_completion TO pf_retained_maintenance;
GRANT REFERENCES ON pathfinder.sensor_batch TO pf_retained_maintenance;
ALTER SCHEMA pathfinder_c_retained OWNER TO pf_retained_maintenance;
DO $owners$
DECLARE v record;
BEGIN
 FOR v IN SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname='pathfinder_c_retained' AND c.relkind IN ('r','p') ORDER BY c.oid
 LOOP EXECUTE format('ALTER TABLE pathfinder_c_retained.%I OWNER TO pf_retained_maintenance',v.relname); END LOOP;
END $owners$;
GRANT EXECUTE ON FUNCTION pathfinder_c_retained.retained_contract() TO pf_retained_maintenance;
DO $guard$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_database WHERE datname='pathfinder') THEN
  IF has_database_privilege('pf_retained_maintenance','pathfinder','CONNECT')
  THEN RAISE EXCEPTION 'maintenance must not connect to live database'; END IF;
 END IF;
END $guard$;
-- Operator grants CREATE on exactly the configured tablespaces.
-- Ownership is required for native partition DDL, not for A/B/C writes.
