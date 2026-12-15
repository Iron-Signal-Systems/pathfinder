-- 0020: current evidence context and audited investigation transitions.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 19 THEN RAISE EXCEPTION 'requires OPTIC revision 19'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before finding lifecycle migration'; END IF;
END
$guard$;
-- Current provider context is calculated once per assertion version in the
-- relational read path, never by rewriting the original evidence record.
-- A rejected snapshot does not invalidate a previous accepted snapshot,
-- but the blocked state is exposed separately for the investigator.
CREATE VIEW optic_assessment.current_assertion_context AS
 SELECT v.assertion_version_id,v.collection_id,
 coalesce(ap.enabled AND optic_runtime.bound_provider(ap.collection_id,ap.policy_id,ap.config_sha256,ap.policy_ref,ap.process_profile),false) AS authorized,
 CASE WHEN m.assertion_id IS NULL THEN 'UNVERIFIED' WHEN m.assertion_version_id<>v.assertion_version_id THEN 'SUPERSEDED' WHEN m.listed THEN 'LISTED' ELSE 'NOT_LISTED' END AS membership,
 m.evaluated_job AS membership_job_id,
 CASE WHEN snap.retrieved_at IS NULL OR pb.retrieval_max_age_seconds IS NULL OR snap.retrieved_at>statement_timestamp() THEN 'UNVERIFIED'
 WHEN snap.retrieved_at<statement_timestamp()-make_interval(secs=>pb.retrieval_max_age_seconds) THEN 'STALE' ELSE 'FRESH' END AS retrieval_freshness,
 CASE WHEN snap.released_at IS NULL OR pb.release_max_age_seconds IS NULL OR snap.released_at>snap.retrieved_at OR snap.released_at>statement_timestamp() THEN 'UNVERIFIED'
 WHEN snap.released_at<statement_timestamp()-make_interval(secs=>pb.release_max_age_seconds) THEN 'STALE' ELSE 'FRESH' END AS release_freshness,
 sb.job_id AS blocked_snapshot_job_id
 FROM optic_intelligence.assertion_version v
 LEFT JOIN optic_lifecycle.snapshot_member m ON m.assertion_id=v.assertion_id
 LEFT JOIN optic_lifecycle.snapshot_receipt snap ON snap.job_id=m.evaluated_job
 LEFT JOIN optic_lifecycle.snapshot_block sb ON sb.collection_id=v.collection_id
 LEFT JOIN optic_runtime.acquisition_approval ap ON ap.collection_id=v.collection_id
 LEFT JOIN optic_runtime.provider_binding pb ON pb.collection_id=ap.collection_id AND pb.policy_id=ap.policy_id AND pb.config_sha256=ap.config_sha256;
CREATE VIEW optic_assessment.current_evidence AS
 SELECT e.projection_id,e.assertion_version_id,e.observed_field,e.rule_profile,e.assessment_profile,
 e.assessed_at,e.disposition AS original_disposition,
 statement_timestamp() AS evaluated_at,c.authorized,c.membership,c.membership_job_id,c.retrieval_freshness,c.release_freshness,c.blocked_snapshot_job_id,
 e.validity_basis,e.event_validity,
 CASE WHEN NOT c.authorized THEN 'AUTHORITY_UNVERIFIED'
 WHEN e.event_validity='OUTSIDE_STATED_BOUNDS' THEN 'OUTSIDE_STATED_VALIDITY'
 WHEN c.membership<>'LISTED' THEN 'MEMBERSHIP_NOT_CURRENT'
 WHEN c.retrieval_freshness='STALE' OR c.release_freshness='STALE' THEN 'SOURCE_STALE'
 WHEN c.retrieval_freshness<>'FRESH' OR c.release_freshness<>'FRESH' THEN 'SOURCE_FRESHNESS_UNVERIFIED'
 ELSE 'CURRENT_LIST_MATCH' END AS current_disposition
 FROM optic_assessment.evidence e JOIN optic_assessment.current_assertion_context c USING(assertion_version_id);
