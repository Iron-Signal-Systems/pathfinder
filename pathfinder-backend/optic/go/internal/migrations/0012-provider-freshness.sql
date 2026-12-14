-- 0012: persistent provider metadata and read-only freshness status.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 11 THEN RAISE EXCEPTION 'requires OPTIC revision 11'; END IF;
END
$guard$;
CREATE TABLE optic_runtime.provider_release_metadata(
 job_id bigint PRIMARY KEY REFERENCES optic_runtime.processing_stage_seal(job_id),
 metadata_kind text NOT NULL CHECK(metadata_kind IN ('RELEASE_TIME','COVERAGE_DATE')),
 source_record_count bigint NOT NULL CHECK(source_record_count BETWEEN 0 AND 1000000),
 released_at timestamptz,
 latest_coverage_date date,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK((metadata_kind='RELEASE_TIME' AND released_at IS NOT NULL AND latest_coverage_date IS NULL) OR
 (metadata_kind='COVERAGE_DATE' AND released_at IS NULL AND latest_coverage_date IS NOT NULL AND source_record_count>0))
);
-- Seal and metadata proof are one transaction, bound to a live dispatch lease.
CREATE FUNCTION optic_runtime.seal_provider_stage(p_job bigint,p_token bytea,p_batches bigint,p_records bigint,p_claims bigint,p_metadata bigint,p_bytes bigint,p_digest bytea,p_count bigint,p_release timestamptz,p_coverage date)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE k text;v optic_runtime.provider_release_metadata%ROWTYPE;
BEGIN
 PERFORM 1 FROM optic_runtime.processing_job WHERE job_id=p_job FOR UPDATE;
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch d WHERE d.job_id=p_job AND d.token=p_token AND d.terminal IS NULL AND d.lease_until>clock_timestamp()) THEN RAISE EXCEPTION 'metadata lease unavailable'; END IF;
 SELECT pc.metadata_kind INTO STRICT k FROM optic_runtime.processing_job j JOIN optic_source.provider_contract pc USING(collection_id)
 JOIN optic_runtime.acquisition_approval a USING(collection_id) JOIN optic_source.retrieval r ON r.retrieval_id=j.retrieval_id AND r.policy_id=a.policy_id
 WHERE j.job_id=p_job AND a.enabled AND a.process_profile=j.process_profile
 AND optic_runtime.bound_provider(a.collection_id,a.policy_id,a.config_sha256,a.policy_ref,a.process_profile);
 IF p_count IS DISTINCT FROM p_claims OR p_metadata IS DISTINCT FROM 1 OR k NOT IN ('RELEASE_TIME','COVERAGE_DATE')
 OR (k='RELEASE_TIME' AND (p_release IS NULL OR p_coverage IS NOT NULL))
 OR (k='COVERAGE_DATE' AND (p_release IS NOT NULL OR p_coverage IS NULL OR p_count=0)) THEN RAISE EXCEPTION 'invalid provider metadata proof'; END IF;
 IF NOT optic_runtime.seal_processing_stage(p_job,p_batches,p_records,p_claims,p_metadata,p_bytes,p_digest) THEN RETURN false; END IF;
 INSERT INTO optic_runtime.provider_release_metadata(job_id,metadata_kind,source_record_count,released_at,latest_coverage_date)
 VALUES(p_job,k,p_count,p_release,p_coverage) ON CONFLICT DO NOTHING;
 SELECT * INTO STRICT v FROM optic_runtime.provider_release_metadata WHERE job_id=p_job;
 IF ROW(v.metadata_kind,v.source_record_count,v.released_at,v.latest_coverage_date) IS DISTINCT FROM ROW(k,p_count,p_release,p_coverage) THEN RAISE EXCEPTION 'metadata replay mismatch'; END IF;
 RETURN true;
END
$fn$;
CREATE OR REPLACE FUNCTION optic_runtime.claim_processing(p_token bytea,p_profiles text[],p_lease integer,p_retry integer,p_max integer)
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
 AND optic_runtime.bound_provider(a.collection_id,a.policy_id,a.config_sha256,a.policy_ref,a.process_profile)
 AND r.outcome IN ('ACQUIRED','UNCHANGED') AND r.artifact_id IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.processing_acceptance x WHERE x.job_id=j.job_id)
 AND coalesce(d.attempt_no,0)<p_max AND (d.retry_at IS NULL OR d.retry_at<=v_now)
 ORDER BY j.created_at,j.job_id LIMIT 1 FOR UPDATE OF j SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 UPDATE optic_runtime.processing_dispatch x SET terminal='INTERRUPTED',finished_at=v_now WHERE x.job_id=v_job AND x.terminal IS NULL AND x.lease_until<=v_now;
 INSERT INTO optic_runtime.processing_dispatch(token,job_id,attempt_no,started_at,lease_until,retry_at)
 VALUES(p_token,v_job,v_attempt,v_now,v_now+make_interval(secs=>p_lease),v_now+make_interval(secs=>p_lease+p_retry));
 RETURN QUERY SELECT j.job_id,j.retrieval_id,j.collection_id,a.artifact_id,a.sha256,a.original_bytes,a.stored_bytes,j.process_profile,
 (EXISTS(SELECT 1 FROM optic_runtime.processing_stage_seal s WHERE s.job_id=j.job_id) AND (EXISTS(SELECT 1 FROM optic_source.provider_contract k WHERE k.collection_id=j.collection_id AND k.metadata_kind='NONE') OR EXISTS(SELECT 1 FROM optic_runtime.provider_release_metadata m WHERE m.job_id=j.job_id)))
 FROM optic_runtime.processing_job j JOIN optic_source.retrieval r ON r.retrieval_id=j.retrieval_id
 JOIN optic_source.artifact a ON a.artifact_id=r.artifact_id WHERE j.job_id=v_job;
