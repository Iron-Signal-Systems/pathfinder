-- Reauthorize only the disposable pre-0011 regression fixture.
BEGIN;
INSERT INTO optic_source.provider_contract(collection_id,endpoint,process_profile,min_interval_seconds,terms_url,metadata_kind,ready,readiness_ref)
VALUES(9001,'https://example.org/fixture','fixture-v1',60,'https://example.org/terms','NONE',true,'disposable regression fixture');
UPDATE optic_source.collection_policy SET license_ref='https://example.org/terms' WHERE policy_id=9001;
SELECT optic_runtime.register_provider_binding(convert_to('{"provider":"stage-driver-fixture","key":"fixture","adapter":"fixture","enabled":true,"endpoint":"https://example.org/fixture","credential_ref":"","policy_ref":"fixture-policy","commercial_use":"ALLOWED","redistribution":"UNKNOWN","schedule_seconds":60,"timeout_seconds":30,"retry_seconds":60,"max_bytes":1048576,"max_expanded_bytes":1048576}','UTF8'),9001,'fixture-v1','disposable fixture only',120,120);
COMMIT;
