-- Run only against the disposable upgraded database.
BEGIN;
DO $test$
DECLARE n bigint;
BEGIN
 IF (SELECT max(revision) FROM optic_runtime.schema_revision)<>28 THEN RAISE EXCEPTION 'wrong threat-only revision'; END IF;
 IF EXISTS(SELECT 1 FROM pg_trigger WHERE NOT tgisinternal AND tgname IN ('enqueue_assertion_version','enqueue_lifecycle_event','enqueue_snapshot_transition')) THEN RAISE EXCEPTION 'retired work generation remains'; END IF;
 IF EXISTS(SELECT 1 FROM optic_correlation.projection_binding WHERE enabled) THEN RAISE EXCEPTION 'projection still enabled'; END IF;
 IF EXISTS(SELECT assertion_version_id FROM optic_correlation.network_match EXCEPT SELECT assertion_version_id FROM optic_runtime.retired_evidence_pin) THEN RAISE EXCEPTION 'legacy evidence not pinned'; END IF;
 IF pg_get_viewdef('optic_runtime.obsolete_assertion_candidate'::regclass) LIKE '%optic_correlation%' OR pg_get_functiondef('optic_runtime.expire_obsolete_assertions(integer,integer)'::regprocedure) LIKE '%optic_correlation%' THEN RAISE EXCEPTION 'retention still coupled to correlation'; END IF;
 IF NOT has_function_privilege('pathfinder_optic','optic_runtime.reconcile_next_snapshot(text[],integer)','EXECUTE') THEN RAISE EXCEPTION 'provider lifecycle lost authority'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.projection_key(text,text,uuid)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.accept_verified_projection(bytea,bytea,bytea)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.correlate_incremental_network(text,text,uuid,integer,integer)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.correlate_historical_network(text,text,uuid,integer,integer,integer,integer)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.assess_next_evidence(text,text,uuid,integer)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.aggregate_next_findings(text,text,uuid,integer,integer)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.compact_historical_work(text,text,uuid,integer)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.expire_projection_window(text,text,uuid,integer)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_runtime.expire_finding(text,text,uuid,integer,integer)','EXECUTE') THEN RAISE EXCEPTION 'retired entrypoint executable'; END IF;
 SELECT count(*) INTO n FROM optic_correlation.work;
 -- A new revision of an existing disposable domain assertion must not create work.
 INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,revision,classification,mapping_profile,semantic_sha256,semantic_payload,validity_basis,domain_id)
 SELECT assertion_id,collection_id,source_record_id,999999,'fixture','fixture',sha256(convert_to('threat-only-fixture','UTF8')),'{"fixture":true}'::jsonb,'UNKNOWN',domain_id
 FROM optic_intelligence.assertion_version WHERE collection_id=9002 AND domain_id IS NOT NULL LIMIT 1;
 IF NOT FOUND OR (SELECT count(*) FROM optic_correlation.work)<>n THEN RAISE EXCEPTION 'new assertion created retired work or fixture missing'; END IF;
 RAISE NOTICE 'OPTIC threat-only isolation, evidence preservation and no new work: PASS';
END
$test$;
ROLLBACK;
