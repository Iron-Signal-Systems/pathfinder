-- Isolated A reclamation. Retention owns deletion; no live grants or
-- scheduler activation. One original per transaction, never age-driven.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 OR to_regnamespace('pathfinder_c_retained') IS NULL
 THEN RAISE EXCEPTION 'empty isolated A reclamation candidate required'; END IF;
END $guard$;
ALTER TABLE pathfinder_a_stage.batch_completion ADD COLUMN reclaimed_at timestamptz;
-- A bounded pending-work index; completed replay pins remain retained.
CREATE INDEX a_reclaim_pending ON pathfinder_a_stage.batch_completion(committed_at,batch_id) WHERE reclaimed_at IS NULL;
CREATE FUNCTION pathfinder_a_stage.reclaim_committed(p_batch uuid,p_pin text,p_contract text,p_summary bigint,p_individual bigint,p_expired bigint,p_source_reports bigint,p_retained_reports bigint,p_expired_reports bigint)
RETURNS TABLE(removed_records bigint,already_reclaimed boolean)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $reclaim$
DECLARE b pathfinder.sensor_batch%ROWTYPE; a pathfinder_a_stage.batch_completion%ROWTYPE; c pathfinder_c_retained.batch_completion%ROWTYPE; w pathfinder_c_retained.wireless_reports%ROWTYPE; n bigint;
BEGIN
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 SELECT * INTO STRICT a FROM pathfinder_a_stage.batch_completion WHERE batch_id=p_batch FOR UPDATE;
 SELECT * INTO STRICT c FROM pathfinder_c_retained.batch_completion WHERE batch_id=p_batch;
 IF a.receipt_proof IS DISTINCT FROM p_pin OR c.receipt_proof IS DISTINCT FROM p_pin
 OR c.contract_sha256 IS DISTINCT FROM p_contract OR p_contract IS DISTINCT FROM pathfinder_c_retained.retained_contract()
 OR a.source_records<>b.record_count OR c.source_records<>b.record_count
 OR c.summarized_records IS DISTINCT FROM p_summary OR c.individual_records IS DISTINCT FROM p_individual
 OR c.expired_records IS DISTINCT FROM p_expired
 OR c.expired_records<0 OR c.expired_records>c.source_records OR c.individual_records<0
 OR c.individual_records>c.source_records-c.expired_records
 OR c.summarized_records<>c.source_records-c.individual_records-c.expired_records
 THEN RAISE EXCEPTION 'A reclamation coverage mismatch'; END IF;
 SELECT * INTO w FROM pathfinder_c_retained.wireless_reports WHERE batch_id=p_batch;
 IF b.stream IN ('wifi','bluetooth_classic','bluetooth_le') THEN
  IF NOT FOUND OR w.source_reports IS DISTINCT FROM p_source_reports
   OR w.represented_reports IS DISTINCT FROM p_retained_reports OR w.expired_reports IS DISTINCT FROM p_expired_reports
   OR w.source_reports<c.source_records OR w.expired_reports<c.expired_records
   OR w.represented_reports<c.source_records-c.expired_records
   OR w.represented_reports<>w.source_reports-w.expired_reports
   OR (c.expired_records=0 AND w.expired_reports<>0)
   OR (c.expired_records=c.source_records AND w.represented_reports<>0)
  THEN RAISE EXCEPTION 'A reclamation wireless report mismatch'; END IF;
 ELSE
  IF FOUND OR p_source_reports IS DISTINCT FROM 0::bigint OR p_retained_reports IS DISTINCT FROM 0::bigint OR p_expired_reports IS DISTINCT FROM 0::bigint
   OR (b.stream<>'observations' AND c.summarized_records<>0)
  THEN RAISE EXCEPTION 'A reclamation unexpected report coverage'; END IF;
 END IF;
 IF a.reclaimed_at IS NOT NULL THEN RETURN QUERY SELECT 0::bigint,true; RETURN; END IF;
 -- Recursive DHCPv6 relay reference is deferred while options and
 -- messages are removed together. Immediate keys remain enforced.
 SET CONSTRAINTS ALL DEFERRED;
 CASE b.stream
 WHEN 'observations' THEN
  DELETE FROM pathfinder_a_stage.sensor_observation_dhcp_v6_option d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_dhcp_v6 d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_lacp_tlvs d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_lacp d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_igmp_groups d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_igmp d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_ospf d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_eigrp_tlvs d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_eigrp d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_nbns_records_nb_addresses d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_nbns_records d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_nbns_questions d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_nbns d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_llmnr_records_nb_addresses d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_llmnr_records d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_llmnr_questions d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_llmnr d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_radius_attributes d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_radius d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_eapol d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_nd_options d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_nd d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_dhcp_v4_options d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_dhcp_v4 d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_lldp_tlvs d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_lldp d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_cdp_tlvs_addresses d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_cdp_tlvs d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_cdp d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_stp_mstp_instances d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_stp d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_fragment d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_vlan_tag d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation_control d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_enrichment_name d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_dns_record d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_dns_question d USING pathfinder_a_stage.sensor_observation p WHERE d.observation_id=p.observation_id AND d.observation_at=p.observed_at AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_observation WHERE batch_id=p_batch;
  GET DIAGNOSTICS n=ROW_COUNT;
 WHEN 'conntrack' THEN

  DELETE FROM pathfinder_a_stage.sensor_conntrack_event WHERE batch_id=p_batch;
  GET DIAGNOSTICS n=ROW_COUNT;
 WHEN 'identity' THEN
  DELETE FROM pathfinder_a_stage.sensor_identity_endpoint d USING pathfinder_a_stage.sensor_identity_snapshot p WHERE d.snapshot_id=p.snapshot_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_identity_snapshot WHERE batch_id=p_batch;
  GET DIAGNOSTICS n=ROW_COUNT;
 WHEN 'health' THEN
  DELETE FROM pathfinder_a_stage.sensor_health_lifecycle d USING pathfinder_a_stage.sensor_health p WHERE d.health_id=p.health_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_health_storage d USING pathfinder_a_stage.sensor_health p WHERE d.health_id=p.health_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_health_interface d USING pathfinder_a_stage.sensor_health p WHERE d.health_id=p.health_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_health WHERE batch_id=p_batch;
  GET DIAGNOSTICS n=ROW_COUNT;
 WHEN 'wifi' THEN
  DELETE FROM pathfinder_a_stage.sensor_wifi_ie d USING pathfinder_a_stage.sensor_wifi_observation p WHERE d.observation_id=p.observation_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_wifi_suite d USING pathfinder_a_stage.sensor_wifi_observation p WHERE d.observation_id=p.observation_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_wifi_observation WHERE batch_id=p_batch;
  GET DIAGNOSTICS n=ROW_COUNT;
 WHEN 'bluetooth_classic' THEN
  DELETE FROM pathfinder_a_stage.sensor_bt_classic_eir d USING pathfinder_a_stage.sensor_bt_classic_observation p WHERE d.observation_id=p.observation_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_bt_classic_service d USING pathfinder_a_stage.sensor_bt_classic_observation p WHERE d.observation_id=p.observation_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_bt_classic_observation WHERE batch_id=p_batch;
  GET DIAGNOSTICS n=ROW_COUNT;
 WHEN 'bluetooth_le' THEN
  DELETE FROM pathfinder_a_stage.sensor_ble_manufacturer d USING pathfinder_a_stage.sensor_ble_observation p WHERE d.observation_id=p.observation_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_ble_ad d USING pathfinder_a_stage.sensor_ble_observation p WHERE d.observation_id=p.observation_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_ble_service d USING pathfinder_a_stage.sensor_ble_observation p WHERE d.observation_id=p.observation_id AND p.batch_id=p_batch;
  DELETE FROM pathfinder_a_stage.sensor_ble_observation WHERE batch_id=p_batch;
  GET DIAGNOSTICS n=ROW_COUNT;
 ELSE RAISE EXCEPTION 'unmapped A reclamation family';
 END CASE;
 IF n<>b.record_count THEN RAISE EXCEPTION 'A reclamation parent count mismatch'; END IF;
 SET CONSTRAINTS ALL IMMEDIATE;
 UPDATE pathfinder_a_stage.batch_completion SET reclaimed_at=clock_timestamp() WHERE batch_id=p_batch AND reclaimed_at IS NULL;
 RETURN QUERY SELECT n,false;
END $reclaim$;
REVOKE ALL ON FUNCTION pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint) FROM PUBLIC;
