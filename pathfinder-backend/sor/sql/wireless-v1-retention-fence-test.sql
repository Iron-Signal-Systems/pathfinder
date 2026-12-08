-- Run after merge fixtures, in the same rollback-only transaction.
DO $test$
BEGIN
 IF (SELECT count(*) FROM pathfinder.sensor_retention_floor WHERE stream IN ('wifi','bluetooth_classic','bluetooth_le') AND admitted_from='-infinity')<>3 THEN
  RAISE EXCEPTION 'wireless floor roster mismatch'; END IF;
 UPDATE pathfinder.sensor_retention_floor SET admitted_from='1970-01-02 00:00:00+00' WHERE stream='wifi';
 PERFORM pathfinder.lock_wireless_retention_range('wifi',86400000000000,86400000000000);
 -- The instant one ns below the floor must not round into admission.
 BEGIN
  PERFORM pathfinder.lock_wireless_retention_range('wifi',86399999999999,86400000000000);
  RAISE EXCEPTION 'late summary accepted' USING ERRCODE='XX000';
 EXCEPTION WHEN check_violation THEN NULL; END;
 PERFORM pathfinder.lock_wireless_retention_range('bluetooth_le',0,0);
 IF (SELECT admitted_from FROM pathfinder.sensor_retention_floor WHERE stream='observations')<>'-infinity' THEN RAISE EXCEPTION 'wired floor changed'; END IF;
 UPDATE pathfinder.sensor_retention_floor SET admitted_from='1970-01-02 00:00:01+00' WHERE stream='wifi';
 BEGIN
  PERFORM pathfinder.lock_wireless_retention_range('wifi',86401000000000,86401000000000);
  RAISE EXCEPTION 'non-midnight floor accepted' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL; END;
 UPDATE pathfinder.sensor_retention_floor SET admitted_from='-infinity' WHERE stream='wifi';
END $test$;
SELECT 'WIRELESS_SHARED_RETENTION_FENCE_FIXTURE_PASS' AS result;
