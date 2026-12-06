-- Apply once, transactionally, as the clone schema owner.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 THEN RAISE EXCEPTION 'authorized development schema owner required'; END IF;
END
$guard$;
ALTER TABLE pathfinder.sensor_batch
 ADD COLUMN retention_mixed_floor timestamptz,
 ADD COLUMN retention_original_records bigint,
 ADD COLUMN retention_ordinal_sha256 text,
 ADD CONSTRAINT sensor_batch_retention_selection_check CHECK(
  (retention_mixed_floor IS NULL AND retention_original_records IS NULL AND retention_ordinal_sha256 IS NULL)
  OR
  (retention_mixed_floor IS NOT NULL AND isfinite(retention_mixed_floor)
   AND retention_original_records IS NOT NULL AND retention_original_records>record_count
   AND retention_ordinal_sha256 IS NOT NULL AND retention_ordinal_sha256 ~ '^[0-9a-f]{64}$'
   AND first_observed_at>=retention_mixed_floor));
-- A needs no UPDATE grant on the floor. Hold the same stream row lock
-- through the original transaction, including the bounded retained COPY.
CREATE FUNCTION pathfinder.lock_sensor_retention_floor(p_stream text)
RETURNS timestamptz LANGUAGE plpgsql SECURITY DEFINER
SET search_path=pg_catalog,pg_temp AS $floor$
DECLARE boundary timestamptz;
BEGIN
 SELECT admitted_from INTO STRICT boundary FROM pathfinder.sensor_retention_floor WHERE stream=p_stream FOR SHARE;
 RETURN boundary;
END
$floor$;
REVOKE ALL ON FUNCTION pathfinder.lock_sensor_retention_floor(text) FROM PUBLIC;
SELECT 'RETENTION_MIXED_ADMISSION_PREPARED' AS result;
