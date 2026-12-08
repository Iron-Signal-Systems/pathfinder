-- Run after wireless-v1-stage-test.sql, in the same disposable transaction.
-- Existing fixture contains one Wi-Fi source and a duplicate suite selector.
UPDATE pathfinder.sensor_wifi_fact SET advertised_channel=36 WHERE ssid=''::bytea;
INSERT INTO pathfinder.sensor_wifi_fact(fact_sha256,bssid,station,status_code)
 VALUES(decode(repeat('09',32),'hex'),'02:11:22:33:44:55','02:11:22:33:44:66',0);
INSERT INTO pathfinder.sensor_wifi_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,fact_id)
 SELECT '1970-01-01','00000000-0000-0000-0000-000000000009','00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000002',2,0,300,3,3,1,'epoch','wlan0','passive_frame','driver_clock','association_response','complete',fact_id FROM pathfinder.sensor_wifi_fact WHERE station IS NOT NULL;
UPDATE pathfinder.sensor_batch SET record_count=2 WHERE batch_id='00000000-0000-0000-0000-000000000002';
UPDATE pathfinder.sensor_bt_classic_fact SET reported_name=''::bytea,service_count=2;
INSERT INTO pathfinder.sensor_bt_classic_service(fact_id,ordinal,uuid_width,uuid_bytes)
 SELECT fact_id,n,16,decode('180f','hex') FROM pathfinder.sensor_bt_classic_fact CROSS JOIN generate_series(0,1) n;
UPDATE pathfinder.sensor_ble_fact SET reported_name=decode('41','hex'),appearance=0,manufacturer_count=2 WHERE address_kind='public';
INSERT INTO pathfinder.sensor_ble_manufacturer(fact_id,ordinal,company_identifier)
 SELECT fact_id,n,65535 FROM pathfinder.sensor_ble_fact CROSS JOIN generate_series(0,1) n WHERE address_kind='public';
INSERT INTO pathfinder.sensor_ble_fact(fact_sha256,address_kind,reported_name)
 VALUES(decode(repeat('0a',32),'hex'),'anonymous',decode('41','hex'));
INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 VALUES('00000000-0000-0000-0000-000000000004','00000000-0000-0000-0000-000000000001','bluetooth_classic','test','1',repeat('b',64),1,1,now(),'fixture','1970-01-01','1970-01-01'),
 ('00000000-0000-0000-0000-000000000005','00000000-0000-0000-0000-000000000001','bluetooth_le','test','1',repeat('c',64),1,2,now(),'fixture','1970-01-01','1970-01-01');
CREATE TABLE pathfinder.sensor_classic_extract_fixture PARTITION OF pathfinder.sensor_bt_classic_observation FOR VALUES FROM ('1970-01-01') TO ('1970-01-02');
CREATE TABLE pathfinder.sensor_ble_extract_fixture PARTITION OF pathfinder.sensor_ble_observation FOR VALUES FROM ('1970-01-01') TO ('1970-01-02');
INSERT INTO pathfinder.sensor_bt_classic_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,fact_id)
 SELECT '1970-01-01','00000000-0000-0000-0000-000000000006','00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000004',1,0,300,5,9,7,'epoch','hci0','active_discovery','api_report','inquiry_result','complete',fact_id FROM pathfinder.sensor_bt_classic_fact;
INSERT INTO pathfinder.sensor_ble_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,fact_id)
 SELECT '1970-01-01',CASE WHEN address_kind='public' THEN '00000000-0000-0000-0000-000000000007'::uuid ELSE '00000000-0000-0000-0000-000000000008'::uuid END,'00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000005',CASE WHEN address_kind='public' THEN 1 ELSE 2 END,0,300,5,9,11,'epoch','hci0','passive_report','api_report','advertisement','complete',fact_id FROM pathfinder.sensor_ble_fact WHERE address_kind IN ('public','anonymous');
CREATE TEMP TABLE wireless_extraction_fixture ON COMMIT DROP AS
 SELECT * FROM pathfinder_correlation.extract_wireless_window('00000000-0000-0000-0000-000000000002','wifi','1970-01-01','1970-01-01',1,2)
 UNION ALL SELECT * FROM pathfinder_correlation.extract_wireless_window('00000000-0000-0000-0000-000000000004','bluetooth_classic','1970-01-01','1970-01-01',1,1)
 UNION ALL SELECT * FROM pathfinder_correlation.extract_wireless_window('00000000-0000-0000-0000-000000000005','bluetooth_le','1970-01-01','1970-01-01',1,2);
DO $test$
BEGIN
 IF (SELECT count(*) FROM wireless_extraction_fixture)<>11 OR
 (SELECT count(DISTINCT kind) FROM wireless_extraction_fixture)<>11 OR
 (SELECT sum(report_count) FROM wireless_extraction_fixture)<>9066 OR
 (SELECT count(*) FROM wireless_extraction_fixture WHERE kind='wifi_bssid_ssid' AND object_bytes=''::bytea AND report_count=3000 AND first_ns=1 AND last_ns=299000000000)<>1 OR
 (SELECT count(*) FROM wireless_extraction_fixture WHERE kind='wifi_bssid_security' AND pairwise_ciphers=ARRAY[decode('000fac04','hex'),decode('000fac04','hex')] AND akm_suites IS NULL)<>1 OR
 (SELECT count(*) FROM wireless_extraction_fixture WHERE kind='wifi_association_frame' AND association_status=0 AND report_count=1 AND subject_value=decode('021122334466','hex') AND object_bytes=decode('021122334455','hex'))<>1 OR
 (SELECT count(*) FROM wireless_extraction_fixture WHERE kind='ble_address_service' AND report_count=11 AND object_uuid_width=16 AND object_bytes=decode('180f','hex') AND subject_kind='public')<>1 OR
 (SELECT count(*) FROM wireless_extraction_fixture WHERE kind='ble_address_manufacturer' AND report_count=11 AND object_number=65535)<>1 OR
 (SELECT count(*) FROM wireless_extraction_fixture WHERE subject_kind='anonymous')<>0
 THEN RAISE EXCEPTION 'wireless exact extraction mismatch'; END IF;
 BEGIN
 PERFORM * FROM pathfinder_correlation.extract_wireless_window('00000000-0000-0000-0000-000000000002','wifi','1970-01-01','1970-01-01',1,4097);
 RAISE EXCEPTION 'oversized extraction accepted' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL; END;
END $test$;
SELECT 'WIRELESS_EXACT_EXTRACTION_FIXTURE_PASS' AS result;
