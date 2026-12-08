-- Read-only prerequisite check for a fresh additive wireless schema stage.
-- Run as existing maintenance database owner; no data, roles or DDL changed.
BEGIN READ ONLY;
SET LOCAL search_path=pg_catalog,pg_temp;
DO $preflight$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR current_setting('server_version_num')::integer<180000
 OR to_regprocedure('pathfinder.lock_sensor_retention_floor(text)') IS NULL
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_v7_check' AND convalidated)
 OR NOT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass AND tgname='sensor_batch_retention_admission' AND tgenabled IN('O','A'))
 OR (SELECT count(*) FROM pathfinder.sensor_retention_floor WHERE stream IN('observations','conntrack','identity','health'))<>4
 OR to_regclass('pathfinder.sensor_wifi_fact') IS NOT NULL
 OR to_regclass('pathfinder_correlation.wireless_batch_coverage') IS NOT NULL
 THEN RAISE EXCEPTION 'wireless deployment prerequisite or clean schema check failed'; END IF;
END
$preflight$;
SELECT current_database() AS database, current_setting('server_version') AS server_version,
 (SELECT count(*) FROM pathfinder.sensor_batch) AS existing_batches;
SELECT stream,admitted_from FROM pathfinder.sensor_retention_floor ORDER BY stream;
COMMIT;
