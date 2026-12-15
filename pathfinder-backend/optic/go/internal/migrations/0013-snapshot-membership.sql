-- Accepted provider snapshot membership, distinct from provider validity.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 12 THEN RAISE EXCEPTION 'requires OPTIC revision 12'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before snapshot membership migration'; END IF;
END
$guard$;
CREATE TABLE optic_lifecycle.snapshot_receipt(
 job_id bigint PRIMARY KEY REFERENCES optic_runtime.processing_acceptance(job_id),
 collection_id bigint NOT NULL REFERENCES optic_source.collection,
 retrieval_id bigint NOT NULL REFERENCES optic_source.retrieval,
 retrieved_at timestamptz NOT NULL,
 released_at timestamptz,
 coverage_date date,
 member_count bigint NOT NULL CHECK(member_count>=0),
 changed_count bigint NOT NULL CHECK(changed_count>=0),
 absent_count bigint NOT NULL CHECK(absent_count>=0),
 reconciled_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(job_id,collection_id)
);
CREATE INDEX snapshot_receipt_collection_order ON optic_lifecycle.snapshot_receipt(collection_id,retrieved_at DESC,retrieval_id DESC);
CREATE TABLE optic_lifecycle.snapshot_member(
 assertion_id bigint PRIMARY KEY,
 collection_id bigint NOT NULL,
 assertion_version_id bigint NOT NULL,
 first_listed_job bigint NOT NULL,
 last_listed_job bigint NOT NULL,
 evaluated_job bigint NOT NULL,
 listed boolean NOT NULL,
 FOREIGN KEY(assertion_id,collection_id) REFERENCES optic_intelligence.assertion(assertion_id,collection_id),
 FOREIGN KEY(assertion_version_id,collection_id) REFERENCES optic_intelligence.assertion_version(assertion_version_id,collection_id),
 FOREIGN KEY(first_listed_job,collection_id) REFERENCES optic_lifecycle.snapshot_receipt(job_id,collection_id),
 FOREIGN KEY(last_listed_job,collection_id) REFERENCES optic_lifecycle.snapshot_receipt(job_id,collection_id),
 FOREIGN KEY(evaluated_job,collection_id) REFERENCES optic_lifecycle.snapshot_receipt(job_id,collection_id)
);
CREATE INDEX snapshot_member_collection ON optic_lifecycle.snapshot_member(collection_id,listed,assertion_id);
CREATE TABLE optic_lifecycle.snapshot_transition(
 transition_id bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 job_id bigint NOT NULL,
 collection_id bigint NOT NULL,
 assertion_id bigint NOT NULL,
 prior_version_id bigint,
 current_version_id bigint NOT NULL,
 transition_kind text NOT NULL CHECK(transition_kind IN ('FIRST_LISTED','VERSION_CHANGED','NOT_LISTED','RELISTED')),
 PRIMARY KEY(job_id,assertion_id),
 UNIQUE(transition_id,current_version_id),
 FOREIGN KEY(job_id,collection_id) REFERENCES optic_lifecycle.snapshot_receipt(job_id,collection_id),
 FOREIGN KEY(assertion_id,collection_id) REFERENCES optic_intelligence.assertion(assertion_id,collection_id),
 FOREIGN KEY(prior_version_id,collection_id) REFERENCES optic_intelligence.assertion_version(assertion_version_id,collection_id),
 FOREIGN KEY(current_version_id,collection_id) REFERENCES optic_intelligence.assertion_version(assertion_version_id,collection_id)
);
-- Membership transitions are distinct from immutable semantic versions
-- and provider validity events. Extend the existing durable queue, preserving
-- all original IDs, timestamps, and completion receipts.
LOCK TABLE optic_correlation.work IN ACCESS EXCLUSIVE MODE;
ALTER TABLE optic_correlation.work
 DROP CONSTRAINT work_work_kind_check,
 DROP CONSTRAINT work_assertion_version_id_work_kind_lifecycle_event_id_key,
 ADD COLUMN snapshot_transition_id bigint,
 ADD CONSTRAINT work_kind_check CHECK(work_kind IN ('NEW_VERSION','LIFECYCLE_CHANGE','SNAPSHOT_CHANGE')),
 ADD CONSTRAINT work_snapshot_kind_check CHECK((work_kind='SNAPSHOT_CHANGE')=(snapshot_transition_id IS NOT NULL)),
 ADD CONSTRAINT work_snapshot_transition_fk FOREIGN KEY(snapshot_transition_id,assertion_version_id)
 REFERENCES optic_lifecycle.snapshot_transition(transition_id,current_version_id),
 ADD CONSTRAINT work_exact_identity UNIQUE NULLS NOT DISTINCT(assertion_version_id,work_kind,lifecycle_event_id,snapshot_transition_id);
