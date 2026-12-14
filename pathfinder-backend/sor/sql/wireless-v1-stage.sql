-- Staged additive wireless schema. No stream admission, grants, partition
-- creation, maintenance activation or data migration. Run in a transaction.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR to_regclass('pathfinder.sensor_batch') IS NULL
 OR to_regnamespace('pathfinder_correlation') IS NULL THEN
  RAISE EXCEPTION 'authorized isolated SoR and existing correlation schema required';
 END IF;
END
$guard$;

CREATE FUNCTION pathfinder.wireless_ns_day(ns bigint) RETURNS date
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE SET search_path=pg_catalog,pg_temp
AS $$ SELECT date '1970-01-01'+floor(ns::numeric/86400000000000)::integer $$;

CREATE FUNCTION pathfinder.wireless_measurement_valid(n bigint,lo integer,hi integer,total bigint,reports bigint)
RETURNS boolean LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog,pg_temp
AS $$ SELECT CASE WHEN n IS NULL THEN lo IS NULL AND hi IS NULL AND total IS NULL
 ELSE (lo IS NOT NULL AND hi IS NOT NULL AND total IS NOT NULL AND n BETWEEN 1 AND reports
 AND lo<=hi AND CASE WHEN n=1 THEN lo=hi AND total=lo
 ELSE total::numeric BETWEEN (n-1)::numeric*lo+hi AND (n-1)::numeric*hi+lo END) IS TRUE END $$;

CREATE FUNCTION pathfinder.wireless_address_valid(k text,v bytea,ns text,classic boolean)
RETURNS boolean LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog,pg_temp
AS $$ SELECT (CASE
 WHEN k IS NULL THEN v IS NULL AND ns IS NULL
 WHEN k='platform_id' THEN octet_length(ns) BETWEEN 1 AND 256 AND octet_length(v) BETWEEN 1 AND 256
 WHEN ns IS NOT NULL THEN false
 WHEN classic THEN k='classic_bdaddr' AND octet_length(v)=6
 WHEN k='anonymous' THEN v IS NULL
 WHEN k='unspecified' THEN v IS NULL OR octet_length(v)=6
 ELSE k IN ('public','random','public_identity','random_identity') AND octet_length(v)=6 END) IS TRUE $$;

CREATE FUNCTION pathfinder.wireless_selector_list_valid(v bytea[]) RETURNS boolean
LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog,pg_temp
AS $$ SELECT v IS NULL OR (cardinality(v)<=256 AND (cardinality(v)=0 OR array_ndims(v)=1 AND array_lower(v,1)=1)
 AND NOT EXISTS(SELECT 1 FROM unnest(v) x WHERE x IS NULL OR octet_length(x)<>4)) $$;

