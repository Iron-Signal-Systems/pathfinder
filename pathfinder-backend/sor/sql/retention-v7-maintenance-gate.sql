-- Additive upgrade for an already activated V7 database. Run as postgres
-- while A/B and retention are stopped. No evidence or floor changes.
SELECT set_config('pathfinder.v7_gate_authorization', :'authorization',true),
 set_config('pathfinder.v7_gate_a', :'writer_role',true),
 set_config('pathfinder.v7_gate_b', :'verifier_role',true);
DO $gate$
DECLARE
 a text:=current_setting('pathfinder.v7_gate_a');
 b text:=current_setting('pathfinder.v7_gate_b');
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_setting('pathfinder.v7_gate_authorization')<>'I_APPROVE_V7_MAINTENANCE_GATE'
 OR a=b OR (SELECT count(*) FROM pg_roles WHERE rolname IN(a,b) AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls))<>2
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_v7_check' AND convalidated)
 THEN RAISE EXCEPTION 'activated V7 clone and explicit roles required'; END IF;
 EXECUTE format('GRANT SELECT ON pathfinder.sensor_control_demand TO %I,%I',a,b);
 IF has_table_privilege(a,'pathfinder.sensor_control_demand','INSERT,UPDATE,DELETE,TRUNCATE')
 OR has_table_privilege(b,'pathfinder.sensor_control_demand','INSERT,UPDATE,DELETE,TRUNCATE')
 THEN RAISE EXCEPTION 'unsafe control demand permissions'; END IF;
END
$gate$;
SELECT 'V7_MAINTENANCE_GATE_PREPARED' AS result;