CREATE OR REPLACE FUNCTION optic_correlation.enqueue_assertion_version()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 INSERT INTO optic_correlation.work(assertion_version_id,work_kind)
 VALUES(NEW.assertion_version_id,'NEW_VERSION') ON CONFLICT ON CONSTRAINT work_exact_identity DO NOTHING;
 RETURN NEW;
END
$fn$;
CREATE OR REPLACE FUNCTION optic_correlation.enqueue_lifecycle_event()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 INSERT INTO optic_correlation.work(assertion_version_id,lifecycle_event_id,work_kind)
 VALUES(NEW.assertion_version_id,NEW.event_id,'LIFECYCLE_CHANGE') ON CONFLICT ON CONSTRAINT work_exact_identity DO NOTHING;
 RETURN NEW;
END
$fn$;
CREATE FUNCTION optic_correlation.enqueue_snapshot_transition()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 INSERT INTO optic_correlation.work(assertion_version_id,snapshot_transition_id,work_kind)
 VALUES(NEW.current_version_id,NEW.transition_id,'SNAPSHOT_CHANGE') ON CONFLICT ON CONSTRAINT work_exact_identity DO NOTHING;
 RETURN NEW;
END
$fn$;
REVOKE ALL ON FUNCTION optic_correlation.enqueue_snapshot_transition() FROM PUBLIC;
CREATE TRIGGER enqueue_snapshot_transition AFTER INSERT ON optic_lifecycle.snapshot_transition
 FOR EACH ROW EXECUTE FUNCTION optic_correlation.enqueue_snapshot_transition();
