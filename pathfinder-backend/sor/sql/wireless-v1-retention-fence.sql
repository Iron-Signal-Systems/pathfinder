-- Additive staged floor roster. Existing wired floors are untouched.
-- This does not enable wireless batch/segment admission, mixed selection,
-- expiration, retirement or live scheduler dispatch.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass
 AND tgname='sensor_batch_retention_admission' AND tgenabled IN ('O','A')
 AND tgfoid='pathfinder.check_sensor_retention_admission()'::regprocedure)
 OR (SELECT count(*) FROM pathfinder.sensor_retention_floor WHERE stream IN ('observations','conntrack','identity','health'))<>4
 THEN RAISE EXCEPTION 'existing authorized retention fence required'; END IF;
END $guard$;
ALTER TABLE pathfinder.sensor_retention_floor DROP CONSTRAINT sensor_retention_floor_stream_check;
ALTER TABLE pathfinder.sensor_retention_floor ADD CONSTRAINT sensor_retention_floor_stream_check
 CHECK(stream IN ('observations','conntrack','identity','health','wifi','bluetooth_classic','bluetooth_le'));
INSERT INTO pathfinder.sensor_retention_floor(stream) VALUES ('wifi'),('bluetooth_classic'),('bluetooth_le');
-- The existing batch trigger takes a shared row lock for new originals.
-- This helper is for candidate replay, correlation and explicit preflight.
-- Wireless cutoffs are whole UTC days only. Compare exact nanoseconds,
-- not a rounded PostgreSQL timestamp that could cross the floor.
CREATE FUNCTION pathfinder.lock_wireless_retention_range(p_stream text,first_ns bigint,last_ns bigint)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp SET timezone='UTC'
AS $fence$
DECLARE floor_at timestamptz;
BEGIN
 IF p_stream IS NULL OR p_stream NOT IN ('wifi','bluetooth_classic','bluetooth_le')
 OR first_ns IS NULL OR last_ns IS NULL OR last_ns<first_ns THEN
  RAISE EXCEPTION 'invalid wireless retention range';
 END IF;
 SELECT admitted_from INTO STRICT floor_at FROM pathfinder.sensor_retention_floor WHERE stream=p_stream FOR SHARE;
 IF floor_at='-infinity'::timestamptz THEN RETURN; END IF;
 IF floor_at<>date_trunc('day',floor_at) THEN RAISE EXCEPTION 'wireless floor must be UTC midnight'; END IF;
 IF first_ns::numeric<extract(epoch FROM floor_at)*1000000000 THEN
  RAISE EXCEPTION USING ERRCODE='23514',MESSAGE='wireless original outside admitted retention range';
 END IF;
END
$fence$;
REVOKE ALL ON FUNCTION pathfinder.lock_wireless_retention_range(text,bigint,bigint) FROM PUBLIC;
SELECT 'WIRELESS_SHARED_RETENTION_FENCE_STAGED' AS result;
