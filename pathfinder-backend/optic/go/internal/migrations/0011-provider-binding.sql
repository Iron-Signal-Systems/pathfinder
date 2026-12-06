-- 0011: owner-managed provider contracts and versioned configuration proof.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 10 THEN RAISE EXCEPTION 'requires OPTIC revision 10'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL)
 OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before provider binding migration'; END IF;
END
$guard$;
CREATE TABLE optic_source.provider_contract(
 collection_id bigint PRIMARY KEY REFERENCES optic_source.collection,
 endpoint text NOT NULL CHECK(endpoint LIKE 'https://%' AND octet_length(endpoint)<=2048),
 process_profile text NOT NULL UNIQUE CHECK(octet_length(process_profile) BETWEEN 1 AND 128),
 min_interval_seconds integer NOT NULL CHECK(min_interval_seconds BETWEEN 60 AND 2592000),
 terms_url text NOT NULL CHECK(terms_url LIKE 'https://%'),
 metadata_kind text NOT NULL CHECK(metadata_kind IN ('RELEASE_TIME','COVERAGE_DATE','NONE')),
 ready boolean NOT NULL DEFAULT false,
 readiness_ref text,
 CHECK(NOT ready OR (readiness_ref IS NOT NULL AND btrim(readiness_ref)<>''))
);
INSERT INTO optic_source.provider(provider_key,display_name,origin) VALUES
 ('spamhaus','Spamhaus','EXTERNAL'),('cisa','CISA','EXTERNAL') ON CONFLICT(provider_key) DO NOTHING;
INSERT INTO optic_source.collection(provider_id,collection_key,adapter_key)
 SELECT p.provider_id,v.collection_key,v.adapter_key FROM (VALUES
 ('spamhaus','drop-v4','spamhaus-drop-v4'),('spamhaus','drop-v6','spamhaus-drop-v6'),('cisa','kev','cisa-kev-csv')
 ) v(provider_key,collection_key,adapter_key) JOIN optic_source.provider p USING(provider_key);
INSERT INTO optic_source.provider_contract(collection_id,endpoint,process_profile,min_interval_seconds,terms_url,metadata_kind)
 SELECT c.collection_id,v.endpoint,v.profile,86400,v.terms,v.kind FROM (VALUES
 ('spamhaus','drop-v4','https://www.spamhaus.org/drop/drop_v4.json','spamhaus-drop-v4-jsonl-v1','https://www.spamhaus.org/blocklists/drop-fair-use-policy/','RELEASE_TIME'),
 ('spamhaus','drop-v6','https://www.spamhaus.org/drop/drop_v6.json','spamhaus-drop-v6-jsonl-v1','https://www.spamhaus.org/blocklists/drop-fair-use-policy/','RELEASE_TIME'),
 ('cisa','kev','https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities.csv','cisa-kev-csv-v1','https://github.com/cisagov/kev-data/blob/develop/LICENSE','COVERAGE_DATE')
 ) v(provider_key,collection_key,endpoint,profile,terms,kind)
 JOIN optic_source.provider p USING(provider_key) JOIN optic_source.collection c ON c.provider_id=p.provider_id AND c.collection_key=v.collection_key;
