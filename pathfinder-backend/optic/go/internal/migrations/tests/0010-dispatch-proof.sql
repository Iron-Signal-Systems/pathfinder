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
 IF optic_lifecycle.reconcile_snapshot(9001,100)<>1 THEN RAISE EXCEPTION 'snapshot replay count'; END IF;
 IF (SELECT count(*) FROM optic_lifecycle.snapshot_transition WHERE job_id=9001)<>1 THEN RAISE EXCEPTION 'snapshot replay changed membership'; END IF;
 IF EXISTS(SELECT 1 FROM optic_lifecycle.event WHERE collection_id=9001) THEN RAISE EXCEPTION 'inferred lifecycle assertion'; END IF;
 RAISE NOTICE 'OPTIC accepted snapshot projection and replay: PASS';
END
$test$;
-- Reuse the actual published fixture's staged record envelopes, not
-- fabricated canonical membership. Owner-only synthetic source chronology.
DO $test$
DECLARE i integer; j bigint; r bigint; art bigint; base_time timestamptz;
 ordinal bigint; payload bytea; body json; n bigint; b bigint; bytes bigint;
 digest bytea; empty_art bigint; release_time timestamptz; result record; old_version bigint; original_source bigint; original_revision bigint; original_semantic jsonb; binding bigint; run bigint; shared_domain bigint;
