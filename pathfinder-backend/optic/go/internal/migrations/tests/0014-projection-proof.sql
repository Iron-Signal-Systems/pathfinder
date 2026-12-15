DO $test$
DECLARE b bigint;
BEGIN
 SELECT binding_id INTO STRICT b FROM optic_correlation.projection_binding WHERE authority='projection-fixture' AND scope='ci-optic';
 IF NOT EXISTS(SELECT 1 FROM optic_correlation.projection_binding k JOIN optic_correlation.projection_receipt r ON r.binding_id=k.binding_id AND r.sequence=k.last_sequence WHERE k.binding_id=b AND k.last_sequence=2 AND k.last_sha256=r.message_sha256)
 OR (SELECT count(*) FROM optic_correlation.projection_batch WHERE binding_id=b AND accepted_ordinal=record_count AND record_count=3)<>1
 OR (SELECT count(*) FROM optic_correlation.projection_receipt WHERE binding_id=b)<>2
 OR (SELECT count(*) FROM optic_correlation.projected_observation WHERE binding_id=b)<>3
 OR NOT EXISTS(SELECT 1 FROM optic_correlation.projected_observation WHERE binding_id=b AND ordinal=1 AND source_ip='192.0.2.1'::inet AND destination_ip='2001:db8::1'::inet AND destination_port=443 AND observed_ns=1796570000000000001 AND dns_query='Example.ORG.' AND tls_sni='example.org')
 OR (SELECT count(*) FROM optic_correlation.projected_observation WHERE binding_id=b AND ordinal IN (2,3) AND source_ip IS NULL AND destination_ip IS NULL AND observed_ns<1796570000000000001)<>2
 OR EXISTS(SELECT 1 FROM optic_correlation.projection_binding WHERE authority='projection-disabled' AND last_sequence<>0) THEN RAISE EXCEPTION 'projection atomic receipt, native row or coverage proof failed'; END IF;
 RAISE NOTICE 'OPTIC authenticated projection, native storage, historical replay and contiguous coverage: PASS';
END
$test$;
