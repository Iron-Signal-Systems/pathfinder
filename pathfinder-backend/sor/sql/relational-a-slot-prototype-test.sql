-- Run in the same rolled-back disposable transaction as prototype DDL.
-- Seed uses the typed fixture (one actual observation plus children).
UPDATE pathfinder.sensor_batch SET record_count=1 WHERE wire_batch_id='retention-test-001';
DO $test$
DECLARE b uuid:='00000000-0000-0000-0000-000000000012'; other uuid:='00000000-0000-0000-0000-000000000022'; s record; t record; n bigint;
BEGIN
 IF (SELECT count(*) FROM pathfinder_slot_lab.slot)<>8 THEN RAISE EXCEPTION 'initial slot count'; END IF;
 SELECT * INTO STRICT s FROM pathfinder_slot_lab.reserve(b,repeat('a',64),1);
 IF s.slot_id<>1 OR s.generation<>1 THEN RAISE EXCEPTION 'first allocation'; END IF;
 INSERT INTO pathfinder_slot_lab_1.sensor_observation SELECT * FROM pathfinder.sensor_observation WHERE batch_id=b;
 INSERT INTO pathfinder_slot_lab_1.sensor_dns_question SELECT * FROM pathfinder.sensor_dns_question;
 INSERT INTO pathfinder_slot_lab_1.sensor_dns_record SELECT * FROM pathfinder.sensor_dns_record;
 -- Second slot holds an independent original; reuse the real typed row
 -- with independent identity and batch metadata.
 INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 SELECT other,sensor_id,stream,'slot-lab-second',schema_version,payload_sha256,payload_bytes,1,preserved_at,'slot-lab-second',first_observed_at,last_observed_at
 FROM pathfinder.sensor_batch WHERE batch_id=b;
 SELECT * INTO STRICT t FROM pathfinder_slot_lab.reserve(other,repeat('b',64),1);
 IF t.slot_id<>2 THEN RAISE EXCEPTION 'second allocation'; END IF;
 INSERT INTO pathfinder_slot_lab_2.sensor_observation
 SELECT (jsonb_populate_record(NULL::pathfinder_slot_lab_2.sensor_observation,to_jsonb(o)||jsonb_build_object('batch_id',other,'observation_id','00000000-0000-0000-0000-000000000023'))).* FROM pathfinder.sensor_observation o WHERE batch_id=b;
 BEGIN
  INSERT INTO pathfinder_slot_lab_2.sensor_dns_question SELECT * FROM pathfinder.sensor_dns_question;
  RAISE EXCEPTION 'cross-slot FK accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 PERFORM pathfinder_slot_lab.seal(1,1);
 BEGIN
  PERFORM pathfinder_slot_lab.reclaim(1,1);
  RAISE EXCEPTION 'unfinished slot reclaimed';
 EXCEPTION WHEN raise_exception THEN IF SQLERRM<>'slot contains unfinished members' THEN RAISE; END IF; END;
 BEGIN
  PERFORM pathfinder_slot_lab.authorize(b,1,1,repeat('a',64));
  RAISE EXCEPTION 'absent C accepted';
 EXCEPTION WHEN raise_exception THEN IF SQLERRM<>'incomplete or mismatched C coverage' THEN RAISE; END IF; END;
 -- Synthetic C ledger is fixture-only; not a substitute for B/C proofs.
 INSERT INTO pathfinder_c_retained.batch_completion(batch_id,receipt_proof,contract_sha256,source_records,summarized_records,individual_records)
 VALUES(b,repeat('a',64),pathfinder_c_retained.retained_contract(),1,0,1);
 BEGIN
  PERFORM pathfinder_slot_lab.authorize(b,1,1,repeat('f',64));
  RAISE EXCEPTION 'wrong pin accepted';
 EXCEPTION WHEN raise_exception THEN IF SQLERRM<>'incomplete or mismatched C coverage' THEN RAISE; END IF; END;
 PERFORM pathfinder_slot_lab.authorize(b,1,1,repeat('a',64));
 -- Rollback restores data, ledger and generation together.
 BEGIN
  n:=pathfinder_slot_lab.reclaim(1,1);
  IF n<>1 OR EXISTS(SELECT 1 FROM pathfinder_slot_lab_1.sensor_dns_question) THEN RAISE EXCEPTION 'truncate failed'; END IF;
  RAISE EXCEPTION 'fixture rollback';
 EXCEPTION WHEN raise_exception THEN IF SQLERRM<>'fixture rollback' THEN RAISE; END IF; END;
 IF (SELECT count(*) FROM pathfinder_slot_lab_1.sensor_observation)<>1 OR
    (SELECT generation FROM pathfinder_slot_lab.slot WHERE id=1)<>1 OR
    EXISTS(SELECT 1 FROM pathfinder_slot_lab.member WHERE batch_id=b AND reclaimed_at IS NOT NULL)
 THEN RAISE EXCEPTION 'rollback lost slot evidence'; END IF;
 n:=pathfinder_slot_lab.reclaim(1,1);
 IF n<>1 OR EXISTS(SELECT 1 FROM pathfinder_slot_lab_1.sensor_observation)
 OR EXISTS(SELECT 1 FROM pathfinder_slot_lab_1.sensor_dns_question)
 OR (SELECT count(*) FROM pathfinder_slot_lab_2.sensor_observation)<>1
 OR (SELECT generation FROM pathfinder_slot_lab.slot WHERE id=1)<>2
 OR NOT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member WHERE batch_id=b AND reclaimed_at IS NOT NULL)
 THEN RAISE EXCEPTION 'slot retirement not isolated'; END IF;
 BEGIN
  PERFORM pathfinder_slot_lab.reclaim(1,1);
  RAISE EXCEPTION 'stale generation reclaimed';
 EXCEPTION WHEN raise_exception THEN IF SQLERRM<>'stale or unsealed slot' THEN RAISE; END IF; END;
