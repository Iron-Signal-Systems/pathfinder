-- Isolated C expiration authority. Keep original replay pins and tombstones.
-- No legacy floor change, receiver retirement or live grants.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 THEN RAISE EXCEPTION 'empty isolated retained expiration candidate required'; END IF;
END $guard$;
CREATE TABLE pathfinder_c_retained.expired_day (
 family text NOT NULL CHECK(family IN ('observations','conntrack','identity','health','wifi','bluetooth_classic','bluetooth_le')),
 cohort_day date NOT NULL CHECK(isfinite(cohort_day)),
 contract_sha256 text NOT NULL CHECK(contract_sha256 ~ '^[0-9a-f]{64}$'),
 expired_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(family,cohort_day)
);
REVOKE ALL ON pathfinder_c_retained.expired_day FROM PUBLIC;
-- Monotonic creation floor for days never provisioned (not just
-- tombstoned days). Only the maintenance owner may advance it.
CREATE TABLE pathfinder_c_retained.creation_floor (
 singleton boolean PRIMARY KEY CHECK(singleton),
 first_day date NOT NULL CHECK(isfinite(first_day) AND first_day>='1970-01-01')
);
INSERT INTO pathfinder_c_retained.creation_floor VALUES(true,'1970-01-01');
REVOKE ALL ON pathfinder_c_retained.creation_floor FROM PUBLIC;
-- New originals touching expired days fail closed. Exact previously
-- completed originals may reconcile their durable completion without
-- rewriting evidence. The shared C maintenance fence protects this check.
CREATE FUNCTION pathfinder_c_retained.check_original_day(p_batch uuid,p_pin text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $check$
DECLARE b pathfinder.sensor_batch%ROWTYPE; lo date; hi date; floor_day date; parent_name text; expected integer; attached integer;
BEGIN
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 IF EXISTS(SELECT 1 FROM pathfinder_c_retained.batch_completion c WHERE c.batch_id=p_batch AND c.receipt_proof=p_pin AND c.contract_sha256=pathfinder_c_retained.retained_contract() AND c.source_records=b.record_count) THEN RETURN; END IF;
 IF b.first_observed_at IS NULL OR b.last_observed_at IS NULL OR NOT isfinite(b.first_observed_at) OR NOT isfinite(b.last_observed_at) OR b.first_observed_at>b.last_observed_at THEN RAISE EXCEPTION 'invalid C original bounds'; END IF;
 -- A microsecond conservative margin handles nanosecond timestamps
 -- rounded in PostgreSQL metadata near the UTC boundary.
 lo:=greatest('1970-01-01'::date,((b.first_observed_at-interval '1 microsecond') AT TIME ZONE 'UTC')::date);
 hi:=(b.last_observed_at AT TIME ZONE 'UTC')::date;
 IF EXISTS(SELECT 1 FROM pathfinder_c_retained.expired_day e WHERE e.family=b.stream AND e.cohort_day BETWEEN lo AND hi)
 THEN RAISE EXCEPTION USING ERRCODE='PFC01',MESSAGE='retained original intersects permanently unavailable cohort'; END IF;
 SELECT first_day INTO STRICT floor_day FROM pathfinder_c_retained.creation_floor WHERE singleton;
 -- Already provisioned old days may drain pending A originals before
 -- expiration. Missing days below the creation floor cannot be recreated.
 IF lo<floor_day THEN
  parent_name:=CASE b.stream WHEN 'observations' THEN 'v6_event' WHEN 'conntrack' THEN 'sensor_conntrack_event' WHEN 'identity' THEN 'sensor_identity_snapshot' WHEN 'health' THEN 'sensor_health' WHEN 'wifi' THEN 'sensor_wifi_window' WHEN 'bluetooth_classic' THEN 'sensor_bt_classic_window' WHEN 'bluetooth_le' THEN 'sensor_ble_window' END;
  IF parent_name IS NULL THEN RAISE EXCEPTION 'unknown retained family'; END IF;
  hi:=least(hi,floor_day-1);
  expected:=hi-lo+1;
  -- Count only attached canonical day leaves. No generation of an
  -- unbounded calendar range and no access to retained evidence rows.
  SELECT count(*) INTO attached FROM pg_inherits i JOIN pg_class l ON l.oid=i.inhrelid
  WHERE i.inhparent=to_regclass(format('pathfinder_c_retained.%I',parent_name))
  AND NOT i.inhdetachpending AND l.relnamespace='pathfinder_c_retained'::regnamespace AND l.relkind='r'
  AND l.relname BETWEEN parent_name||'_'||to_char(lo,'YYYYMMDD') AND parent_name||'_'||to_char(hi,'YYYYMMDD')
  AND l.relname ~ ('^'||parent_name||'_[0-9]{8}$');
  IF expected<>attached THEN RAISE EXCEPTION USING ERRCODE='PFC01',MESSAGE='retained original intersects permanently unavailable cohort'; END IF;
 END IF;
END $check$;
REVOKE ALL ON FUNCTION pathfinder_c_retained.check_original_day(uuid,text) FROM PUBLIC;