-- Explicit analyst decisions remain independent of feed state. Identity is
-- authenticated by the database session, not an untrusted actor parameter.
ALTER TABLE optic_assessment.finding ADD COLUMN investigation_revision bigint NOT NULL DEFAULT 0 CHECK(investigation_revision>=0);
CREATE TABLE optic_assessment.finding_decision(
 finding_id bigint NOT NULL REFERENCES optic_assessment.finding,
 revision bigint NOT NULL CHECK(revision>0),
 request_id uuid NOT NULL UNIQUE,
 prior_status text NOT NULL CHECK(prior_status IN ('NEW','INVESTIGATING','RESOLVED','DISMISSED')),
 next_status text NOT NULL CHECK(next_status IN ('INVESTIGATING','RESOLVED','DISMISSED')),
 actor name NOT NULL,
 reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 2048 AND btrim(reason)<>''),
 decided_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 observation_count bigint NOT NULL CHECK(observation_count>0),
 evidence_count bigint NOT NULL CHECK(evidence_count>=observation_count),
 last_seen_ns bigint NOT NULL CHECK(last_seen_ns>0),
 PRIMARY KEY(finding_id,revision),
 CHECK(prior_status<>next_status)
);
CREATE FUNCTION optic_assessment.decide_finding(p_finding bigint,p_expected_revision bigint,p_request uuid,p_next text,p_reason text)
RETURNS bigint LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
DECLARE f optic_assessment.finding%ROWTYPE; old optic_assessment.finding_decision%ROWTYPE; next_rev bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_finding IS NULL OR p_finding<1 OR p_expected_revision IS NULL OR p_expected_revision<0 OR p_request IS NULL OR p_next IS NULL OR p_next NOT IN ('INVESTIGATING','RESOLVED','DISMISSED') OR p_reason IS NULL OR octet_length(p_reason) NOT BETWEEN 1 AND 2048 OR btrim(p_reason)='' THEN RAISE EXCEPTION 'invalid finding decision'; END IF;
 SELECT * INTO STRICT f FROM optic_assessment.finding WHERE finding_id=p_finding FOR UPDATE;
 SELECT * INTO old FROM optic_assessment.finding_decision WHERE request_id=p_request;
 IF FOUND THEN
  IF ROW(old.finding_id,old.revision-1,old.next_status,old.reason,old.actor) IS DISTINCT FROM ROW(p_finding,p_expected_revision,p_next,p_reason,session_user::name) THEN RAISE EXCEPTION 'conflicting finding decision replay'; END IF;
  RETURN old.revision;
 END IF;
 IF f.investigation_revision<>p_expected_revision THEN RAISE EXCEPTION 'stale investigation revision'; END IF;
 IF NOT ((f.investigation_status='NEW' AND p_next IN ('INVESTIGATING','DISMISSED'))
 OR (f.investigation_status='INVESTIGATING' AND p_next IN ('RESOLVED','DISMISSED'))
 OR (f.investigation_status IN ('RESOLVED','DISMISSED') AND p_next='INVESTIGATING')) THEN RAISE EXCEPTION 'invalid investigation transition'; END IF;
 next_rev:=f.investigation_revision+1;
 INSERT INTO optic_assessment.finding_decision(finding_id,revision,request_id,prior_status,next_status,actor,reason,observation_count,evidence_count,last_seen_ns)
 VALUES(p_finding,next_rev,p_request,f.investigation_status,p_next,session_user,p_reason,f.observation_count,f.evidence_count,f.last_seen_ns);
 UPDATE optic_assessment.finding SET investigation_status=p_next,investigation_revision=next_rev,updated_at=clock_timestamp() WHERE finding_id=p_finding;
 RETURN next_rev;
END
$fn$;
-- No automatic reopening from an old historical match or source change.
-- Show exact changes since closure; an authorized analyst may reopen.
CREATE VIEW optic_assessment.finding_investigation AS
 SELECT f.*,d.decided_at AS last_decision_at,d.actor AS last_decision_actor,
 CASE WHEN f.investigation_status IN ('RESOLVED','DISMISSED') AND d.revision IS NOT NULL THEN f.observation_count-d.observation_count ELSE NULL END AS observations_since_closure,
 CASE WHEN f.investigation_status IN ('RESOLVED','DISMISSED') AND d.revision IS NOT NULL THEN f.evidence_count-d.evidence_count ELSE NULL END AS evidence_since_closure,
 CASE WHEN f.investigation_status IN ('RESOLVED','DISMISSED') AND d.revision IS NOT NULL THEN f.last_seen_ns>d.last_seen_ns ELSE NULL END AS later_event_since_closure
 FROM optic_assessment.finding f LEFT JOIN optic_assessment.finding_decision d ON d.finding_id=f.finding_id AND d.revision=f.investigation_revision;
-- Owner-only diagnostic view. Consumers should restrict by finding_id and
-- page exact evidence, not repeatedly aggregate the entire retained store.
CREATE VIEW optic_assessment.finding_current_evidence AS
 SELECT l.finding_id,e.* FROM optic_assessment.finding_evidence l JOIN optic_assessment.current_evidence e
 USING(projection_id,assertion_version_id,observed_field,rule_profile);
REVOKE ALL ON TABLE optic_assessment.current_assertion_context,optic_assessment.current_evidence,optic_assessment.finding_decision,optic_assessment.finding_investigation,optic_assessment.finding_current_evidence FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_assessment.decide_finding(bigint,bigint,uuid,text,text) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(20);
COMMIT;
