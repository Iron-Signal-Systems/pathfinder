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

