-- Isolated C wireless primary representation. Exact scoped fact dictionary
-- includes ordered typed child arrays. Summary merges only identical scope,
-- fact, window start AND width. Events preserve original identity.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 OR to_regnamespace('pathfinder_c_retained') IS NULL
 THEN RAISE EXCEPTION 'empty isolated C candidate required'; END IF;
END $guard$;
-- wifi: explicit fact roster; preserve ordered children, NULL vs
-- empty source lists via scalar list counts, and exact binary values.
DO $roster$ BEGIN
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_wifi_observation'::regclass AND attnum>0 AND NOT attisdropped)<>50 THEN RAISE EXCEPTION 'wireless parent roster drift'; END IF;
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_wifi_suite'::regclass AND attnum>0 AND NOT attisdropped)<>4 THEN RAISE EXCEPTION 'wireless child roster drift'; END IF;
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_wifi_ie'::regclass AND attnum>0 AND NOT attisdropped)<>6 THEN RAISE EXCEPTION 'wireless child roster drift'; END IF;
END $roster$;
CREATE TYPE pathfinder_c_retained.sensor_wifi_suite_tuple AS (kind text,ordinal integer,selector bytea);
CREATE TYPE pathfinder_c_retained.sensor_wifi_ie_tuple AS (ordinal integer,element_id integer,extension_id integer,declared_length integer,decode_state text);
CREATE TYPE pathfinder_c_retained.sensor_wifi_tuple AS (
 sensor_id uuid,
 stream text,
 window_seconds integer,
 capture_instance text,
 interface_name text,
 interface_index integer,
 radio_id text,
 capture_method text,
 timestamp_source text,
 kind text,
 decode_state text,
 bssid macaddr,
 transmitter macaddr,
 receiver macaddr,
 source macaddr,
 destination macaddr,
 station macaddr,
 ssid bytea,
 observed_frequency_mhz integer,
 advertised_channel integer,
 observed_channel_width_mhz integer,
 frame_type integer,
 frame_subtype integer,
 capability_bits integer,
 status_code integer,
 listen_interval integer,
 current_ap macaddr,
 rsn_version integer,
 rsn_capabilities integer,
 group_cipher bytea,
 group_management_cipher bytea,
 pairwise_cipher_count integer,
 akm_count integer,
 ie_count integer,
 suite_rows pathfinder_c_retained.sensor_wifi_suite_tuple[],
 ie_rows pathfinder_c_retained.sensor_wifi_ie_tuple[]
);
CREATE TABLE pathfinder_c_retained.sensor_wifi_fact (
 fact_key bytea PRIMARY KEY CHECK(octet_length(fact_key)=32),
 fact pathfinder_c_retained.sensor_wifi_tuple NOT NULL
);
CREATE TABLE pathfinder_c_retained.sensor_wifi_window (
 cohort_day date NOT NULL,
 window_start_ns bigint NOT NULL,
 fact_key bytea NOT NULL REFERENCES pathfinder_c_retained.sensor_wifi_fact ON DELETE RESTRICT,
 -- Zero UUID denotes a merged repeatable report, never an event ID.
 event_id uuid NOT NULL,
 batch_id uuid REFERENCES pathfinder.sensor_batch ON DELETE RESTRICT,
 source_ordinal bigint,
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 source_records bigint NOT NULL CHECK(source_records>0),
 report_count bigint NOT NULL CHECK(report_count>0),
 rssi_count bigint,rssi_min integer,rssi_max integer,rssi_sum bigint,
 tx_count bigint,tx_min integer,tx_max integer,tx_sum bigint,
 CHECK(cohort_day=pathfinder.wireless_ns_day(window_start_ns)),
 CHECK(first_ns>=window_start_ns AND last_ns>=first_ns),
 CHECK(pathfinder.wireless_measurement_valid(rssi_count,rssi_min,rssi_max,rssi_sum,report_count)),
 CHECK(pathfinder.wireless_measurement_valid(tx_count,tx_min,tx_max,tx_sum,report_count)),
 CHECK((event_id='00000000-0000-0000-0000-000000000000' AND batch_id IS NULL AND source_ordinal IS NULL)
 OR (event_id<>'00000000-0000-0000-0000-000000000000' AND batch_id IS NOT NULL AND source_ordinal IS NOT NULL AND source_ordinal>0 AND source_records=1 AND report_count=1 AND first_ns=last_ns)),
 PRIMARY KEY(cohort_day,window_start_ns,fact_key,event_id)
) PARTITION BY RANGE(cohort_day);
CREATE FUNCTION pathfinder_c_retained.prepare_sensor_wifi_worker() RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $prepare$
BEGIN
 CREATE TEMP TABLE pf_c_sensor_wifi_delta (
  cohort_day date,window_start_ns bigint,fact_key bytea,fact pathfinder_c_retained.sensor_wifi_tuple,
  event_id uuid,batch_id uuid,source_ordinal bigint,
  first_ns bigint,last_ns bigint,source_records bigint,report_count bigint,
  rssi_count bigint,rssi_min integer,rssi_max integer,rssi_sum bigint,
  tx_count bigint,tx_min integer,tx_max integer,tx_sum bigint
 ) ON COMMIT DELETE ROWS;