END
$fn$;
-- Exact token check prevents a stale dispatcher from starting publication.
CREATE OR REPLACE FUNCTION optic_runtime.accept_dispatched_job(p_job bigint,p_token bytea,p_records integer,p_bytes bigint)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
BEGIN
 PERFORM 1 FROM optic_runtime.processing_job WHERE job_id=p_job FOR UPDATE;
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch d WHERE d.job_id=p_job AND d.token=p_token AND d.terminal IS NULL AND d.lease_until>clock_timestamp()) THEN RAISE EXCEPTION 'processing lease unavailable'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.processing_job j JOIN optic_source.retrieval r ON r.retrieval_id=j.retrieval_id JOIN optic_runtime.acquisition_approval a ON a.collection_id=j.collection_id AND a.policy_id=r.policy_id AND a.process_profile=j.process_profile JOIN optic_source.collection_policy cp ON cp.policy_id=r.policy_id AND cp.collection_id=r.collection_id WHERE j.job_id=p_job AND a.enabled AND cp.commercial_use='ALLOWED' AND optic_runtime.bound_provider(a.collection_id,a.policy_id,a.config_sha256,a.policy_ref,a.process_profile)) THEN RAISE EXCEPTION 'processing approval unavailable'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.processing_job j JOIN optic_source.provider_contract k USING(collection_id) WHERE j.job_id=p_job AND k.metadata_kind<>'NONE')
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.provider_release_metadata WHERE job_id=p_job) THEN RAISE EXCEPTION 'provider metadata proof unavailable'; END IF;
 RETURN optic_runtime.accept_processing_job(p_job,p_records,p_bytes);
END
$fn$;

CREATE VIEW optic_runtime.provider_status AS
 SELECT p.provider_key,c.collection_key,k.process_profile,k.ready,
 coalesce(a.enabled AND optic_runtime.bound_provider(a.collection_id,a.policy_id,a.config_sha256,a.policy_ref,a.process_profile),false) AS approved,
 s.next_due_at,s.active_attempt_id IS NOT NULL AS acquisition_active,
 latest.completed_at AS last_attempt_at,latest.outcome AS last_attempt_outcome,
 good.completed_at AS last_successful_retrieval_at,
 accepted.completed_at AS last_accepted_retrieval_at,
 accepted.job_id AS last_accepted_job_id,accepted.policy_id AS last_accepted_policy_id,
 accepted.accepted_at,accepted.released_at,accepted.latest_coverage_date,accepted.source_record_count,
 b.retrieval_max_age_seconds,b.release_max_age_seconds,
 CASE WHEN good.completed_at IS NULL OR b.retrieval_max_age_seconds IS NULL OR good.completed_at>statement_timestamp() THEN 'UNVERIFIED'
 WHEN good.completed_at<statement_timestamp()-make_interval(secs=>b.retrieval_max_age_seconds) THEN 'STALE' ELSE 'FRESH' END AS retrieval_freshness,
 CASE WHEN accepted.released_at IS NULL OR b.release_max_age_seconds IS NULL OR accepted.released_at>accepted.completed_at OR accepted.released_at>statement_timestamp() THEN 'UNVERIFIED'
 WHEN accepted.released_at<statement_timestamp()-make_interval(secs=>b.release_max_age_seconds) THEN 'STALE' ELSE 'FRESH' END AS release_freshness
 FROM optic_source.provider_contract k JOIN optic_source.collection c USING(collection_id) JOIN optic_source.provider p USING(provider_id)
 LEFT JOIN optic_runtime.acquisition_approval a USING(collection_id)
 LEFT JOIN optic_runtime.provider_binding b ON b.collection_id=a.collection_id AND b.policy_id=a.policy_id AND b.config_sha256=a.config_sha256
 LEFT JOIN optic_runtime.acquisition_schedule s ON s.collection_id=c.collection_id
 LEFT JOIN LATERAL(SELECT r.completed_at,r.outcome FROM optic_source.retrieval r WHERE r.collection_id=c.collection_id ORDER BY r.completed_at DESC,r.retrieval_id DESC LIMIT 1) latest ON true
 LEFT JOIN LATERAL(SELECT r.completed_at FROM optic_source.retrieval r WHERE r.collection_id=c.collection_id AND r.outcome IN ('ACQUIRED','UNCHANGED') ORDER BY r.completed_at DESC,r.retrieval_id DESC LIMIT 1) good ON true
 LEFT JOIN LATERAL(SELECT j.job_id,r.policy_id,r.completed_at,pa.accepted_at,m.released_at,m.latest_coverage_date,m.source_record_count
 FROM optic_runtime.processing_job j JOIN optic_source.retrieval r USING(retrieval_id)
 JOIN optic_runtime.processing_acceptance pa USING(job_id) LEFT JOIN optic_runtime.provider_release_metadata m USING(job_id)
 WHERE j.collection_id=c.collection_id AND j.process_profile=k.process_profile
 ORDER BY r.completed_at DESC,r.retrieval_id DESC,j.job_id DESC LIMIT 1) accepted ON true;
REVOKE ALL ON TABLE optic_runtime.provider_release_metadata,optic_runtime.provider_status FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.seal_provider_stage(bigint,bytea,bigint,bigint,bigint,bigint,bigint,bytea,bigint,timestamptz,date) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(12);
COMMIT;