-- The queue contains the transition's exact identity, including its previous
-- version via the transition row. A repeat of the same assertion version in
-- a later relisting is a new transition, not a duplicate version.
-- Internal owner reconciliation. Never infer revocation/expiry.
CREATE FUNCTION optic_lifecycle.reconcile_snapshot(p_job bigint,p_max_members integer)
RETURNS bigint LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
DECLARE j record; prev optic_lifecycle.snapshot_receipt%ROWTYPE; n bigint; deliveries bigint; changes bigint; missing bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_job IS NULL OR p_max_members IS NULL OR p_max_members NOT BETWEEN 1 AND 1000000 THEN RAISE EXCEPTION 'invalid snapshot bounds'; END IF;
 SELECT pj.collection_id,pj.retrieval_id,r.completed_at,r.outcome,pa.claim_count,m.source_record_count,m.released_at,m.latest_coverage_date,k.metadata_kind
 INTO STRICT j FROM optic_runtime.processing_job pj
 JOIN optic_runtime.processing_acceptance pa USING(job_id)
 JOIN optic_source.retrieval r ON r.retrieval_id=pj.retrieval_id
 JOIN optic_runtime.provider_release_metadata m USING(job_id)
 JOIN optic_source.provider_contract k ON k.collection_id=pj.collection_id AND k.process_profile=pj.process_profile
 WHERE pj.job_id=p_job AND k.ready AND k.metadata_kind IN ('RELEASE_TIME','COVERAGE_DATE');
 PERFORM 1 FROM optic_source.collection WHERE collection_id=j.collection_id FOR UPDATE;
 SELECT member_count INTO n FROM optic_lifecycle.snapshot_receipt WHERE job_id=p_job;
 IF FOUND THEN RETURN n; END IF;
 IF j.outcome NOT IN ('ACQUIRED','UNCHANGED') OR j.claim_count<>j.source_record_count OR j.claim_count>p_max_members OR (j.metadata_kind='RELEASE_TIME' AND (j.released_at IS NULL OR j.released_at>j.completed_at)) OR (j.metadata_kind='COVERAGE_DATE' AND (j.latest_coverage_date IS NULL OR j.latest_coverage_date>(j.completed_at AT TIME ZONE 'UTC')::date)) THEN RAISE EXCEPTION 'snapshot completeness or metadata proof unavailable' USING ERRCODE='P1301'; END IF;
 SELECT * INTO prev FROM optic_lifecycle.snapshot_receipt WHERE collection_id=j.collection_id ORDER BY retrieved_at DESC,retrieval_id DESC LIMIT 1;
 IF FOUND AND (ROW(j.completed_at,j.retrieval_id)<=ROW(prev.retrieved_at,prev.retrieval_id) OR j.released_at<prev.released_at OR j.latest_coverage_date<prev.coverage_date) THEN RAISE EXCEPTION 'snapshot source chronology regressed' USING ERRCODE='P1301'; END IF;
 -- One accepted claim must resolve to exactly one source-scoped assertion.
 SELECT count(DISTINCT av.assertion_id),count(*) INTO n,deliveries FROM optic_source.source_record sr
 JOIN optic_intelligence.assertion_delivery d USING(source_record_id,collection_id)
 JOIN optic_intelligence.assertion_version av USING(assertion_version_id,collection_id)
 WHERE sr.retrieval_id=j.retrieval_id AND sr.collection_id=j.collection_id;
 IF n<>j.claim_count OR deliveries<>j.claim_count THEN RAISE EXCEPTION 'ambiguous snapshot membership' USING ERRCODE='P1301'; END IF;
 IF (SELECT count(*) FROM optic_lifecycle.snapshot_member WHERE collection_id=j.collection_id)
 + (SELECT count(DISTINCT av.assertion_id) FROM optic_source.source_record sr
 JOIN optic_intelligence.assertion_delivery d USING(source_record_id,collection_id)
 JOIN optic_intelligence.assertion_version av USING(assertion_version_id,collection_id)
 WHERE sr.retrieval_id=j.retrieval_id AND sr.collection_id=j.collection_id
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_member m WHERE m.assertion_id=av.assertion_id))>p_max_members THEN RAISE EXCEPTION 'membership budget exceeded' USING ERRCODE='P1301'; END IF;
 INSERT INTO optic_lifecycle.snapshot_receipt(job_id,collection_id,retrieval_id,retrieved_at,released_at,coverage_date,member_count,changed_count,absent_count)
 VALUES(p_job,j.collection_id,j.retrieval_id,j.completed_at,j.released_at,j.latest_coverage_date,n,0,0);
 WITH incoming AS(
 SELECT DISTINCT av.assertion_id,av.assertion_version_id FROM optic_source.source_record sr
 JOIN optic_intelligence.assertion_delivery d USING(source_record_id,collection_id)
 JOIN optic_intelligence.assertion_version av USING(assertion_version_id,collection_id)
 WHERE sr.retrieval_id=j.retrieval_id AND sr.collection_id=j.collection_id
 )
 INSERT INTO optic_lifecycle.snapshot_transition(job_id,collection_id,assertion_id,prior_version_id,current_version_id,transition_kind)
 SELECT p_job,j.collection_id,i.assertion_id,m.assertion_version_id,i.assertion_version_id,
 CASE WHEN m.assertion_id IS NULL THEN 'FIRST_LISTED' WHEN NOT m.listed THEN 'RELISTED' ELSE 'VERSION_CHANGED' END
 FROM incoming i LEFT JOIN optic_lifecycle.snapshot_member m USING(assertion_id)
 WHERE m.assertion_id IS NULL OR NOT m.listed OR m.assertion_version_id<>i.assertion_version_id;
 GET DIAGNOSTICS changes=ROW_COUNT;
 INSERT INTO optic_lifecycle.snapshot_transition(job_id,collection_id,assertion_id,prior_version_id,current_version_id,transition_kind)
 SELECT p_job,j.collection_id,m.assertion_id,m.assertion_version_id,m.assertion_version_id,'NOT_LISTED'
 FROM optic_lifecycle.snapshot_member m WHERE m.collection_id=j.collection_id AND m.listed
 AND NOT EXISTS(SELECT 1 FROM optic_source.source_record sr JOIN optic_intelligence.assertion_delivery d USING(source_record_id,collection_id) JOIN optic_intelligence.assertion_version av USING(assertion_version_id,collection_id) WHERE sr.retrieval_id=j.retrieval_id AND sr.collection_id=j.collection_id AND av.assertion_id=m.assertion_id);
 GET DIAGNOSTICS missing=ROW_COUNT;
 UPDATE optic_lifecycle.snapshot_member m SET listed=false,evaluated_job=p_job
 FROM optic_lifecycle.snapshot_transition t WHERE t.job_id=p_job AND t.transition_kind='NOT_LISTED' AND t.assertion_id=m.assertion_id;
 INSERT INTO optic_lifecycle.snapshot_member(assertion_id,collection_id,assertion_version_id,first_listed_job,last_listed_job,evaluated_job,listed)
 SELECT DISTINCT av.assertion_id,j.collection_id,av.assertion_version_id,p_job,p_job,p_job,true FROM optic_source.source_record sr
 JOIN optic_intelligence.assertion_delivery d USING(source_record_id,collection_id)
 JOIN optic_intelligence.assertion_version av USING(assertion_version_id,collection_id)
 WHERE sr.retrieval_id=j.retrieval_id AND sr.collection_id=j.collection_id
 ON CONFLICT(assertion_id) DO UPDATE SET assertion_version_id=EXCLUDED.assertion_version_id,last_listed_job=p_job,evaluated_job=p_job,listed=true;
 UPDATE optic_lifecycle.snapshot_receipt SET changed_count=changes,absent_count=missing WHERE job_id=p_job;
 RETURN n;