END $prepare$;
CREATE FUNCTION pathfinder_c_retained.merge_sensor_wifi(p_batch uuid,p_days date[])
RETURNS TABLE(summarized bigint,individual bigint,reports bigint)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $merge$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_wifi_delta) THEN RAISE EXCEPTION 'wireless worker delta not empty'; END IF;
 WITH src AS (
  SELECT o.cohort_day,o.window_start_ns,
   CASE WHEN o.kind IN ('association_request','association_response','reassociation_request','reassociation_response') THEN o.observation_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END AS event_id,
   CASE WHEN o.kind IN ('association_request','association_response','reassociation_request','reassociation_response') THEN o.batch_id END AS batch_id,
   CASE WHEN o.kind IN ('association_request','association_response','reassociation_request','reassociation_response') THEN o.source_ordinal END AS source_ordinal,
   o.first_ns,o.last_ns,o.report_count,o.rssi_count,o.rssi_min,o.rssi_max,o.rssi_sum,o.tx_count,o.tx_min,o.tx_max,o.tx_sum,
   ROW(o.sensor_id,
    o.stream,
    o.window_seconds,
    o.capture_instance,
    o.interface_name,
    o.interface_index,
    o.radio_id,
    o.capture_method,
    o.timestamp_source,
    o.kind,
    o.decode_state,
    o.bssid,
    o.transmitter,
    o.receiver,
    o.source,
    o.destination,
    o.station,
    o.ssid,
    o.observed_frequency_mhz,
    o.advertised_channel,
    o.observed_channel_width_mhz,
    o.frame_type,
    o.frame_subtype,
    o.capability_bits,
    o.status_code,
    o.listen_interval,
    o.current_ap,
    o.rsn_version,
    o.rsn_capabilities,
    o.group_cipher,
    o.group_management_cipher,
    o.pairwise_cipher_count,
    o.akm_count,
    o.ie_count,
    ARRAY(SELECT ROW(d.kind,d.ordinal,d.selector)::pathfinder_c_retained.sensor_wifi_suite_tuple FROM pathfinder_a_stage.sensor_wifi_suite d WHERE d.observation_id=o.observation_id ORDER BY d.kind,d.ordinal),
    ARRAY(SELECT ROW(d.ordinal,d.element_id,d.extension_id,d.declared_length,d.decode_state)::pathfinder_c_retained.sensor_wifi_ie_tuple FROM pathfinder_a_stage.sensor_wifi_ie d WHERE d.observation_id=o.observation_id ORDER BY d.ordinal))::pathfinder_c_retained.sensor_wifi_tuple AS fact
  FROM pathfinder_a_stage.sensor_wifi_observation o WHERE o.batch_id=p_batch AND o.cohort_day=ANY(p_days)
 ), keyed AS (
  SELECT *,sha256(record_send(fact)) AS fact_key FROM src
 )
 INSERT INTO pg_temp.pf_c_sensor_wifi_delta
 SELECT cohort_day,window_start_ns,fact_key,fact,event_id,batch_id,source_ordinal,
 min(first_ns),max(last_ns),count(*),sum(report_count)::bigint,
 sum(rssi_count)::bigint,min(rssi_min),max(rssi_max),sum(rssi_sum)::bigint,
 sum(tx_count)::bigint,min(tx_min),max(tx_max),sum(tx_sum)::bigint
 FROM keyed GROUP BY cohort_day,window_start_ns,fact_key,fact,event_id,batch_id,source_ordinal;
 INSERT INTO pathfinder_c_retained.sensor_wifi_fact(fact_key,fact)
 SELECT DISTINCT fact_key,fact FROM pg_temp.pf_c_sensor_wifi_delta ORDER BY fact_key
 ON CONFLICT(fact_key) DO NOTHING;
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_wifi_delta d LEFT JOIN pathfinder_c_retained.sensor_wifi_fact f USING(fact_key)
 WHERE f.fact_key IS NULL OR record_send(f.fact) IS DISTINCT FROM record_send(d.fact))
 THEN RAISE EXCEPTION 'wireless exact fact digest collision'; END IF;
 INSERT INTO pathfinder_c_retained.sensor_wifi_window AS w
 SELECT cohort_day,window_start_ns,fact_key,event_id,batch_id,source_ordinal,first_ns,last_ns,source_records,report_count,
 rssi_count,rssi_min,rssi_max,rssi_sum,tx_count,tx_min,tx_max,tx_sum
 FROM pg_temp.pf_c_sensor_wifi_delta ORDER BY cohort_day,window_start_ns,fact_key,event_id
 ON CONFLICT(cohort_day,window_start_ns,fact_key,event_id) DO UPDATE SET
 first_ns=least(w.first_ns,excluded.first_ns),last_ns=greatest(w.last_ns,excluded.last_ns),
 source_records=w.source_records+excluded.source_records,report_count=w.report_count+excluded.report_count,
 rssi_count=CASE WHEN w.rssi_count IS NULL AND excluded.rssi_count IS NULL THEN NULL ELSE coalesce(w.rssi_count,0)+coalesce(excluded.rssi_count,0) END,
 rssi_min=least(w.rssi_min,excluded.rssi_min),
 rssi_max=greatest(w.rssi_max,excluded.rssi_max),
 rssi_sum=CASE WHEN w.rssi_sum IS NULL AND excluded.rssi_sum IS NULL THEN NULL ELSE coalesce(w.rssi_sum,0)+coalesce(excluded.rssi_sum,0) END,
 tx_count=CASE WHEN w.tx_count IS NULL AND excluded.tx_count IS NULL THEN NULL ELSE coalesce(w.tx_count,0)+coalesce(excluded.tx_count,0) END,
 tx_min=least(w.tx_min,excluded.tx_min),
 tx_max=greatest(w.tx_max,excluded.tx_max),
 tx_sum=CASE WHEN w.tx_sum IS NULL AND excluded.tx_sum IS NULL THEN NULL ELSE coalesce(w.tx_sum,0)+coalesce(excluded.tx_sum,0) END
 WHERE w.event_id='00000000-0000-0000-0000-000000000000';
 -- Event conflicts must fail, never disappear under an ignored conflict.
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_wifi_delta d JOIN pathfinder_c_retained.sensor_wifi_window w USING(cohort_day,window_start_ns,fact_key,event_id)
 WHERE d.event_id<>'00000000-0000-0000-0000-000000000000' AND ROW(w.batch_id,w.source_ordinal,w.first_ns,w.last_ns,w.report_count,w.rssi_count,w.rssi_min,w.rssi_max,w.rssi_sum,w.tx_count,w.tx_min,w.tx_max,w.tx_sum) IS DISTINCT FROM ROW(d.batch_id,d.source_ordinal,d.first_ns,d.last_ns,d.report_count,d.rssi_count,d.rssi_min,d.rssi_max,d.rssi_sum,d.tx_count,d.tx_min,d.tx_max,d.tx_sum))
 THEN RAISE EXCEPTION 'wireless individual conflict'; END IF;
 RETURN QUERY SELECT coalesce(sum(d.source_records) FILTER(WHERE d.event_id='00000000-0000-0000-0000-000000000000'),0)::bigint,
 coalesce(sum(d.source_records) FILTER(WHERE d.event_id<>'00000000-0000-0000-0000-000000000000'),0)::bigint,
 coalesce(sum(d.report_count),0)::bigint FROM pg_temp.pf_c_sensor_wifi_delta d;
