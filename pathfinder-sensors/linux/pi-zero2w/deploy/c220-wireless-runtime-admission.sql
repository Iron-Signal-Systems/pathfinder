-- Explicit offline activation after staged wireless schema, retention and
-- current V7 admission. Not a default migration or install hook.
SELECT set_config('pathfinder.wireless_authorization', :'authorization',true),
 set_config('pathfinder.wireless_writer_role', :'writer_role',true),
 set_config('pathfinder.wireless_verifier_role', :'verifier_role',true);
CREATE FUNCTION pathfinder.pin_wireless_fact_keys(p_stream text,p_digests bytea[])
RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp
AS $pin$
DECLARE relation_name text; n bigint;
BEGIN
 relation_name:=CASE p_stream WHEN 'wifi' THEN 'sensor_wifi_fact' WHEN 'bluetooth_classic' THEN 'sensor_bt_classic_fact' WHEN 'bluetooth_le' THEN 'sensor_ble_fact' ELSE NULL END;
 IF relation_name IS NULL OR p_digests IS NULL OR cardinality(p_digests) NOT BETWEEN 1 AND 4096 OR EXISTS(SELECT 1 FROM unnest(p_digests) d WHERE d IS NULL OR octet_length(d)<>32) THEN RAISE EXCEPTION 'invalid wireless fact pin'; END IF;
 EXECUTE format('SELECT count(*) FROM (SELECT fact_id FROM pathfinder.%I WHERE fact_sha256=ANY($1) ORDER BY fact_sha256 FOR KEY SHARE) x',relation_name) INTO n USING p_digests;
 RETURN n;
END
$pin$;
REVOKE ALL ON FUNCTION pathfinder.pin_wireless_fact_keys(text,bytea[]) FROM PUBLIC;
DO $activate$
DECLARE a text:=current_setting('pathfinder.wireless_writer_role');
 b text:=current_setting('pathfinder.wireless_verifier_role'); n text; seq text;
 roster constant text[]:=ARRAY['sensor_wifi_fact','sensor_wifi_suite','sensor_wifi_ie','sensor_wifi_observation','sensor_bt_classic_fact','sensor_bt_classic_service','sensor_bt_classic_eir','sensor_bt_classic_observation','sensor_ble_fact','sensor_ble_service','sensor_ble_ad','sensor_ble_manufacturer','sensor_ble_observation'];
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR current_setting('pathfinder.wireless_authorization')<>'I_APPROVE_WIRELESS_RELATIONAL_ADMISSION'
 OR a=b OR (SELECT count(*) FROM pg_roles WHERE rolname IN(a,b) AND NOT(rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls))<>2
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_v7_check' AND convalidated)
 OR (SELECT count(*) FROM pathfinder.sensor_retention_floor WHERE stream IN('wifi','bluetooth_classic','bluetooth_le'))<>3
 THEN RAISE EXCEPTION 'wireless schema/role activation prerequisites missing'; END IF;
 ALTER TABLE pathfinder.sensor_segment DROP CONSTRAINT sensor_segment_stream_check;
 ALTER TABLE pathfinder.sensor_segment ADD CONSTRAINT sensor_segment_stream_check CHECK(stream IN('observations','conntrack','identity','health','wifi','bluetooth_classic','bluetooth_le'));
 ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_stream_check;
 ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_stream_check CHECK(stream IN('observations','conntrack','identity','health','wifi','bluetooth_classic','bluetooth_le'));
 ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_wire_schema_wireless_check CHECK(
 (stream='observations' AND schema_version IN('5','6','7')) OR (stream IN('conntrack','identity','wifi','bluetooth_classic','bluetooth_le') AND schema_version='1') OR (stream='health' AND schema_version='2'));
 ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v7_check;
 -- COPY staging requires database TEMP even when PUBLIC has been revoked.
 -- Grant only to the previously validated writer, never the verifier.
 EXECUTE format('GRANT TEMPORARY ON DATABASE %I TO %I',current_database(),a);
 IF NOT has_database_privilege(a,current_database(),'TEMPORARY') THEN
  RAISE EXCEPTION 'wireless writer temporary staging authority missing';
 END IF;
 FOREACH n IN ARRAY roster LOOP
  EXECUTE format('GRANT SELECT, INSERT ON pathfinder.%I TO %I',n,a);
  EXECUTE format('GRANT SELECT ON pathfinder.%I TO %I',n,b);
  IF right(n,5)='_fact' THEN
   seq:=pg_get_serial_sequence('pathfinder.'||n,'fact_id');
   IF seq IS NULL THEN RAISE EXCEPTION 'missing wireless fact identity'; END IF;
   EXECUTE format('GRANT USAGE ON SEQUENCE %s TO %I',seq,a);
  END IF;
  IF has_table_privilege(a,'pathfinder.'||n,'UPDATE,DELETE,TRUNCATE,TRIGGER,REFERENCES') OR has_any_column_privilege(a,'pathfinder.'||n,'UPDATE,REFERENCES')
  OR has_table_privilege(b,'pathfinder.'||n,'INSERT,UPDATE,DELETE,TRUNCATE,TRIGGER,REFERENCES') OR has_any_column_privilege(b,'pathfinder.'||n,'INSERT,UPDATE,REFERENCES') THEN RAISE EXCEPTION 'unsafe wireless role privileges'; END IF;
 END LOOP;
 EXECUTE format('GRANT EXECUTE ON FUNCTION pathfinder.lock_wireless_retention_range(text,bigint,bigint),pathfinder.pin_wireless_fact_keys(text,bytea[]),pathfinder.lock_sensor_retention_floor(text) TO %I',a);
 EXECUTE format('GRANT SELECT ON pathfinder.sensor_retention_floor TO %I',b);
 EXECUTE format('GRANT EXECUTE ON FUNCTION pathfinder.wireless_ns_day(bigint),pathfinder.wireless_measurement_valid(bigint,integer,integer,bigint,bigint),pathfinder.wireless_address_valid(text,bytea,text,boolean),pathfinder.wireless_selector_list_valid(bytea[]) TO %I',a);
 IF has_schema_privilege(a,'pathfinder','CREATE') OR has_schema_privilege(b,'pathfinder','CREATE') OR has_function_privilege(b,'pathfinder.pin_wireless_fact_keys(text,bytea[])','EXECUTE') OR has_function_privilege(b,'pathfinder.lock_wireless_retention_range(text,bigint,bigint)','EXECUTE') THEN RAISE EXCEPTION 'unsafe wireless authority'; END IF;
END
$activate$;
SELECT 'WIRELESS_RELATIONAL_RUNTIME_ADMISSION_PREPARED' AS result;