CREATE TABLE optic_runtime.provider_binding(
 collection_id bigint NOT NULL REFERENCES optic_source.provider_contract,
 policy_id bigint NOT NULL,
 config_sha256 bytea NOT NULL CHECK(octet_length(config_sha256)=32),
 config_bytes bytea NOT NULL CHECK(octet_length(config_bytes) BETWEEN 1 AND 16384 AND sha256(config_bytes)=config_sha256),
 policy_ref text NOT NULL CHECK(octet_length(policy_ref) BETWEEN 1 AND 128),
 process_profile text NOT NULL,
 review_ref text NOT NULL CHECK(octet_length(review_ref) BETWEEN 1 AND 512 AND btrim(review_ref)<>''),
 retrieval_max_age_seconds integer NOT NULL CHECK(retrieval_max_age_seconds BETWEEN 60 AND 5184000),
 release_max_age_seconds integer NOT NULL CHECK(release_max_age_seconds BETWEEN 60 AND 5184000),
 approved_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(collection_id,policy_id,config_sha256),
 FOREIGN KEY(policy_id,collection_id) REFERENCES optic_source.collection_policy(policy_id,collection_id)
);
-- No migration silently blesses pre-existing approvals or invents reviews.
UPDATE optic_runtime.acquisition_approval SET enabled=false WHERE enabled;
-- Readiness and policy are rechecked on every admission; a disabled contract
-- cannot be resurrected by an old approval or a cached configuration digest.
CREATE FUNCTION optic_runtime.bound_provider(p_collection bigint,p_policy bigint,p_config bytea,p_ref text,p_profile text)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $fn$
 SELECT EXISTS(
  SELECT 1 FROM optic_runtime.provider_binding b
  JOIN optic_source.provider_contract k USING(collection_id)
  JOIN optic_source.collection_policy p ON p.policy_id=b.policy_id AND p.collection_id=b.collection_id
  WHERE b.collection_id=p_collection AND b.policy_id=p_policy AND b.config_sha256=p_config
  AND b.policy_ref=p_ref AND b.process_profile=p_profile AND k.process_profile=p_profile AND k.ready
  AND p.commercial_use='ALLOWED' AND p.license_ref=k.terms_url
  AND (convert_from(b.config_bytes,'UTF8')::jsonb->>'redistribution')=p.redistribution
  AND (convert_from(b.config_bytes,'UTF8')::jsonb->>'endpoint')=k.endpoint
  AND (convert_from(b.config_bytes,'UTF8')::jsonb->>'schedule_seconds')::integer>=k.min_interval_seconds
  AND (convert_from(b.config_bytes,'UTF8')::jsonb->>'retry_seconds')::integer>=k.min_interval_seconds
 );