END $merge$;
-- bluetooth_classic: explicit fact roster; preserve ordered children, NULL vs
-- empty source lists via scalar list counts, and exact binary values.
DO $roster$ BEGIN
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_bt_classic_observation'::regclass AND attnum>0 AND NOT attisdropped)<>40 THEN RAISE EXCEPTION 'wireless parent roster drift'; END IF;
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_bt_classic_service'::regclass AND attnum>0 AND NOT attisdropped)<>4 THEN RAISE EXCEPTION 'wireless child roster drift'; END IF;
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_bt_classic_eir'::regclass AND attnum>0 AND NOT attisdropped)<>5 THEN RAISE EXCEPTION 'wireless child roster drift'; END IF;
END $roster$;
CREATE TYPE pathfinder_c_retained.sensor_bt_classic_service_tuple AS (ordinal integer,uuid_width integer,uuid_bytes bytea);
CREATE TYPE pathfinder_c_retained.sensor_bt_classic_eir_tuple AS (ordinal integer,ad_type integer,declared_length integer,decode_state text);
CREATE TYPE pathfinder_c_retained.sensor_bt_classic_tuple AS (
 sensor_id uuid,
 stream text,
 window_seconds integer,
 capture_instance text,
 interface_name text,
 interface_index integer,
 radio_id text,
 capture_method text,
 timestamp_source text,
 kind text,
 decode_state text,
 address_kind text,
 address_value bytea,
 address_namespace text,
 reported_name bytea,
 class_of_device integer,
 page_scan_repetition_mode integer,
 clock_offset integer,
 company_identifier integer,
 connection_event text,
 status_code integer,
 reason_code integer,
 service_count integer,
 eir_count integer,
 service_rows pathfinder_c_retained.sensor_bt_classic_service_tuple[],
 eir_rows pathfinder_c_retained.sensor_bt_classic_eir_tuple[]
);
CREATE TABLE pathfinder_c_retained.sensor_bt_classic_fact (
 fact_key bytea PRIMARY KEY CHECK(octet_length(fact_key)=32),
 fact pathfinder_c_retained.sensor_bt_classic_tuple NOT NULL
);
CREATE TABLE pathfinder_c_retained.sensor_bt_classic_window (
 cohort_day date NOT NULL,
 window_start_ns bigint NOT NULL,
 fact_key bytea NOT NULL REFERENCES pathfinder_c_retained.sensor_bt_classic_fact ON DELETE RESTRICT,
 -- Zero UUID denotes a merged repeatable report, never an event ID.
 event_id uuid NOT NULL,
 batch_id uuid REFERENCES pathfinder.sensor_batch ON DELETE RESTRICT,
 source_ordinal bigint,
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 source_records bigint NOT NULL CHECK(source_records>0),
 report_count bigint NOT NULL CHECK(report_count>0),
 rssi_count bigint,rssi_min integer,rssi_max integer,rssi_sum bigint,
 tx_count bigint,tx_min integer,tx_max integer,tx_sum bigint,
 CHECK(cohort_day=pathfinder.wireless_ns_day(window_start_ns)),
 CHECK(first_ns>=window_start_ns AND last_ns>=first_ns),
 CHECK(pathfinder.wireless_measurement_valid(rssi_count,rssi_min,rssi_max,rssi_sum,report_count)),
 CHECK(pathfinder.wireless_measurement_valid(tx_count,tx_min,tx_max,tx_sum,report_count)),
 CHECK((event_id='00000000-0000-0000-0000-000000000000' AND batch_id IS NULL AND source_ordinal IS NULL)
 OR (event_id<>'00000000-0000-0000-0000-000000000000' AND batch_id IS NOT NULL AND source_ordinal IS NOT NULL AND source_ordinal>0 AND source_records=1 AND report_count=1 AND first_ns=last_ns)),
 PRIMARY KEY(cohort_day,window_start_ns,fact_key,event_id)
) PARTITION BY RANGE(cohort_day);
CREATE FUNCTION pathfinder_c_retained.prepare_sensor_bt_classic_worker() RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $prepare$
BEGIN
 CREATE TEMP TABLE pf_c_sensor_bt_classic_delta (
  cohort_day date,window_start_ns bigint,fact_key bytea,fact pathfinder_c_retained.sensor_bt_classic_tuple,
  event_id uuid,batch_id uuid,source_ordinal bigint,
  first_ns bigint,last_ns bigint,source_records bigint,report_count bigint,
  rssi_count bigint,rssi_min integer,rssi_max integer,rssi_sum bigint,
  tx_count bigint,tx_min integer,tx_max integer,tx_sum bigint
 ) ON COMMIT DELETE ROWS;
