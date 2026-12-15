-- Isolated retained dictionary cleanup. No reference counters on the
-- ingest path. A single narrow reverse lookup index per summary parent
-- supports FK checks and bounded orphan probes in all native tiers.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 THEN RAISE EXCEPTION 'empty isolated dictionary GC candidate required'; END IF;
END $guard$;
CREATE INDEX observation_summary_fact_ref_idx ON pathfinder_c_retained.observation_summary(fact_key);
CREATE INDEX sensor_wifi_window_fact_ref_idx ON pathfinder_c_retained.sensor_wifi_window(fact_key);
CREATE INDEX sensor_bt_classic_window_fact_ref_idx ON pathfinder_c_retained.sensor_bt_classic_window(fact_key);
CREATE INDEX sensor_ble_window_fact_ref_idx ON pathfinder_c_retained.sensor_ble_window(fact_key);
CREATE TABLE pathfinder_c_retained.dictionary_gc_cursor(
 family text PRIMARY KEY CHECK(family IN ('observations','wifi','bluetooth_classic','bluetooth_le')),
 last_key bytea NOT NULL DEFAULT ''::bytea CHECK(octet_length(last_key) IN (0,32)),
 completed_sweeps bigint NOT NULL DEFAULT 0 CHECK(completed_sweeps>=0)
);
INSERT INTO pathfinder_c_retained.dictionary_gc_cursor(family) VALUES ('observations'),('wifi'),('bluetooth_classic'),('bluetooth_le');
REVOKE ALL ON pathfinder_c_retained.dictionary_gc_cursor FROM PUBLIC;