-- Digest is a lookup candidate only. Runtime resolution must compare all
-- scalar and ordered child values; a digest collision fails closed.
CREATE TABLE pathfinder.sensor_wifi_fact (
 fact_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 fact_sha256 bytea NOT NULL UNIQUE CHECK (octet_length(fact_sha256)=32),
 bssid macaddr,
 transmitter macaddr,
 receiver macaddr,
 source macaddr,
 destination macaddr,
 station macaddr,
 ssid bytea CHECK (octet_length(ssid) BETWEEN 0 AND 32),
 observed_frequency_mhz integer CHECK(observed_frequency_mhz>0),
 advertised_channel integer CHECK (advertised_channel BETWEEN 0 AND 255),
 observed_channel_width_mhz integer CHECK(observed_channel_width_mhz>0),
 frame_type integer CHECK (frame_type BETWEEN 0 AND 255),
 frame_subtype integer CHECK (frame_subtype BETWEEN 0 AND 255),
 capability_bits integer CHECK (capability_bits BETWEEN 0 AND 65535),
 status_code integer CHECK (status_code BETWEEN 0 AND 65535),
 listen_interval integer CHECK (listen_interval BETWEEN 0 AND 65535),
 current_ap macaddr,
 rsn_version integer CHECK (rsn_version BETWEEN 0 AND 65535),
 rsn_capabilities integer CHECK (rsn_capabilities BETWEEN 0 AND 65535),
 group_cipher bytea CHECK (octet_length(group_cipher) BETWEEN 4 AND 4),
 group_management_cipher bytea CHECK (octet_length(group_management_cipher) BETWEEN 4 AND 4),
 pairwise_cipher_count integer CHECK (pairwise_cipher_count BETWEEN 0 AND 256),
 akm_count integer CHECK (akm_count BETWEEN 0 AND 256),
 ie_count integer CHECK (ie_count BETWEEN 0 AND 256)
);
CREATE TABLE pathfinder.sensor_wifi_suite (
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_wifi_fact ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('pairwise','akm')),
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 255),
 selector bytea NOT NULL CHECK(octet_length(selector)=4),
 PRIMARY KEY(fact_id,kind,ordinal)
);
CREATE TABLE pathfinder.sensor_wifi_ie (
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_wifi_fact ON DELETE CASCADE,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 255),
 element_id integer NOT NULL CHECK(element_id BETWEEN 0 AND 255),
 extension_id integer CHECK (extension_id BETWEEN 0 AND 255),
 declared_length integer NOT NULL CHECK(declared_length BETWEEN 0 AND 255),
 decode_state text NOT NULL CHECK(decode_state IN ('complete','partial','truncated','malformed','unsupported')),
 CHECK(extension_id IS NULL OR element_id=255 AND declared_length>0),
 PRIMARY KEY(fact_id,ordinal)
);
CREATE TABLE pathfinder.sensor_bt_classic_fact (
 fact_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 fact_sha256 bytea NOT NULL UNIQUE CHECK (octet_length(fact_sha256)=32),
 address_kind text COLLATE "C",
 address_value bytea,
 address_namespace text COLLATE "C" CHECK (octet_length(address_namespace) BETWEEN 1 AND 256),
 reported_name bytea CHECK (octet_length(reported_name) BETWEEN 0 AND 248),
 class_of_device integer CHECK (class_of_device BETWEEN 0 AND 16777215),
 page_scan_repetition_mode integer CHECK (page_scan_repetition_mode BETWEEN 0 AND 255),
 clock_offset integer CHECK (clock_offset BETWEEN 0 AND 65535),
 company_identifier integer CHECK (company_identifier BETWEEN 0 AND 65535),
 connection_event text COLLATE "C" CHECK (connection_event IN ('connection_complete','disconnection_complete','connection_report')),
 status_code integer CHECK (status_code BETWEEN 0 AND 255),
 reason_code integer CHECK (reason_code BETWEEN 0 AND 255),
 service_count integer CHECK (service_count BETWEEN 0 AND 256),
 eir_count integer CHECK (eir_count BETWEEN 0 AND 256),
 CHECK (pathfinder.wireless_address_valid(address_kind,address_value,address_namespace,true))
);
CREATE TABLE pathfinder.sensor_ble_fact (
 fact_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 fact_sha256 bytea NOT NULL UNIQUE CHECK (octet_length(fact_sha256)=32),
 address_kind text COLLATE "C",
 address_value bytea,
 address_namespace text COLLATE "C" CHECK (octet_length(address_namespace) BETWEEN 1 AND 256),
 reported_name bytea CHECK (octet_length(reported_name) BETWEEN 0 AND 254),
 appearance integer CHECK (appearance BETWEEN 0 AND 65535),
 flags integer CHECK (flags BETWEEN 0 AND 255),
 event_bits integer CHECK (event_bits BETWEEN 0 AND 65535),
 primary_phy integer CHECK (primary_phy BETWEEN 0 AND 255),
 secondary_phy integer CHECK (secondary_phy BETWEEN 0 AND 255),
 advertising_sid integer CHECK (advertising_sid BETWEEN 0 AND 255),
 periodic_interval_units integer CHECK (periodic_interval_units BETWEEN 0 AND 65535),
 data_status integer CHECK (data_status BETWEEN 0 AND 255),
 connection_event text COLLATE "C" CHECK (connection_event IN ('connection_complete','disconnection_complete','connection_report')),
 status_code integer CHECK (status_code BETWEEN 0 AND 255),
 reason_code integer CHECK (reason_code BETWEEN 0 AND 255),
 service_count integer CHECK (service_count BETWEEN 0 AND 256),
 manufacturer_count integer CHECK (manufacturer_count BETWEEN 0 AND 256),
 ad_count integer CHECK (ad_count BETWEEN 0 AND 256),
 CHECK (pathfinder.wireless_address_valid(address_kind,address_value,address_namespace,false))
);
CREATE TABLE pathfinder.sensor_bt_classic_service (
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_bt_classic_fact ON DELETE CASCADE,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 255),
 uuid_width integer NOT NULL CHECK(uuid_width IN (16,32,128)),
 uuid_bytes bytea NOT NULL CHECK(octet_length(uuid_bytes)=uuid_width/8),
 PRIMARY KEY(fact_id,ordinal)
);
CREATE TABLE pathfinder.sensor_bt_classic_eir (
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_bt_classic_fact ON DELETE CASCADE,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 255),
 ad_type integer NOT NULL CHECK(ad_type BETWEEN 0 AND 255),
 declared_length integer NOT NULL CHECK(declared_length BETWEEN 0 AND 255),
 decode_state text NOT NULL CHECK(decode_state IN ('complete','partial','truncated','malformed','unsupported')),
 PRIMARY KEY(fact_id,ordinal)
);
CREATE TABLE pathfinder.sensor_ble_service (
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_ble_fact ON DELETE CASCADE,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 255),
 uuid_width integer NOT NULL CHECK(uuid_width IN (16,32,128)),
 uuid_bytes bytea NOT NULL CHECK(octet_length(uuid_bytes)=uuid_width/8),
 PRIMARY KEY(fact_id,ordinal)
);
CREATE TABLE pathfinder.sensor_ble_ad (
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_ble_fact ON DELETE CASCADE,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 255),
 ad_type integer NOT NULL CHECK(ad_type BETWEEN 0 AND 255),
 declared_length integer NOT NULL CHECK(declared_length BETWEEN 0 AND 255),
 decode_state text NOT NULL CHECK(decode_state IN ('complete','partial','truncated','malformed','unsupported')),
 PRIMARY KEY(fact_id,ordinal)
);
CREATE TABLE pathfinder.sensor_ble_manufacturer (
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_ble_fact ON DELETE CASCADE,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 255),
 company_identifier integer NOT NULL CHECK(company_identifier BETWEEN 0 AND 65535),
 PRIMARY KEY(fact_id,ordinal)
);
CREATE TABLE pathfinder.sensor_wifi_observation (
 cohort_day date NOT NULL,
 observation_id uuid NOT NULL,
 sensor_id uuid NOT NULL,
 batch_id uuid NOT NULL,
 stream text NOT NULL DEFAULT 'wifi' CHECK(stream='wifi'),
 source_ordinal bigint NOT NULL CHECK(source_ordinal>0),
 window_start_ns bigint NOT NULL,
 window_seconds integer NOT NULL CHECK(window_seconds BETWEEN 1 AND 3600 AND 3600%NULLIF(window_seconds,0)=0),
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 report_count bigint NOT NULL CHECK(report_count>0),
 capture_instance text COLLATE "C" NOT NULL CHECK(octet_length(capture_instance) BETWEEN 1 AND 256),
 interface_name text COLLATE "C" NOT NULL CHECK(octet_length(interface_name) BETWEEN 1 AND 256),
 interface_index integer CHECK(interface_index>=0),
 radio_id text COLLATE "C" CHECK (octet_length(radio_id) BETWEEN 1 AND 256),
 capture_method text NOT NULL CHECK(capture_method IN ('passive_frame','passive_report','active_discovery','local_stack_event','cached_report')),
 timestamp_source text NOT NULL CHECK(timestamp_source IN ('rf_clock','driver_clock','host_receive','api_report')),
 CHECK(capture_method<>'cached_report' OR timestamp_source IN ('rf_clock','driver_clock')),
 kind text NOT NULL CHECK(kind IN ('beacon','probe_response','scan_result','association_request','association_response','reassociation_request','reassociation_response')),
 decode_state text NOT NULL CHECK(decode_state IN ('complete','partial','truncated','malformed','unsupported')),
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_wifi_fact ON DELETE RESTRICT,
 rssi_count bigint,
 rssi_min integer,
 rssi_max integer,
 rssi_sum bigint,
 CHECK(pathfinder.wireless_measurement_valid(rssi_count,rssi_min,rssi_max,rssi_sum,report_count)),
 tx_count bigint,
 tx_min integer,
 tx_max integer,
 tx_sum bigint,
 CHECK(pathfinder.wireless_measurement_valid(tx_count,tx_min,tx_max,tx_sum,report_count)),
 CHECK(cohort_day=pathfinder.wireless_ns_day(window_start_ns)),
 CHECK(window_start_ns%NULLIF(window_seconds::bigint*1000000000,0)=0 AND first_ns>=window_start_ns AND last_ns>=first_ns AND last_ns::numeric<window_start_ns::numeric+window_seconds::numeric*1000000000 AND window_start_ns::numeric+window_seconds::numeric*1000000000<=9223372036854775807),
 CHECK(NOT (kind IN ('association_request','association_response','reassociation_request','reassociation_response')) OR report_count=1 AND first_ns=last_ns),
 PRIMARY KEY(cohort_day,observation_id),
 UNIQUE(cohort_day,batch_id,source_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream) ON DELETE RESTRICT
) PARTITION BY RANGE(cohort_day);
CREATE INDEX sensor_wifi_observation_batch_ordinal ON pathfinder.sensor_wifi_observation(batch_id,source_ordinal);
CREATE INDEX sensor_wifi_observation_fact_day ON pathfinder.sensor_wifi_observation(fact_id,cohort_day);
CREATE TABLE pathfinder.sensor_bt_classic_observation (
 cohort_day date NOT NULL,
 observation_id uuid NOT NULL,
 sensor_id uuid NOT NULL,
 batch_id uuid NOT NULL,
 stream text NOT NULL DEFAULT 'bluetooth_classic' CHECK(stream='bluetooth_classic'),
 source_ordinal bigint NOT NULL CHECK(source_ordinal>0),
 window_start_ns bigint NOT NULL,
 window_seconds integer NOT NULL CHECK(window_seconds BETWEEN 1 AND 3600 AND 3600%NULLIF(window_seconds,0)=0),
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 report_count bigint NOT NULL CHECK(report_count>0),
 capture_instance text COLLATE "C" NOT NULL CHECK(octet_length(capture_instance) BETWEEN 1 AND 256),
 interface_name text COLLATE "C" NOT NULL CHECK(octet_length(interface_name) BETWEEN 1 AND 256),
 interface_index integer CHECK(interface_index>=0),
 radio_id text COLLATE "C" CHECK (octet_length(radio_id) BETWEEN 1 AND 256),
 capture_method text NOT NULL CHECK(capture_method IN ('passive_frame','passive_report','active_discovery','local_stack_event','cached_report')),
 timestamp_source text NOT NULL CHECK(timestamp_source IN ('rf_clock','driver_clock','host_receive','api_report')),
 CHECK(capture_method<>'cached_report' OR timestamp_source IN ('rf_clock','driver_clock')),
 kind text NOT NULL CHECK(kind IN ('inquiry_result','extended_inquiry_result','connection_event')),
 decode_state text NOT NULL CHECK(decode_state IN ('complete','partial','truncated','malformed','unsupported')),
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_bt_classic_fact ON DELETE RESTRICT,
 rssi_count bigint,
 rssi_min integer,
 rssi_max integer,
 rssi_sum bigint,
 CHECK(pathfinder.wireless_measurement_valid(rssi_count,rssi_min,rssi_max,rssi_sum,report_count)),
 tx_count bigint,
 tx_min integer,
 tx_max integer,
 tx_sum bigint,
 CHECK(pathfinder.wireless_measurement_valid(tx_count,tx_min,tx_max,tx_sum,report_count)),
 CHECK(cohort_day=pathfinder.wireless_ns_day(window_start_ns)),
 CHECK(window_start_ns%NULLIF(window_seconds::bigint*1000000000,0)=0 AND first_ns>=window_start_ns AND last_ns>=first_ns AND last_ns::numeric<window_start_ns::numeric+window_seconds::numeric*1000000000 AND window_start_ns::numeric+window_seconds::numeric*1000000000<=9223372036854775807),
 CHECK(NOT (kind='connection_event') OR report_count=1 AND first_ns=last_ns),
 PRIMARY KEY(cohort_day,observation_id),
 UNIQUE(cohort_day,batch_id,source_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream) ON DELETE RESTRICT
) PARTITION BY RANGE(cohort_day);
CREATE INDEX sensor_bt_classic_observation_batch_ordinal ON pathfinder.sensor_bt_classic_observation(batch_id,source_ordinal);
CREATE INDEX sensor_bt_classic_observation_fact_day ON pathfinder.sensor_bt_classic_observation(fact_id,cohort_day);
CREATE TABLE pathfinder.sensor_ble_observation (
 cohort_day date NOT NULL,
 observation_id uuid NOT NULL,
 sensor_id uuid NOT NULL,
 batch_id uuid NOT NULL,
 stream text NOT NULL DEFAULT 'bluetooth_le' CHECK(stream='bluetooth_le'),
 source_ordinal bigint NOT NULL CHECK(source_ordinal>0),
 window_start_ns bigint NOT NULL,
 window_seconds integer NOT NULL CHECK(window_seconds BETWEEN 1 AND 3600 AND 3600%NULLIF(window_seconds,0)=0),
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 report_count bigint NOT NULL CHECK(report_count>0),
 capture_instance text COLLATE "C" NOT NULL CHECK(octet_length(capture_instance) BETWEEN 1 AND 256),
 interface_name text COLLATE "C" NOT NULL CHECK(octet_length(interface_name) BETWEEN 1 AND 256),
 interface_index integer CHECK(interface_index>=0),
 radio_id text COLLATE "C" CHECK (octet_length(radio_id) BETWEEN 1 AND 256),
 capture_method text NOT NULL CHECK(capture_method IN ('passive_frame','passive_report','active_discovery','local_stack_event','cached_report')),
 timestamp_source text NOT NULL CHECK(timestamp_source IN ('rf_clock','driver_clock','host_receive','api_report')),
 CHECK(capture_method<>'cached_report' OR timestamp_source IN ('rf_clock','driver_clock')),
 kind text NOT NULL CHECK(kind IN ('advertisement','scan_response','connection_event')),
 decode_state text NOT NULL CHECK(decode_state IN ('complete','partial','truncated','malformed','unsupported')),
 fact_id bigint NOT NULL REFERENCES pathfinder.sensor_ble_fact ON DELETE RESTRICT,
 rssi_count bigint,
 rssi_min integer,
 rssi_max integer,
 rssi_sum bigint,
 CHECK(pathfinder.wireless_measurement_valid(rssi_count,rssi_min,rssi_max,rssi_sum,report_count)),
 tx_count bigint,
 tx_min integer,
 tx_max integer,
 tx_sum bigint,
 CHECK(pathfinder.wireless_measurement_valid(tx_count,tx_min,tx_max,tx_sum,report_count)),
 CHECK(cohort_day=pathfinder.wireless_ns_day(window_start_ns)),
 CHECK(window_start_ns%NULLIF(window_seconds::bigint*1000000000,0)=0 AND first_ns>=window_start_ns AND last_ns>=first_ns AND last_ns::numeric<window_start_ns::numeric+window_seconds::numeric*1000000000 AND window_start_ns::numeric+window_seconds::numeric*1000000000<=9223372036854775807),
 CHECK(NOT (kind='connection_event') OR report_count=1 AND first_ns=last_ns),
 PRIMARY KEY(cohort_day,observation_id),
 UNIQUE(cohort_day,batch_id,source_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream) ON DELETE RESTRICT
) PARTITION BY RANGE(cohort_day);
CREATE INDEX sensor_ble_observation_batch_ordinal ON pathfinder.sensor_ble_observation(batch_id,source_ordinal);
CREATE INDEX sensor_ble_observation_fact_day ON pathfinder.sensor_ble_observation(fact_id,cohort_day);
-- Separate typed exact security projection: unrelated frame facts cannot
-- split one BSSID/security relationship. Arrays preserve observed order,
-- null/empty and duplicate selectors; they contain only fixed-size values.
CREATE TABLE pathfinder_correlation.wireless_security_fact (
 security_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 fact_sha256 bytea NOT NULL UNIQUE CHECK(octet_length(fact_sha256)=32),
 capability_bits integer CHECK (capability_bits BETWEEN 0 AND 65535),
 rsn_version integer CHECK (rsn_version BETWEEN 0 AND 65535),
 rsn_capabilities integer CHECK (rsn_capabilities BETWEEN 0 AND 65535),
 group_cipher bytea CHECK (octet_length(group_cipher) BETWEEN 4 AND 4),
 group_management_cipher bytea CHECK (octet_length(group_management_cipher) BETWEEN 4 AND 4),
 pairwise_ciphers bytea[] CHECK(pathfinder.wireless_selector_list_valid(pairwise_ciphers)),
 akm_suites bytea[] CHECK(pathfinder.wireless_selector_list_valid(akm_suites)),
 CHECK(capability_bits IS NOT NULL OR rsn_version IS NOT NULL OR rsn_capabilities IS NOT NULL OR group_cipher IS NOT NULL OR group_management_cipher IS NOT NULL OR pairwise_ciphers IS NOT NULL OR akm_suites IS NOT NULL)
);