END $prepare$;
CREATE FUNCTION pathfinder_c_retained.merge_sensor_bt_classic(p_batch uuid,p_days date[])
RETURNS TABLE(summarized bigint,individual bigint,reports bigint)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $merge$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_bt_classic_delta) THEN RAISE EXCEPTION 'wireless worker delta not empty'; END IF;
 WITH src AS (
  SELECT o.cohort_day,o.window_start_ns,
   CASE WHEN o.kind='connection_event' THEN o.observation_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END AS event_id,
   CASE WHEN o.kind='connection_event' THEN o.batch_id END AS batch_id,
   CASE WHEN o.kind='connection_event' THEN o.source_ordinal END AS source_ordinal,
   o.first_ns,o.last_ns,o.report_count,o.rssi_count,o.rssi_min,o.rssi_max,o.rssi_sum,o.tx_count,o.tx_min,o.tx_max,o.tx_sum,
   ROW(o.sensor_id,
    o.stream,
    o.window_seconds,
    o.capture_instance,
    o.interface_name,
    o.interface_index,
    o.radio_id,
    o.capture_method,
    o.timestamp_source,
    o.kind,
    o.decode_state,
    o.address_kind,
    o.address_value,
    o.address_namespace,
    o.reported_name,
    o.class_of_device,
    o.page_scan_repetition_mode,
    o.clock_offset,
    o.company_identifier,
    o.connection_event,
    o.status_code,
    o.reason_code,
    o.service_count,
    o.eir_count,
    ARRAY(SELECT ROW(d.ordinal,d.uuid_width,d.uuid_bytes)::pathfinder_c_retained.sensor_bt_classic_service_tuple FROM pathfinder_a_stage.sensor_bt_classic_service d WHERE d.observation_id=o.observation_id ORDER BY d.ordinal),
    ARRAY(SELECT ROW(d.ordinal,d.ad_type,d.declared_length,d.decode_state)::pathfinder_c_retained.sensor_bt_classic_eir_tuple FROM pathfinder_a_stage.sensor_bt_classic_eir d WHERE d.observation_id=o.observation_id ORDER BY d.ordinal))::pathfinder_c_retained.sensor_bt_classic_tuple AS fact
  FROM pathfinder_a_stage.sensor_bt_classic_observation o WHERE o.batch_id=p_batch AND o.cohort_day=ANY(p_days)
 ), keyed AS (
  SELECT *,sha256(record_send(fact)) AS fact_key FROM src
 )
 INSERT INTO pg_temp.pf_c_sensor_bt_classic_delta
 SELECT cohort_day,window_start_ns,fact_key,fact,event_id,batch_id,source_ordinal,
 min(first_ns),max(last_ns),count(*),sum(report_count)::bigint,
 sum(rssi_count)::bigint,min(rssi_min),max(rssi_max),sum(rssi_sum)::bigint,
 sum(tx_count)::bigint,min(tx_min),max(tx_max),sum(tx_sum)::bigint
 FROM keyed GROUP BY cohort_day,window_start_ns,fact_key,fact,event_id,batch_id,source_ordinal;
 INSERT INTO pathfinder_c_retained.sensor_bt_classic_fact(fact_key,fact)
 SELECT DISTINCT fact_key,fact FROM pg_temp.pf_c_sensor_bt_classic_delta ORDER BY fact_key
 ON CONFLICT(fact_key) DO NOTHING;
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_bt_classic_delta d LEFT JOIN pathfinder_c_retained.sensor_bt_classic_fact f USING(fact_key)
 WHERE f.fact_key IS NULL OR record_send(f.fact) IS DISTINCT FROM record_send(d.fact))
 THEN RAISE EXCEPTION 'wireless exact fact digest collision'; END IF;
 INSERT INTO pathfinder_c_retained.sensor_bt_classic_window AS w
 SELECT cohort_day,window_start_ns,fact_key,event_id,batch_id,source_ordinal,first_ns,last_ns,source_records,report_count,
 rssi_count,rssi_min,rssi_max,rssi_sum,tx_count,tx_min,tx_max,tx_sum
 FROM pg_temp.pf_c_sensor_bt_classic_delta ORDER BY cohort_day,window_start_ns,fact_key,event_id
 ON CONFLICT(cohort_day,window_start_ns,fact_key,event_id) DO UPDATE SET
 first_ns=least(w.first_ns,excluded.first_ns),last_ns=greatest(w.last_ns,excluded.last_ns),
 source_records=w.source_records+excluded.source_records,report_count=w.report_count+excluded.report_count,
 rssi_count=CASE WHEN w.rssi_count IS NULL AND excluded.rssi_count IS NULL THEN NULL ELSE coalesce(w.rssi_count,0)+coalesce(excluded.rssi_count,0) END,
 rssi_min=least(w.rssi_min,excluded.rssi_min),
 rssi_max=greatest(w.rssi_max,excluded.rssi_max),
 rssi_sum=CASE WHEN w.rssi_sum IS NULL AND excluded.rssi_sum IS NULL THEN NULL ELSE coalesce(w.rssi_sum,0)+coalesce(excluded.rssi_sum,0) END,
 tx_count=CASE WHEN w.tx_count IS NULL AND excluded.tx_count IS NULL THEN NULL ELSE coalesce(w.tx_count,0)+coalesce(excluded.tx_count,0) END,
 tx_min=least(w.tx_min,excluded.tx_min),
 tx_max=greatest(w.tx_max,excluded.tx_max),
 tx_sum=CASE WHEN w.tx_sum IS NULL AND excluded.tx_sum IS NULL THEN NULL ELSE coalesce(w.tx_sum,0)+coalesce(excluded.tx_sum,0) END
 WHERE w.event_id='00000000-0000-0000-0000-000000000000';
 -- Event conflicts must fail, never disappear under an ignored conflict.
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_bt_classic_delta d JOIN pathfinder_c_retained.sensor_bt_classic_window w USING(cohort_day,window_start_ns,fact_key,event_id)
 WHERE d.event_id<>'00000000-0000-0000-0000-000000000000' AND ROW(w.batch_id,w.source_ordinal,w.first_ns,w.last_ns,w.report_count,w.rssi_count,w.rssi_min,w.rssi_max,w.rssi_sum,w.tx_count,w.tx_min,w.tx_max,w.tx_sum) IS DISTINCT FROM ROW(d.batch_id,d.source_ordinal,d.first_ns,d.last_ns,d.report_count,d.rssi_count,d.rssi_min,d.rssi_max,d.rssi_sum,d.tx_count,d.tx_min,d.tx_max,d.tx_sum))
 THEN RAISE EXCEPTION 'wireless individual conflict'; END IF;
 RETURN QUERY SELECT coalesce(sum(d.source_records) FILTER(WHERE d.event_id='00000000-0000-0000-0000-000000000000'),0)::bigint,
 coalesce(sum(d.source_records) FILTER(WHERE d.event_id<>'00000000-0000-0000-0000-000000000000'),0)::bigint,
 coalesce(sum(d.report_count),0)::bigint FROM pg_temp.pf_c_sensor_bt_classic_delta d;
