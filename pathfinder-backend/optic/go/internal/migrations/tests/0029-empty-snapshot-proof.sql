-- Disposable existing accepted publication fixtures; rollback every mutation.
BEGIN;
DO $test$
DECLARE a bigint; v bigint; before_count bigint;
BEGIN
 IF (SELECT max(revision) FROM optic_runtime.schema_revision)<>29 THEN RAISE EXCEPTION 'wrong snapshot guard revision'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_lifecycle.guard_empty_snapshot()','EXECUTE') THEN RAISE EXCEPTION 'guard has excess runtime privilege'; END IF;
 -- The earlier real Go publication fixture accepted jobs 9002 and 9003.
 SELECT assertion_id,assertion_version_id INTO STRICT a,v FROM optic_intelligence.assertion_version WHERE collection_id=9002 ORDER BY assertion_version_id LIMIT 1;
 INSERT INTO optic_lifecycle.snapshot_receipt(job_id,collection_id,retrieval_id,retrieved_at,member_count,changed_count,absent_count)
 SELECT 9002,9002,retrieval_id,completed_at,1,1,0 FROM optic_source.retrieval WHERE retrieval_id=9002;
 INSERT INTO optic_lifecycle.snapshot_member(assertion_id,collection_id,assertion_version_id,first_listed_job,last_listed_job,evaluated_job,listed)
 VALUES(a,9002,v,9002,9002,9002,true);
 SELECT count(*) INTO before_count FROM optic_lifecycle.snapshot_member WHERE collection_id=9002 AND listed;
 BEGIN
  INSERT INTO optic_lifecycle.snapshot_receipt(job_id,collection_id,retrieval_id,retrieved_at,member_count,changed_count,absent_count)
  SELECT 9003,9002,retrieval_id,completed_at,0,0,0 FROM optic_source.retrieval WHERE retrieval_id=9003;
  RAISE EXCEPTION 'empty snapshot accepted with existing membership' USING ERRCODE='XX000';
 EXCEPTION WHEN SQLSTATE 'P1301' THEN
  IF SQLERRM<>'empty snapshot cannot withdraw existing listed intelligence' THEN RAISE; END IF;
 END;
 IF EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt WHERE job_id=9003) OR (SELECT count(*) FROM optic_lifecycle.snapshot_member WHERE collection_id=9002 AND listed)<>before_count THEN RAISE EXCEPTION 'empty snapshot mutated membership'; END IF;
 -- A subsequent nonempty receipt is not blocked by this guard.
 INSERT INTO optic_lifecycle.snapshot_receipt(job_id,collection_id,retrieval_id,retrieved_at,member_count,changed_count,absent_count)
 SELECT 9003,9002,retrieval_id,completed_at,1,0,0 FROM optic_source.retrieval WHERE retrieval_id=9003;
 IF NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt WHERE job_id=9003 AND member_count=1) THEN RAISE EXCEPTION 'nonempty snapshot rejected'; END IF;
 RAISE NOTICE 'OPTIC empty snapshot cannot withdraw prior intelligence: PASS';
END
$test$;
ROLLBACK;
