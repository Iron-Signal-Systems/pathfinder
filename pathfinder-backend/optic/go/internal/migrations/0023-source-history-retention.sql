-- 0023: bounded redundant source-delivery and processing history cleanup.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 22 THEN RAISE EXCEPTION 'requires OPTIC revision 22'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before source retention migration'; END IF;
END
$guard$;
-- Keep original assertion/event sources, all current membership anchors,
-- and unreconciled or blocked retrievals. A reconciled older snapshot can
-- replay its exact compact receipt without replaying every duplicate line.
CREATE INDEX source_record_retrieval_id ON optic_source.source_record(retrieval_id,source_record_id);
CREATE INDEX assertion_delivery_source ON optic_intelligence.assertion_delivery(source_record_id);
CREATE INDEX assertion_version_source ON optic_intelligence.assertion_version(source_record_id);
CREATE INDEX lifecycle_event_source ON optic_lifecycle.event(source_record_id) WHERE source_record_id IS NOT NULL;
CREATE INDEX retrieval_artifact_age ON optic_source.retrieval(artifact_id,completed_at DESC) WHERE artifact_id IS NOT NULL;
-- The per-job ledger records actual logical deletion, not inferred coverage.
CREATE TABLE optic_runtime.source_reclamation(
 job_id bigint PRIMARY KEY REFERENCES optic_lifecycle.snapshot_receipt,
 removed_records bigint NOT NULL DEFAULT 0 CHECK(removed_records>=0),
 removed_deliveries bigint NOT NULL DEFAULT 0 CHECK(removed_deliveries>=0),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE FUNCTION optic_runtime.reclaim_source_history(p_days integer,p_limit integer)
RETURNS TABLE(job_id bigint,removed_records bigint,removed_deliveries bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE j bigint; c bigint; retrieval bigint; ids bigint[]; n bigint; d bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_days IS NULL OR p_days NOT BETWEEN 1 AND 36500 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 THEN RAISE EXCEPTION 'invalid source history retention'; END IF;
 SELECT snap.job_id,snap.collection_id,snap.retrieval_id INTO j,c,retrieval
 FROM optic_lifecycle.snapshot_receipt snap JOIN optic_source.collection col USING(collection_id)
 WHERE snap.reconciled_at<statement_timestamp()-make_interval(days=>p_days)
 AND EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt newer WHERE newer.collection_id=snap.collection_id AND ROW(newer.retrieved_at,newer.retrieval_id)>ROW(snap.retrieved_at,snap.retrieval_id))
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_block sb WHERE sb.collection_id=snap.collection_id)
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_member m WHERE m.collection_id=snap.collection_id AND snap.job_id IN (m.first_listed_job,m.last_listed_job,m.evaluated_job))
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.processing_job pj WHERE pj.retrieval_id=snap.retrieval_id AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt sr WHERE sr.job_id=pj.job_id))
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.processing_job pj JOIN optic_runtime.processing_dispatch pd ON pd.job_id=pj.job_id WHERE pj.retrieval_id=snap.retrieval_id AND pd.terminal IS NULL)
 AND EXISTS(SELECT 1 FROM optic_source.source_record sr WHERE sr.retrieval_id=snap.retrieval_id
  AND NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.source_record_id=sr.source_record_id)
  AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.event e WHERE e.source_record_id=sr.source_record_id))
 ORDER BY snap.reconciled_at,snap.job_id LIMIT 1 FOR UPDATE OF col SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 -- Serialize with provider publication and membership reconciliation by
 -- collection. Every removed row is non-original and fully reconciled.
 SELECT array_agg(q.source_record_id) INTO ids FROM(
  SELECT sr.source_record_id FROM optic_source.source_record sr WHERE sr.retrieval_id=retrieval AND sr.collection_id=c
  AND NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.source_record_id=sr.source_record_id)
  AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.event e WHERE e.source_record_id=sr.source_record_id)
  ORDER BY sr.source_record_id LIMIT p_limit FOR UPDATE OF sr
 ) q;
 IF ids IS NULL THEN RETURN; END IF;
 DELETE FROM optic_intelligence.assertion_delivery x WHERE x.source_record_id=ANY(ids);
 GET DIAGNOSTICS d=ROW_COUNT;
 DELETE FROM optic_source.source_record sr WHERE sr.source_record_id=ANY(ids);
 GET DIAGNOSTICS n=ROW_COUNT;
 IF n<>cardinality(ids) THEN RAISE EXCEPTION 'source history reclamation mismatch'; END IF;
 INSERT INTO optic_runtime.source_reclamation(job_id,removed_records,removed_deliveries)
 VALUES(j,n,d) ON CONFLICT ON CONSTRAINT source_reclamation_pkey DO UPDATE SET removed_records=optic_runtime.source_reclamation.removed_records+excluded.removed_records,removed_deliveries=optic_runtime.source_reclamation.removed_deliveries+excluded.removed_deliveries,updated_at=clock_timestamp();
 RETURN QUERY SELECT j,n,d;
END
$fn$;
-- Owner diagnostics only: age is measured from latest referencing retrieval,
-- not original file creation. Eligibility is not permission to unlink.
-- The physical retirement protocol must handle reacquisition and local
-- terminal receipt recovery before any filesystem action is authorized.
CREATE VIEW optic_runtime.artifact_retention_inventory AS
 SELECT a.artifact_id,a.sha256,a.original_bytes,a.stored_bytes,a.preserved_at,
 max(r.completed_at) AS last_retrieved_at,count(DISTINCT r.retrieval_id) AS retrieval_count,
 EXISTS(SELECT 1 FROM optic_source.source_record sr WHERE sr.artifact_id=a.artifact_id) AS has_source_records,
 EXISTS(SELECT 1 FROM optic_source.retrieval rr JOIN optic_runtime.processing_job pj USING(retrieval_id)
 WHERE rr.artifact_id=a.artifact_id AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt snap WHERE snap.job_id=pj.job_id)) AS has_unreconciled_jobs,
 EXISTS(SELECT 1 FROM optic_source.retrieval rr JOIN optic_runtime.processing_job pj USING(retrieval_id)
 JOIN optic_runtime.processing_dispatch pd ON pd.job_id=pj.job_id WHERE rr.artifact_id=a.artifact_id AND pd.terminal IS NULL) AS has_active_dispatch,
 EXISTS(SELECT 1 FROM optic_source.retrieval rr JOIN optic_lifecycle.snapshot_block sb ON sb.collection_id=rr.collection_id WHERE rr.artifact_id=a.artifact_id) AS has_blocked_collection
 FROM optic_source.artifact a LEFT JOIN optic_source.retrieval r ON r.artifact_id=a.artifact_id GROUP BY a.artifact_id;
REVOKE ALL ON TABLE optic_runtime.source_reclamation,optic_runtime.artifact_retention_inventory FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.reclaim_source_history(integer,integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(23);
COMMIT;
