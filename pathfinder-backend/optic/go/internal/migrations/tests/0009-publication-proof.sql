-- Owner-side verification after Go driver publication fixtures.
DO $test$
BEGIN
 IF (SELECT count(*) FROM optic_runtime.processing_acceptance WHERE job_id IN(9002,9003))<>2
 OR (SELECT count(*) FROM optic_runtime.processing_terminal t JOIN optic_runtime.processing_attempt a USING(attempt_id) WHERE a.job_id IN(9002,9003) AND t.outcome='COMPLETE')<>2
 OR (SELECT count(*) FROM optic_runtime.processing_batch WHERE job_id IN(9002,9003))<>6
 OR (SELECT count(*) FROM optic_source.source_record WHERE collection_id=9002)<>24
 OR (SELECT count(*) FROM optic_intelligence.assertion WHERE collection_id=9002)<>10
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002)<>11
 OR (SELECT count(*) FROM optic_intelligence.assertion_delivery WHERE collection_id=9002)<>24
 OR (SELECT count(*) FROM optic_correlation.work w JOIN optic_intelligence.assertion_version v USING(assertion_version_id) WHERE v.collection_id=9002)<>11
 OR EXISTS(SELECT 1 FROM optic_lifecycle.event WHERE collection_id=9002)
 OR EXISTS(SELECT 1 FROM optic_source.source_record WHERE retrieval_id=9004)
 OR EXISTS(SELECT 1 FROM optic_runtime.processing_attempt WHERE job_id=9004)
 OR EXISTS(SELECT 1 FROM optic_runtime.processing_acceptance WHERE job_id=9004)
 OR EXISTS(SELECT 1 FROM optic_runtime.processing_batch WHERE job_id=9004)
 THEN RAISE EXCEPTION 'typed publication, deduplication or rollback proof failed'; END IF;
 IF (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND domain_id IS NOT NULL)<>2
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND endpoint_id IS NOT NULL)<>1
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND ip_address_id IS NOT NULL)<>1
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND network_range_id IS NOT NULL)<>1
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND url_id IS NOT NULL)<>1
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND file_hash_id IS NOT NULL)<>1
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND certificate_id IS NOT NULL)<>1
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND vulnerability_id IS NOT NULL)<>1
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND asn_id IS NOT NULL)<>1
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND email_id IS NOT NULL)<>1 THEN RAISE EXCEPTION 'typed family mapping failed'; END IF;
 RAISE NOTICE 'OPTIC typed publication, exact replay, cross-delivery deduplication and atomic rollback: PASS';
END
$test$;