END $merge$;
-- bluetooth_le: explicit fact roster; preserve ordered children, NULL vs
-- empty source lists via scalar list counts, and exact binary values.
DO $roster$ BEGIN
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_ble_observation'::regclass AND attnum>0 AND NOT attisdropped)<>45 THEN RAISE EXCEPTION 'wireless parent roster drift'; END IF;
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_ble_service'::regclass AND attnum>0 AND NOT attisdropped)<>4 THEN RAISE EXCEPTION 'wireless child roster drift'; END IF;
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_ble_ad'::regclass AND attnum>0 AND NOT attisdropped)<>5 THEN RAISE EXCEPTION 'wireless child roster drift'; END IF;
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_ble_manufacturer'::regclass AND attnum>0 AND NOT attisdropped)<>3 THEN RAISE EXCEPTION 'wireless child roster drift'; END IF;
END $roster$;
CREATE TYPE pathfinder_c_retained.sensor_ble_service_tuple AS (ordinal integer,uuid_width integer,uuid_bytes bytea);
CREATE TYPE pathfinder_c_retained.sensor_ble_ad_tuple AS (ordinal integer,ad_type integer,declared_length integer,decode_state text);
CREATE TYPE pathfinder_c_retained.sensor_ble_manufacturer_tuple AS (ordinal integer,company_identifier integer);
CREATE TYPE pathfinder_c_retained.sensor_ble_tuple AS (
 sensor_id uuid,
 stream text,
 window_seconds integer,
 capture_instance text,
 interface_name text,
 interface_index integer,
 radio_id text,
 capture_method text,
 timestamp_source text,
 kind text,
 decode_state text,
 address_kind text,
 address_value bytea,
 address_namespace text,
 reported_name bytea,
 appearance integer,
 flags integer,
 event_bits integer,
 primary_phy integer,
 secondary_phy integer,
 advertising_sid integer,
 periodic_interval_units integer,
 data_status integer,
 connection_event text,
 status_code integer,
 reason_code integer,
 service_count integer,
 manufacturer_count integer,
 ad_count integer,
 service_rows pathfinder_c_retained.sensor_ble_service_tuple[],
 ad_rows pathfinder_c_retained.sensor_ble_ad_tuple[],
 manufacturer_rows pathfinder_c_retained.sensor_ble_manufacturer_tuple[]
);
CREATE TABLE pathfinder_c_retained.sensor_ble_fact (
 fact_key bytea PRIMARY KEY CHECK(octet_length(fact_key)=32),
 fact pathfinder_c_retained.sensor_ble_tuple NOT NULL
);
CREATE TABLE pathfinder_c_retained.sensor_ble_window (
 cohort_day date NOT NULL,
 window_start_ns bigint NOT NULL,
 fact_key bytea NOT NULL REFERENCES pathfinder_c_retained.sensor_ble_fact ON DELETE RESTRICT,
 -- Zero UUID denotes a merged repeatable report, never an event ID.
 event_id uuid NOT NULL,
 batch_id uuid REFERENCES pathfinder.sensor_batch ON DELETE RESTRICT,
 source_ordinal bigint,
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 source_records bigint NOT NULL CHECK(source_records>0),
 report_count bigint NOT NULL CHECK(report_count>0),
 rssi_count bigint,rssi_min integer,rssi_max integer,rssi_sum bigint,
 tx_count bigint,tx_min integer,tx_max integer,tx_sum bigint,
 CHECK(cohort_day=pathfinder.wireless_ns_day(window_start_ns)),
 CHECK(first_ns>=window_start_ns AND last_ns>=first_ns),
 CHECK(pathfinder.wireless_measurement_valid(rssi_count,rssi_min,rssi_max,rssi_sum,report_count)),
 CHECK(pathfinder.wireless_measurement_valid(tx_count,tx_min,tx_max,tx_sum,report_count)),
 CHECK((event_id='00000000-0000-0000-0000-000000000000' AND batch_id IS NULL AND source_ordinal IS NULL)
 OR (event_id<>'00000000-0000-0000-0000-000000000000' AND batch_id IS NOT NULL AND source_ordinal IS NOT NULL AND source_ordinal>0 AND source_records=1 AND report_count=1 AND first_ns=last_ns)),
 PRIMARY KEY(cohort_day,window_start_ns,fact_key,event_id)
) PARTITION BY RANGE(cohort_day);
CREATE FUNCTION pathfinder_c_retained.prepare_sensor_ble_worker() RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $prepare$
BEGIN
 CREATE TEMP TABLE pf_c_sensor_ble_delta (
  cohort_day date,window_start_ns bigint,fact_key bytea,fact pathfinder_c_retained.sensor_ble_tuple,
  event_id uuid,batch_id uuid,source_ordinal bigint,
  first_ns bigint,last_ns bigint,source_records bigint,report_count bigint,
  rssi_count bigint,rssi_min integer,rssi_max integer,rssi_sum bigint,
  tx_count bigint,tx_min integer,tx_max integer,tx_sum bigint
 ) ON COMMIT DELETE ROWS;
