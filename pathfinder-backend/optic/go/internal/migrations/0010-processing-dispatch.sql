-- 0010: durable, bounded processing dispatch and retry admission.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 9 THEN RAISE EXCEPTION 'requires OPTIC revision 9'; END IF;
END
$guard$;
CREATE TABLE optic_runtime.processing_dispatch (
 token bytea PRIMARY KEY CHECK(octet_length(token)=16),
 job_id bigint NOT NULL REFERENCES optic_runtime.processing_job,
 attempt_no integer NOT NULL CHECK(attempt_no BETWEEN 1 AND 16),
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 lease_until timestamptz NOT NULL,
 retry_at timestamptz NOT NULL,
 terminal text CHECK(terminal IN ('PROCESSING_ACCEPTED','PROCESSING_RETRY','INTERRUPTED')),
 finished_at timestamptz,
 UNIQUE(job_id,attempt_no),
 CHECK(lease_until>started_at AND retry_at>=lease_until),
 CHECK((terminal IS NULL)=(finished_at IS NULL))
);
CREATE UNIQUE INDEX processing_dispatch_active ON optic_runtime.processing_dispatch(job_id) WHERE terminal IS NULL;
CREATE FUNCTION optic_runtime.claim_processing(p_token bytea,p_profiles text[],p_lease integer,p_retry integer,p_max integer)
RETURNS TABLE(job_id bigint,retrieval_id bigint,collection_id bigint,artifact_id bigint,artifact_sha256 bytea,original_bytes bigint,stored_bytes bigint,parser_profile text,sealed boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE v_job bigint;v_attempt integer;v_now timestamptz:=clock_timestamp();
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_token IS NULL OR octet_length(p_token)<>16 OR p_token=decode(repeat('00',16),'hex')
 OR p_profiles IS NULL OR cardinality(p_profiles) NOT BETWEEN 1 AND 128
 OR p_lease IS NULL OR p_lease NOT BETWEEN 61 AND 3720 OR p_retry IS NULL OR p_retry NOT BETWEEN 60 AND 86400 OR p_max IS NULL OR p_max NOT BETWEEN 1 AND 16 THEN RAISE EXCEPTION 'invalid processing admission'; END IF;
 -- Job row lock is the dispatch serialization point, independent of retrieval
 -- scheduling. Only a currently authorized processing profile may run.
 SELECT j.job_id,coalesce(d.attempt_no,0)+1 INTO v_job,v_attempt
 FROM optic_runtime.processing_job j
 JOIN optic_source.retrieval r ON r.retrieval_id=j.retrieval_id AND r.collection_id=j.collection_id
 JOIN optic_runtime.acquisition_approval a ON a.collection_id=j.collection_id AND a.policy_id=r.policy_id AND a.process_profile=j.process_profile
 JOIN optic_source.collection_policy cp ON cp.policy_id=r.policy_id AND cp.collection_id=r.collection_id
 LEFT JOIN LATERAL (SELECT x.attempt_no,x.retry_at,x.terminal FROM optic_runtime.processing_dispatch x WHERE x.job_id=j.job_id ORDER BY x.attempt_no DESC LIMIT 1) d ON true
 WHERE j.process_profile=ANY(p_profiles) AND a.enabled AND cp.commercial_use='ALLOWED'
 AND r.outcome IN ('ACQUIRED','UNCHANGED') AND r.artifact_id IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.processing_acceptance x WHERE x.job_id=j.job_id)
 AND coalesce(d.attempt_no,0)<p_max AND (d.retry_at IS NULL OR d.retry_at<=v_now)
 ORDER BY j.created_at,j.job_id LIMIT 1 FOR UPDATE OF j SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 UPDATE optic_runtime.processing_dispatch x SET terminal='INTERRUPTED',finished_at=v_now WHERE x.job_id=v_job AND x.terminal IS NULL AND x.lease_until<=v_now;
 INSERT INTO optic_runtime.processing_dispatch(token,job_id,attempt_no,started_at,lease_until,retry_at)
 VALUES(p_token,v_job,v_attempt,v_now,v_now+make_interval(secs=>p_lease),v_now+make_interval(secs=>p_lease+p_retry));
 RETURN QUERY SELECT j.job_id,j.retrieval_id,j.collection_id,a.artifact_id,a.sha256,a.original_bytes,a.stored_bytes,j.process_profile,
 EXISTS(SELECT 1 FROM optic_runtime.processing_stage_seal s WHERE s.job_id=j.job_id)
 FROM optic_runtime.processing_job j JOIN optic_source.retrieval r ON r.retrieval_id=j.retrieval_id
 JOIN optic_source.artifact a ON a.artifact_id=r.artifact_id WHERE j.job_id=v_job;
