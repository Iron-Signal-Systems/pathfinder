-- Disposable CI fixture only, after lifecycle tests.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL timezone='UTC';
DO $fixture$
DECLARE r pathfinder.sensor_batch%ROWTYPE;
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR
  (SELECT count(*) FROM pathfinder.sensor)<>1 OR
  NOT EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test')
 THEN RAISE EXCEPTION 'retention fixture required'; END IF;
 IF EXISTS(SELECT 1 FROM pathfinder.sensor_retention_floor WHERE admitted_from<>'-infinity')
 THEN RAISE EXCEPTION 'unexpected initially active floor'; END IF;
 SELECT * INTO STRICT r FROM pathfinder.sensor_batch;
 r.batch_id:='00000000-0000-0000-0000-000000000021';
 r.wire_batch_id:='retention-fence-001';
 -- One stream advances; the others remain unaffected.
 UPDATE pathfinder.sensor_retention_floor SET admitted_from='2026-12-07 00:00:00+00'
 WHERE stream='observations';
 BEGIN
  INSERT INTO pathfinder.sensor_batch SELECT r.*;
  RAISE EXCEPTION 'expired batch admitted';
 EXCEPTION WHEN check_violation THEN
  IF SQLERRM<>'sensor batch outside admitted retention range' THEN RAISE; END IF;
 END;
 r.last_observed_at:='2026-12-07 00:00:00+00';
 BEGIN
  INSERT INTO pathfinder.sensor_batch SELECT r.*;
  RAISE EXCEPTION 'mixed-age batch admitted';
 EXCEPTION WHEN check_violation THEN
  IF SQLERRM<>'sensor batch outside admitted retention range' THEN RAISE; END IF;
 END;
 r.first_observed_at:=r.last_observed_at;
 INSERT INTO pathfinder.sensor_batch SELECT r.*;
 IF (SELECT count(*) FROM pathfinder.sensor_batch)<>2 THEN RAISE EXCEPTION 'batch admission count mismatch'; END IF;
 IF has_table_privilege('pathfinder_app','pathfinder.sensor_retention_floor','UPDATE')
 OR has_table_privilege('pathfinder_app','pathfinder.sensor_retention_floor','SELECT')
 THEN RAISE EXCEPTION 'writer can access maintenance fence'; END IF;
END
$fixture$;
SELECT 'RETENTION_ADMISSION_FENCE_FIXTURE_PASS' AS result;
