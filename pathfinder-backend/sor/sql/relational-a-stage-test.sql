-- Fixture only: existing V6 source fixture is loaded AFTER candidate DDL.
-- Verify exact row equivalence and stronger batch ordinal constraint.
INSERT INTO pathfinder_a_stage.sensor_observation SELECT * FROM pathfinder.sensor_observation;
INSERT INTO pathfinder_a_stage.sensor_dns_question SELECT * FROM pathfinder.sensor_dns_question;
INSERT INTO pathfinder_a_stage.sensor_dns_record SELECT * FROM pathfinder.sensor_dns_record;
INSERT INTO pathfinder_a_stage.sensor_enrichment_name SELECT * FROM pathfinder.sensor_enrichment_name;
DO $test$
DECLARE tbl text; mismatch boolean; n integer;
BEGIN
 FOREACH tbl IN ARRAY ARRAY['sensor_observation',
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
  'sensor_health_lifecycle']
 LOOP
  EXECUTE format('SELECT EXISTS((SELECT * FROM pathfinder.%I EXCEPT ALL SELECT * FROM pathfinder_a_stage.%I) UNION ALL (SELECT * FROM pathfinder_a_stage.%I EXCEPT ALL SELECT * FROM pathfinder.%I))',tbl,tbl,tbl,tbl) INTO mismatch;
  IF mismatch THEN RAISE EXCEPTION 'exact staging mismatch %',tbl; END IF;
  SELECT count(*) INTO n FROM pg_index WHERE indrelid=format('pathfinder_a_stage.%I',tbl)::regclass;
  IF n<>(CASE WHEN tbl IN ('sensor_observation','sensor_conntrack_event','sensor_identity_snapshot','sensor_health') THEN 2 ELSE 1 END) THEN RAISE EXCEPTION 'unnecessary index %',tbl; END IF;
 END LOOP;
 IF EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder_a_stage' AND c.relkind='r' AND c.relpersistence<>'p') THEN RAISE EXCEPTION 'staging not durable'; END IF;
 BEGIN
  INSERT INTO pathfinder_a_stage.sensor_observation SELECT (jsonb_populate_record(NULL::pathfinder_a_stage.sensor_observation,to_jsonb(s)||jsonb_build_object('observation_id','00000000-0000-0000-0000-000000000019','observed_at','2026-12-06 00:00:01+00'))).* FROM pathfinder_a_stage.sensor_observation s;
  RAISE EXCEPTION 'duplicate batch ordinal accepted';
 EXCEPTION WHEN unique_violation THEN NULL; END;
 BEGIN
  DELETE FROM pathfinder_a_stage.sensor_observation;
  RAISE EXCEPTION 'staged children orphaned';
 EXCEPTION WHEN foreign_key_violation OR restrict_violation THEN NULL; END;
 BEGIN
  INSERT INTO pathfinder_a_stage.sensor_dns_question(observation_at,observation_id,question_ordinal,question_name,question_type)
  VALUES ('2026-12-06 00:00:00+00','00000000-0000-0000-0000-000000000019',0,'missing.invalid','A');
  RAISE EXCEPTION 'orphan accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL; END;
END $test$;
INSERT INTO pathfinder_a_stage.sensor_observation_control(observation_at,observation_id,vlan_count,fragment_present)
 VALUES ('2026-12-06 00:00:00+00','00000000-0000-0000-0000-000000000013',1,false);
INSERT INTO pathfinder_a_stage.sensor_observation_vlan_tag(observation_at,observation_id,ordinal_1,tpid,tci)
 VALUES ('2026-12-06 00:00:00+00','00000000-0000-0000-0000-000000000013',0,33024,0);
DO $nested$
BEGIN
 BEGIN
 DELETE FROM pathfinder_a_stage.sensor_observation_control;
 RAISE EXCEPTION 'nested child orphaned';
 EXCEPTION WHEN foreign_key_violation OR restrict_violation THEN NULL; END;
 IF (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder_a_stage' AND c.relkind='r')<>45 THEN RAISE EXCEPTION 'incomplete wired roster'; END IF;
 IF (SELECT count(*) FROM pg_constraint WHERE conrelid IN ('pathfinder_a_stage.sensor_observation_dhcp_v6'::regclass,'pathfinder_a_stage.sensor_observation_dhcp_v6_option'::regclass) AND conname IN ('pf_dhcpv6_option_parent_local','pf_dhcpv6_relay_parent_local'))<>2 THEN RAISE EXCEPTION 'missing DHCPv6 recursive edges'; END IF;
END $nested$;
SELECT 'A_STAGING_WIRED_SCHEMA_FIXTURE_PASS' AS result;