END
$fn$;
-- Exact token check prevents a stale dispatcher from starting publication.
CREATE FUNCTION optic_runtime.accept_dispatched_job(p_job bigint,p_token bytea,p_records integer,p_bytes bigint)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
BEGIN
 PERFORM 1 FROM optic_runtime.processing_job WHERE job_id=p_job FOR UPDATE;
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch d WHERE d.job_id=p_job AND d.token=p_token AND d.terminal IS NULL AND d.lease_until>clock_timestamp()) THEN RAISE EXCEPTION 'processing lease unavailable'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.processing_job j JOIN optic_source.retrieval r ON r.retrieval_id=j.retrieval_id JOIN optic_runtime.acquisition_approval a ON a.collection_id=j.collection_id AND a.policy_id=r.policy_id AND a.process_profile=j.process_profile JOIN optic_source.collection_policy cp ON cp.policy_id=r.policy_id AND cp.collection_id=r.collection_id WHERE j.job_id=p_job AND a.enabled AND cp.commercial_use='ALLOWED') THEN RAISE EXCEPTION 'processing approval unavailable'; END IF;
 RETURN optic_runtime.accept_processing_job(p_job,p_records,p_bytes);
END
$fn$;
CREATE FUNCTION optic_runtime.finish_processing_dispatch(p_job bigint,p_token bytea,p_state text)
RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE v optic_runtime.processing_dispatch%ROWTYPE;v_state text;
BEGIN
 IF p_state IS NULL OR p_state NOT IN ('PROCESSING_ACCEPTED','PROCESSING_RETRY') THEN RAISE EXCEPTION 'invalid dispatch outcome'; END IF;
 PERFORM 1 FROM optic_runtime.processing_job WHERE job_id=p_job FOR UPDATE;
 SELECT * INTO STRICT v FROM optic_runtime.processing_dispatch WHERE job_id=p_job AND token=p_token FOR UPDATE;
 IF v.terminal IS NOT NULL THEN
  IF v.terminal='PROCESSING_ACCEPTED' OR v.terminal=p_state THEN RETURN v.terminal; END IF;
  RAISE EXCEPTION 'conflicting dispatch terminal';
 END IF;
 -- Resolve a lost publication acknowledgement against durable acceptance.
 IF EXISTS(SELECT 1 FROM optic_runtime.processing_acceptance WHERE job_id=p_job) THEN v_state:='PROCESSING_ACCEPTED';
 ELSIF p_state='PROCESSING_ACCEPTED' THEN RAISE EXCEPTION 'acceptance not proven';
 ELSE v_state:='PROCESSING_RETRY'; END IF;
 UPDATE optic_runtime.processing_dispatch SET terminal=v_state,finished_at=clock_timestamp() WHERE token=p_token;
 RETURN v_state;
END
$fn$;
REVOKE ALL ON TABLE optic_runtime.processing_dispatch FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.claim_processing(bytea,text[],integer,integer,integer),optic_runtime.accept_dispatched_job(bigint,bytea,integer,bigint),optic_runtime.finish_processing_dispatch(bigint,bytea,text) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(10);
COMMIT;