$fn$;
-- Owner-only approval function. Runtime role is never granted EXECUTE.
-- Configuration bytes are the exact Go ConfigDigest serialization.
CREATE FUNCTION optic_runtime.register_provider_binding(p_config bytea,p_policy bigint,p_profile text,p_review text,p_retrieval_age integer,p_release_age integer)
RETURNS bigint LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
DECLARE v jsonb;k optic_source.provider_contract%ROWTYPE;c optic_source.collection%ROWTYPE;pol optic_source.collection_policy%ROWTYPE;h bytea;b optic_runtime.provider_binding%ROWTYPE;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_config IS NULL OR octet_length(p_config) NOT BETWEEN 1 AND 16384 OR p_policy IS NULL OR p_review IS NULL OR octet_length(p_review) NOT BETWEEN 1 AND 512 OR btrim(p_review)='' THEN RAISE EXCEPTION 'invalid provider registration'; END IF;
 v:=convert_from(p_config,'UTF8')::jsonb;h:=sha256(p_config);
 IF jsonb_typeof(v) IS DISTINCT FROM 'object' OR NOT (v ?& ARRAY['provider','key','adapter','enabled','endpoint','credential_ref','policy_ref','commercial_use','redistribution','schedule_seconds','timeout_seconds','retry_seconds','max_bytes','max_expanded_bytes'])
 OR (SELECT count(*) FROM jsonb_object_keys(v))<>14 THEN RAISE EXCEPTION 'invalid configuration shape'; END IF;
 SELECT cc.* INTO STRICT c FROM optic_source.collection cc JOIN optic_source.provider pp USING(provider_id) WHERE pp.provider_key=v->>'provider' AND cc.collection_key=v->>'key' FOR UPDATE OF cc;
 SELECT * INTO STRICT k FROM optic_source.provider_contract WHERE collection_id=c.collection_id FOR SHARE;
 SELECT * INTO STRICT pol FROM optic_source.collection_policy WHERE collection_id=c.collection_id AND policy_id=p_policy FOR SHARE;
 IF NOT k.ready OR p_profile IS DISTINCT FROM k.process_profile OR v->>'adapter' IS DISTINCT FROM c.adapter_key OR v->>'endpoint' IS DISTINCT FROM k.endpoint
 OR v->'enabled' IS DISTINCT FROM 'true'::jsonb OR v->>'credential_ref' IS DISTINCT FROM ''
 OR coalesce(v->>'policy_ref','') !~ '^[a-z][a-z0-9_-]{0,127}$' OR v->>'commercial_use' IS DISTINCT FROM 'ALLOWED' OR pol.commercial_use<>'ALLOWED'
 OR v->>'redistribution' IS DISTINCT FROM pol.redistribution OR pol.license_ref IS DISTINCT FROM k.terms_url
 OR NOT coalesce((v->>'schedule_seconds')::integer BETWEEN k.min_interval_seconds AND 2592000 AND (v->>'retry_seconds')::integer BETWEEN k.min_interval_seconds AND (v->>'schedule_seconds')::integer
 AND (v->>'timeout_seconds')::integer BETWEEN 1 AND (v->>'schedule_seconds')::integer
 AND (v->>'max_bytes')::bigint BETWEEN 1 AND 1073741824 AND (v->>'max_expanded_bytes')::bigint BETWEEN (v->>'max_bytes')::bigint AND 8589934592,false)
 OR p_retrieval_age IS NULL OR p_retrieval_age NOT BETWEEN (v->>'schedule_seconds')::integer AND 5184000 OR p_release_age IS NULL OR p_release_age NOT BETWEEN 60 AND 5184000
 THEN RAISE EXCEPTION 'provider policy, configuration or readiness mismatch'; END IF;
 -- A configuration authority must quiesce active work before changing policy.
 PERFORM 1 FROM optic_runtime.acquisition_schedule WHERE collection_id=c.collection_id FOR UPDATE;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE collection_id=c.collection_id AND active_attempt_id IS NOT NULL)
 OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch d JOIN optic_runtime.processing_job j USING(job_id) WHERE j.collection_id=c.collection_id AND d.terminal IS NULL) THEN RAISE EXCEPTION 'provider has active work'; END IF;
 INSERT INTO optic_runtime.provider_binding(collection_id,policy_id,config_sha256,config_bytes,policy_ref,process_profile,review_ref,retrieval_max_age_seconds,release_max_age_seconds)
 VALUES(c.collection_id,p_policy,h,p_config,v->>'policy_ref',p_profile,p_review,p_retrieval_age,p_release_age) ON CONFLICT DO NOTHING;
 SELECT * INTO STRICT b FROM optic_runtime.provider_binding WHERE collection_id=c.collection_id AND policy_id=p_policy AND config_sha256=h;
 IF ROW(b.config_bytes,b.policy_ref,b.process_profile,b.review_ref,b.retrieval_max_age_seconds,b.release_max_age_seconds)
 IS DISTINCT FROM ROW(p_config,v->>'policy_ref',p_profile,p_review,p_retrieval_age,p_release_age) THEN RAISE EXCEPTION 'binding replay conflict'; END IF;
 INSERT INTO optic_runtime.acquisition_schedule(collection_id,next_due_at) VALUES(c.collection_id,clock_timestamp()) ON CONFLICT DO NOTHING;
 -- Do not reset an existing due time, even after reapproval.
 INSERT INTO optic_runtime.acquisition_approval(collection_id,policy_id,policy_ref,config_sha256,process_profile,enabled)
 VALUES(c.collection_id,p_policy,b.policy_ref,h,p_profile,true)
 ON CONFLICT(collection_id) DO UPDATE SET policy_id=EXCLUDED.policy_id,policy_ref=EXCLUDED.policy_ref,config_sha256=EXCLUDED.config_sha256,process_profile=EXCLUDED.process_profile,enabled=true;
 RETURN c.collection_id;
END
$fn$;
CREATE FUNCTION optic_runtime.check_provider_approval() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 IF NEW.enabled AND NOT optic_runtime.bound_provider(NEW.collection_id,NEW.policy_id,NEW.config_sha256,NEW.policy_ref,NEW.process_profile) THEN RAISE EXCEPTION 'provider approval lacks authoritative binding'; END IF;
 RETURN NEW;
