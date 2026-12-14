-- Isolated C individual stream candidate. No duplicate retained evidence.
-- Identity and health children receive their parent's observation time
-- solely as a native partition/FK key. All source values stay exact.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 OR to_regnamespace('pathfinder_c_retained') IS NULL
 THEN RAISE EXCEPTION 'empty isolated C candidate required'; END IF;
END $guard$;
CREATE TABLE pathfinder_c_retained.sensor_conntrack_event (
 LIKE pathfinder_a_stage.sensor_conntrack_event INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observed_at,event_id),
 UNIQUE(observed_at,batch_id,record_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream) ON DELETE RESTRICT
) PARTITION BY RANGE(observed_at);
CREATE TABLE pathfinder_c_retained.sensor_identity_snapshot (
 LIKE pathfinder_a_stage.sensor_identity_snapshot INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observed_at,snapshot_id),
 UNIQUE(observed_at,batch_id,record_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream) ON DELETE RESTRICT
) PARTITION BY RANGE(observed_at);
CREATE TABLE pathfinder_c_retained.sensor_identity_endpoint (
 LIKE pathfinder_a_stage.sensor_identity_endpoint INCLUDING ALL EXCLUDING INDEXES,
 parent_observed_at timestamptz NOT NULL,
 PRIMARY KEY(parent_observed_at,snapshot_id,endpoint_ordinal),
 FOREIGN KEY(parent_observed_at,snapshot_id) REFERENCES pathfinder_c_retained.sensor_identity_snapshot(observed_at,snapshot_id) ON DELETE RESTRICT
) PARTITION BY RANGE(parent_observed_at);
CREATE TABLE pathfinder_c_retained.sensor_health (
 LIKE pathfinder_a_stage.sensor_health INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observed_at,health_id),
 UNIQUE(observed_at,batch_id,record_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream) ON DELETE RESTRICT
) PARTITION BY RANGE(observed_at);
CREATE TABLE pathfinder_c_retained.sensor_health_interface (
 LIKE pathfinder_a_stage.sensor_health_interface INCLUDING ALL EXCLUDING INDEXES,
 parent_observed_at timestamptz NOT NULL,
 PRIMARY KEY(parent_observed_at,health_id,interface_ordinal),
 FOREIGN KEY(parent_observed_at,health_id) REFERENCES pathfinder_c_retained.sensor_health(observed_at,health_id) ON DELETE RESTRICT
) PARTITION BY RANGE(parent_observed_at);
CREATE TABLE pathfinder_c_retained.sensor_health_storage (
 LIKE pathfinder_a_stage.sensor_health_storage INCLUDING ALL EXCLUDING INDEXES,
 parent_observed_at timestamptz NOT NULL,
 PRIMARY KEY(parent_observed_at,health_id,storage_kind),
 FOREIGN KEY(parent_observed_at,health_id) REFERENCES pathfinder_c_retained.sensor_health(observed_at,health_id) ON DELETE RESTRICT
) PARTITION BY RANGE(parent_observed_at);
CREATE TABLE pathfinder_c_retained.sensor_health_lifecycle (
 LIKE pathfinder_a_stage.sensor_health_lifecycle INCLUDING ALL EXCLUDING INDEXES,
 parent_observed_at timestamptz NOT NULL,
 PRIMARY KEY(parent_observed_at,health_id,lifecycle_ordinal),
 FOREIGN KEY(parent_observed_at,health_id) REFERENCES pathfinder_c_retained.sensor_health(observed_at,health_id) ON DELETE RESTRICT
) PARTITION BY RANGE(parent_observed_at);

-- Single terminal transaction for conntrack, identity and health. Caller
-- holds original and shared maintenance fence and exact B receipt pin.
CREATE FUNCTION pathfinder_c_retained.commit_individual(p_batch uuid,p_pin text)
RETURNS TABLE(summarized bigint,individual bigint,replay boolean,expired bigint)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $terminal$
DECLARE b pathfinder.sensor_batch%ROWTYPE; done pathfinder_c_retained.batch_completion%ROWTYPE;
 parent_name text; n bigint; source_count bigint; expired_count bigint; retained_count bigint;
 days date[]; counts bigint[]; keep_days date[]; missing_count bigint; conflict_count bigint;