END
$fn$;
REVOKE ALL ON TABLE optic_lifecycle.snapshot_receipt,optic_lifecycle.snapshot_member,optic_lifecycle.snapshot_transition FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_lifecycle.reconcile_snapshot(bigint,integer) FROM PUBLIC;
-- A known data/proof rejection quarantines only its collection. Transient
-- SQL errors still roll back and retry. Owner review is required to clear.
CREATE TABLE optic_lifecycle.snapshot_block(
 collection_id bigint PRIMARY KEY REFERENCES optic_source.collection,
 job_id bigint NOT NULL UNIQUE REFERENCES optic_runtime.processing_acceptance(job_id),
 reason text NOT NULL CHECK(octet_length(reason) BETWEEN 1 AND 256),
 blocked_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON TABLE optic_lifecycle.snapshot_block FROM PUBLIC;
CREATE FUNCTION optic_runtime.reconcile_next_snapshot(p_profiles text[],p_max_members integer)
RETURNS TABLE(job_id bigint,member_count bigint,state text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE v_job bigint;v_collection bigint;v_count bigint;v_reason text;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_profiles IS NULL OR cardinality(p_profiles) NOT BETWEEN 1 AND 128 OR p_max_members IS NULL OR p_max_members NOT BETWEEN 1 AND 1000000 THEN RAISE EXCEPTION 'invalid snapshot scheduler bounds'; END IF;
 SELECT pj.job_id,pj.collection_id INTO v_job,v_collection
 FROM optic_runtime.processing_job pj
 JOIN optic_runtime.processing_acceptance pa USING(job_id)
 JOIN optic_source.retrieval r ON r.retrieval_id=pj.retrieval_id
 JOIN optic_source.collection c ON c.collection_id=pj.collection_id
 JOIN optic_source.provider_contract k ON k.collection_id=pj.collection_id AND k.process_profile=pj.process_profile
 JOIN optic_runtime.provider_release_metadata md USING(job_id)
 JOIN optic_runtime.acquisition_approval a ON a.collection_id=pj.collection_id AND a.policy_id=r.policy_id AND a.process_profile=pj.process_profile
 WHERE pj.process_profile=ANY(p_profiles) AND k.ready AND a.enabled
 AND optic_runtime.bound_provider(a.collection_id,a.policy_id,a.config_sha256,a.policy_ref,a.process_profile)
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt s WHERE s.job_id=pj.job_id)
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_block b WHERE b.collection_id=pj.collection_id)
 ORDER BY r.completed_at,r.retrieval_id,pj.job_id LIMIT 1 FOR UPDATE OF c SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 BEGIN
  v_count:=optic_lifecycle.reconcile_snapshot(v_job,p_max_members);
 EXCEPTION WHEN SQLSTATE 'P1301' THEN
  GET STACKED DIAGNOSTICS v_reason=MESSAGE_TEXT;
  INSERT INTO optic_lifecycle.snapshot_block(collection_id,job_id,reason) VALUES(v_collection,v_job,v_reason);
  RETURN QUERY SELECT v_job,0::bigint,'SNAPSHOT_BLOCKED'::text;
  RETURN;
 END;
 RETURN QUERY SELECT v_job,v_count,'SNAPSHOT_RECONCILED'::text;
END
$fn$;
REVOKE ALL ON FUNCTION optic_runtime.reconcile_next_snapshot(text[],integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(13);
COMMIT;
