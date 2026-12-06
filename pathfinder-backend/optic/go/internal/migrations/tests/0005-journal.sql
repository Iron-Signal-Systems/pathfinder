-- Run only against a disposable pathfinder_optic revision 5 database.
-- psql -X -v ON_ERROR_STOP=1 -d pathfinder_optic -f 0005-journal.sql
BEGIN;
DO $test$
DECLARE
 p bigint; c bigint; pol bigint; a bytea:=decode('00000000000000000000000000000001','hex');
 b bytea:=decode('00000000000000000000000000000002','hex');
 cfg bytea:=sha256('fixture configuration'::bytea);
 digest bytea:=sha256('fixture'::bytea);
 started timestamptz:=clock_timestamp(); finished timestamptz;
 retrieval bigint; state_value text;
BEGIN
 IF current_database()<>'pathfinder_optic' OR
 (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 5 THEN
  RAISE EXCEPTION 'requires disposable OPTIC revision 5 database';
 END IF;
 INSERT INTO optic_source.provider(provider_key,display_name,origin)
 VALUES('optic-journal-fixture','Journal fixture','EXTERNAL') RETURNING provider_id INTO p;
 INSERT INTO optic_source.collection(provider_id,collection_key,adapter_key)
 VALUES(p,'fixture','fixture') RETURNING collection_id INTO c;
 INSERT INTO optic_source.collection_policy(collection_id,revision,commercial_use,redistribution,handling)
 VALUES(c,1,'ALLOWED','UNKNOWN','LOCAL_ONLY') RETURNING policy_id INTO pol;
 INSERT INTO optic_runtime.acquisition_approval(collection_id,policy_id,policy_ref,config_sha256,process_profile,enabled)
 VALUES(c,pol,'fixture-v1',cfg,'fixture-parser-v1',true);
 INSERT INTO optic_runtime.acquisition_schedule(collection_id,next_due_at) VALUES(c,started);
 IF NOT optic_runtime.approve_acquisition('optic-journal-fixture','fixture','fixture','fixture-v1',cfg) THEN
  RAISE EXCEPTION 'valid approval denied';
 END IF;
 IF optic_runtime.approve_acquisition('optic-journal-fixture','fixture','fixture','fixture-v1',digest) THEN
  RAISE EXCEPTION 'wrong config digest approved';
 END IF;
 IF NOT optic_runtime.begin_acquisition(a,'optic-journal-fixture','fixture','fixture','fixture-v1',cfg,started,3600,60) THEN
  RAISE EXCEPTION 'valid attempt denied';
 END IF;
 IF optic_runtime.begin_acquisition(a,'optic-journal-fixture','fixture','fixture','fixture-v1',cfg,started,3600,60)
 OR optic_runtime.begin_acquisition(b,'optic-journal-fixture','fixture','fixture','fixture-v1',cfg,started,3600,60) THEN
  RAISE EXCEPTION 'duplicate or overlapping acquisition admitted';
 END IF;
 SELECT s.state INTO state_value FROM optic_runtime.acquisition_state(a) s;
 IF state_value IS DISTINCT FROM 'ACTIVE' THEN RAISE EXCEPTION 'missing active attempt'; END IF;
 finished:=clock_timestamp();
 IF NOT optic_runtime.finish_acquisition(a,cfg,started,finished,digest,7,16,NULL) THEN
  RAISE EXCEPTION 'registration failed';
 END IF;
 IF NOT optic_runtime.finish_acquisition(a,cfg,started,finished,digest,7,16,NULL) THEN
  RAISE EXCEPTION 'exact replay failed';
 END IF;
 SELECT s.state,s.retrieval_id INTO state_value,retrieval FROM optic_runtime.acquisition_state(a) s;
 IF state_value IS DISTINCT FROM 'REGISTERED' OR retrieval IS NULL THEN
  RAISE EXCEPTION 'missing registration';
 END IF;
 IF (SELECT count(*) FROM optic_runtime.processing_job j WHERE j.retrieval_id=retrieval)<>1
 OR (SELECT count(*) FROM optic_source.retrieval r WHERE r.collection_id=c)<>1
 OR NOT EXISTS (SELECT 1 FROM optic_runtime.acquisition_schedule s WHERE s.collection_id=c
  AND s.active_attempt_id IS NULL AND s.last_terminal_id=a
  AND s.next_due_at=finished+interval '3600 seconds') THEN
  RAISE EXCEPTION 'atomic registration proof failed';
 END IF;
 BEGIN
  PERFORM optic_runtime.finish_acquisition(a,cfg,started,finished,digest,8,16,NULL);
  RAISE EXCEPTION 'fixture accepted mismatched replay' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;
 END;
 IF optic_runtime.begin_acquisition(b,'optic-journal-fixture','fixture','fixture','fixture-v1',cfg,started,3600,60) THEN
  RAISE EXCEPTION 'admitted before next due time';
 END IF;
 -- Administrative fixture adjustment only; no production schedule mutation.
 UPDATE optic_runtime.acquisition_schedule SET next_due_at=clock_timestamp() WHERE collection_id=c;
 started:=clock_timestamp();
 IF NOT optic_runtime.begin_acquisition(b,'optic-journal-fixture','fixture','fixture','fixture-v1',cfg,started,3600,60) THEN
  RAISE EXCEPTION 'second attempt denied';
 END IF;
 finished:=clock_timestamp();
 IF NOT optic_runtime.finish_acquisition(b,cfg,started,finished,NULL,NULL,NULL,'ACQUISITION_OR_CUSTODY_FAILED') THEN
  RAISE EXCEPTION 'failure registration failed';
 END IF;
 IF NOT EXISTS (SELECT 1 FROM optic_runtime.acquisition_schedule s WHERE s.collection_id=c
  AND s.active_attempt_id IS NULL AND s.last_terminal_id=b AND s.next_due_at=finished+interval '60 seconds')
 OR (SELECT count(*) FROM optic_runtime.processing_job j WHERE j.collection_id=c)<>1 THEN
  RAISE EXCEPTION 'failure retry proof failed';
 END IF;
 RAISE NOTICE 'OPTIC journal fixture: PASS';
END
$test$;
ROLLBACK;
