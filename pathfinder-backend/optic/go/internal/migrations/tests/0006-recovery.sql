-- Disposable OPTIC revision 6 only.
BEGIN;
DO $test$
DECLARE
 p bigint; c bigint; pol bigint; ident bytea:=decode('00000000000000000000000000000006','hex');
 cfg bytea:=sha256('schedule fixture'::bytea); started timestamptz:=clock_timestamp(); finished timestamptz;
 due timestamptz; active bytea;
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 6 THEN RAISE EXCEPTION 'requires OPTIC revision 6'; END IF;
 INSERT INTO optic_source.provider(provider_key,display_name,origin) VALUES('optic-recovery-fixture','Recovery fixture','EXTERNAL') RETURNING provider_id INTO p;
 INSERT INTO optic_source.collection(provider_id,collection_key,adapter_key) VALUES(p,'fixture','fixture') RETURNING collection_id INTO c;
 INSERT INTO optic_source.collection_policy(collection_id,revision,commercial_use,redistribution,handling) VALUES(c,1,'ALLOWED','UNKNOWN','LOCAL_ONLY') RETURNING policy_id INTO pol;
 INSERT INTO optic_runtime.acquisition_approval(collection_id,policy_id,policy_ref,config_sha256,process_profile,enabled) VALUES(c,pol,'fixture-v1',cfg,'fixture-parser',true);
 INSERT INTO optic_runtime.acquisition_schedule(collection_id,next_due_at) VALUES(c,started);
 SELECT s.next_due_at,s.active_attempt_id INTO STRICT due,active FROM optic_runtime.acquisition_schedule_state('optic-recovery-fixture','fixture','fixture','fixture-v1',cfg) s;
 IF due IS DISTINCT FROM started OR active IS NOT NULL THEN RAISE EXCEPTION 'initial schedule mismatch'; END IF;
 IF NOT optic_runtime.begin_acquisition(ident,'optic-recovery-fixture','fixture','fixture','fixture-v1',cfg,started,3600,60) THEN RAISE EXCEPTION 'begin failed'; END IF;
 SELECT s.active_attempt_id INTO STRICT active FROM optic_runtime.acquisition_schedule_state('optic-recovery-fixture','fixture','fixture','fixture-v1',cfg) s;
 IF active IS DISTINCT FROM ident THEN RAISE EXCEPTION 'active attempt not exposed'; END IF;
 finished:=clock_timestamp();
 IF NOT optic_runtime.finish_acquisition(ident,cfg,started,finished,NULL,NULL,NULL,'ACQUISITION_OR_CUSTODY_FAILED') THEN RAISE EXCEPTION 'finish failed'; END IF;
 SELECT s.next_due_at,s.active_attempt_id INTO STRICT due,active FROM optic_runtime.acquisition_schedule_state('optic-recovery-fixture','fixture','fixture','fixture-v1',cfg) s;
 IF due IS DISTINCT FROM finished+interval '60 seconds' OR active IS NOT NULL THEN RAISE EXCEPTION 'restored retry mismatch'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule_state('optic-recovery-fixture','fixture','fixture','fixture-v1',sha256('other'::bytea))) THEN RAISE EXCEPTION 'unapproved configuration exposed'; END IF;
 UPDATE optic_runtime.acquisition_approval SET enabled=false WHERE collection_id=c;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule_state('optic-recovery-fixture','fixture','fixture','fixture-v1',cfg)) THEN RAISE EXCEPTION 'disabled approval exposed'; END IF;
 RAISE NOTICE 'OPTIC schedule restoration fixture: PASS';
END
$test$;
ROLLBACK;