END
$fn$;
CREATE TRIGGER provider_approval_guard BEFORE INSERT OR UPDATE ON optic_runtime.acquisition_approval FOR EACH ROW EXECUTE FUNCTION optic_runtime.check_provider_approval();
CREATE FUNCTION optic_runtime.check_provider_attempt() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.acquisition_approval a JOIN optic_runtime.provider_binding b ON b.collection_id=a.collection_id AND b.policy_id=a.policy_id AND b.config_sha256=a.config_sha256
 WHERE a.collection_id=NEW.collection_id AND a.policy_id=NEW.policy_id AND a.config_sha256=NEW.config_sha256 AND a.process_profile=NEW.process_profile AND a.enabled
 AND optic_runtime.bound_provider(a.collection_id,a.policy_id,a.config_sha256,a.policy_ref,a.process_profile)
 AND NEW.schedule_seconds=(convert_from(b.config_bytes,'UTF8')::jsonb->>'schedule_seconds')::integer
 AND NEW.retry_seconds=(convert_from(b.config_bytes,'UTF8')::jsonb->>'retry_seconds')::integer
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule s JOIN optic_runtime.acquisition_terminal t ON t.attempt_id=s.last_terminal_id
 JOIN optic_source.retrieval r ON r.retrieval_id=t.retrieval_id JOIN optic_source.provider_contract k ON k.collection_id=s.collection_id
 WHERE s.collection_id=NEW.collection_id AND r.completed_at+make_interval(secs=>k.min_interval_seconds)>clock_timestamp()))
 THEN RAISE EXCEPTION 'attempt configuration not bound'; END IF;
 RETURN NEW;
END
$fn$;
CREATE TRIGGER provider_attempt_guard BEFORE INSERT ON optic_runtime.acquisition_attempt FOR EACH ROW EXECUTE FUNCTION optic_runtime.check_provider_attempt();
CREATE OR REPLACE FUNCTION optic_runtime.approve_acquisition(p_provider text,p_collection text,p_adapter text,p_policy_ref text,p_config bytea)
RETURNS boolean LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
 SELECT EXISTS(SELECT 1 FROM optic_source.provider p JOIN optic_source.collection c USING(provider_id)
 JOIN optic_runtime.acquisition_approval a USING(collection_id)
 WHERE p.provider_key=p_provider AND c.collection_key=p_collection AND c.adapter_key=p_adapter AND a.enabled AND a.policy_ref=p_policy_ref AND a.config_sha256=p_config
 AND optic_runtime.bound_provider(c.collection_id,a.policy_id,a.config_sha256,a.policy_ref,a.process_profile));
$fn$;
CREATE OR REPLACE FUNCTION optic_runtime.acquisition_schedule_state(p_provider text,p_collection text,p_adapter text,p_policy_ref text,p_config bytea)
RETURNS TABLE(next_due_at timestamptz,active_attempt_id bytea)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fn$
 SELECT s.next_due_at,s.active_attempt_id FROM optic_source.provider p JOIN optic_source.collection c USING(provider_id)
 JOIN optic_runtime.acquisition_approval a USING(collection_id) JOIN optic_runtime.acquisition_schedule s ON s.collection_id=c.collection_id
 WHERE p.provider_key=p_provider AND c.collection_key=p_collection AND c.adapter_key=p_adapter AND a.policy_ref=p_policy_ref AND a.config_sha256=p_config AND a.enabled
 AND optic_runtime.bound_provider(c.collection_id,a.policy_id,a.config_sha256,a.policy_ref,a.process_profile);
$fn$;
REVOKE ALL ON TABLE optic_source.provider_contract,optic_runtime.provider_binding FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.bound_provider(bigint,bigint,bytea,text,text),optic_runtime.register_provider_binding(bytea,bigint,text,text,integer,integer),optic_runtime.check_provider_approval(),optic_runtime.check_provider_attempt() FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(11);
COMMIT;
