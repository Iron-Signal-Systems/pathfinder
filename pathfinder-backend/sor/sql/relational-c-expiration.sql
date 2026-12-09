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
-- New originals touching expired days fail closed. Exact previously
-- completed originals may reconcile their durable completion without
-- rewriting evidence. The shared C maintenance fence protects this check.
CREATE FUNCTION pathfinder_c_retained.check_original_day(p_batch uuid,p_pin text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $check$
DECLARE b pathfinder.sensor_batch%ROWTYPE;
BEGIN
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 IF EXISTS(SELECT 1 FROM pathfinder_c_retained.batch_completion c WHERE c.batch_id=p_batch AND c.receipt_proof=p_pin AND c.contract_sha256=pathfinder_c_retained.retained_contract() AND c.source_records=b.record_count) THEN RETURN; END IF;
 IF b.first_observed_at IS NULL OR b.last_observed_at IS NULL OR NOT isfinite(b.first_observed_at) OR NOT isfinite(b.last_observed_at) OR b.first_observed_at>b.last_observed_at THEN RAISE EXCEPTION 'invalid C original bounds'; END IF;
 -- A microsecond conservative margin handles nanosecond timestamps
 -- rounded in PostgreSQL metadata near the UTC boundary.
 IF EXISTS(SELECT 1 FROM pathfinder_c_retained.expired_day e WHERE e.family=b.stream
 AND e.cohort_day BETWEEN ((b.first_observed_at-interval '1 microsecond') AT TIME ZONE 'UTC')::date AND (b.last_observed_at AT TIME ZONE 'UTC')::date)
 THEN RAISE EXCEPTION 'C original intersects expired cohort; explicit late disposition required'; END IF;
END $check$;
REVOKE ALL ON FUNCTION pathfinder_c_retained.check_original_day(uuid,text) FROM PUBLIC;
