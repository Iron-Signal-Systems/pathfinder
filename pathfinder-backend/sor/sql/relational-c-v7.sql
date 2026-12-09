-- Isolated C V7 candidate. Retain all typed V7 evidence individually.
-- Shared base event tables, one database, no raw payload copy.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 OR to_regnamespace('pathfinder_c_retained') IS NULL
 THEN RAISE EXCEPTION 'empty isolated C candidate required'; END IF;
END $guard$;
CREATE FUNCTION pathfinder_c_retained.v7_children() RETURNS text[]
 LANGUAGE sql IMMUTABLE SET search_path=pg_catalog,pg_temp AS $$ SELECT ARRAY['sensor_observation_control',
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
  'sensor_observation_dhcp_v6_option']::text[] $$;
DO $ddl$
DECLARE t text; k record; def text; src oid; parent_name text;
 roster text[]:=pathfinder_c_retained.v7_children();
BEGIN
 FOREACH t IN ARRAY roster LOOP
  EXECUTE format('CREATE TABLE pathfinder_c_retained.%I (LIKE pathfinder_a_stage.%I INCLUDING ALL EXCLUDING INDEXES) PARTITION BY RANGE(observation_at)',t,t);
 END LOOP;
 FOREACH t IN ARRAY roster LOOP
  src:=format('pathfinder_a_stage.%I',t)::regclass;
  FOR k IN SELECT conname,contype,confrelid,pg_get_constraintdef(oid) AS ddl FROM pg_constraint WHERE conrelid=src AND contype IN ('p','u') LOOP
   EXECUTE format('ALTER TABLE pathfinder_c_retained.%I ADD CONSTRAINT %I %s',t,k.conname,k.ddl);
  END LOOP;
 END LOOP;
 FOREACH t IN ARRAY roster LOOP
  src:=format('pathfinder_a_stage.%I',t)::regclass;
  FOR k IN SELECT conname,confrelid,pg_get_constraintdef(oid) AS ddl FROM pg_constraint WHERE conrelid=src AND contype='f' LOOP
   SELECT c.relname INTO STRICT parent_name FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE c.oid=k.confrelid AND n.nspname='pathfinder_a_stage';
   IF parent_name<>'sensor_observation' AND NOT parent_name=ANY(roster) THEN RAISE EXCEPTION 'unexpected V7 parent %',parent_name; END IF;
   def:=replace(k.ddl,format('REFERENCES pathfinder_a_stage.%I(',parent_name),format('REFERENCES pathfinder_c_retained.%I(',CASE WHEN parent_name='sensor_observation' THEN 'v6_event' ELSE parent_name END));
   IF def=k.ddl THEN RAISE EXCEPTION 'unmapped V7 FK %',k.conname; END IF;
   EXECUTE format('ALTER TABLE pathfinder_c_retained.%I ADD CONSTRAINT %I %s',t,k.conname,def);
  END LOOP;
 END LOOP;
END $ddl$;
CREATE FUNCTION pathfinder_c_retained.commit_v7(p_batch uuid,p_pin text)
RETURNS TABLE(summarized bigint,individual bigint,replay boolean)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $commit$
DECLARE b pathfinder.sensor_batch%ROWTYPE; done pathfinder_c_retained.batch_completion%ROWTYPE;
 n bigint; t text; target text;
BEGIN
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 IF b.stream<>'observations' OR b.schema_version<>'7' THEN RAISE EXCEPTION 'unmapped V7 C family'; END IF;
 SELECT * INTO done FROM pathfinder_c_retained.batch_completion WHERE batch_id=p_batch;
 IF FOUND THEN
  IF done.receipt_proof<>p_pin OR done.contract_sha256<>pathfinder_c_retained.retained_contract() OR done.source_records<>b.record_count THEN RAISE EXCEPTION 'C replay conflict'; END IF;
  RETURN QUERY SELECT done.summarized_records,done.individual_records,true; RETURN;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion c WHERE c.batch_id=p_batch AND c.receipt_proof=p_pin AND c.source_records=b.record_count) THEN RAISE EXCEPTION 'C requires exact A completion and B receipt pin'; END IF;
 INSERT INTO pathfinder_c_retained.v6_event SELECT * FROM pathfinder_a_stage.sensor_observation WHERE batch_id=p_batch;
 GET DIAGNOSTICS n=ROW_COUNT;
 IF n<>b.record_count THEN RAISE EXCEPTION 'C individual disposition count mismatch'; END IF;
 FOREACH t IN ARRAY ARRAY['sensor_dns_question','sensor_dns_record','sensor_enrichment_name']||pathfinder_c_retained.v7_children() LOOP
  target:=CASE t WHEN 'sensor_dns_question' THEN 'v6_dns_question' WHEN 'sensor_dns_record' THEN 'v6_dns_record' WHEN 'sensor_enrichment_name' THEN 'v6_enrichment_name' ELSE t END;
  EXECUTE format('INSERT INTO pathfinder_c_retained.%I SELECT d.* FROM pathfinder_a_stage.%I d JOIN pathfinder_a_stage.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1',target,t) USING p_batch;
 END LOOP;
 SET CONSTRAINTS ALL IMMEDIATE;
 INSERT INTO pathfinder_c_retained.batch_completion(batch_id,receipt_proof,contract_sha256,source_records,summarized_records,individual_records)
 VALUES(p_batch,p_pin,pathfinder_c_retained.retained_contract(),n,0,n);
 RETURN QUERY SELECT 0::bigint,n,false;
END $commit$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA pathfinder_c_retained FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA pathfinder_c_retained FROM PUBLIC;