-- Typed subject/object dictionary. No opaque polymorphic value or
-- relationship inferred from name, proximity or similar radio measurements.
CREATE TABLE pathfinder_correlation.wireless_relationship (
 relationship_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 relationship_sha256 bytea NOT NULL UNIQUE CHECK(octet_length(relationship_sha256)=32),
 stream text NOT NULL CHECK(stream IN ('wifi','bluetooth_classic','bluetooth_le')),
 schema_version integer NOT NULL CHECK(schema_version=1),
 kind text NOT NULL,
 subject_kind text COLLATE "C" NOT NULL,
 subject_value bytea NOT NULL,
 subject_namespace text COLLATE "C" CHECK (octet_length(subject_namespace) BETWEEN 1 AND 256),
 object_bytes bytea,
 object_number integer,
 object_uuid_width integer,
 security_id bigint REFERENCES pathfinder_correlation.wireless_security_fact ON DELETE RESTRICT,
 association_kind text,
 association_status integer CHECK(association_status BETWEEN 0 AND 65535),
 CHECK((CASE stream WHEN 'wifi' THEN subject_kind=CASE WHEN kind='wifi_association_frame' THEN 'station' ELSE 'bssid' END AND octet_length(subject_value)=6 AND subject_namespace IS NULL
 ELSE subject_kind<>'anonymous' AND pathfinder.wireless_address_valid(subject_kind,subject_value,subject_namespace,stream='bluetooth_classic') END) IS TRUE),
 CHECK((CASE kind
 WHEN 'wifi_bssid_ssid' THEN stream='wifi' AND octet_length(object_bytes) BETWEEN 0 AND 32 AND object_number IS NULL AND object_uuid_width IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'wifi_bssid_advertised_channel' THEN stream='wifi' AND object_number BETWEEN 0 AND 255 AND object_bytes IS NULL AND object_uuid_width IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'wifi_bssid_security' THEN stream='wifi' AND security_id IS NOT NULL AND object_bytes IS NULL AND object_number IS NULL AND object_uuid_width IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'wifi_association_frame' THEN stream='wifi' AND octet_length(object_bytes)=6 AND association_kind IN ('association_request','association_response','reassociation_request','reassociation_response') AND (association_kind IN ('association_response','reassociation_response') OR association_status IS NULL) AND object_number IS NULL AND object_uuid_width IS NULL AND security_id IS NULL
 WHEN 'classic_address_name' THEN stream='bluetooth_classic' AND octet_length(object_bytes) BETWEEN 0 AND 248 AND object_number IS NULL AND object_uuid_width IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'ble_address_name' THEN stream='bluetooth_le' AND octet_length(object_bytes) BETWEEN 0 AND 254 AND object_number IS NULL AND object_uuid_width IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'classic_address_class' THEN stream='bluetooth_classic' AND object_number BETWEEN 0 AND 16777215 AND object_bytes IS NULL AND object_uuid_width IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'ble_address_manufacturer' THEN stream='bluetooth_le' AND object_number BETWEEN 0 AND 65535 AND object_bytes IS NULL AND object_uuid_width IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'ble_address_appearance' THEN stream='bluetooth_le' AND object_number BETWEEN 0 AND 65535 AND object_bytes IS NULL AND object_uuid_width IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'classic_address_service' THEN stream='bluetooth_classic' AND object_uuid_width IN (16,32,128) AND octet_length(object_bytes)=object_uuid_width/8 AND object_number IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 WHEN 'ble_address_service' THEN stream='bluetooth_le' AND object_uuid_width IN (16,32,128) AND octet_length(object_bytes)=object_uuid_width/8 AND object_number IS NULL AND security_id IS NULL AND association_kind IS NULL AND association_status IS NULL
 ELSE false END) IS TRUE)
);
CREATE INDEX wireless_relationship_subject ON pathfinder_correlation.wireless_relationship(stream,subject_kind,subject_value,subject_namespace,kind);
CREATE INDEX wireless_relationship_object_bytes ON pathfinder_correlation.wireless_relationship(kind,object_bytes) WHERE object_bytes IS NOT NULL;
CREATE INDEX wireless_relationship_object_number ON pathfinder_correlation.wireless_relationship(kind,object_number) WHERE object_number IS NOT NULL;
CREATE INDEX wireless_relationship_security ON pathfinder_correlation.wireless_relationship(security_id) WHERE security_id IS NOT NULL;