END $test$;
SELECT 'A_SLOT_PROTOTYPE_PASS' AS result;

-- Management fixture: occupy every slot with a bounded original,
-- force age-based sealing, then grow once and stop at the configured cap.
-- All changes remain in the disposable rollback transaction.
DO $manage$
DECLARE i integer; b uuid; picked record; p record;
BEGIN
 -- Slot 2 is occupied by the preceding isolation fixture.
 FOR i IN 1..8 LOOP
  IF i=2 THEN CONTINUE; END IF;
  b:=('00000000-0000-0000-0000-'||lpad((100+i)::text,12,'0'))::uuid;
  INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
  SELECT b,sensor_id,stream,'slot-lab-manage-'||i,schema_version,payload_sha256,payload_bytes,1,preserved_at,'slot-lab-manage-'||i,first_observed_at,last_observed_at
  FROM pathfinder.sensor_batch WHERE wire_batch_id='retention-test-001';
  SELECT * INTO STRICT picked FROM pathfinder_slot_lab.reserve(b,repeat('c',64),1);
 END LOOP;
 UPDATE pathfinder_slot_lab.slot SET opened_at=clock_timestamp()-interval '2 minutes' WHERE state='open';
 SELECT * INTO STRICT p FROM pathfinder_slot_lab.manage(9,100,1073741824,interval '1 minute',1,123);
 IF p.sealed<>8 OR p.provisioned<>1 OR p.blocked OR (SELECT count(*) FROM pathfinder_slot_lab.slot)<>9
 THEN RAISE EXCEPTION 'adaptive slot growth mismatch: %',p; END IF;
 b:='00000000-0000-0000-0000-000000000199';
 INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 SELECT b,sensor_id,stream,'slot-lab-cap',schema_version,payload_sha256,payload_bytes,1,preserved_at,'slot-lab-cap',first_observed_at,last_observed_at
 FROM pathfinder.sensor_batch WHERE wire_batch_id='retention-test-001';
 SELECT * INTO STRICT picked FROM pathfinder_slot_lab.reserve(b,repeat('d',64),1,false,123);
 IF picked.slot_id<>9 THEN RAISE EXCEPTION 'new slot not allocated'; END IF;
 SELECT * INTO STRICT p FROM pathfinder_slot_lab.manage(9,100,123,interval '1 minute',1,123);
 IF p.sealed<>1 OR p.provisioned<>0 OR NOT p.blocked THEN RAISE EXCEPTION 'slot cap not enforced: %',p; END IF;
END $manage$;
SELECT 'A_SLOT_MANAGER_PROTOTYPE_PASS' AS result;

-- All nine active slots are sealed by the previous fixture. Offline
-- provision one more, then prove restricted runtime logical activation
-- and capacity backpressure without granting any DDL authority.
SELECT pathfinder_slot_lab.provision(10);
UPDATE pathfinder_slot_lab.slot SET enabled=false WHERE id=10;
SET LOCAL ROLE pf_retained_a;
DO $native_manager$
DECLARE p record;
BEGIN
 SELECT * INTO STRICT p FROM pathfinder_slot_lab.manage_native(1000000,1073741824);
 IF p.activated<>1 OR p.blocked THEN RAISE EXCEPTION 'restricted activation mismatch: %',p; END IF;
 SELECT * INTO STRICT p FROM pathfinder_slot_lab.manage_native(1000000,1073741824);
 IF p.activated<>0 OR p.blocked THEN RAISE EXCEPTION 'unnecessary activation: %',p; END IF;
END $native_manager$;
RESET ROLE;
DO $native_manager_check$
BEGIN
 IF (SELECT count(*) FROM pathfinder_slot_lab.slot)<>10 OR NOT (SELECT enabled FROM pathfinder_slot_lab.slot WHERE id=10)
 THEN RAISE EXCEPTION 'runtime changed physical roster or failed activation'; END IF;
END $native_manager_check$;
SELECT 'A_SLOT_RUNTIME_MANAGER_PASS' AS result;
