-- OPTIC 0005: acquisition journal transaction functions.
-- Apply only in dedicated OPTIC database. Provision a separate migration owner
-- and runtime identity; grant EXECUTE on these functions explicitly.
BEGIN;
DO $guard$
BEGIN
 IF current_database() <> 'pathfinder_optic' THEN
  RAISE EXCEPTION 'OPTIC migrations require dedicated pathfinder_optic database';
 END IF;
END
$guard$;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $revision$
BEGIN
 IF (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 4 THEN
  RAISE EXCEPTION 'OPTIC migration 0005 requires revision 4';
 END IF;
END
$revision$;

-- Only the configuration authority may modify these bindings. A config digest
-- identifies the exact collection JSON serialization under the Go profile.
-- A policy reference is not sufficient by itself to authorize network access.
CREATE TABLE optic_runtime.acquisition_approval (
 collection_id bigint PRIMARY KEY REFERENCES optic_source.collection,
 policy_id bigint NOT NULL,
 policy_ref text NOT NULL CHECK (octet_length(policy_ref) BETWEEN 1 AND 128),
 config_sha256 bytea NOT NULL CHECK (octet_length(config_sha256) = 32),
 process_profile text NOT NULL CHECK (octet_length(process_profile) BETWEEN 1 AND 128),
 enabled boolean NOT NULL DEFAULT false,
 FOREIGN KEY (policy_id, collection_id)
  REFERENCES optic_source.collection_policy (policy_id, collection_id)
);
ALTER TABLE optic_runtime.acquisition_attempt ADD COLUMN process_profile text;
-- Existing pre-0005 attempts have no sealed process profile; do not invent one.
-- They remain recoverable only through explicitly reviewed reconciliation.
ALTER TABLE optic_runtime.acquisition_attempt ADD CHECK
 (process_profile IS NULL OR octet_length(process_profile) BETWEEN 1 AND 128);

CREATE FUNCTION optic_runtime.begin_acquisition(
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

-- The runtime transport calls this immediately before the HTTP request.
-- A policy disabled after this check is an administrative race; the deployment
-- must quiesce active acquisitions before changing approved network policy.
CREATE FUNCTION optic_runtime.approve_acquisition(
 p_provider text, p_collection text, p_adapter text, p_policy_ref text, p_config bytea
) RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $fn$
 SELECT EXISTS (
  SELECT 1 FROM optic_source.provider p
  JOIN optic_source.collection c USING(provider_id)
  JOIN optic_runtime.acquisition_approval a USING(collection_id)
  JOIN optic_source.collection_policy cp ON cp.policy_id=a.policy_id AND cp.collection_id=a.collection_id
  WHERE p.provider_key=p_provider AND c.collection_key=p_collection
  AND c.adapter_key=p_adapter AND a.enabled AND cp.commercial_use='ALLOWED'
  AND a.policy_ref=p_policy_ref AND a.config_sha256=p_config
 );
$fn$;

CREATE FUNCTION optic_runtime.finish_acquisition(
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
  VALUES(p_digest,p_original,p_stored,'ZSTD') ON CONFLICT(sha256) DO NOTHING;
  SELECT * INTO STRICT v_artifact FROM optic_source.artifact WHERE sha256=p_digest;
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

REVOKE ALL ON TABLE optic_runtime.acquisition_approval FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.begin_acquisition(bytea,text,text,text,text,bytea,timestamptz,integer,integer),
 optic_runtime.approve_acquisition(text,text,text,text,bytea),
 optic_runtime.finish_acquisition(bytea,bytea,timestamptz,timestamptz,bytea,bigint,bigint,text) FROM PUBLIC;
-- Read-only recovery proof. Do not infer that an absent attempt is safe to
-- retry while another transaction may still be running.
CREATE FUNCTION optic_runtime.acquisition_state(p_id bytea)
RETURNS TABLE (state text, collection_id bigint, retrieval_id bigint, next_due_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $fn$
 SELECT CASE WHEN a.attempt_id IS NULL THEN 'ABSENT'
             WHEN t.attempt_id IS NOT NULL THEN t.outcome
             WHEN s.active_attempt_id=a.attempt_id THEN 'ACTIVE'
             ELSE 'INCONSISTENT' END,
        a.collection_id,t.retrieval_id,t.next_due_at
 FROM (SELECT p_id AS id) q
 LEFT JOIN optic_runtime.acquisition_attempt a ON a.attempt_id=q.id
 LEFT JOIN optic_runtime.acquisition_terminal t ON t.attempt_id=a.attempt_id
 LEFT JOIN optic_runtime.acquisition_schedule s ON s.collection_id=a.collection_id
 WHERE octet_length(p_id)=16;
$fn$;
REVOKE ALL ON FUNCTION optic_runtime.acquisition_state(bytea) FROM PUBLIC;

INSERT INTO optic_runtime.schema_revision(revision) VALUES(5);
COMMIT;
