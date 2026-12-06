-- Rollback-only staging validation, revision 8.
BEGIN;
DO $test$
DECLARE
 p bigint;c bigint;pol bigint;a bigint;r bigint;j bigint;
 raw bytea:=convert_to(E'#one\n#two\n','UTF8');jd jsonb;d bytea;first_record jsonb;second_record jsonb;b0 bytea;b1 bytea;bad bytea;
BEGIN
 IF current_database()<>'pathfinder_optic' OR optic_runtime.runtime_revision()<>8 THEN RAISE EXCEPTION 'requires OPTIC revision 8'; END IF;
 INSERT INTO optic_source.provider(provider_key,display_name,origin) VALUES('stage-fixture','Stage fixture','EXTERNAL') RETURNING provider_id INTO p;
 INSERT INTO optic_source.collection(provider_id,collection_key,adapter_key) VALUES(p,'fixture','fixture') RETURNING collection_id INTO c;
 INSERT INTO optic_source.collection_policy(collection_id,revision,commercial_use,redistribution,handling) VALUES(c,1,'ALLOWED','UNKNOWN','LOCAL_ONLY') RETURNING policy_id INTO pol;
 INSERT INTO optic_source.artifact(sha256,original_bytes,stored_bytes,compression) VALUES(sha256(raw),octet_length(raw),24,'ZSTD') RETURNING artifact_id INTO a;
 INSERT INTO optic_source.retrieval(collection_id,policy_id,started_at,completed_at,outcome,artifact_id) VALUES(c,pol,clock_timestamp(),clock_timestamp(),'ACQUIRED',a) RETURNING retrieval_id INTO r;
 INSERT INTO optic_runtime.processing_job(retrieval_id,collection_id,process_profile) VALUES(r,c,'fixture-v1') RETURNING job_id INTO j;
 jd:=optic_runtime.stage_job_identity(j);
 d:=sha256(convert_to(E'#one\n','UTF8'));
 first_record:=jsonb_build_object('Line',1,'Offset',0,'RawBytes',5,'RawSHA256',(SELECT jsonb_agg(get_byte(d,i) ORDER BY i) FROM generate_series(0,31)i),'Disposition','METADATA','Assertion',NULL);
 d:=sha256(convert_to(E'#two\n','UTF8'));
 second_record:=jsonb_build_object('Line',2,'Offset',5,'RawBytes',5,'RawSHA256',(SELECT jsonb_agg(get_byte(d,i) ORDER BY i) FROM generate_series(0,31)i),'Disposition','METADATA','Assertion',NULL);
 b0:=convert_to(jsonb_build_object('Job',jd,'Ordinal',0,'Records',jsonb_build_array(first_record))::text,'UTF8');
 b1:=convert_to(jsonb_build_object('Job',jd,'Ordinal',1,'Records',jsonb_build_array(second_record))::text,'UTF8');
 BEGIN
  PERFORM optic_runtime.stage_processing_batch(j,1,b1,sha256(b1));RAISE EXCEPTION 'accepted gap' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 IF NOT optic_runtime.stage_processing_batch(j,0,b0,sha256(b0)) OR NOT optic_runtime.stage_processing_batch(j,0,b0,sha256(b0)) THEN RAISE EXCEPTION 'exact stage replay failed'; END IF;
 BEGIN
  PERFORM optic_runtime.seal_processing_stage(j,1,1,0,1,5,sha256(raw));RAISE EXCEPTION 'sealed partial artifact' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 bad:=b0||convert_to(' ','UTF8');
 BEGIN
  PERFORM optic_runtime.stage_processing_batch(j,0,bad,sha256(bad));RAISE EXCEPTION 'accepted different payload' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 bad:=convert_to(jsonb_build_object('Job',jd,'Ordinal',1,'Records',jsonb_build_array(second_record||jsonb_build_object('Offset',4)))::text,'UTF8');
 BEGIN
  PERFORM optic_runtime.stage_processing_batch(j,1,bad,sha256(bad));RAISE EXCEPTION 'accepted wrong offset' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 IF NOT optic_runtime.stage_processing_batch(j,1,b1,sha256(b1)) OR NOT optic_runtime.seal_processing_stage(j,2,2,0,2,10,sha256(raw)) OR NOT optic_runtime.seal_processing_stage(j,2,2,0,2,10,sha256(raw)) THEN RAISE EXCEPTION 'complete stage proof failed'; END IF;
 BEGIN
  PERFORM optic_runtime.seal_processing_stage(j,2,2,1,1,10,sha256(raw));RAISE EXCEPTION 'accepted conflicting seal' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 IF EXISTS(SELECT 1 FROM optic_source.source_record WHERE retrieval_id=r) OR EXISTS(SELECT 1 FROM optic_intelligence.assertion WHERE collection_id=c) OR EXISTS(SELECT 1 FROM optic_runtime.processing_batch WHERE job_id=j) THEN RAISE EXCEPTION 'private stage published accepted data'; END IF;
 RAISE NOTICE 'OPTIC private staging fixture: PASS';
END
$test$;
ROLLBACK;
