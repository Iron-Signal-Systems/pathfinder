-- 0024: crash-recoverable provider artifact expiry and reacquisition.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 23 THEN RAISE EXCEPTION 'requires OPTIC revision 23'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before artifact retirement migration'; END IF;
END
$guard$;
ALTER TABLE optic_source.artifact ADD COLUMN retiring_at timestamptz,ADD COLUMN retired_at timestamptz,ADD COLUMN purged_at timestamptz,
 ADD CHECK(retired_at IS NULL OR (retiring_at IS NOT NULL AND retired_at>=retiring_at)),
 ADD CHECK(purged_at IS NULL OR (retired_at IS NOT NULL AND purged_at>=retired_at));
ALTER TABLE optic_source.artifact DROP CONSTRAINT artifact_sha256_key;
CREATE UNIQUE INDEX artifact_active_digest ON optic_source.artifact(sha256) WHERE retired_at IS NULL;
CREATE UNIQUE INDEX artifact_one_retirement ON optic_source.artifact((true)) WHERE retiring_at IS NOT NULL AND purged_at IS NULL;
-- Short transaction-level serialization of retirement admission and new
-- acquisition admission. Never hold this lock during network or file IO.
CREATE FUNCTION optic_runtime.claim_artifact_retirement(p_days integer)
RETURNS TABLE(artifact_id bigint,digest bytea,original_bytes bigint,stored_bytes bigint,state text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE a optic_source.artifact%ROWTYPE;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_days IS NULL OR p_days NOT BETWEEN 1 AND 36500 THEN RAISE EXCEPTION 'invalid artifact retention'; END IF;
 PERFORM pg_advisory_xact_lock(74715,24);
 SELECT * INTO a FROM optic_source.artifact x WHERE x.retiring_at IS NOT NULL AND x.purged_at IS NULL FOR UPDATE;
 IF NOT FOUND THEN
  IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL)
  OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RETURN; END IF;
  SELECT x.* INTO a FROM optic_source.artifact x
  WHERE x.retiring_at IS NULL AND x.preserved_at<statement_timestamp()-make_interval(days=>p_days)
  AND EXISTS(SELECT 1 FROM optic_source.retrieval r WHERE r.artifact_id=x.artifact_id)
  AND NOT EXISTS(SELECT 1 FROM optic_source.retrieval r WHERE r.artifact_id=x.artifact_id AND (
   r.completed_at>=statement_timestamp()-make_interval(days=>p_days)
   OR EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_block sb WHERE sb.collection_id=r.collection_id)
   OR NOT EXISTS(SELECT 1 FROM optic_runtime.processing_job pj WHERE pj.retrieval_id=r.retrieval_id)
   OR EXISTS(SELECT 1 FROM optic_runtime.processing_job pj WHERE pj.retrieval_id=r.retrieval_id AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt snap WHERE snap.job_id=pj.job_id))
  ))
  ORDER BY x.preserved_at,x.artifact_id LIMIT 1 FOR UPDATE OF x;
  IF NOT FOUND THEN RETURN; END IF;
  UPDATE optic_source.artifact x SET retiring_at=clock_timestamp() WHERE x.artifact_id=a.artifact_id;
 END IF;
 RETURN QUERY SELECT a.artifact_id,a.sha256,a.original_bytes,a.stored_bytes,CASE WHEN a.retired_at IS NULL THEN 'MOVE' ELSE 'PURGE' END;
