-- Isolated transaction, rollback. Source admission remains unchanged
-- outside this fixture. All three source families, no dictionary in A.
INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name)
 VALUES('00000000-0000-0000-0000-000000000081','stage-wireless','fixture','Wireless staging');
INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 SELECT id::uuid,'00000000-0000-0000-0000-000000000081',stream,'a-stage-'||stream,'1',repeat('a',64),1,2,now(),'fixture','1970-01-01','1970-01-01 00:04:59+00'
 FROM (VALUES ('00000000-0000-0000-0000-000000000082','wifi'),('00000000-0000-0000-0000-000000000083','bluetooth_classic'),('00000000-0000-0000-0000-000000000084','bluetooth_le')) v(id,stream);
INSERT INTO pathfinder_a_stage.sensor_wifi_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,ssid,pairwise_cipher_count)
 VALUES ('1970-01-01','00000000-0000-0000-0000-000000000090','00000000-0000-0000-0000-000000000081','00000000-0000-0000-0000-000000000082',1,0,300,1,299000000000,2,'epoch','radio0','passive_frame','driver_clock','beacon','complete',''::bytea,2);
INSERT INTO pathfinder_a_stage.sensor_bt_classic_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,address_kind,address_value,service_count)
 VALUES ('1970-01-01','00000000-0000-0000-0000-000000000091','00000000-0000-0000-0000-000000000081','00000000-0000-0000-0000-000000000083',1,0,300,1,299000000000,2,'epoch','radio0','passive_report','driver_clock','inquiry_result','complete','classic_bdaddr',decode('001122334455','hex'),1);
INSERT INTO pathfinder_a_stage.sensor_ble_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,address_kind,address_value,manufacturer_count)
 VALUES ('1970-01-01','00000000-0000-0000-0000-000000000092','00000000-0000-0000-0000-000000000081','00000000-0000-0000-0000-000000000084',1,0,300,1,299000000000,2,'epoch','radio0','passive_report','driver_clock','advertisement','complete','random',decode('001122334455','hex'),1);
INSERT INTO pathfinder_a_stage.sensor_wifi_suite(observation_id,kind,ordinal,selector)
 SELECT '00000000-0000-0000-0000-000000000090','pairwise',n,decode('000fac04','hex') FROM generate_series(0,1) n;
INSERT INTO pathfinder_a_stage.sensor_bt_classic_service VALUES ('00000000-0000-0000-0000-000000000091',0,16,decode('180f','hex'));
INSERT INTO pathfinder_a_stage.sensor_ble_manufacturer VALUES ('00000000-0000-0000-0000-000000000092',0,65535);
DO $test$
BEGIN
 IF (SELECT count(*) FROM pathfinder_a_stage.sensor_wifi_suite)<>2
 OR (SELECT ssid FROM pathfinder_a_stage.sensor_wifi_observation) IS DISTINCT FROM ''::bytea
 OR (SELECT report_count FROM pathfinder_a_stage.sensor_ble_observation)<>2
 THEN RAISE EXCEPTION 'wireless exact typed evidence mismatch'; END IF;
 -- Exact cache read admitted; old scan_result cannot claim cache read time.
 UPDATE pathfinder_a_stage.sensor_wifi_observation SET kind='cache_read',capture_method='cached_report',timestamp_source='api_report',bssid='02:11:22:33:44:55';
 BEGIN
 UPDATE pathfinder_a_stage.sensor_wifi_observation SET kind='scan_result';
 RAISE EXCEPTION 'cache retrieval mislabeled as scan';
 EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN
 UPDATE pathfinder_a_stage.sensor_wifi_observation SET transmitter='02:11:22:33:44:55';
 RAISE EXCEPTION 'cache retrieval invented frame role';
 EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN
 UPDATE pathfinder_a_stage.sensor_wifi_observation SET timestamp_source='driver_clock';
 RAISE EXCEPTION 'cache retrieval mislabeled as RF time';
 EXCEPTION WHEN check_violation THEN NULL; END;
 IF EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder_a_stage' AND c.relname LIKE 'sensor_%_fact') THEN RAISE EXCEPTION 'duplicated A dictionary'; END IF;
 BEGIN
 INSERT INTO pathfinder_a_stage.sensor_wifi_observation SELECT (jsonb_populate_record(NULL::pathfinder_a_stage.sensor_wifi_observation,to_jsonb(o)||jsonb_build_object('observation_id','00000000-0000-0000-0000-000000000099'))).* FROM pathfinder_a_stage.sensor_wifi_observation o;
 RAISE EXCEPTION 'duplicate source ordinal accepted';
 EXCEPTION WHEN unique_violation THEN NULL; END;
 BEGIN
 DELETE FROM pathfinder_a_stage.sensor_wifi_observation;
 RAISE EXCEPTION 'child orphaned';
 EXCEPTION WHEN foreign_key_violation OR restrict_violation THEN NULL; END;
 BEGIN
 UPDATE pathfinder_a_stage.sensor_ble_observation SET address_value=NULL;
 RAISE EXCEPTION 'invalid address accepted';
 EXCEPTION WHEN check_violation THEN NULL; END;
END $test$;
SELECT 'A_WIRELESS_STAGING_SCHEMA_FIXTURE_PASS' AS result;