END $prepare$;
CREATE FUNCTION pathfinder_c_retained.merge_sensor_ble(p_batch uuid,p_days date[])
RETURNS TABLE(summarized bigint,individual bigint,reports bigint)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $merge$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_ble_delta) THEN RAISE EXCEPTION 'wireless worker delta not empty'; END IF;
 WITH src AS (
  SELECT o.cohort_day,o.window_start_ns,
   CASE WHEN o.kind='connection_event' THEN o.observation_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END AS event_id,
   CASE WHEN o.kind='connection_event' THEN o.batch_id END AS batch_id,
   CASE WHEN o.kind='connection_event' THEN o.source_ordinal END AS source_ordinal,
   o.first_ns,o.last_ns,o.report_count,o.rssi_count,o.rssi_min,o.rssi_max,o.rssi_sum,o.tx_count,o.tx_min,o.tx_max,o.tx_sum,
   ROW(o.sensor_id,
    o.stream,
    o.window_seconds,
    o.capture_instance,
    o.interface_name,
    o.interface_index,
    o.radio_id,
    o.capture_method,
    o.timestamp_source,
    o.kind,
    o.decode_state,
    o.address_kind,
    o.address_value,
    o.address_namespace,
    o.reported_name,
    o.appearance,
    o.flags,
    o.event_bits,
    o.primary_phy,
    o.secondary_phy,
    o.advertising_sid,
    o.periodic_interval_units,
    o.data_status,
    o.connection_event,
    o.status_code,
    o.reason_code,
    o.service_count,
    o.manufacturer_count,
    o.ad_count,
    ARRAY(SELECT ROW(d.ordinal,d.uuid_width,d.uuid_bytes)::pathfinder_c_retained.sensor_ble_service_tuple FROM pathfinder_a_stage.sensor_ble_service d WHERE d.observation_id=o.observation_id ORDER BY d.ordinal),
    ARRAY(SELECT ROW(d.ordinal,d.ad_type,d.declared_length,d.decode_state)::pathfinder_c_retained.sensor_ble_ad_tuple FROM pathfinder_a_stage.sensor_ble_ad d WHERE d.observation_id=o.observation_id ORDER BY d.ordinal),
    ARRAY(SELECT ROW(d.ordinal,d.company_identifier)::pathfinder_c_retained.sensor_ble_manufacturer_tuple FROM pathfinder_a_stage.sensor_ble_manufacturer d WHERE d.observation_id=o.observation_id ORDER BY d.ordinal))::pathfinder_c_retained.sensor_ble_tuple AS fact
  FROM pathfinder_a_stage.sensor_ble_observation o WHERE o.batch_id=p_batch AND o.cohort_day=ANY(p_days)
 ), keyed AS (
  SELECT *,sha256(record_send(fact)) AS fact_key FROM src
 )
 INSERT INTO pg_temp.pf_c_sensor_ble_delta
 SELECT cohort_day,window_start_ns,fact_key,fact,event_id,batch_id,source_ordinal,
 min(first_ns),max(last_ns),count(*),sum(report_count)::bigint,
 sum(rssi_count)::bigint,min(rssi_min),max(rssi_max),sum(rssi_sum)::bigint,
 sum(tx_count)::bigint,min(tx_min),max(tx_max),sum(tx_sum)::bigint
 FROM keyed GROUP BY cohort_day,window_start_ns,fact_key,fact,event_id,batch_id,source_ordinal;
 INSERT INTO pathfinder_c_retained.sensor_ble_fact(fact_key,fact)
 SELECT DISTINCT fact_key,fact FROM pg_temp.pf_c_sensor_ble_delta ORDER BY fact_key
 ON CONFLICT(fact_key) DO NOTHING;
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_ble_delta d LEFT JOIN pathfinder_c_retained.sensor_ble_fact f USING(fact_key)
 WHERE f.fact_key IS NULL OR record_send(f.fact) IS DISTINCT FROM record_send(d.fact))
 THEN RAISE EXCEPTION 'wireless exact fact digest collision'; END IF;
 INSERT INTO pathfinder_c_retained.sensor_ble_window AS w
 SELECT cohort_day,window_start_ns,fact_key,event_id,batch_id,source_ordinal,first_ns,last_ns,source_records,report_count,
 rssi_count,rssi_min,rssi_max,rssi_sum,tx_count,tx_min,tx_max,tx_sum
 FROM pg_temp.pf_c_sensor_ble_delta ORDER BY cohort_day,window_start_ns,fact_key,event_id
 ON CONFLICT(cohort_day,window_start_ns,fact_key,event_id) DO UPDATE SET
 first_ns=least(w.first_ns,excluded.first_ns),last_ns=greatest(w.last_ns,excluded.last_ns),
 source_records=w.source_records+excluded.source_records,report_count=w.report_count+excluded.report_count,
 rssi_count=CASE WHEN w.rssi_count IS NULL AND excluded.rssi_count IS NULL THEN NULL ELSE coalesce(w.rssi_count,0)+coalesce(excluded.rssi_count,0) END,
 rssi_min=least(w.rssi_min,excluded.rssi_min),
 rssi_max=greatest(w.rssi_max,excluded.rssi_max),
 rssi_sum=CASE WHEN w.rssi_sum IS NULL AND excluded.rssi_sum IS NULL THEN NULL ELSE coalesce(w.rssi_sum,0)+coalesce(excluded.rssi_sum,0) END,
 tx_count=CASE WHEN w.tx_count IS NULL AND excluded.tx_count IS NULL THEN NULL ELSE coalesce(w.tx_count,0)+coalesce(excluded.tx_count,0) END,
 tx_min=least(w.tx_min,excluded.tx_min),
 tx_max=greatest(w.tx_max,excluded.tx_max),
 tx_sum=CASE WHEN w.tx_sum IS NULL AND excluded.tx_sum IS NULL THEN NULL ELSE coalesce(w.tx_sum,0)+coalesce(excluded.tx_sum,0) END
 WHERE w.event_id='00000000-0000-0000-0000-000000000000';
 -- Event conflicts must fail, never disappear under an ignored conflict.
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_sensor_ble_delta d JOIN pathfinder_c_retained.sensor_ble_window w USING(cohort_day,window_start_ns,fact_key,event_id)
 WHERE d.event_id<>'00000000-0000-0000-0000-000000000000' AND ROW(w.batch_id,w.source_ordinal,w.first_ns,w.last_ns,w.report_count,w.rssi_count,w.rssi_min,w.rssi_max,w.rssi_sum,w.tx_count,w.tx_min,w.tx_max,w.tx_sum) IS DISTINCT FROM ROW(d.batch_id,d.source_ordinal,d.first_ns,d.last_ns,d.report_count,d.rssi_count,d.rssi_min,d.rssi_max,d.rssi_sum,d.tx_count,d.tx_min,d.tx_max,d.tx_sum))
 THEN RAISE EXCEPTION 'wireless individual conflict'; END IF;
 RETURN QUERY SELECT coalesce(sum(d.source_records) FILTER(WHERE d.event_id='00000000-0000-0000-0000-000000000000'),0)::bigint,
 coalesce(sum(d.source_records) FILTER(WHERE d.event_id<>'00000000-0000-0000-0000-000000000000'),0)::bigint,
 coalesce(sum(d.report_count),0)::bigint FROM pg_temp.pf_c_sensor_ble_delta d;