BEGIN
 SELECT completed_at INTO STRICT base_time FROM optic_source.retrieval WHERE retrieval_id=9001;
 INSERT INTO optic_source.artifact(sha256,original_bytes,stored_bytes,compression)
 VALUES(sha256(convert_to(E'#driver\n','UTF8')),8,16,'ZSTD') RETURNING artifact_id INTO empty_art;
 FOR i IN 1..6 LOOP
  art:=CASE WHEN i IN (2,4) THEN empty_art ELSE 9001 END;
  n:=CASE WHEN i IN (2,4) THEN 0 ELSE 1 END;
  b:=n+1;
  release_time:=CASE WHEN i=6 THEN base_time ELSE base_time+i*interval '1 minute' END;
  INSERT INTO optic_source.retrieval(collection_id,policy_id,started_at,completed_at,outcome,artifact_id)
  VALUES(9001,9001,base_time+i*interval '1 minute',base_time+i*interval '1 minute','ACQUIRED',art) RETURNING retrieval_id INTO r;
  INSERT INTO optic_runtime.processing_job(retrieval_id,collection_id,process_profile)
  VALUES(r,9001,'fixture-v1') RETURNING job_id INTO j;
  FOR ordinal IN 0..b-1 LOOP
   SELECT convert_from(s.payload,'UTF8')::json INTO STRICT body FROM optic_runtime.processing_stage_batch s WHERE s.job_id=9001 AND s.batch_ordinal=ordinal;
   -- Rebuild only the outer envelope; retain the exact nested semantic JSON.
   payload:=convert_to(format('{"Job":%s,"Ordinal":%s,"Records":%s}',optic_runtime.stage_job_identity(j)::text,ordinal,(body->'Records')::text),'UTF8');
   IF NOT optic_runtime.stage_processing_batch(j,ordinal,payload,sha256(payload)) THEN RAISE EXCEPTION 'snapshot fixture stage'; END IF;
  END LOOP;
  SELECT original_bytes,sha256 INTO STRICT bytes,digest FROM optic_source.artifact WHERE artifact_id=art;
  IF NOT optic_runtime.seal_processing_stage(j,b,b,n,1,bytes,digest) THEN RAISE EXCEPTION 'snapshot fixture seal'; END IF;
  INSERT INTO optic_runtime.provider_release_metadata(job_id,metadata_kind,source_record_count,released_at) VALUES(j,'RELEASE_TIME',n,release_time);
  IF NOT optic_runtime.accept_processing_job(j,100,1048576) THEN RAISE EXCEPTION 'snapshot fixture acceptance'; END IF;
  SELECT * INTO STRICT result FROM optic_runtime.reconcile_next_snapshot(ARRAY['fixture-v1'],100);
  IF result.job_id<>j THEN RAISE EXCEPTION 'snapshot scheduler selected wrong job'; END IF;
  IF i=6 THEN
   IF result.state<>'SNAPSHOT_BLOCKED' OR NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_block WHERE job_id=j) OR EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt WHERE job_id=j) THEN RAISE EXCEPTION 'regressed snapshot not isolated'; END IF;
  ELSE
   IF result.state<>'SNAPSHOT_RECONCILED' OR result.member_count<>n THEN RAISE EXCEPTION 'snapshot reconciliation failed'; END IF;
   IF i=1 AND EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_transition WHERE job_id=j) THEN RAISE EXCEPTION 'unchanged snapshot generated transition'; END IF;
   IF i IN (2,4) AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_transition WHERE job_id=j AND transition_kind='NOT_LISTED') THEN RAISE EXCEPTION 'missing absence transition'; END IF;
   IF i IN (3,5) AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_transition WHERE job_id=j AND transition_kind='RELISTED') THEN RAISE EXCEPTION 'missing relisting transition'; END IF;
   IF (SELECT count(*) FROM optic_lifecycle.snapshot_member WHERE collection_id=9001 AND listed)<>n THEN RAISE EXCEPTION 'current listed state mismatch'; END IF;
  END IF;
  IF i=1 THEN
   SELECT assertion_version_id,source_record_id,revision,semantic_payload INTO STRICT old_version,original_source,original_revision,original_semantic FROM optic_intelligence.assertion_version WHERE collection_id=9001;
   SELECT domain_id INTO STRICT shared_domain FROM optic_intelligence.assertion_version WHERE assertion_version_id=old_version;
   UPDATE optic_intelligence.assertion_version SET recorded_at=statement_timestamp()-interval '100 days' WHERE assertion_version_id=old_version;
   UPDATE optic_lifecycle.snapshot_receipt SET reconciled_at=statement_timestamp()-interval '100 days' WHERE collection_id=9001;
   IF EXISTS(SELECT 1 FROM optic_runtime.expire_obsolete_assertions(90,1)) THEN RAISE EXCEPTION 'listed assertion expired'; END IF;
  ELSIF i=2 THEN
   IF EXISTS(SELECT 1 FROM optic_runtime.expire_obsolete_assertions(90,1)) THEN RAISE EXCEPTION 'recent absence expired'; END IF;
   UPDATE optic_lifecycle.snapshot_receipt SET reconciled_at=statement_timestamp()-interval '100 days' WHERE collection_id=9001;
   IF EXISTS(SELECT 1 FROM optic_runtime.expire_obsolete_assertions(90,1)) THEN RAISE EXCEPTION 'pending historical work expired'; END IF;
   -- Owner-only fixture receipts isolate expiration from the separately
   -- validated Engine B scan; the real publication path restores payload.
   SELECT binding_id INTO STRICT binding FROM optic_correlation.projection_binding WHERE authority='projection-fixture';
   INSERT INTO optic_correlation.historical_run(binding_id,horizon_sequence,completed_sequence,completed_at) VALUES(binding,2,2,clock_timestamp()) RETURNING run_id INTO run;
   INSERT INTO optic_correlation.historical_run_work(run_id,binding_id,work_id)
   SELECT run,binding,w.work_id FROM optic_correlation.work w JOIN optic_lifecycle.snapshot_transition t ON t.transition_id=w.snapshot_transition_id WHERE w.assertion_version_id=old_version AND t.transition_kind='FIRST_LISTED';
   SELECT * INTO STRICT result FROM optic_runtime.expire_obsolete_assertions(90,1);
   IF result.expired_versions<>1 OR result.reclaimed_semantic_bytes<=0 OR NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version WHERE assertion_version_id=old_version AND expired_at IS NOT NULL AND semantic_payload IS NULL AND domain_id IS NULL AND octet_length(expired_semantic_sha512)=64 AND source_record_id=original_source AND revision=original_revision) THEN RAISE EXCEPTION 'expired version receipt'; END IF;
   IF EXISTS(SELECT 1 FROM optic_runtime.expire_obsolete_assertions(90,1)) THEN RAISE EXCEPTION 'assertion expiration replay'; END IF;
   IF NOT EXISTS(SELECT 1 FROM optic_runtime.observable_reclamation_queue WHERE family='DOMAIN' AND observable_id=shared_domain) THEN RAISE EXCEPTION 'released observable not queued'; END IF;
   SELECT * INTO STRICT result FROM optic_runtime.reclaim_observable_dictionary(1);
   IF result.family<>'DOMAIN' OR result.examined<>1 OR result.reclaimed<>0 OR NOT EXISTS(SELECT 1 FROM optic_intelligence.domain_name WHERE domain_id=shared_domain) OR NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND domain_id=shared_domain) THEN RAISE EXCEPTION 'shared observable reclamation'; END IF;
   IF NOT optic_runtime.accept_processing_job(j,100,1048576) OR optic_lifecycle.reconcile_snapshot(j,100)<>0 THEN RAISE EXCEPTION 'expired assertion historical receipt replay'; END IF;
  ELSIF i=3 THEN
   IF NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version WHERE assertion_version_id=old_version AND expired_at IS NULL AND expired_semantic_sha512 IS NULL AND semantic_payload=original_semantic AND domain_id IS NOT NULL AND source_record_id=original_source AND revision=original_revision) THEN RAISE EXCEPTION 'assertion version rehydration'; END IF;
   RAISE NOTICE 'OPTIC obsolete assertion payload expiration, protection, exact identity and relisting restoration: PASS';
  END IF;
 END LOOP;
 IF (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9001)<>1 OR EXISTS(SELECT 1 FROM optic_lifecycle.event WHERE collection_id=9001) OR (SELECT count(*) FROM optic_lifecycle.snapshot_member WHERE collection_id=9001 AND listed)<>1 THEN RAISE EXCEPTION 'deduplication or preserved state failed'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.reconcile_next_snapshot(ARRAY['fixture-v1'],100)) THEN RAISE EXCEPTION 'blocked snapshot immediately retried'; END IF;
 IF (SELECT count(*) FROM optic_correlation.work w JOIN optic_lifecycle.snapshot_transition t ON t.transition_id=w.snapshot_transition_id WHERE t.collection_id=9001 AND w.work_kind='SNAPSHOT_CHANGE' AND w.completed_at IS NULL)<>5 THEN RAISE EXCEPTION 'snapshot correlation queue coverage'; END IF;
 IF (SELECT count(*) FROM optic_correlation.work w JOIN optic_intelligence.assertion_version v USING(assertion_version_id) WHERE v.collection_id=9001 AND w.work_kind='NEW_VERSION')<>1 THEN RAISE EXCEPTION 'semantic version queue duplication'; END IF;
 IF EXISTS(SELECT 1 FROM optic_correlation.work w JOIN optic_lifecycle.snapshot_transition t ON t.transition_id=w.snapshot_transition_id WHERE t.collection_id=9001 AND w.assertion_version_id<>t.current_version_id) THEN RAISE EXCEPTION 'snapshot work version mismatch'; END IF;
 RAISE NOTICE 'OPTIC unchanged, repeated absence/relisting, regression isolation and exact correlation work: PASS';
 -- Use actual accepted/reconciled duplicate deliveries. A blocked
 -- collection is protected; after owner review only non-anchor old
 -- snapshots are eligible.
 UPDATE optic_lifecycle.snapshot_receipt SET reconciled_at=statement_timestamp()-interval '100 days' WHERE collection_id=9001;
 IF EXISTS(SELECT 1 FROM optic_runtime.reclaim_source_history(90,1)) THEN RAISE EXCEPTION 'blocked collection history reclaimed'; END IF;
 DELETE FROM optic_lifecycle.snapshot_block WHERE collection_id=9001;
 SELECT count(*) INTO b FROM optic_source.source_record WHERE collection_id=9001;
 SELECT * INTO STRICT result FROM optic_runtime.reclaim_source_history(90,1);
 IF result.removed_records<>1 OR result.removed_deliveries NOT BETWEEN 0 AND 1 THEN RAISE EXCEPTION 'source history batch bounds'; END IF;
 FOR i IN 1..20 LOOP
  SELECT * INTO result FROM optic_runtime.reclaim_source_history(90,1);
  EXIT WHEN NOT FOUND;
 END LOOP;
 IF (SELECT count(*) FROM optic_source.source_record WHERE collection_id=9001)>=b
 OR (SELECT count(*) FROM optic_intelligence.assertion_version WHERE collection_id=9001)<>1
 OR (SELECT count(*) FROM optic_lifecycle.snapshot_member WHERE collection_id=9001 AND listed)<>1
 OR (SELECT count(*) FROM optic_source.source_record WHERE retrieval_id=9001)<>2
 OR NOT EXISTS(SELECT 1 FROM optic_runtime.source_reclamation WHERE removed_records>0)
 OR EXISTS(SELECT 1 FROM optic_runtime.source_reclamation sc JOIN optic_lifecycle.snapshot_member m ON sc.job_id IN (m.first_listed_job,m.last_listed_job,m.evaluated_job))
 THEN RAISE EXCEPTION 'source history retention or lineage mismatch'; END IF;
 FOR j IN SELECT job_id FROM optic_runtime.source_reclamation LOOP
  IF optic_lifecycle.reconcile_snapshot(j,100) IS DISTINCT FROM (SELECT member_count FROM optic_lifecycle.snapshot_receipt WHERE job_id=j) THEN RAISE EXCEPTION 'compacted snapshot replay mismatch'; END IF;
 END LOOP;
 RAISE NOTICE 'OPTIC bounded source compaction, blocked collection protection and snapshot replay: PASS';
END
$test$;
ROLLBACK;