CREATE TABLE pathfinder_correlation.wireless_hourly_relationship (
 cohort_day date NOT NULL,
 hour_start_ns bigint NOT NULL,
 relationship_id bigint NOT NULL REFERENCES pathfinder_correlation.wireless_relationship ON DELETE RESTRICT,
 sensor_id uuid NOT NULL REFERENCES pathfinder.sensor ON DELETE RESTRICT,
 capture_instance text COLLATE "C" NOT NULL CHECK(octet_length(capture_instance) BETWEEN 1 AND 256),
 interface_name text COLLATE "C" NOT NULL CHECK(octet_length(interface_name) BETWEEN 1 AND 256),
 interface_index integer CHECK(interface_index>=0),
 radio_id text COLLATE "C" CHECK (octet_length(radio_id) BETWEEN 1 AND 256),
 capture_method text NOT NULL CHECK(capture_method IN ('passive_frame','passive_report','active_discovery','local_stack_event','cached_report')),
 timestamp_source text NOT NULL CHECK(timestamp_source IN ('rf_clock','driver_clock','host_receive','api_report')),
 CHECK(capture_method<>'cached_report' OR timestamp_source IN ('rf_clock','driver_clock')),
 projection_version integer NOT NULL CHECK(projection_version=1),
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 report_count bigint NOT NULL CHECK(report_count>0),
 rssi_count bigint,
 rssi_min integer,
 rssi_max integer,
 rssi_sum bigint,
 CHECK(pathfinder.wireless_measurement_valid(rssi_count,rssi_min,rssi_max,rssi_sum,report_count)),
 tx_count bigint,
 tx_min integer,
 tx_max integer,
 tx_sum bigint,
 CHECK(pathfinder.wireless_measurement_valid(tx_count,tx_min,tx_max,tx_sum,report_count)),
 CHECK(cohort_day=pathfinder.wireless_ns_day(hour_start_ns) AND hour_start_ns%3600000000000=0 AND first_ns>=hour_start_ns AND last_ns>=first_ns AND last_ns::numeric<hour_start_ns::numeric+3600000000000),
 UNIQUE NULLS NOT DISTINCT(cohort_day,hour_start_ns,relationship_id,sensor_id,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,projection_version)
) PARTITION BY RANGE(cohort_day);
CREATE INDEX wireless_hourly_relationship_lookup ON pathfinder_correlation.wireless_hourly_relationship(relationship_id,cohort_day,hour_start_ns);