END $merge$;
-- Report counts are separate from source record conservation.
CREATE TABLE pathfinder_c_retained.wireless_reports (
 batch_id uuid PRIMARY KEY REFERENCES pathfinder_c_retained.batch_completion ON DELETE RESTRICT,
 source_reports bigint NOT NULL CHECK(source_reports>0),
 represented_reports bigint NOT NULL CHECK(represented_reports>=0 AND represented_reports<=source_reports),
 expired_reports bigint NOT NULL CHECK(expired_reports>=0 AND expired_reports=source_reports-represented_reports)
);
CREATE FUNCTION pathfinder_c_retained.commit_wireless(p_batch uuid,p_pin text)
RETURNS TABLE(summarized bigint,individual bigint,replay boolean,expired bigint)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $commit$
DECLARE b pathfinder.sensor_batch%ROWTYPE; done pathfinder_c_retained.batch_completion%ROWTYPE; n bigint; i bigint; reports bigint;
 parent_name text; source_count bigint; source_reports bigint; expired_count bigint; expired_reports bigint;
 keep_days date[]; missing_count bigint; conflict_count bigint; day_counts date[];
 record_counts bigint[]; report_counts bigint[]; contract text;
 candidate_contract constant text:=encode(sha256(convert_to('pathfinder-c-terminal-candidate-v1','UTF8')),'hex');
