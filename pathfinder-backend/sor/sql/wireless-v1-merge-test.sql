-- After the staged schema and extraction fixtures, within rollback-only CI.
-- Discard the earlier artificial hourly row; merge uses its own exact keys.
DELETE FROM pathfinder_correlation.wireless_hourly_relationship;
DELETE FROM pathfinder_correlation.wireless_relationship;
INSERT INTO pathfinder.sensor_batch_index_completion(batch_id,indexed_record_count,indexer_version)
 SELECT batch_id,record_count,'fixture' FROM pathfinder.sensor_batch;
DO $test$
DECLARE r record;
BEGIN
 SELECT * INTO r FROM pathfinder_correlation.merge_wireless_candidate_batch('00000000-0000-0000-0000-000000000002',1,100);
 IF r.source_records<>2 OR r.represented_reports<>3001 OR r.relationship_keys<>4 OR r.relationship_sightings<>9001 OR r.already_complete THEN RAISE EXCEPTION 'Wi-Fi merge mismatch: %',r; END IF;
 SELECT * INTO r FROM pathfinder_correlation.merge_wireless_candidate_batch('00000000-0000-0000-0000-000000000002',2,100);
 IF NOT r.already_complete OR r.relationship_sightings<>9001 THEN RAISE EXCEPTION 'replay mismatch'; END IF;
 SELECT * INTO r FROM pathfinder_correlation.merge_wireless_candidate_batch('00000000-0000-0000-0000-000000000004',1,100);
 IF r.source_records<>1 OR r.represented_reports<>7 OR r.relationship_keys<>3 OR r.relationship_sightings<>21 THEN RAISE EXCEPTION 'classic merge mismatch: %',r; END IF;
 SELECT * INTO r FROM pathfinder_correlation.merge_wireless_candidate_batch('00000000-0000-0000-0000-000000000005',1,100);
 IF r.source_records<>2 OR r.represented_reports<>22 OR r.relationship_keys<>4 OR r.relationship_sightings<>44 THEN RAISE EXCEPTION 'BLE merge mismatch: %',r; END IF;
 IF (SELECT count(*) FROM pathfinder_correlation.wireless_hourly_relationship)<>11 OR
 (SELECT sum(report_count) FROM pathfinder_correlation.wireless_hourly_relationship)<>9066 OR
 (SELECT count(*) FROM pathfinder_correlation.wireless_batch_coverage)<>3
 THEN RAISE EXCEPTION 'wireless hourly totals mismatch'; END IF;
END $test$;
-- A second original with identical Wi-Fi relationship and different time
-- /measurement evidence must reuse the relationship and hourly key.
INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 VALUES('00000000-0000-0000-0000-000000000012','00000000-0000-0000-0000-000000000001','wifi','second','1',repeat('d',64),1,2,now(),'fixture','1970-01-01','1970-01-01 00:09:59+00');
INSERT INTO pathfinder.sensor_batch_index_completion VALUES('00000000-0000-0000-0000-000000000012',2,'fixture',now());
INSERT INTO pathfinder.sensor_wifi_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,fact_id,rssi_count,rssi_min,rssi_max,rssi_sum)
 SELECT '1970-01-01',CASE n WHEN 1 THEN '00000000-0000-0000-0000-000000000013'::uuid ELSE '00000000-0000-0000-0000-000000000014'::uuid END,
 '00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000012',n,300000000000,300,300000000001,599000000000,2,'epoch','wlan0','passive_frame','driver_clock','beacon','complete',fact_id,2,-70,-60,-130
 FROM pathfinder.sensor_wifi_fact CROSS JOIN generate_series(1,2) n WHERE ssid=''::bytea;
DO $test$
DECLARE r record;
BEGIN
 -- Key capacity fails after provisional writes; subtransaction rollback
 -- must leave no partial dictionary, hourly count or coverage change.
 BEGIN
  PERFORM * FROM pathfinder_correlation.merge_wireless_candidate_batch('00000000-0000-0000-0000-000000000012',1,1);
  RAISE EXCEPTION 'capacity guard missing' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL; END;
 IF (SELECT sum(report_count) FROM pathfinder_correlation.wireless_hourly_relationship)<>9066 OR
 EXISTS(SELECT 1 FROM pathfinder_correlation.wireless_batch_coverage WHERE batch_id='00000000-0000-0000-0000-000000000012')
 THEN RAISE EXCEPTION 'partial correlation survived'; END IF;
 SELECT * INTO r FROM pathfinder_correlation.merge_wireless_candidate_batch('00000000-0000-0000-0000-000000000012',1,100);
 IF r.relationship_keys<>3 OR r.relationship_sightings<>12 OR r.represented_reports<>4 THEN RAISE EXCEPTION 'multi-window distinct count mismatch: %',r; END IF;
 IF (SELECT count(*) FROM pathfinder_correlation.wireless_hourly_relationship)<>11 OR
 (SELECT count(*) FROM pathfinder_correlation.wireless_relationship)<>11 OR
 (SELECT count(*) FROM pathfinder_correlation.wireless_hourly_relationship h JOIN pathfinder_correlation.wireless_relationship d USING(relationship_id)
  WHERE d.kind='wifi_bssid_ssid' AND h.report_count=3004 AND h.first_ns=1 AND h.last_ns=599000000000 AND h.rssi_count=4 AND h.rssi_sum=-260 AND h.rssi_min=-70 AND h.rssi_max=-60)<>1
 THEN RAISE EXCEPTION 'exact repeat merge mismatch'; END IF;
END $test$;
SELECT 'WIRELESS_HOURLY_MERGE_FIXTURE_PASS' AS result;
