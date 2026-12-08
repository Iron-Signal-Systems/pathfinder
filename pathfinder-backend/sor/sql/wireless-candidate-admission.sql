-- Explicit candidate-only schema activation. Apply after V7 admission.
-- psql -X -1 -v ON_ERROR_STOP=1 -v authorization=I_APPROVE_WIRELESS_CANDIDATE -v writer_role=... -v verifier_role=... -f this-file
SELECT set_config('pathfinder.wireless_authorization', :'authorization',true),
 set_config('pathfinder.wireless_writer', :'writer_role',true),
 set_config('pathfinder.wireless_verifier', :'verifier_role',true);
DO $radio$
DECLARE
 a text:=current_setting('pathfinder.wireless_writer');
 b text:=current_setting('pathfinder.wireless_verifier');
 t text; n text; matches int;
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_setting('pathfinder.wireless_authorization')<>'I_APPROVE_WIRELESS_CANDIDATE'
 OR a=b OR a='' OR b='' OR (SELECT count(*) FROM pg_roles WHERE rolname IN(a,b) AND NOT(rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls))<>2
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_v7_check' AND convalidated)
 THEN RAISE EXCEPTION 'wireless candidate requires explicit V7 clone and role authorization'; END IF;
 FOREACH t IN ARRAY ARRAY['sensor_segment','sensor_batch'] LOOP
  SELECT count(*),min(c.conname) INTO matches,n FROM pg_constraint c
   WHERE c.conrelid=format('pathfinder.%I',t)::regclass AND c.contype='c' AND c.convalidated
     AND c.conkey=ARRAY[(SELECT attnum FROM pg_attribute WHERE attrelid=c.conrelid AND attname='stream')]::smallint[];
  IF matches<>1 THEN RAISE EXCEPTION 'unexpected stream constraint for %',t; END IF;
  EXECUTE format('ALTER TABLE pathfinder.%I DROP CONSTRAINT %I',t,n);
  EXECUTE format('ALTER TABLE pathfinder.%I ADD CHECK (stream IN (''observations'',''conntrack'',''identity'',''health'',''wifi'',''bluetooth''))',t);
 END LOOP;
 ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_wire_schema_wireless_check CHECK(
 (stream='observations' AND schema_version IN('5','6','7')) OR
 (stream IN('conntrack','identity','wifi','bluetooth') AND schema_version='1') OR
 (stream='health' AND schema_version='2'));
 ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v7_check;
 -- The existing admission trigger requires a locked floor per stream.
 -- Wireless floors remain at -infinity until a separate maintenance
 -- implementation and expiration acceptance are approved.
 SELECT count(*),min(c.conname) INTO matches,n FROM pg_constraint c
 WHERE c.conrelid='pathfinder.sensor_retention_floor'::regclass AND c.contype='c'
 AND c.conkey=ARRAY[(SELECT attnum FROM pg_attribute WHERE attrelid=c.conrelid AND attname='stream')]::smallint[];
 IF matches<>1 THEN RAISE EXCEPTION 'unexpected retention floor stream constraint'; END IF;
 EXECUTE format('ALTER TABLE pathfinder.sensor_retention_floor DROP CONSTRAINT %I',n);
 ALTER TABLE pathfinder.sensor_retention_floor ADD CHECK(stream IN('observations','conntrack','identity','health','wifi','bluetooth'));
 INSERT INTO pathfinder.sensor_retention_floor(stream) VALUES('wifi'),('bluetooth');
END $radio$;
CREATE TABLE pathfinder.sensor_wifi_bss (
 record_id uuid PRIMARY KEY,
 sensor_id uuid NOT NULL,
 batch_id uuid NOT NULL,
 record_ordinal integer NOT NULL CHECK(record_ordinal>0),
 segment_record_ordinal bigint NOT NULL CHECK(segment_record_ordinal>0),
 observed_at timestamptz NOT NULL,
 observed_at_ns bigint NOT NULL,
 boot_id text NOT NULL,
 acquisition_id text NOT NULL,
 source text NOT NULL,
 interface_name text NOT NULL,
 interface_index bigint NOT NULL CHECK(interface_index>0),
 bssid macaddr NOT NULL,
 frequency_mhz bigint,
 tsf_us numeric(20,0),
 beacon_interval_tu integer,
 capability integer,
 signal_mbm integer,
 signal_unspecified integer,
 status bigint,
 seen_ms_ago bigint,
 last_seen_boot_ns numeric(20,0),
 channel_width bigint,
 probe_response_data boolean NOT NULL,
 raw_bss bytea NOT NULL,
 ie_raw bytea,
 ie_state text,
 ie_ids integer[],
 ie_values bytea[],
 beacon_raw bytea,
 beacon_state text,
 beacon_ids integer[],
 beacon_values bytea[],
 stream text NOT NULL CHECK(stream='wifi'),
 UNIQUE(batch_id,record_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream)
);
CREATE TABLE pathfinder.sensor_bluetooth_discovery (
 record_id uuid PRIMARY KEY,
 sensor_id uuid NOT NULL,
 batch_id uuid NOT NULL,
 record_ordinal integer NOT NULL CHECK(record_ordinal>0),
 segment_record_ordinal bigint NOT NULL CHECK(segment_record_ordinal>0),
 observed_at timestamptz NOT NULL,
 observed_at_ns bigint NOT NULL,
 boot_id text NOT NULL,
 acquisition_id text NOT NULL,
 source text NOT NULL,
 controller_index integer NOT NULL CHECK(controller_index BETWEEN 0 AND 65534),
 timestamp_source text NOT NULL,
 address macaddr NOT NULL,
 address_type integer NOT NULL CHECK(address_type BETWEEN 0 AND 255),
 transport text NOT NULL CHECK(transport IN('le','bredr','unknown')),
 rssi_raw integer NOT NULL CHECK(rssi_raw BETWEEN -128 AND 127),
 rssi_dbm integer,
 flags bigint NOT NULL,
 eir bytea NOT NULL,
 element_state text NOT NULL,
 element_types integer[] NOT NULL,
 element_values bytea[] NOT NULL,
 stream text NOT NULL CHECK(stream='bluetooth'),
 UNIQUE(batch_id,record_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream)
);
CREATE INDEX sensor_wifi_bss_sensor_time ON pathfinder.sensor_wifi_bss(sensor_id,observed_at);
CREATE INDEX sensor_bluetooth_sensor_time ON pathfinder.sensor_bluetooth_discovery(sensor_id,observed_at);
DO $priv$
DECLARE a text:=current_setting('pathfinder.wireless_writer');b text:=current_setting('pathfinder.wireless_verifier');n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['sensor_wifi_bss','sensor_bluetooth_discovery'] LOOP
  EXECUTE format('REVOKE ALL ON pathfinder.%I FROM PUBLIC',n);
  EXECUTE format('GRANT SELECT, INSERT ON pathfinder.%I TO %I',n,a);
  EXECUTE format('GRANT SELECT ON pathfinder.%I TO %I',n,b);
  IF has_table_privilege(b,'pathfinder.'||n,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') OR has_any_column_privilege(b,'pathfinder.'||n,'INSERT,UPDATE,REFERENCES')
  OR has_table_privilege(a,'pathfinder.'||n,'UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
  THEN RAISE EXCEPTION 'unsafe wireless table privileges';END IF;
 END LOOP;
END $priv$;
SELECT 'WIRELESS_CANDIDATE_SCHEMA_PREPARED' AS result;
