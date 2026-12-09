-- Isolated candidate: logged reusable A staging, existing typed wired V6/V7
-- projection, no historical indexes, no live migration or grants.
-- Apply in a transaction on disposable pathfinder_c1_clone.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='30s';
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone'
 OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='pathfinder_a_stage')
 OR NOT EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='pathfinder.sensor_observation'::regclass AND attname='wire_kind' AND NOT attisdropped)
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 THEN RAISE EXCEPTION 'empty relational development clone required'; END IF;
END $guard$;
CREATE SCHEMA pathfinder_a_stage;
REVOKE ALL ON SCHEMA pathfinder_a_stage FROM PUBLIC;
DO $stage$
DECLARE
 tbl text;
 src oid;
 dst oid;
 a jsonb;
 b jsonb;
 k record;
 def text;
 keys integer;
 parent_name text;
 roster text[] := ARRAY['sensor_observation',
  'sensor_dns_question',
  'sensor_dns_record',
  'sensor_enrichment_name',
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
  'sensor_observation_dhcp_v6_option',
  'sensor_conntrack_event',
  'sensor_identity_snapshot',
  'sensor_identity_endpoint',
  'sensor_health',
  'sensor_health_interface',
  'sensor_health_storage',
  'sensor_health_lifecycle'];
BEGIN
 FOREACH tbl IN ARRAY roster
 LOOP
  src:=format('pathfinder.%I',tbl)::regclass;
  IF EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid=src AND attname IN ('raw_record','raw_endpoint') AND NOT attisdropped)
   OR EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid=src AND NOT tgisinternal)
   OR EXISTS(SELECT 1 FROM pg_class WHERE oid=src AND (relrowsecurity OR relforcerowsecurity))
   OR EXISTS(SELECT 1 FROM pg_index x WHERE x.indrelid=src AND x.indisunique AND NOT EXISTS(SELECT 1 FROM pg_constraint c WHERE c.conrelid=src AND c.conindid=x.indexrelid AND c.contype IN ('p','u','x')))
  THEN RAISE EXCEPTION 'unsupported source contract %',tbl; END IF;
  EXECUTE format('CREATE TABLE pathfinder_a_stage.%I (LIKE pathfinder.%I INCLUDING ALL EXCLUDING INDEXES)',tbl,tbl);
  dst:=format('pathfinder_a_stage.%I',tbl)::regclass;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum) INTO a FROM pg_attribute WHERE attrelid=src AND attnum>0 AND NOT attisdropped;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum) INTO b FROM pg_attribute WHERE attrelid=dst AND attnum>0 AND NOT attisdropped;
  IF a IS DISTINCT FROM b THEN RAISE EXCEPTION 'column drift %',tbl; END IF;
  keys:=0;
  FOR k IN SELECT conname,contype,convalidated,confrelid,pg_get_constraintdef(oid) AS ddl FROM pg_constraint WHERE conrelid=src AND conparentid=0 ORDER BY CASE contype WHEN 'p' THEN 0 WHEN 'u' THEN 1 ELSE 2 END
  LOOP
   IF NOT k.convalidated THEN RAISE EXCEPTION 'unvalidated source constraint %',k.conname; END IF;
   def:=k.ddl;
   IF k.contype IN ('p','u') THEN
    -- Flat staging can enforce batch-wide ordinal uniqueness directly.
    IF tbl IN ('sensor_observation','sensor_conntrack_event') AND k.contype='u' THEN
     IF def NOT IN ('UNIQUE (batch_id, record_ordinal, observed_at)','UNIQUE (observed_at, batch_id, record_ordinal)') THEN RAISE EXCEPTION 'unexpected time-partitioned uniqueness'; END IF;
     def:='UNIQUE (batch_id, record_ordinal)';
    END IF;
    keys:=keys+1;
   ELSIF k.contype='f' THEN
    IF k.confrelid<>'pathfinder.sensor_batch'::regclass THEN
     SELECT c.relname INTO STRICT parent_name FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE c.oid=k.confrelid AND n.nspname='pathfinder';
     IF NOT parent_name=ANY(roster) OR to_regclass(format('pathfinder_a_stage.%I',parent_name)) IS NULL THEN RAISE EXCEPTION 'unexpected staging FK %',def; END IF;
     def:=replace(def,format('REFERENCES pathfinder.%I(',parent_name),format('REFERENCES pathfinder_a_stage.%I(',parent_name));
     IF position(format('REFERENCES pathfinder_a_stage.%I(',parent_name) IN def)=0 THEN RAISE EXCEPTION 'unexpected child reference'; END IF;
    END IF;
   ELSIF k.contype IN ('c','n') THEN CONTINUE;
   ELSE RAISE EXCEPTION 'unexpected constraint %',k.conname;
   END IF;
   EXECUTE format('ALTER TABLE pathfinder_a_stage.%I ADD CONSTRAINT %I %s',tbl,k.conname,def);
  END LOOP;
  IF keys<>(CASE WHEN tbl IN ('sensor_observation','sensor_conntrack_event','sensor_identity_snapshot','sensor_health') THEN 2 ELSE 1 END) THEN RAISE EXCEPTION 'unexpected integrity key count %',tbl; END IF;
  EXECUTE format('REVOKE ALL ON pathfinder_a_stage.%I FROM PUBLIC',tbl);
 END LOOP;
END $stage$;
-- Preserve the leaf-local recursive DHCPv6 constraints from migration 0018
-- in the flat staging representation. Deferred relay edge permits COPY
-- of messages before options within the same original transaction.
ALTER TABLE pathfinder_a_stage.sensor_observation_dhcp_v6_option ADD CONSTRAINT pf_dhcpv6_option_parent_local FOREIGN KEY (observation_at,observation_id,message_ordinal,parent_option_ordinal) REFERENCES pathfinder_a_stage.sensor_observation_dhcp_v6_option(observation_at,observation_id,message_ordinal,option_ordinal) ON DELETE RESTRICT;
ALTER TABLE pathfinder_a_stage.sensor_observation_dhcp_v6 ADD CONSTRAINT pf_dhcpv6_relay_parent_local FOREIGN KEY (observation_at,observation_id,parent_message_ordinal,parent_option_ordinal) REFERENCES pathfinder_a_stage.sensor_observation_dhcp_v6_option(observation_at,observation_id,message_ordinal,option_ordinal) DEFERRABLE INITIALLY DEFERRED;
SELECT 'A_STAGING_WIRED_SCHEMA_CANDIDATE' AS result;