END
$fn$;
CREATE FUNCTION optic_runtime.advance_artifact_retirement(p_artifact bigint,p_digest bytea,p_state text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE a optic_source.artifact%ROWTYPE;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_artifact IS NULL OR p_artifact<1 OR p_digest IS NULL OR octet_length(p_digest)<>32 OR p_state IS NULL OR p_state NOT IN ('MOVED','PURGED') THEN RAISE EXCEPTION 'invalid artifact retirement receipt'; END IF;
 PERFORM pg_advisory_xact_lock(74715,24);
 SELECT * INTO STRICT a FROM optic_source.artifact WHERE artifact_id=p_artifact FOR UPDATE;
 IF a.sha256<>p_digest OR a.retiring_at IS NULL THEN RAISE EXCEPTION 'artifact retirement identity mismatch'; END IF;
 IF p_state='MOVED' THEN
  IF a.retired_at IS NULL THEN UPDATE optic_source.artifact SET retired_at=clock_timestamp() WHERE artifact_id=p_artifact; END IF;
 ELSE
  IF a.retired_at IS NULL THEN RAISE EXCEPTION 'artifact not moved'; END IF;
  IF a.purged_at IS NULL THEN UPDATE optic_source.artifact SET purged_at=clock_timestamp() WHERE artifact_id=p_artifact; END IF;
 END IF;
 RETURN true;
END
$fn$;
CREATE VIEW optic_source.artifact_availability AS
 SELECT artifact_id,sha256,original_bytes,stored_bytes,preserved_at,retiring_at,retired_at,purged_at,
 CASE WHEN purged_at IS NOT NULL THEN 'EXPIRED' WHEN retiring_at IS NOT NULL THEN 'RETIRING' ELSE 'AVAILABLE' END AS availability
 FROM optic_source.artifact;
CREATE OR REPLACE FUNCTION optic_runtime.begin_acquisition(
 p_id bytea, p_provider text, p_collection text, p_adapter text,
 p_policy_ref text, p_config bytea, p_started timestamptz,
 p_interval integer, p_retry integer
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $fn$
DECLARE
 v_collection bigint;
 v_schedule optic_runtime.acquisition_schedule%ROWTYPE;
 v_approval optic_runtime.acquisition_approval%ROWTYPE;
BEGIN
 IF current_database() <> 'pathfinder_optic' OR p_id IS NULL OR
    octet_length(p_id) <> 16 OR p_config IS NULL OR octet_length(p_config) <> 32 OR
    p_started IS NULL OR p_started > clock_timestamp() + interval '5 seconds' OR
    p_interval IS NULL OR p_interval NOT BETWEEN 60 AND 2592000 OR
    p_retry IS NULL OR p_retry NOT BETWEEN 1 AND p_interval THEN
  RAISE EXCEPTION 'invalid acquisition begin parameters';
 END IF;
 PERFORM pg_advisory_xact_lock(74715,24);
 IF EXISTS(SELECT 1 FROM optic_source.artifact WHERE retiring_at IS NOT NULL AND purged_at IS NULL) THEN RETURN false; END IF;
 SELECT c.collection_id INTO STRICT v_collection
 FROM optic_source.collection c JOIN optic_source.provider p USING(provider_id)
 WHERE p.provider_key = p_provider AND c.collection_key = p_collection
 AND c.adapter_key = p_adapter;
 SELECT * INTO STRICT v_schedule FROM optic_runtime.acquisition_schedule
 WHERE collection_id = v_collection FOR UPDATE;
 -- Never return permission to fetch twice for an existing attempt.
 IF EXISTS (SELECT 1 FROM optic_runtime.acquisition_attempt WHERE attempt_id = p_id) THEN
  RETURN false;
 END IF;
 IF v_schedule.active_attempt_id IS NOT NULL OR v_schedule.next_due_at > clock_timestamp() THEN
  RETURN false;
 END IF;
 SELECT a.* INTO STRICT v_approval FROM optic_runtime.acquisition_approval a
 JOIN optic_source.collection_policy p ON p.policy_id = a.policy_id AND p.collection_id = a.collection_id
 WHERE a.collection_id = v_collection AND a.enabled AND p.commercial_use = 'ALLOWED'
 AND a.policy_ref = p_policy_ref AND a.config_sha256 = p_config
 FOR SHARE OF a;
 INSERT INTO optic_runtime.acquisition_attempt(attempt_id,collection_id,policy_id,started_at,
  config_sha256,schedule_seconds,retry_seconds,process_profile)
 VALUES(p_id,v_collection,v_approval.policy_id,p_started,p_config,p_interval,p_retry,v_approval.process_profile);
 UPDATE optic_runtime.acquisition_schedule SET active_attempt_id = p_id
 WHERE collection_id = v_collection;
 RETURN true;
END
$fn$;

CREATE OR REPLACE FUNCTION optic_runtime.finish_acquisition(
 p_id bytea, p_config bytea, p_started timestamptz, p_completed timestamptz,
 p_digest bytea, p_original bigint, p_stored bigint, p_failure text
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $fn$
DECLARE
 v_attempt optic_runtime.acquisition_attempt%ROWTYPE;
 v_schedule optic_runtime.acquisition_schedule%ROWTYPE;
 v_terminal optic_runtime.acquisition_terminal%ROWTYPE;
 v_retrieval optic_source.retrieval%ROWTYPE;
 v_artifact optic_source.artifact%ROWTYPE;
 v_artifact_id bigint;
 v_retrieval_id bigint;
 v_job_id bigint;
 v_due timestamptz;
 v_success boolean := p_failure IS NULL;
BEGIN
 IF current_database() <> 'pathfinder_optic' OR p_id IS NULL OR octet_length(p_id)<>16
 OR p_config IS NULL OR octet_length(p_config)<>32 OR p_started IS NULL OR p_completed IS NULL
 OR p_completed < p_started OR p_completed > clock_timestamp() + interval '5 seconds' THEN
  RAISE EXCEPTION 'invalid acquisition finish parameters';
 END IF;
 IF v_success THEN
  IF p_digest IS NULL OR octet_length(p_digest)<>32 OR p_original IS NULL OR
     p_original NOT BETWEEN 0 AND 1073741824 OR p_stored IS NULL OR
     p_stored NOT BETWEEN 1 AND 2147483648 THEN
   RAISE EXCEPTION 'invalid custody receipt';
  END IF;
 ELSE
  IF p_digest IS NOT NULL OR p_original IS NOT NULL OR p_stored IS NOT NULL OR
     p_failure NOT IN ('ACQUISITION_OR_CUSTODY_FAILED','INTERRUPTED_RECONCILED') THEN
   RAISE EXCEPTION 'invalid failure receipt';
  END IF;
 END IF;
 SELECT * INTO STRICT v_attempt FROM optic_runtime.acquisition_attempt WHERE attempt_id=p_id;
 IF v_attempt.config_sha256 IS DISTINCT FROM p_config OR v_attempt.started_at IS DISTINCT FROM p_started
 OR v_attempt.process_profile IS NULL THEN RAISE EXCEPTION 'attempt identity mismatch'; END IF;
 SELECT * INTO STRICT v_schedule FROM optic_runtime.acquisition_schedule
 WHERE collection_id=v_attempt.collection_id FOR UPDATE;
 -- A replay is success only for exactly the previously committed receipt.
 SELECT * INTO v_terminal FROM optic_runtime.acquisition_terminal WHERE attempt_id=p_id;
 IF FOUND THEN
  SELECT * INTO STRICT v_retrieval FROM optic_source.retrieval WHERE retrieval_id=v_terminal.retrieval_id;
  IF v_retrieval.completed_at IS DISTINCT FROM p_completed OR v_retrieval.failure_class IS DISTINCT FROM p_failure
     OR (v_terminal.outcome='REGISTERED') IS DISTINCT FROM v_success THEN
   RAISE EXCEPTION 'terminal replay mismatch';
  END IF;
  IF v_success THEN
   SELECT * INTO STRICT v_artifact FROM optic_source.artifact WHERE artifact_id=v_retrieval.artifact_id;
   IF v_artifact.sha256 IS DISTINCT FROM p_digest OR v_artifact.original_bytes IS DISTINCT FROM p_original
      OR v_artifact.stored_bytes IS DISTINCT FROM p_stored OR v_retrieval.outcome<>'ACQUIRED'
      OR NOT EXISTS(SELECT 1 FROM optic_runtime.processing_job j WHERE j.job_id=v_terminal.job_id
       AND j.retrieval_id=v_retrieval.retrieval_id AND j.process_profile=v_attempt.process_profile) THEN
    RAISE EXCEPTION 'artifact replay mismatch';
   END IF;
  ELSIF v_retrieval.outcome<>'FAILED' OR v_retrieval.artifact_id IS NOT NULL THEN
   RAISE EXCEPTION 'failure replay mismatch';
  END IF;
  RETURN true;
 END IF;
 IF v_schedule.active_attempt_id IS DISTINCT FROM p_id THEN
  RAISE EXCEPTION 'attempt does not own collection slot';
 END IF;
 IF v_success THEN
  INSERT INTO optic_source.artifact(sha256,original_bytes,stored_bytes,compression)
  VALUES(p_digest,p_original,p_stored,'ZSTD') ON CONFLICT(sha256) WHERE retired_at IS NULL DO NOTHING;
  SELECT * INTO STRICT v_artifact FROM optic_source.artifact WHERE sha256=p_digest AND retired_at IS NULL;
  IF v_artifact.original_bytes<>p_original OR v_artifact.stored_bytes<>p_stored OR v_artifact.compression<>'ZSTD' THEN
   RAISE EXCEPTION 'existing artifact metadata mismatch';
  END IF;
  v_artifact_id:=v_artifact.artifact_id;
 END IF;
 INSERT INTO optic_source.retrieval(collection_id,policy_id,started_at,completed_at,outcome,artifact_id,failure_class)
 VALUES(v_attempt.collection_id,v_attempt.policy_id,p_started,p_completed,
 CASE WHEN v_success THEN 'ACQUIRED' ELSE 'FAILED' END,v_artifact_id,p_failure)
 RETURNING retrieval_id INTO v_retrieval_id;
 IF v_success THEN
  INSERT INTO optic_runtime.processing_job(retrieval_id,collection_id,process_profile)
  VALUES(v_retrieval_id,v_attempt.collection_id,v_attempt.process_profile) RETURNING job_id INTO v_job_id;
 END IF;
 v_due:=p_completed + make_interval(secs=>CASE WHEN v_success THEN v_attempt.schedule_seconds ELSE v_attempt.retry_seconds END);
 INSERT INTO optic_runtime.acquisition_terminal(attempt_id,collection_id,policy_id,retrieval_id,job_id,outcome,next_due_at)
 VALUES(p_id,v_attempt.collection_id,v_attempt.policy_id,v_retrieval_id,v_job_id,
 CASE WHEN v_success THEN 'REGISTERED' ELSE 'FAILED' END,v_due);
 UPDATE optic_runtime.acquisition_schedule SET active_attempt_id=NULL,last_terminal_id=p_id,next_due_at=v_due
 WHERE collection_id=v_attempt.collection_id;
 RETURN true;
END
$fn$;

REVOKE ALL ON TABLE optic_source.artifact_availability FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.claim_artifact_retirement(integer),optic_runtime.advance_artifact_retirement(bigint,bytea,text) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(24);
COMMIT;
