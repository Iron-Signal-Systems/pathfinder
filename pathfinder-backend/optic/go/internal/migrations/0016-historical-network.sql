-- 0016: bounded historical network correlation over accepted receipt coverage.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 15 THEN RAISE EXCEPTION 'requires OPTIC revision 15'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before historical correlation migration'; END IF;
END
$guard$;
CREATE TABLE optic_correlation.historical_run(
 run_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 binding_id bigint NOT NULL REFERENCES optic_correlation.projection_binding,
 horizon_sequence bigint NOT NULL CHECK(horizon_sequence>=1),
 cutoff_ns bigint,
 completed_sequence bigint NOT NULL DEFAULT 0 CHECK(completed_sequence>=0 AND completed_sequence<=horizon_sequence),
 partial_records integer NOT NULL DEFAULT 0 CHECK(partial_records BETWEEN 0 AND 4095),
 examined_records bigint NOT NULL DEFAULT 0 CHECK(examined_records>=0),
 eligible_records bigint NOT NULL DEFAULT 0 CHECK(eligible_records BETWEEN 0 AND examined_records),
 inserted_matches bigint NOT NULL DEFAULT 0 CHECK(inserted_matches>=0),
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 completed_at timestamptz,
 CHECK(completed_at IS NULL OR (completed_sequence=horizon_sequence AND partial_records=0)),
 UNIQUE(run_id,binding_id)
);
CREATE UNIQUE INDEX historical_one_active ON optic_correlation.historical_run(binding_id) WHERE completed_at IS NULL;
CREATE TABLE optic_correlation.historical_run_work(
 run_id bigint NOT NULL,
 binding_id bigint NOT NULL,
 work_id bigint NOT NULL REFERENCES optic_correlation.work,
 PRIMARY KEY(run_id,work_id),
 UNIQUE(binding_id,work_id),
 FOREIGN KEY(run_id,binding_id) REFERENCES optic_correlation.historical_run(run_id,binding_id)
);
-- Work is not globally completed: assessment and other observable families
-- have independent obligations. This ledger proves network coverage only.
CREATE INDEX historical_snapshot_work ON optic_correlation.work(work_id) WHERE work_kind='SNAPSHOT_CHANGE';
CREATE FUNCTION optic_runtime.correlate_historical_network(p_authority text,p_scope text,p_epoch uuid,p_records integer,p_matches integer,p_work integer,p_days integer)
RETURNS TABLE(run_id bigint,sequence bigint,examined integer,eligible integer,matched bigint,inserted bigint,finished boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE b optic_correlation.projection_binding%ROWTYPE; j optic_correlation.historical_run%ROWTYPE;
 r optic_correlation.projection_receipt%ROWTYPE; ids bigint[]; n integer; lo bigint; hi bigint;
 actual bigint; selected_count bigint; hits bigint; added bigint; done boolean; cut bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_records IS NULL OR p_records NOT BETWEEN 1 AND 4096 OR p_matches IS NULL OR p_matches NOT BETWEEN 1 AND 1000000 OR p_work IS NULL OR p_work NOT BETWEEN 1 AND 4096 OR p_days IS NULL OR p_days NOT BETWEEN 0 AND 36500 THEN RAISE EXCEPTION 'invalid historical correlation bounds'; END IF;
 -- Serialize against intake and incremental checkpoint advancement. A
 -- stable accepted sequence horizon, not an allocated identity, bounds B.
 SELECT * INTO b FROM optic_correlation.projection_binding k WHERE k.authority=p_authority AND k.scope=p_scope AND k.epoch=p_epoch AND k.enabled FOR UPDATE;
 IF NOT FOUND OR b.last_sequence=0 THEN RETURN; END IF;
 SELECT * INTO j FROM optic_correlation.historical_run h WHERE h.binding_id=b.binding_id AND h.completed_at IS NULL FOR UPDATE;
 IF NOT FOUND THEN
  SELECT array_agg(q.work_id ORDER BY q.work_id) INTO ids FROM(
   SELECT w.work_id FROM optic_correlation.work w
   JOIN optic_lifecycle.snapshot_transition t ON t.transition_id=w.snapshot_transition_id
   JOIN optic_intelligence.assertion_version v ON v.assertion_version_id=w.assertion_version_id
   JOIN optic_runtime.acquisition_approval ap ON ap.collection_id=v.collection_id AND ap.enabled
   WHERE w.work_kind='SNAPSHOT_CHANGE' AND t.transition_kind IN ('FIRST_LISTED','VERSION_CHANGED','RELISTED')
   AND (v.ip_address_id IS NOT NULL OR v.network_range_id IS NOT NULL)
   AND optic_runtime.bound_provider(ap.collection_id,ap.policy_id,ap.config_sha256,ap.policy_ref,ap.process_profile)
   AND NOT EXISTS(SELECT 1 FROM optic_correlation.historical_run_work rw WHERE rw.binding_id=b.binding_id AND rw.work_id=w.work_id)
   ORDER BY w.work_id LIMIT p_work
  ) q;
  IF ids IS NULL THEN RETURN; END IF;
  cut:=CASE WHEN p_days=0 THEN NULL ELSE (extract(epoch FROM statement_timestamp()-make_interval(days=>p_days))*1000000000)::bigint END;
  INSERT INTO optic_correlation.historical_run(binding_id,horizon_sequence,cutoff_ns)
  VALUES(b.binding_id,b.last_sequence,cut) RETURNING * INTO j;
  INSERT INTO optic_correlation.historical_run_work(run_id,binding_id,work_id)
  SELECT j.run_id,b.binding_id,x FROM unnest(ids) x;
 END IF;
 -- Never extend a run's target horizon or change its original lookback
 -- on restart. New work and observations are handled by later runs / A.
 IF j.horizon_sequence>b.last_sequence OR j.completed_sequence>=j.horizon_sequence THEN RAISE EXCEPTION 'historical coverage horizon conflict'; END IF;
 -- Revoked provider authority pauses this run instead of silently consuming
 -- work or continuing under a no-longer-approved policy.
 IF EXISTS(SELECT 1 FROM optic_correlation.historical_run_work rw
 JOIN optic_correlation.work w USING(work_id)
 JOIN optic_intelligence.assertion_version v ON v.assertion_version_id=w.assertion_version_id
 LEFT JOIN optic_runtime.acquisition_approval ap ON ap.collection_id=v.collection_id
 WHERE rw.run_id=j.run_id AND NOT coalesce(ap.enabled AND optic_runtime.bound_provider(ap.collection_id,ap.policy_id,ap.config_sha256,ap.policy_ref,ap.process_profile),false)) THEN
  RAISE EXCEPTION 'historical run provider authorization changed';
 END IF;
 SELECT * INTO STRICT r FROM optic_correlation.projection_receipt k WHERE k.binding_id=b.binding_id AND k.sequence=j.completed_sequence+1;
 IF j.partial_records>=r.record_count THEN RAISE EXCEPTION 'invalid historical partial checkpoint'; END IF;
 n:=least(p_records,r.record_count-j.partial_records);
 lo:=r.first_ordinal+j.partial_records; hi:=lo+(n-1);
 SELECT count(*),count(*) FILTER(WHERE j.cutoff_ns IS NULL OR o.observed_ns>=j.cutoff_ns) INTO actual,selected_count
 FROM optic_correlation.projected_observation o WHERE o.binding_id=b.binding_id AND o.sequence=r.sequence AND o.ordinal BETWEEN lo AND hi;
 IF actual<>n THEN RAISE EXCEPTION 'historical observation coverage incomplete'; END IF;
 WITH versions AS MATERIALIZED(
  SELECT DISTINCT w.assertion_version_id FROM optic_correlation.historical_run_work rw JOIN optic_correlation.work w USING(work_id) WHERE rw.run_id=j.run_id
 ), observations AS MATERIALIZED(
  SELECT o.projection_id,o.source_ip,o.destination_ip FROM optic_correlation.projected_observation o
  WHERE o.binding_id=b.binding_id AND o.sequence=r.sequence AND o.ordinal BETWEEN lo AND hi AND (j.cutoff_ns IS NULL OR o.observed_ns>=j.cutoff_ns)
 ), fields AS MATERIALIZED(
  SELECT o.projection_id,'SOURCE_IP'::text AS field,o.source_ip AS address FROM observations o WHERE o.source_ip IS NOT NULL
  UNION ALL SELECT o.projection_id,'DESTINATION_IP',o.destination_ip FROM observations o WHERE o.destination_ip IS NOT NULL
 ), addresses AS MATERIALIZED(SELECT DISTINCT address FROM fields),
 candidates AS MATERIALIZED(
  SELECT a.address,v.assertion_version_id,v.rule_profile FROM addresses a
  CROSS JOIN LATERAL optic_correlation.network_candidates(a.address) v JOIN versions x USING(assertion_version_id)
 ), bounded AS MATERIALIZED(
  SELECT f.projection_id,v.assertion_version_id,f.field,v.rule_profile FROM fields f JOIN candidates v USING(address) LIMIT p_matches+1
 ), tally AS MATERIALIZED(SELECT count(*) AS total FROM bounded),
 written AS(
  INSERT INTO optic_correlation.network_match(projection_id,assertion_version_id,observed_field,rule_profile)
  SELECT x.projection_id,x.assertion_version_id,x.field,x.rule_profile FROM bounded x CROSS JOIN tally t WHERE t.total<=p_matches
  ON CONFLICT DO NOTHING RETURNING 1
 )
 SELECT t.total,(SELECT count(*) FROM written) INTO hits,added FROM tally t;
 IF hits>p_matches THEN RAISE EXCEPTION 'historical match budget exceeded; reduce window or increase match limit'; END IF;
 done:=j.partial_records+n=r.record_count AND r.sequence=j.horizon_sequence;
 UPDATE optic_correlation.historical_run k SET
 completed_sequence=CASE WHEN j.partial_records+n=r.record_count THEN r.sequence ELSE j.completed_sequence END,
 partial_records=CASE WHEN j.partial_records+n=r.record_count THEN 0 ELSE j.partial_records+n END,
 examined_records=k.examined_records+n,eligible_records=k.eligible_records+selected_count,
 inserted_matches=k.inserted_matches+added,completed_at=CASE WHEN done THEN clock_timestamp() ELSE NULL END
 WHERE k.run_id=j.run_id;
 RETURN QUERY SELECT j.run_id,r.sequence,n,selected_count::integer,hits,added,done;
END
$fn$;
REVOKE ALL ON TABLE optic_correlation.historical_run,optic_correlation.historical_run_work FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.correlate_historical_network(text,text,uuid,integer,integer,integer,integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(16);
COMMIT;
