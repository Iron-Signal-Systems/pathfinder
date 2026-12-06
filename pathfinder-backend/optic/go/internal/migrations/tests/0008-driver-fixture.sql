-- ONLY for disposable CI database; leaves known IDs for Go socket test.
BEGIN;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR optic_runtime.runtime_revision()<>8 THEN RAISE EXCEPTION 'requires disposable OPTIC revision 8'; END IF;
END
$guard$;
INSERT INTO optic_source.provider(provider_id,provider_key,display_name,origin) OVERRIDING SYSTEM VALUE VALUES(9001,'stage-driver-fixture','Stage driver fixture','EXTERNAL');
INSERT INTO optic_source.collection(collection_id,provider_id,collection_key,adapter_key) OVERRIDING SYSTEM VALUE VALUES(9001,9001,'fixture','fixture');
INSERT INTO optic_source.collection_policy(policy_id,collection_id,revision,commercial_use,redistribution,handling) OVERRIDING SYSTEM VALUE VALUES(9001,9001,1,'ALLOWED','UNKNOWN','LOCAL_ONLY');
INSERT INTO optic_source.artifact(artifact_id,sha256,original_bytes,stored_bytes,compression) OVERRIDING SYSTEM VALUE VALUES(9001,sha256(convert_to(E'#driver\nexample.org\n','UTF8')),octet_length(convert_to(E'#driver\nexample.org\n','UTF8')),32,'ZSTD');
INSERT INTO optic_source.retrieval(retrieval_id,collection_id,policy_id,started_at,completed_at,outcome,artifact_id) OVERRIDING SYSTEM VALUE VALUES(9001,9001,9001,clock_timestamp(),clock_timestamp(),'ACQUIRED',9001);
INSERT INTO optic_runtime.processing_job(job_id,retrieval_id,collection_id,process_profile) OVERRIDING SYSTEM VALUE VALUES(9001,9001,9001,'fixture-v1');
COMMIT;
