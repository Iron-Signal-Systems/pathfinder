-- Disposable CI only: two independent deliveries of the same complete
-- artifact and a third whose staged semantic proof will be deliberately bad.
BEGIN;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR optic_runtime.runtime_revision()<>9 THEN RAISE EXCEPTION 'requires disposable revision 9'; END IF;
END
$guard$;
INSERT INTO optic_source.provider(provider_id,provider_key,display_name,origin) OVERRIDING SYSTEM VALUE VALUES(9002,'publication-fixture','Publication fixture','EXTERNAL');
INSERT INTO optic_source.collection(collection_id,provider_id,collection_key,adapter_key) OVERRIDING SYSTEM VALUE VALUES(9002,9002,'fixture','fixture');
INSERT INTO optic_source.collection_policy(policy_id,collection_id,revision,commercial_use,redistribution,handling) OVERRIDING SYSTEM VALUE VALUES(9002,9002,1,'ALLOWED','UNKNOWN','LOCAL_ONLY');
INSERT INTO optic_source.artifact(artifact_id,sha256,original_bytes,stored_bytes,compression) OVERRIDING SYSTEM VALUE VALUES
 (9002,sha256(convert_to(E'ip\nnetwork\nendpoint\ndomain\nurl\nhash\ncertificate\ncve\nasn\nemail\ndomain\ndomain-revised\n','UTF8')),octet_length(convert_to(E'ip\nnetwork\nendpoint\ndomain\nurl\nhash\ncertificate\ncve\nasn\nemail\ndomain\ndomain-revised\n','UTF8')),64,'ZSTD'),
 (9004,sha256(convert_to(E'ip\nbad\n','UTF8')),octet_length(convert_to(E'ip\nbad\n','UTF8')),32,'ZSTD');
INSERT INTO optic_source.retrieval(retrieval_id,collection_id,policy_id,started_at,completed_at,outcome,artifact_id) OVERRIDING SYSTEM VALUE VALUES
 (9002,9002,9002,clock_timestamp(),clock_timestamp(),'ACQUIRED',9002),
 (9003,9002,9002,clock_timestamp(),clock_timestamp(),'ACQUIRED',9002),
 (9004,9002,9002,clock_timestamp(),clock_timestamp(),'ACQUIRED',9004);
INSERT INTO optic_runtime.processing_job(job_id,retrieval_id,collection_id,process_profile) OVERRIDING SYSTEM VALUE VALUES
 (9002,9002,9002,'fixture-v1'),(9003,9003,9002,'fixture-v1'),(9004,9004,9002,'fixture-v1');
COMMIT;
