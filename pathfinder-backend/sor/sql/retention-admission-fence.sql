-- Development schema preparation; no active expiration floor initially.
-- Apply transactionally only to the authorized clone after CI and operator
-- acceptance. Existing A/B roles receive no maintenance privileges.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 THEN RAISE EXCEPTION 'authorized development schema owner required'; END IF;
 IF (SELECT relowner FROM pg_class WHERE oid='pathfinder.sensor_batch'::regclass)
    <> (SELECT oid FROM pg_roles WHERE rolname=current_user)
 THEN RAISE EXCEPTION 'unexpected batch owner'; END IF;
END
$guard$;

CREATE TABLE pathfinder.sensor_retention_floor (
 stream text PRIMARY KEY CHECK(stream IN ('observations','conntrack','identity','health')),
 admitted_from timestamptz NOT NULL DEFAULT '-infinity',
 CHECK(admitted_from='-infinity'::timestamptz OR isfinite(admitted_from))
);
INSERT INTO pathfinder.sensor_retention_floor(stream)
 VALUES ('observations'),('conntrack'),('identity'),('health');
REVOKE ALL ON pathfinder.sensor_retention_floor FROM PUBLIC;

-- The shared row lock lasts through A's original-batch transaction.
-- Maintenance must lock the same stream row FOR UPDATE before advancing
-- its floor and rechecking all intersecting batch verification. Under
-- repeatable read, a concurrent floor update causes serialization failure
-- rather than permitting A to continue with a stale floor.
-- One check per batch, not per observation. No new original-payload pass.
CREATE FUNCTION pathfinder.check_sensor_retention_admission()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path=pg_catalog,pg_temp AS $admit$
DECLARE floor_at timestamptz;
BEGIN
 SELECT admitted_from INTO STRICT floor_at
 FROM pathfinder.sensor_retention_floor WHERE stream=NEW.stream FOR SHARE;
 IF NOT isfinite(NEW.first_observed_at) OR NOT isfinite(NEW.last_observed_at)
 OR NEW.first_observed_at<floor_at
 THEN
  RAISE EXCEPTION USING ERRCODE='23514',
   MESSAGE='sensor batch outside admitted retention range',
   DETAIL='The entire batch is blocked; no partial admission or silent acknowledgement.';
 END IF;
 RETURN NEW;
END
$admit$;
REVOKE ALL ON FUNCTION pathfinder.check_sensor_retention_admission() FROM PUBLIC;
CREATE TRIGGER sensor_batch_retention_admission
 BEFORE INSERT ON pathfinder.sensor_batch
 FOR EACH ROW EXECUTE FUNCTION pathfinder.check_sensor_retention_admission();

-- The production maintenance executor is deliberately NOT installed here.
-- It must verify the configured cutoff, close outstanding work, validate
-- retained ranges, and atomically advance the floor and expire data.
-- A rejected mixed/expired batch requires explicit receiver/A handling;
-- never remove its custody merely because this trigger rejected it.
SELECT 'RETENTION_ADMISSION_FENCE_PREPARED_DISABLED' AS result;
