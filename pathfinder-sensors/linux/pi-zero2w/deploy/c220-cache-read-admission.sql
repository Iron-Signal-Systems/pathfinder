-- Candidate extension for the pinned authoritative wirelessv1 SoR.
-- Run only after backups and approval on the isolated existing schema,
-- as one psql -X -1 -v ON_ERROR_STOP=1 transaction.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
DO $cache$
DECLARE
 parent oid:='pathfinder.sensor_wifi_observation'::regclass;
 old_kind text;
 old_clock text;
 n bigint;
 kind_col smallint;
 method_col smallint;
 source_col smallint;
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres' THEN
  RAISE EXCEPTION 'authorized isolated wireless SoR required';
 END IF;
 IF NOT EXISTS(SELECT 1 FROM pg_class WHERE oid=parent AND relkind='p') THEN
  RAISE EXCEPTION 'expected canonical partitioned Wi-Fi parent';
 END IF;
 SELECT attnum INTO STRICT kind_col FROM pg_attribute WHERE attrelid=parent AND attname='kind' AND NOT attisdropped;
 SELECT attnum INTO STRICT method_col FROM pg_attribute WHERE attrelid=parent AND attname='capture_method' AND NOT attisdropped;
 SELECT attnum INTO STRICT source_col FROM pg_attribute WHERE attrelid=parent AND attname='timestamp_source' AND NOT attisdropped;
 LOCK TABLE pathfinder.sensor_wifi_observation IN ACCESS EXCLUSIVE MODE;
 -- Identify the exact old checks by their attribute roster and required
 -- terms, never drop arbitrary constraint names or alter other families.
 SELECT count(*),min(conname::text) INTO n,old_kind FROM pg_constraint
 WHERE conrelid=parent AND contype='c' AND conkey=ARRAY[kind_col]
 AND pg_get_constraintdef(oid) LIKE '%scan_result%' AND pg_get_constraintdef(oid) LIKE '%beacon%'
 AND pg_get_constraintdef(oid) NOT LIKE '%cache_read%';
 IF n<>1 THEN RAISE EXCEPTION 'unexpected canonical Wi-Fi kind check'; END IF;
 SELECT count(*),min(conname::text) INTO n,old_clock FROM pg_constraint
 WHERE conrelid=parent AND contype='c' AND cardinality(conkey)=2 AND conkey @> ARRAY[method_col,source_col]
 AND pg_get_constraintdef(oid) LIKE '%cached_report%' AND pg_get_constraintdef(oid) LIKE '%rf_clock%' AND pg_get_constraintdef(oid) LIKE '%driver_clock%';
 IF n<>1 THEN RAISE EXCEPTION 'unexpected canonical Wi-Fi cache clock check'; END IF;
 EXECUTE format('ALTER TABLE pathfinder.sensor_wifi_observation DROP CONSTRAINT %I, DROP CONSTRAINT %I',old_kind,old_clock);
 ALTER TABLE pathfinder.sensor_wifi_observation
  ADD CONSTRAINT sensor_wifi_observation_kind_cache_read_v1 CHECK(kind IN ('beacon','probe_response','scan_result','association_request','association_response','reassociation_request','reassociation_response','cache_read')),
  ADD CONSTRAINT sensor_wifi_observation_cache_clock_v1 CHECK(
   (kind='cache_read' AND capture_method='cached_report' AND timestamp_source='api_report')
   OR (kind<>'cache_read' AND (capture_method<>'cached_report' OR timestamp_source IN ('rf_clock','driver_clock'))));
END $cache$;

-- Preserve the existing staged extractor exactly except for the explicit
-- cache-read exclusion. This does not enable or schedule correlation.
CREATE OR REPLACE FUNCTION pathfinder_correlation.extract_wireless_window(
 wanted uuid, wanted_stream text, lo date, hi date, first_ordinal bigint,last_ordinal bigint)
