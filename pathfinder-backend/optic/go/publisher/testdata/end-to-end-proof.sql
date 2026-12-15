DO $test$
DECLARE b bigint; n bigint;
BEGIN
 SELECT binding_id,last_sequence INTO STRICT b,n FROM optic_correlation.projection_binding WHERE authority='publisher-e2e' AND scope='ci-optic';
 IF n<>4 OR (SELECT count(*) FROM optic_correlation.projection_receipt WHERE binding_id=b)<>4
 OR (SELECT count(*) FROM optic_correlation.projection_batch WHERE binding_id=b AND record_count=2 AND accepted_ordinal=2)<>2
 OR (SELECT count(*) FROM optic_correlation.projected_observation WHERE binding_id=b)<>4
 OR (SELECT count(*) FROM optic_correlation.projected_observation WHERE binding_id=b AND source_ip IS NULL)<>2
 OR (SELECT count(*) FROM optic_correlation.projected_observation WHERE binding_id=b AND dns_query='example.org')<>2
 THEN RAISE EXCEPTION 'publisher end-to-end exact coverage failed'; END IF;
 IF EXISTS(SELECT 1 FROM optic_correlation.projection_receipt r JOIN optic_correlation.projection_receipt prev ON prev.binding_id=r.binding_id AND prev.sequence=r.sequence-1 WHERE r.binding_id=b AND r.previous_sha256<>prev.message_sha256) THEN RAISE EXCEPTION 'publisher digest chain mismatch'; END IF;
 RAISE NOTICE 'OPTIC end-to-end exact accepted batch, receipt, ordinal and digest coverage: PASS';
END
$test$;
