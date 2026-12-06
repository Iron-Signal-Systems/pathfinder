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