RETURNS TABLE(
 cohort_day date,
 hour_start_ns bigint,
 source_ordinal bigint,
 sensor_id uuid,
 capture_instance text,
 interface_name text,
 interface_index integer,
 radio_id text,
 capture_method text,
 timestamp_source text,
 first_ns bigint,
 last_ns bigint,
 report_count bigint,
 rssi_count bigint,
 rssi_min integer,
 rssi_max integer,
 rssi_sum bigint,
 tx_count bigint,
 tx_min integer,
 tx_max integer,
 tx_sum bigint,
 stream text,
 kind text,
 subject_kind text,
 subject_value bytea,
 subject_namespace text,
 object_bytes bytea,
 object_number integer,
 object_uuid_width integer,
 association_kind text,
 association_status integer,
 capability_bits integer,
 rsn_version integer,
 rsn_capabilities integer,
 group_cipher bytea,
 group_management_cipher bytea,
 pairwise_ciphers bytea[],
 akm_suites bytea[]
)
LANGUAGE plpgsql STABLE SET search_path=pg_catalog,pg_temp AS $extract$
BEGIN
 IF wanted IS NULL OR wanted_stream IS NULL OR wanted_stream NOT IN ('wifi','bluetooth_classic','bluetooth_le')
 OR lo IS NULL OR hi IS NULL OR NOT isfinite(lo) OR NOT isfinite(hi)
 OR hi<lo OR hi-lo>32 OR first_ordinal IS NULL OR last_ordinal IS NULL
 OR first_ordinal<1 OR last_ordinal<first_ordinal OR last_ordinal>1000000
 OR last_ordinal-first_ordinal>=4096 THEN
  RAISE EXCEPTION 'invalid wireless extraction window';
 END IF;
 -- Require a matching registered original family. Retirement authority and
 -- full-batch coverage are separate responsibilities of the future executor.
 IF NOT EXISTS(SELECT 1 FROM pathfinder.sensor_batch b WHERE b.batch_id=wanted AND b.stream=wanted_stream AND b.schema_version='1') THEN
  RAISE EXCEPTION 'wireless original identity mismatch';
 END IF;
 IF wanted_stream='wifi' THEN
 RETURN QUERY
 SELECT o.cohort_day, (floor(o.window_start_ns::numeric/3600000000000)*3600000000000)::bigint AS hour_start_ns, o.source_ordinal, o.sensor_id, o.capture_instance, o.interface_name, o.interface_index, o.radio_id, o.capture_method, o.timestamp_source, o.first_ns, o.last_ns, o.report_count, o.rssi_count, o.rssi_min, o.rssi_max, o.rssi_sum, o.tx_count, o.tx_min, o.tx_max, o.tx_sum,o.stream,c.kind,c.subject_kind,c.subject_value,c.subject_namespace,c.object_bytes,c.object_number,c.object_uuid_width,c.association_kind,c.association_status,c.capability_bits,c.rsn_version,c.rsn_capabilities,c.group_cipher,c.group_management_cipher,c.pairwise_ciphers,c.akm_suites
 FROM pathfinder.sensor_wifi_observation o
 JOIN pathfinder.sensor_wifi_fact f ON f.fact_id=o.fact_id
 CROSS JOIN LATERAL (
 SELECT 'wifi_bssid_ssid'::text AS kind, 'bssid'::text AS subject_kind, macaddr_send(f.bssid) AS subject_value, NULL::text AS subject_namespace, f.ssid AS object_bytes, NULL::integer AS object_number, NULL::integer AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites WHERE f.bssid IS NOT NULL AND f.ssid IS NOT NULL
 UNION ALL
 SELECT 'wifi_bssid_advertised_channel'::text AS kind, 'bssid'::text AS subject_kind, macaddr_send(f.bssid) AS subject_value, NULL::text AS subject_namespace, NULL::bytea AS object_bytes, f.advertised_channel AS object_number, NULL::integer AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites WHERE f.bssid IS NOT NULL AND f.advertised_channel IS NOT NULL
 UNION ALL
 SELECT 'wifi_bssid_security'::text AS kind, 'bssid'::text AS subject_kind, macaddr_send(f.bssid) AS subject_value, NULL::text AS subject_namespace, NULL::bytea AS object_bytes, NULL::integer AS object_number, NULL::integer AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, f.capability_bits AS capability_bits, f.rsn_version AS rsn_version, f.rsn_capabilities AS rsn_capabilities, f.group_cipher AS group_cipher, f.group_management_cipher AS group_management_cipher, CASE WHEN f.pairwise_cipher_count IS NULL THEN NULL::bytea[] ELSE ARRAY(SELECT s.selector FROM pathfinder.sensor_wifi_suite s WHERE s.fact_id=f.fact_id AND s.kind='pairwise' ORDER BY s.ordinal) END AS pairwise_ciphers, CASE WHEN f.akm_count IS NULL THEN NULL::bytea[] ELSE ARRAY(SELECT s.selector FROM pathfinder.sensor_wifi_suite s WHERE s.fact_id=f.fact_id AND s.kind='akm' ORDER BY s.ordinal) END AS akm_suites WHERE f.bssid IS NOT NULL AND (f.capability_bits IS NOT NULL OR f.rsn_version IS NOT NULL OR f.rsn_capabilities IS NOT NULL OR f.group_cipher IS NOT NULL OR f.group_management_cipher IS NOT NULL OR f.pairwise_cipher_count IS NOT NULL OR f.akm_count IS NOT NULL)
 UNION ALL
 SELECT 'wifi_association_frame'::text AS kind, 'station'::text AS subject_kind, macaddr_send(f.station) AS subject_value, NULL::text AS subject_namespace, macaddr_send(f.bssid) AS object_bytes, NULL::integer AS object_number, NULL::integer AS object_uuid_width, o.kind AS association_kind, f.status_code AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites WHERE f.station IS NOT NULL AND f.bssid IS NOT NULL AND o.kind IN ('association_request','association_response','reassociation_request','reassociation_response')
 ) c
 WHERE o.batch_id=wanted AND o.cohort_day BETWEEN lo AND hi AND o.source_ordinal BETWEEN first_ordinal AND last_ordinal AND o.kind<>'cache_read';
 RETURN;
 END IF;
 IF wanted_stream='bluetooth_classic' THEN
 RETURN QUERY
 SELECT o.cohort_day, (floor(o.window_start_ns::numeric/3600000000000)*3600000000000)::bigint AS hour_start_ns, o.source_ordinal, o.sensor_id, o.capture_instance, o.interface_name, o.interface_index, o.radio_id, o.capture_method, o.timestamp_source, o.first_ns, o.last_ns, o.report_count, o.rssi_count, o.rssi_min, o.rssi_max, o.rssi_sum, o.tx_count, o.tx_min, o.tx_max, o.tx_sum,o.stream,c.kind,c.subject_kind,c.subject_value,c.subject_namespace,c.object_bytes,c.object_number,c.object_uuid_width,c.association_kind,c.association_status,c.capability_bits,c.rsn_version,c.rsn_capabilities,c.group_cipher,c.group_management_cipher,c.pairwise_ciphers,c.akm_suites
 FROM pathfinder.sensor_bt_classic_observation o
 JOIN pathfinder.sensor_bt_classic_fact f ON f.fact_id=o.fact_id
 CROSS JOIN LATERAL (
 SELECT 'classic_address_name'::text AS kind, f.address_kind AS subject_kind, f.address_value AS subject_value, f.address_namespace AS subject_namespace, f.reported_name AS object_bytes, NULL::integer AS object_number, NULL::integer AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites WHERE f.reported_name IS NOT NULL
 UNION ALL
 SELECT 'classic_address_class'::text AS kind, f.address_kind AS subject_kind, f.address_value AS subject_value, f.address_namespace AS subject_namespace, NULL::bytea AS object_bytes, f.class_of_device AS object_number, NULL::integer AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites WHERE f.class_of_device IS NOT NULL
 UNION ALL
 SELECT 'classic_address_service'::text AS kind, f.address_kind AS subject_kind, f.address_value AS subject_value, f.address_namespace AS subject_namespace, s.uuid_bytes AS object_bytes, NULL::integer AS object_number, s.uuid_width AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites FROM (SELECT DISTINCT uuid_width,uuid_bytes FROM pathfinder.sensor_bt_classic_service WHERE fact_id=f.fact_id) s
 ) c
 WHERE o.batch_id=wanted AND o.cohort_day BETWEEN lo AND hi AND o.source_ordinal BETWEEN first_ordinal AND last_ordinal AND f.address_value IS NOT NULL AND f.address_kind IS NOT NULL AND f.address_kind NOT IN ('anonymous','unspecified');
 RETURN;
 END IF;
 IF wanted_stream='bluetooth_le' THEN
 RETURN QUERY
 SELECT o.cohort_day, (floor(o.window_start_ns::numeric/3600000000000)*3600000000000)::bigint AS hour_start_ns, o.source_ordinal, o.sensor_id, o.capture_instance, o.interface_name, o.interface_index, o.radio_id, o.capture_method, o.timestamp_source, o.first_ns, o.last_ns, o.report_count, o.rssi_count, o.rssi_min, o.rssi_max, o.rssi_sum, o.tx_count, o.tx_min, o.tx_max, o.tx_sum,o.stream,c.kind,c.subject_kind,c.subject_value,c.subject_namespace,c.object_bytes,c.object_number,c.object_uuid_width,c.association_kind,c.association_status,c.capability_bits,c.rsn_version,c.rsn_capabilities,c.group_cipher,c.group_management_cipher,c.pairwise_ciphers,c.akm_suites
 FROM pathfinder.sensor_ble_observation o
 JOIN pathfinder.sensor_ble_fact f ON f.fact_id=o.fact_id
 CROSS JOIN LATERAL (
 SELECT 'ble_address_name'::text AS kind, f.address_kind AS subject_kind, f.address_value AS subject_value, f.address_namespace AS subject_namespace, f.reported_name AS object_bytes, NULL::integer AS object_number, NULL::integer AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites WHERE f.reported_name IS NOT NULL
 UNION ALL
 SELECT 'ble_address_service'::text AS kind, f.address_kind AS subject_kind, f.address_value AS subject_value, f.address_namespace AS subject_namespace, s.uuid_bytes AS object_bytes, NULL::integer AS object_number, s.uuid_width AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites FROM (SELECT DISTINCT uuid_width,uuid_bytes FROM pathfinder.sensor_ble_service WHERE fact_id=f.fact_id) s
 UNION ALL
 SELECT 'ble_address_manufacturer'::text AS kind, f.address_kind AS subject_kind, f.address_value AS subject_value, f.address_namespace AS subject_namespace, NULL::bytea AS object_bytes, s.company_identifier AS object_number, NULL::integer AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites FROM (SELECT DISTINCT company_identifier FROM pathfinder.sensor_ble_manufacturer WHERE fact_id=f.fact_id) s
 UNION ALL
 SELECT 'ble_address_appearance'::text AS kind, f.address_kind AS subject_kind, f.address_value AS subject_value, f.address_namespace AS subject_namespace, NULL::bytea AS object_bytes, f.appearance AS object_number, NULL::integer AS object_uuid_width, NULL::text AS association_kind, NULL::integer AS association_status, NULL::integer AS capability_bits, NULL::integer AS rsn_version, NULL::integer AS rsn_capabilities, NULL::bytea AS group_cipher, NULL::bytea AS group_management_cipher, NULL::bytea[] AS pairwise_ciphers, NULL::bytea[] AS akm_suites WHERE f.appearance IS NOT NULL
 ) c
 WHERE o.batch_id=wanted AND o.cohort_day BETWEEN lo AND hi AND o.source_ordinal BETWEEN first_ordinal AND last_ordinal AND f.address_value IS NOT NULL AND f.address_kind IS NOT NULL AND f.address_kind NOT IN ('anonymous','unspecified');
 RETURN;
 END IF;
END
$extract$;
SELECT 'WIRELESS_WIFI_CACHE_READ_ADMISSION_PASS' AS result;
