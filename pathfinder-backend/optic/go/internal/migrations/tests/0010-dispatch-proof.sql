DO $test$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.processing_acceptance WHERE job_id=9001)
 OR (SELECT count(*) FROM optic_runtime.processing_dispatch WHERE job_id=9001 AND terminal='PROCESSING_ACCEPTED')<>1
 OR (SELECT count(*) FROM optic_source.source_record WHERE retrieval_id=9001)<>2
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9001)<>1
 THEN RAISE EXCEPTION 'dispatch publication proof failed'; END IF;
 RAISE NOTICE 'OPTIC processing dispatch proof: PASS';
END
$test$;

-- Snapshot projection consumes the already accepted, actual Go-published
-- fixture under an explicitly synthetic provider metadata contract.
BEGIN;
UPDATE optic_source.provider_contract SET metadata_kind='RELEASE_TIME' WHERE collection_id=9001;
INSERT INTO optic_runtime.provider_release_metadata(job_id,metadata_kind,source_record_count,released_at)
SELECT 9001,'RELEASE_TIME',1,completed_at FROM optic_source.retrieval WHERE retrieval_id=9001;
DO $test$
BEGIN
 IF optic_lifecycle.reconcile_snapshot(9001,100)<>1 THEN RAISE EXCEPTION 'initial membership count'; END IF;
 IF (SELECT count(*) FROM optic_lifecycle.snapshot_member WHERE collection_id=9001 AND listed AND first_listed_job=9001 AND last_listed_job=9001)<>1 OR
 (SELECT count(*) FROM optic_lifecycle.snapshot_transition WHERE job_id=9001 AND transition_kind='FIRST_LISTED')<>1 THEN RAISE EXCEPTION 'first membership projection'; END IF;
 IF optic_lifecycle.reconcile_snapshot(9001,100)<>1 OR (SELECT count(*) FROM optic_lifecycle.snapshot_transition WHERE job_id=9001)<>1 THEN RAISE EXCEPTION 'snapshot replay changed membership'; END IF;
 IF EXISTS(SELECT 1 FROM optic_lifecycle.event WHERE collection_id=9001) THEN RAISE EXCEPTION 'inferred lifecycle assertion'; END IF;
 RAISE NOTICE 'OPTIC accepted snapshot projection and replay: PASS';
END
$test$;
ROLLBACK;
