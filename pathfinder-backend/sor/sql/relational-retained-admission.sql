-- Fresh retained clone only. Never relax admission in an existing store.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 OR (SELECT count(*) FROM pathfinder.sensor_retention_floor)<>7
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_retention_floor WHERE admitted_from<>'-infinity'::timestamptz)
 OR NOT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass AND tgname='sensor_batch_retention_admission' AND tgenabled IN('O','A'))
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_v6_check' AND convalidated)
 THEN RAISE EXCEPTION 'empty retained clone and active seven-family fence required'; END IF;
END $guard$;
ALTER TABLE pathfinder.sensor_segment DROP CONSTRAINT sensor_segment_stream_check;
ALTER TABLE pathfinder.sensor_segment ADD CONSTRAINT sensor_segment_stream_check CHECK(stream IN('observations','conntrack','identity','health','wifi','bluetooth_classic','bluetooth_le'));
ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_stream_check;
ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_stream_check CHECK(stream IN('observations','conntrack','identity','health','wifi','bluetooth_classic','bluetooth_le'));
ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_retained_wire_check CHECK(
 (stream='observations' AND schema_version IN('6','7')) OR
 (stream IN('conntrack','identity','wifi','bluetooth_classic','bluetooth_le') AND schema_version='1') OR
 (stream='health' AND schema_version='2'));
ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v6_check;
GRANT EXECUTE ON FUNCTION pathfinder.wireless_ns_day(bigint),pathfinder.wireless_measurement_valid(bigint,integer,integer,bigint,bigint),pathfinder.wireless_address_valid(text,bytea,text,boolean),pathfinder.wireless_selector_list_valid(bytea[]) TO pf_retained_a,pf_retained_c,pf_retained_maintenance;