BEGIN
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 IF b.stream NOT IN ('wifi','bluetooth_classic','bluetooth_le') OR b.schema_version<>'1' THEN RAISE EXCEPTION 'unmapped wireless family'; END IF;
 SELECT * INTO done FROM pathfinder_c_retained.batch_completion WHERE batch_id=p_batch;
 IF FOUND THEN
  contract:=CASE WHEN done.expired_records>0 AND current_user='postgres' THEN candidate_contract ELSE pathfinder_c_retained.retained_contract() END;
  IF done.receipt_proof IS DISTINCT FROM p_pin OR done.contract_sha256<>contract OR done.source_records<>b.record_count
   OR NOT EXISTS(SELECT 1 FROM pathfinder_c_retained.wireless_reports w WHERE w.batch_id=p_batch AND w.represented_reports>=done.source_records-done.expired_records AND w.expired_reports>=done.expired_records AND (done.expired_records>0 OR w.expired_reports=0))
  THEN RAISE EXCEPTION 'wireless C replay conflict'; END IF;
  RETURN QUERY SELECT done.summarized_records,done.individual_records,true,done.expired_records; RETURN;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion c WHERE c.batch_id=p_batch AND c.receipt_proof=p_pin AND c.source_records=b.record_count AND c.reclaimed_at IS NULL) THEN RAISE EXCEPTION 'C requires exact A completion and B receipt pin'; END IF;
 -- Group the original by the actual native wireless window day before
 -- reading child facts or computing dictionary hashes. No per-record
 -- catalog probes; expired evidence never enters a retained delta.
 parent_name:=CASE b.stream WHEN 'wifi' THEN 'sensor_wifi' WHEN 'bluetooth_classic' THEN 'sensor_bt_classic' WHEN 'bluetooth_le' THEN 'sensor_ble' END;
 EXECUTE format('SELECT array_agg(d ORDER BY d),array_agg(n ORDER BY d),array_agg(r ORDER BY d),coalesce(sum(n),0)::bigint,coalesce(sum(r),0)::bigint FROM (SELECT cohort_day d,count(*) n,sum(report_count)::bigint r FROM pathfinder_a_stage.%I WHERE batch_id=$1 GROUP BY cohort_day) s',parent_name||'_observation')
 INTO day_counts,record_counts,report_counts,source_count,source_reports USING p_batch;
 IF source_count<>b.record_count OR source_reports<source_count OR day_counts IS NULL THEN RAISE EXCEPTION 'wireless source conservation failed'; END IF;
 SELECT coalesce(array_agg(c.cohort_day) FILTER(WHERE c.disposition='retained'),ARRAY[]::date[]),
  coalesce(sum(d.n) FILTER(WHERE c.disposition='expired'),0)::bigint,
  coalesce(sum(d.r) FILTER(WHERE c.disposition='expired'),0)::bigint,
  count(*) FILTER(WHERE c.disposition='missing'),
  count(*) FILTER(WHERE c.disposition IS NULL OR c.disposition NOT IN('retained','expired','missing'))
 INTO keep_days,expired_count,expired_reports,missing_count,conflict_count
 FROM unnest(day_counts,record_counts,report_counts) d(day,n,r)
 LEFT JOIN pathfinder_c_retained.classify_destination_days(b.stream,parent_name||'_window',day_counts) c ON c.cohort_day=d.day;
 IF conflict_count<>0 THEN RAISE EXCEPTION 'C wireless destination conflict'; END IF;
 IF missing_count<>0 THEN RAISE EXCEPTION USING ERRCODE='PFC02',MESSAGE='retained wireless destination not provisioned'; END IF;
 IF expired_count>0 AND current_user<>'postgres' THEN RAISE EXCEPTION USING ERRCODE='PFC01',MESSAGE='retained original intersects permanently unavailable cohort'; END IF;
 contract:=CASE WHEN expired_count>0 THEN candidate_contract ELSE pathfinder_c_retained.retained_contract() END;
 CASE b.stream
 WHEN 'wifi' THEN SELECT m.summarized,m.individual,m.reports INTO STRICT n,i,reports FROM pathfinder_c_retained.merge_sensor_wifi(p_batch,keep_days) m;
 WHEN 'bluetooth_classic' THEN SELECT m.summarized,m.individual,m.reports INTO STRICT n,i,reports FROM pathfinder_c_retained.merge_sensor_bt_classic(p_batch,keep_days) m;
 WHEN 'bluetooth_le' THEN SELECT m.summarized,m.individual,m.reports INTO STRICT n,i,reports FROM pathfinder_c_retained.merge_sensor_ble(p_batch,keep_days) m;
 END CASE;
 IF i<0 OR n<0 OR expired_count<0 OR i>source_count-expired_count OR n<>source_count-i-expired_count
 OR expired_reports<expired_count OR reports<source_count-expired_count OR reports<>source_reports-expired_reports
 THEN RAISE EXCEPTION 'wireless C conservation failed'; END IF;
 INSERT INTO pathfinder_c_retained.batch_completion(batch_id,receipt_proof,contract_sha256,source_records,summarized_records,individual_records,expired_records)
 VALUES(p_batch,p_pin,contract,source_count,n,i,expired_count);
 INSERT INTO pathfinder_c_retained.wireless_reports(batch_id,source_reports,represented_reports,expired_reports) VALUES(p_batch,source_reports,reports,expired_reports);
 RETURN QUERY SELECT n,i,false,expired_count;
END $commit$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA pathfinder_c_retained FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA pathfinder_c_retained FROM PUBLIC;
