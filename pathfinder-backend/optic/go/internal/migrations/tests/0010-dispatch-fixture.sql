-- Disposable CI only, enable the known staged fixture profile.
BEGIN;
INSERT INTO optic_runtime.acquisition_approval(collection_id,policy_id,policy_ref,config_sha256,process_profile,enabled)
VALUES(9001,9001,'fixture-policy',sha256('fixture-policy'::bytea),'fixture-v1',true);
COMMIT;
