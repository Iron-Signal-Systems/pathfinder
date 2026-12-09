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
  parent_name:=CASE b.stream WHEN 'observations' THEN 'observation_event' WHEN 'conntrack' THEN 'sensor_conntrack_event' WHEN 'identity' THEN 'sensor_identity_snapshot' WHEN 'health' THEN 'sensor_health' WHEN 'wifi' THEN 'sensor_wifi_window' WHEN 'bluetooth_classic' THEN 'sensor_bt_classic_window' WHEN 'bluetooth_le' THEN 'sensor_ble_window' END;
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

-- Classification primitive for distinct actual destination days, not
-- receipt bounds. Caller holds the shared maintenance fence. Missing
-- eligible partitions remain retryable; they are never counted expired.
-- No writes, no completion authority, no per-record catalog lookup.
CREATE FUNCTION pathfinder_c_retained.classify_destination_days(p_family text,p_parent text,p_days date[])
RETURNS TABLE(cohort_day date,disposition text)
LANGUAGE plpgsql STABLE SET search_path=pg_catalog,pg_temp AS $classify$
DECLARE floor_day date; parent_oid regclass;
BEGIN
 IF p_family IS NULL OR p_parent IS NULL OR p_days IS NULL OR cardinality(p_days)>366
 OR EXISTS(SELECT 1 FROM unnest(p_days) d WHERE d IS NULL OR NOT isfinite(d) OR d<'1970-01-01'::date)
 OR NOT (CASE p_family
 WHEN 'observations' THEN p_parent IN ('observation_summary','observation_event')
 WHEN 'conntrack' THEN p_parent='sensor_conntrack_event'
 WHEN 'identity' THEN p_parent='sensor_identity_snapshot'
 WHEN 'health' THEN p_parent='sensor_health'
 WHEN 'wifi' THEN p_parent='sensor_wifi_window'
 WHEN 'bluetooth_classic' THEN p_parent='sensor_bt_classic_window'
 WHEN 'bluetooth_le' THEN p_parent='sensor_ble_window'
 ELSE false END) THEN RAISE EXCEPTION 'invalid retained destination classification'; END IF;
 SELECT first_day INTO STRICT floor_day FROM pathfinder_c_retained.creation_floor WHERE singleton;
 parent_oid:=to_regclass(format('pathfinder_c_retained.%I',p_parent));
 IF parent_oid IS NULL THEN RAISE EXCEPTION 'missing retained destination parent'; END IF;
 RETURN QUERY
 WITH days AS (SELECT DISTINCT d AS day FROM unnest(p_days) d),
 attached AS (
 SELECT l.relname::text AS name FROM pg_inherits i JOIN pg_class l ON l.oid=i.inhrelid
 WHERE i.inhparent=parent_oid AND NOT i.inhdetachpending
 AND l.relnamespace='pathfinder_c_retained'::regnamespace AND l.relkind='r'
 )
 SELECT d.day,CASE
 WHEN e.cohort_day IS NOT NULL AND a.name IS NOT NULL THEN 'conflict'
 WHEN e.cohort_day IS NOT NULL THEN 'expired'
 WHEN a.name IS NOT NULL THEN 'retained'
 WHEN d.day<floor_day THEN 'expired'
 ELSE 'missing' END
 FROM days d LEFT JOIN attached a ON a.name=p_parent||'_'||to_char(d.day,'YYYYMMDD')
 LEFT JOIN pathfinder_c_retained.expired_day e ON e.family=p_family AND e.cohort_day=d.day
 ORDER BY d.day;
END $classify$;
REVOKE ALL ON FUNCTION pathfinder_c_retained.classify_destination_days(text,text,date[]) FROM PUBLIC;

