-- 0018: bounded, deterministic evidence assessment. No threat score inferred.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 17 THEN RAISE EXCEPTION 'requires OPTIC revision 17'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before assessment migration'; END IF;
END
$guard$;
CREATE SCHEMA optic_assessment;
REVOKE ALL ON SCHEMA optic_assessment FROM PUBLIC;
-- Work references the exact A/B shared identity. Statement-level trigger
-- queues newly inserted matches once, even when an engine replays history.
CREATE TABLE optic_assessment.pending(
 projection_id bigint NOT NULL,
 assertion_version_id bigint NOT NULL,
 observed_field text NOT NULL,
 rule_profile text NOT NULL,
 PRIMARY KEY(projection_id,assertion_version_id,observed_field,rule_profile),
 FOREIGN KEY(projection_id,assertion_version_id,observed_field,rule_profile)
 REFERENCES optic_correlation.network_match
);
CREATE TABLE optic_assessment.evidence(
 projection_id bigint NOT NULL,
 assertion_version_id bigint NOT NULL,
 observed_field text NOT NULL,
 rule_profile text NOT NULL,
 assessment_profile text NOT NULL CHECK(assessment_profile='optic-evidence-v1'),
 assessed_at timestamptz NOT NULL,
 authorized boolean NOT NULL,
 membership text NOT NULL CHECK(membership IN ('LISTED','NOT_LISTED','SUPERSEDED','UNVERIFIED')),
 membership_job_id bigint REFERENCES optic_lifecycle.snapshot_receipt,
 retrieval_freshness text NOT NULL CHECK(retrieval_freshness IN ('FRESH','STALE','UNVERIFIED')),
 release_freshness text NOT NULL CHECK(release_freshness IN ('FRESH','STALE','UNVERIFIED')),
 validity_basis text NOT NULL CHECK(validity_basis IN ('PROVIDER','LOCAL_POLICY','UNKNOWN')),
 event_validity text NOT NULL CHECK(event_validity IN ('WITHIN_STATED_BOUNDS','OUTSIDE_STATED_BOUNDS','UNKNOWN')),
 disposition text NOT NULL CHECK(disposition IN ('AUTHORITY_UNVERIFIED','OUTSIDE_STATED_VALIDITY','MEMBERSHIP_NOT_CURRENT','SOURCE_FRESHNESS_UNVERIFIED','SOURCE_STALE','CURRENT_LIST_MATCH')),
 -- Listing at event time, independent corroboration, reliability,
 -- compromise and severity are not established by a candidate match.
 PRIMARY KEY(projection_id,assertion_version_id,observed_field,rule_profile),
 FOREIGN KEY(projection_id,assertion_version_id,observed_field,rule_profile)
 REFERENCES optic_correlation.network_match
);
CREATE FUNCTION optic_assessment.enqueue_matches()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 INSERT INTO optic_assessment.pending(projection_id,assertion_version_id,observed_field,rule_profile)
 SELECT projection_id,assertion_version_id,observed_field,rule_profile FROM new_matches ON CONFLICT DO NOTHING;
 RETURN NULL;
END
$fn$;
LOCK TABLE optic_correlation.network_match IN SHARE ROW EXCLUSIVE MODE;
CREATE TRIGGER enqueue_assessment AFTER INSERT ON optic_correlation.network_match
 REFERENCING NEW TABLE AS new_matches FOR EACH STATEMENT EXECUTE FUNCTION optic_assessment.enqueue_matches();
