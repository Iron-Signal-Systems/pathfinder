-- Disposable CI fixture only. Run inside transaction; rollback afterwards.
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres' THEN RAISE EXCEPTION 'fixture database required'; END IF;
END $guard$;
INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name)
 VALUES('00000000-0000-0000-0000-000000000001','wireless-test','fixture','Wireless fixture');
INSERT INTO pathfinder.sensor_wifi_fact(fact_sha256,bssid,ssid,pairwise_cipher_count)
 VALUES(decode(repeat('01',32),'hex'),'02:11:22:33:44:55',''::bytea,2);
INSERT INTO pathfinder.sensor_wifi_suite(fact_id,kind,ordinal,selector)
 SELECT fact_id,'pairwise',n,decode('000fac04','hex') FROM pathfinder.sensor_wifi_fact CROSS JOIN generate_series(0,1) n;
INSERT INTO pathfinder.sensor_wifi_fact(fact_sha256,bssid,ssid)
 VALUES(decode(repeat('02',32),'hex'),'02:11:22:33:44:55',NULL);
INSERT INTO pathfinder.sensor_ble_fact(fact_sha256,address_kind,address_value,service_count)
 VALUES(decode(repeat('03',32),'hex'),'public',decode('001122334455','hex'),2),
 (decode(repeat('04',32),'hex'),'random',decode('001122334455','hex'),0);
INSERT INTO pathfinder.sensor_ble_service(fact_id,ordinal,uuid_width,uuid_bytes)
 SELECT fact_id,n,16,decode('180f','hex') FROM pathfinder.sensor_ble_fact CROSS JOIN generate_series(0,1) n WHERE address_kind='public';
INSERT INTO pathfinder.sensor_bt_classic_fact(fact_sha256,address_kind,address_value,class_of_device)
 VALUES(decode(repeat('05',32),'hex'),'classic_bdaddr',decode('001122334455','hex'),16777215);
DO $test$
BEGIN
 IF (SELECT count(*) FROM pathfinder.sensor_wifi_fact WHERE ssid IS NULL)<>1 OR
 (SELECT count(*) FROM pathfinder.sensor_wifi_fact WHERE ssid=''::bytea)<>1 OR
 (SELECT count(*) FROM pathfinder.sensor_wifi_suite)<>2 OR
 (SELECT count(*) FROM pathfinder.sensor_ble_fact WHERE address_value=decode('001122334455','hex'))<>2 OR
 (SELECT count(*) FROM pathfinder.sensor_ble_service)<>2
 THEN RAISE EXCEPTION 'exact fact storage mismatch'; END IF;
 IF NOT pathfinder.wireless_measurement_valid(3000,-72,-66,-207000,3000)
 OR pathfinder.wireless_measurement_valid(2,-72,-66,-144,2)
 OR pathfinder.wireless_measurement_valid(NULL,0,NULL,NULL,2)
 OR pathfinder.wireless_measurement_valid(9223372036854775807,2,2,9223372036854775807,9223372036854775807)
 OR pathfinder.wireless_ns_day(-1)<>date '1969-12-31'
 OR pathfinder.wireless_ns_day(86400000000000)<>date '1970-01-02'
 THEN RAISE EXCEPTION 'measurement/time validation mismatch'; END IF;
 BEGIN
 INSERT INTO pathfinder.sensor_ble_fact(fact_sha256,address_kind,address_value) VALUES(decode(repeat('06',32),'hex'),'public',NULL);
 RAISE EXCEPTION 'invalid address accepted';
 EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN
 INSERT INTO pathfinder_correlation.wireless_relationship(relationship_sha256,stream,schema_version,kind,subject_kind,subject_value)
 VALUES(decode(repeat('07',32),'hex'),'wifi',1,'wifi_bssid_ssid','bssid',decode('021122334455','hex'));
 RAISE EXCEPTION 'missing typed object accepted';
 EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN
 INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 VALUES('00000000-0000-0000-0000-000000000002','00000000-0000-0000-0000-000000000001','wifi','test','1',repeat('a',64),1,1,now(),'fixture',now(),now());
 RAISE EXCEPTION 'wireless admission enabled prematurely';
 EXCEPTION WHEN check_violation THEN NULL; END;
END $test$;
INSERT INTO pathfinder_correlation.wireless_relationship(relationship_sha256,stream,schema_version,kind,subject_kind,subject_value,object_bytes)
 VALUES(decode(repeat('08',32),'hex'),'wifi',1,'wifi_bssid_ssid','bssid',decode('021122334455','hex'),''::bytea);
CREATE TABLE pathfinder_correlation.wireless_hourly_fixture PARTITION OF pathfinder_correlation.wireless_hourly_relationship
 FOR VALUES FROM ('1970-01-01') TO ('1970-01-02');
INSERT INTO pathfinder_correlation.wireless_hourly_relationship(cohort_day,hour_start_ns,relationship_id,sensor_id,capture_instance,interface_name,capture_method,timestamp_source,projection_version,first_ns,last_ns,report_count,rssi_count,rssi_min,rssi_max,rssi_sum)
 SELECT '1970-01-01',0,relationship_id,'00000000-0000-0000-0000-000000000001','epoch','wlan0','passive_frame','driver_clock',1,1,299000000000,3000,3000,-72,-66,-207000 FROM pathfinder_correlation.wireless_relationship;
DO $test$
BEGIN
 BEGIN
 INSERT INTO pathfinder_correlation.wireless_hourly_relationship SELECT * FROM pathfinder_correlation.wireless_hourly_relationship;
 RAISE EXCEPTION 'duplicate NULL scope accepted';
 EXCEPTION WHEN unique_violation THEN NULL; END;
 BEGIN
 DELETE FROM pathfinder_correlation.wireless_relationship;
 RAISE EXCEPTION 'referenced dictionary deleted';
 EXCEPTION WHEN foreign_key_violation OR restrict_violation THEN NULL; END;
END $test$;
-- Test source parent only after explicitly relaxing admission inside this
-- rolled-back disposable fixture. Never part of the staged schema.
ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_stream_check;
ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v6_check;
INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 VALUES('00000000-0000-0000-0000-000000000002','00000000-0000-0000-0000-000000000001','wifi','test','1',repeat('a',64),1,1,now(),'fixture','1970-01-01','1970-01-01 00:04:59+00');
CREATE TABLE pathfinder.sensor_wifi_fixture PARTITION OF pathfinder.sensor_wifi_observation FOR VALUES FROM ('1970-01-01') TO ('1970-01-02');
INSERT INTO pathfinder.sensor_wifi_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,fact_id)
 SELECT '1970-01-01','00000000-0000-0000-0000-000000000003','00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000002',1,0,300,1,299000000000,3000,'epoch','wlan0','passive_frame','driver_clock','beacon','complete',fact_id FROM pathfinder.sensor_wifi_fact WHERE ssid=''::bytea;
DO $test$
BEGIN
 BEGIN
 UPDATE pathfinder.sensor_wifi_observation SET last_ns=300000000000;
 RAISE EXCEPTION 'window end accepted';
 EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN
 DELETE FROM pathfinder.sensor_wifi_fact WHERE ssid=''::bytea;
 RAISE EXCEPTION 'referenced fact deleted';
 EXCEPTION WHEN foreign_key_violation OR restrict_violation THEN NULL; END;
END $test$;
SELECT 'WIRELESS_V1_STAGED_SCHEMA_FIXTURE_PASS' AS result;