CREATE TABLE pathfinder_correlation.wireless_batch_coverage (
 batch_id uuid PRIMARY KEY REFERENCES pathfinder.sensor_batch ON DELETE RESTRICT,
 source_records bigint NOT NULL CHECK(source_records>0),
 represented_reports bigint NOT NULL CHECK(represented_reports>=source_records),
 relationship_keys bigint NOT NULL CHECK(relationship_keys>=0),
 relationship_sightings bigint NOT NULL CHECK(relationship_sightings>=0),
 projection_version integer NOT NULL CHECK(projection_version=1),
 completed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- No A/B grants or changes to existing admission constraints. No DEFAULT
-- partitions: the future bounded provisioning service must create cohorts.
REVOKE ALL ON FUNCTION pathfinder.wireless_ns_day(bigint),pathfinder.wireless_measurement_valid(bigint,integer,integer,bigint,bigint),pathfinder.wireless_address_valid(text,bytea,text,boolean),pathfinder.wireless_selector_list_valid(bytea[]) FROM PUBLIC;
REVOKE ALL ON TABLE pathfinder.sensor_wifi_fact, pathfinder.sensor_wifi_suite, pathfinder.sensor_wifi_ie, pathfinder.sensor_bt_classic_fact, pathfinder.sensor_bt_classic_service, pathfinder.sensor_bt_classic_eir, pathfinder.sensor_ble_fact, pathfinder.sensor_ble_service, pathfinder.sensor_ble_ad, pathfinder.sensor_ble_manufacturer, pathfinder.sensor_wifi_observation, pathfinder.sensor_bt_classic_observation, pathfinder.sensor_ble_observation FROM PUBLIC;
REVOKE ALL ON TABLE pathfinder_correlation.wireless_security_fact,pathfinder_correlation.wireless_relationship,pathfinder_correlation.wireless_hourly_relationship,pathfinder_correlation.wireless_batch_coverage FROM PUBLIC;
SELECT 'WIRELESS_V1_SCHEMA_STAGED_ADMISSION_DISABLED' AS result;