INSERT INTO optic_assessment.pending SELECT projection_id,assertion_version_id,observed_field,rule_profile FROM optic_correlation.network_match;
CREATE INDEX assessment_evidence_version ON optic_assessment.evidence(assertion_version_id,projection_id);
CREATE FUNCTION optic_runtime.assess_next_evidence(p_authority text,p_scope text,p_epoch uuid,p_limit integer)
RETURNS TABLE(assessed bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE b bigint; n bigint; removed bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 THEN RAISE EXCEPTION 'invalid evidence assessment bounds'; END IF;
 SELECT k.binding_id INTO b FROM optic_correlation.projection_binding k WHERE k.authority=p_authority AND k.scope=p_scope AND k.epoch=p_epoch AND k.enabled FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
 WITH todo AS MATERIALIZED(
  SELECT q.* FROM optic_assessment.pending q
  JOIN optic_correlation.projected_observation o ON o.projection_id=q.projection_id
  WHERE o.binding_id=b ORDER BY q.projection_id,q.assertion_version_id,q.observed_field,q.rule_profile
  LIMIT p_limit FOR UPDATE OF q SKIP LOCKED
 ), facts AS MATERIALIZED(
  SELECT q.*,coalesce(ap.enabled AND optic_runtime.bound_provider(ap.collection_id,ap.policy_id,ap.config_sha256,ap.policy_ref,ap.process_profile),false) AS authorized,
   CASE WHEN m.assertion_id IS NULL THEN 'UNVERIFIED' WHEN m.assertion_version_id<>v.assertion_version_id THEN 'SUPERSEDED' WHEN m.listed THEN 'LISTED' ELSE 'NOT_LISTED' END AS membership,
   m.evaluated_job AS membership_job_id,
   CASE WHEN snap.retrieved_at IS NULL OR pb.retrieval_max_age_seconds IS NULL OR snap.retrieved_at>statement_timestamp() THEN 'UNVERIFIED'
    WHEN snap.retrieved_at<statement_timestamp()-make_interval(secs=>pb.retrieval_max_age_seconds) THEN 'STALE' ELSE 'FRESH' END AS retrieval_freshness,
   CASE WHEN snap.released_at IS NULL OR pb.release_max_age_seconds IS NULL OR snap.released_at>snap.retrieved_at OR snap.released_at>statement_timestamp() THEN 'UNVERIFIED'
    WHEN snap.released_at<statement_timestamp()-make_interval(secs=>pb.release_max_age_seconds) THEN 'STALE' ELSE 'FRESH' END AS release_freshness,
   v.validity_basis,
   CASE WHEN v.validity_basis='UNKNOWN' THEN 'UNKNOWN'
    WHEN (v.valid_from IS NOT NULL AND o.observed_ns::numeric<extract(epoch FROM v.valid_from)*1000000000)
      OR (v.valid_until IS NOT NULL AND o.observed_ns::numeric>=extract(epoch FROM v.valid_until)*1000000000) THEN 'OUTSIDE_STATED_BOUNDS'
    ELSE 'WITHIN_STATED_BOUNDS' END AS event_validity
  FROM todo q JOIN optic_correlation.projected_observation o USING(projection_id)
  JOIN optic_intelligence.assertion_version v USING(assertion_version_id)
  LEFT JOIN optic_lifecycle.snapshot_member m ON m.assertion_id=v.assertion_id
  LEFT JOIN optic_lifecycle.snapshot_receipt snap ON snap.job_id=m.evaluated_job
  LEFT JOIN optic_runtime.acquisition_approval ap ON ap.collection_id=v.collection_id
  LEFT JOIN optic_runtime.provider_binding pb ON pb.collection_id=ap.collection_id AND pb.policy_id=ap.policy_id AND pb.config_sha256=ap.config_sha256
 ), written AS(
  INSERT INTO optic_assessment.evidence(projection_id,assertion_version_id,observed_field,rule_profile,assessment_profile,assessed_at,authorized,membership,membership_job_id,retrieval_freshness,release_freshness,validity_basis,event_validity,disposition)
  SELECT f.projection_id,f.assertion_version_id,f.observed_field,f.rule_profile,'optic-evidence-v1',statement_timestamp(),f.authorized,f.membership,f.membership_job_id,f.retrieval_freshness,f.release_freshness,f.validity_basis,f.event_validity,
   CASE WHEN NOT f.authorized THEN 'AUTHORITY_UNVERIFIED'
    WHEN f.event_validity='OUTSIDE_STATED_BOUNDS' THEN 'OUTSIDE_STATED_VALIDITY'
    WHEN f.membership<>'LISTED' THEN 'MEMBERSHIP_NOT_CURRENT'
    WHEN f.retrieval_freshness='STALE' OR f.release_freshness='STALE' THEN 'SOURCE_STALE'
    WHEN f.retrieval_freshness<>'FRESH' OR f.release_freshness<>'FRESH' THEN 'SOURCE_FRESHNESS_UNVERIFIED'
    ELSE 'CURRENT_LIST_MATCH' END
  FROM facts f
  ON CONFLICT DO NOTHING
  RETURNING projection_id,assertion_version_id,observed_field,rule_profile
 ), retired AS(
  DELETE FROM optic_assessment.pending q USING written w
  WHERE ROW(q.projection_id,q.assertion_version_id,q.observed_field,q.rule_profile)=ROW(w.projection_id,w.assertion_version_id,w.observed_field,w.rule_profile)
  RETURNING 1
 )
 SELECT (SELECT count(*) FROM todo),(SELECT count(*) FROM retired) INTO n,removed;
 IF n<>removed THEN RAISE EXCEPTION 'assessment queue reconciliation mismatch'; END IF;
 IF n>0 THEN RETURN QUERY SELECT n; END IF;
END
$fn$;
REVOKE ALL ON TABLE optic_assessment.pending,optic_assessment.evidence FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_assessment.enqueue_matches(),optic_runtime.assess_next_evidence(text,text,uuid,integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(18);
COMMIT;
