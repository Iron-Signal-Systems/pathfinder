-- Explicit offline V7 database activation. Apply 0015..0018 first.
-- psql -X -1 -v ON_ERROR_STOP=1 -v authorization=I_APPROVE_V7_RELATIONAL_ADMISSION
-- -v writer_role=... -v verifier_role=... -f this-file
SELECT set_config('pathfinder.v7_authorization', :'authorization',true),
 set_config('pathfinder.v7_writer_role', :'writer_role',true),
 set_config('pathfinder.v7_verifier_role', :'verifier_role',true);
DO $v7$
DECLARE
 a text:=current_setting('pathfinder.v7_writer_role');
 b text:=current_setting('pathfinder.v7_verifier_role');
 n text;
 roster constant text[]:=ARRAY[
  'sensor_observation_control',
  'sensor_observation_vlan_tag',
  'sensor_observation_fragment',
  'sensor_observation_stp',
  'sensor_observation_stp_mstp_instances',
  'sensor_observation_cdp',
  'sensor_observation_cdp_tlvs',
  'sensor_observation_cdp_tlvs_addresses',
  'sensor_observation_lldp',
  'sensor_observation_lldp_tlvs',
  'sensor_observation_dhcp_v4',
  'sensor_observation_dhcp_v4_options',
  'sensor_observation_nd',
  'sensor_observation_nd_options',
  'sensor_observation_eapol',
  'sensor_observation_radius',
  'sensor_observation_radius_attributes',
  'sensor_observation_llmnr',
  'sensor_observation_llmnr_questions',
  'sensor_observation_llmnr_records',
  'sensor_observation_llmnr_records_nb_addresses',
  'sensor_observation_nbns',
  'sensor_observation_nbns_questions',
  'sensor_observation_nbns_records',
  'sensor_observation_nbns_records_nb_addresses',
  'sensor_observation_eigrp',
  'sensor_observation_eigrp_tlvs',
  'sensor_observation_ospf',
  'sensor_observation_igmp',
  'sensor_observation_igmp_groups',
  'sensor_observation_lacp',
  'sensor_observation_lacp_tlvs',
  'sensor_observation_dhcp_v6',
  'sensor_observation_dhcp_v6_option'
 ];
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_setting('pathfinder.v7_authorization')<>'I_APPROVE_V7_RELATIONAL_ADMISSION'
 OR a=b OR a='' OR b=''
 OR (SELECT count(*) FROM pg_roles WHERE rolname IN(a,b) AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls))<>2
 OR to_regprocedure('pathfinder.request_sensor_control_cohort(date,text[])') IS NULL
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_v6_check' AND convalidated)
 THEN RAISE EXCEPTION 'explicit V7 schema/role preflight required'; END IF;
 ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_wire_schema_v7_check CHECK (
 (stream='observations' AND schema_version IN('5','6','7')) OR
 (stream IN('conntrack','identity') AND schema_version='1') OR
 (stream='health' AND schema_version='2'));
 ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v6_check;
 FOREACH n IN ARRAY roster LOOP
  EXECUTE format('GRANT SELECT, INSERT ON pathfinder.%I TO %I',n,a);
  EXECUTE format('GRANT SELECT ON pathfinder.%I TO %I',n,b);
 END LOOP;
 EXECUTE format('GRANT SELECT ON pathfinder.sensor_control_cohort TO %I',a);
 EXECUTE format('GRANT EXECUTE ON FUNCTION pathfinder.request_sensor_control_cohort(date,text[]) TO %I',a);
 -- B must not gain write privileges, A must not be able to create DDL
 -- or mutate the sparse roster/queue directly.
 IF has_schema_privilege(a,'pathfinder','CREATE') OR has_schema_privilege(b,'pathfinder','CREATE')
 OR has_table_privilege(a,'pathfinder.sensor_control_cohort','INSERT,UPDATE,DELETE,TRUNCATE')
 OR has_table_privilege(a,'pathfinder.sensor_control_demand','INSERT,UPDATE,DELETE,TRUNCATE')
 OR has_function_privilege(a,'pathfinder.ensure_sensor_control_cohort(date,text,text[])','EXECUTE')
 OR has_function_privilege(b,'pathfinder.request_sensor_control_cohort(date,text[])','EXECUTE')
 OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace ns ON ns.oid=c.relnamespace
 WHERE ns.nspname='pathfinder' AND c.relkind IN('r','p','v','m','f')
 AND (has_table_privilege(b,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') OR has_any_column_privilege(b,c.oid,'INSERT,UPDATE,REFERENCES')))
 THEN RAISE EXCEPTION 'unsafe V7 role privileges'; END IF;
END
$v7$;
SELECT 'V7_RELATIONAL_SCHEMA_ADMISSION_PREPARED' AS result;