BEGIN
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 parent_name:=CASE WHEN b.stream='conntrack' AND b.schema_version='1' THEN 'sensor_conntrack_event'
 WHEN b.stream='identity' AND b.schema_version='1' THEN 'sensor_identity_snapshot'
 WHEN b.stream='health' AND b.schema_version='2' THEN 'sensor_health' END;
 IF parent_name IS NULL OR p_pin IS NULL THEN RAISE EXCEPTION 'unmapped terminal individual family'; END IF;
 SELECT * INTO done FROM pathfinder_c_retained.batch_completion WHERE batch_id=p_batch;
 IF FOUND THEN
  IF done.receipt_proof IS DISTINCT FROM p_pin OR done.contract_sha256<>pathfinder_c_retained.retained_contract() OR done.source_records<>b.record_count OR done.summarized_records<>0
  THEN RAISE EXCEPTION 'terminal individual replay conflict'; END IF;
  RETURN QUERY SELECT done.summarized_records,done.individual_records,true,done.expired_records; RETURN;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion c WHERE c.batch_id=p_batch AND c.receipt_proof=p_pin AND c.source_records=b.record_count AND c.reclaimed_at IS NULL)
 THEN RAISE EXCEPTION 'terminal individual requires exact A completion and B receipt pin'; END IF;
 -- Aggregate typed parent rows once by their actual native destination
 -- key. No receipt-range expiration and no per-record catalog lookup.
 EXECUTE format('SELECT array_agg(d ORDER BY d),array_agg(n ORDER BY d),coalesce(sum(n),0)::bigint FROM (SELECT (observed_at AT TIME ZONE ''UTC'')::date d,count(*) n FROM pathfinder_a_stage.%I WHERE batch_id=$1 GROUP BY 1) x',parent_name)
 INTO days,counts,source_count USING p_batch;
 IF source_count<>b.record_count OR days IS NULL THEN RAISE EXCEPTION 'terminal individual source count mismatch'; END IF;
 SELECT coalesce(array_agg(x.cohort_day) FILTER(WHERE x.disposition='retained'),ARRAY[]::date[]),
 coalesce(sum(v.n) FILTER(WHERE x.disposition='retained'),0)::bigint,
 coalesce(sum(v.n) FILTER(WHERE x.disposition='expired'),0)::bigint,
 count(*) FILTER(WHERE x.disposition='missing'),
 count(*) FILTER(WHERE x.disposition NOT IN ('retained','expired','missing') OR x.disposition IS NULL)
 INTO keep_days,retained_count,expired_count,missing_count,conflict_count
 FROM unnest(days,counts) v(day,n)
 LEFT JOIN pathfinder_c_retained.classify_destination_days(b.stream,parent_name,days) x ON x.cohort_day=v.day;
 IF conflict_count<>0 THEN RAISE EXCEPTION 'C individual destination conflict'; END IF;
 IF missing_count<>0 THEN RAISE EXCEPTION USING ERRCODE='PFC02',MESSAGE='retained individual destination not provisioned'; END IF;
 IF retained_count<>source_count-expired_count THEN RAISE EXCEPTION 'terminal individual classification count mismatch'; END IF;
 CASE b.stream
 WHEN 'conntrack' THEN
  INSERT INTO pathfinder_c_retained.sensor_conntrack_event SELECT * FROM pathfinder_a_stage.sensor_conntrack_event WHERE batch_id=p_batch AND (observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
  GET DIAGNOSTICS n=ROW_COUNT;

 WHEN 'identity' THEN
  INSERT INTO pathfinder_c_retained.sensor_identity_snapshot SELECT * FROM pathfinder_a_stage.sensor_identity_snapshot WHERE batch_id=p_batch AND (observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
  GET DIAGNOSTICS n=ROW_COUNT;
  INSERT INTO pathfinder_c_retained.sensor_identity_endpoint SELECT d.*,p.observed_at FROM pathfinder_a_stage.sensor_identity_endpoint d JOIN pathfinder_a_stage.sensor_identity_snapshot p USING(snapshot_id) WHERE p.batch_id=p_batch AND (p.observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
 WHEN 'health' THEN
  INSERT INTO pathfinder_c_retained.sensor_health SELECT * FROM pathfinder_a_stage.sensor_health WHERE batch_id=p_batch AND (observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
  GET DIAGNOSTICS n=ROW_COUNT;
  INSERT INTO pathfinder_c_retained.sensor_health_interface SELECT d.*,p.observed_at FROM pathfinder_a_stage.sensor_health_interface d JOIN pathfinder_a_stage.sensor_health p USING(health_id) WHERE p.batch_id=p_batch AND (p.observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
  INSERT INTO pathfinder_c_retained.sensor_health_storage SELECT d.*,p.observed_at FROM pathfinder_a_stage.sensor_health_storage d JOIN pathfinder_a_stage.sensor_health p USING(health_id) WHERE p.batch_id=p_batch AND (p.observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
  INSERT INTO pathfinder_c_retained.sensor_health_lifecycle SELECT d.*,p.observed_at FROM pathfinder_a_stage.sensor_health_lifecycle d JOIN pathfinder_a_stage.sensor_health p USING(health_id) WHERE p.batch_id=p_batch AND (p.observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);

 ELSE RAISE EXCEPTION 'unsupported terminal individual stream';
 END CASE;
 IF n<>retained_count THEN RAISE EXCEPTION 'terminal individual inserted count mismatch'; END IF;
 INSERT INTO pathfinder_c_retained.batch_completion(batch_id,receipt_proof,contract_sha256,source_records,summarized_records,individual_records,expired_records)
 VALUES(p_batch,p_pin,pathfinder_c_retained.retained_contract(),source_count,0,n,expired_count);
 RETURN QUERY SELECT 0::bigint,n,false,expired_count;
END $terminal$;
REVOKE ALL ON FUNCTION pathfinder_c_retained.commit_individual(uuid,text) FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA pathfinder_c_retained FROM PUBLIC;
