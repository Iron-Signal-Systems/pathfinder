-- Rollback-only correlation fixture, using actual authenticated observation
-- rows and the previously accepted disposable provider job.
BEGIN;
DO $test$
DECLARE a bigint; v bigint; ip bigint; net bigint; sr bigint; b bigint; i integer; result record;
BEGIN
 SELECT binding_id INTO STRICT b FROM optic_correlation.projection_binding WHERE authority='projection-fixture' AND scope='ci-optic';
 SELECT source_record_id INTO STRICT sr FROM optic_source.source_record WHERE retrieval_id=9001 AND record_locator='line:2';
 INSERT INTO optic_lifecycle.snapshot_receipt(job_id,collection_id,retrieval_id,retrieved_at,member_count,changed_count,absent_count)
 SELECT 9001,9001,9001,completed_at,4,4,1 FROM optic_source.retrieval WHERE retrieval_id=9001;
 FOR i IN 1..5 LOOP
  ip:=NULL;net:=NULL;
  IF i=1 THEN
   INSERT INTO optic_intelligence.ip_address(normalization_profile,address) VALUES('optic-native-v1','192.0.2.1') ON CONFLICT DO NOTHING;
   SELECT ip_address_id INTO STRICT ip FROM optic_intelligence.ip_address WHERE normalization_profile='optic-native-v1' AND address='192.0.2.1'::inet;
  ELSE
   INSERT INTO optic_intelligence.network_range(normalization_profile,network)
   VALUES('optic-native-v1',CASE i WHEN 2 THEN '192.0.2.0/24' WHEN 3 THEN '2001:db8::/32' WHEN 4 THEN '198.51.100.0/24' ELSE '192.0.0.0/16' END::cidr) ON CONFLICT DO NOTHING;
   SELECT network_range_id INTO STRICT net FROM optic_intelligence.network_range WHERE normalization_profile='optic-native-v1' AND network=CASE i WHEN 2 THEN '192.0.2.0/24' WHEN 3 THEN '2001:db8::/32' WHEN 4 THEN '198.51.100.0/24' ELSE '192.0.0.0/16' END::cidr;
  END IF;
  INSERT INTO optic_intelligence.assertion(collection_id,source_assertion_key,identity_profile)
  VALUES(9001,'network-fixture-'||i,'test-network-v1') RETURNING assertion_id INTO a;
  INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,revision,classification,mapping_profile,semantic_sha256,validity_basis,ip_address_id,network_range_id,semantic_payload)
  VALUES(a,9001,sr,1,'TEST_NETWORK','test-network-v1',sha256(convert_to('network-fixture-'||i,'UTF8')),'UNKNOWN',ip,net,'{}'::jsonb) RETURNING assertion_version_id INTO v;
  INSERT INTO optic_lifecycle.snapshot_member(assertion_id,collection_id,assertion_version_id,first_listed_job,last_listed_job,evaluated_job,listed)
  VALUES(a,9001,v,9001,9001,9001,i<>5);
  INSERT INTO optic_lifecycle.snapshot_transition(job_id,collection_id,assertion_id,prior_version_id,current_version_id,transition_kind)
  VALUES(9001,9001,a,CASE WHEN i=5 THEN v ELSE NULL END,v,CASE WHEN i=5 THEN 'NOT_LISTED' ELSE 'FIRST_LISTED' END);
 END LOOP;
 BEGIN
  PERFORM optic_runtime.correlate_incremental_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,2);
  RAISE EXCEPTION 'match budget not enforced' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN
  IF SQLERRM NOT LIKE 'incremental match budget exceeded%' THEN RAISE; END IF;
 END;
 IF EXISTS(SELECT 1 FROM optic_correlation.network_match) OR EXISTS(SELECT 1 FROM optic_correlation.incremental_cursor WHERE binding_id=b) THEN RAISE EXCEPTION 'failed match budget advanced coverage'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_incremental_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10);
 IF ROW(result.sequence,result.examined,result.matched,result.inserted) IS DISTINCT FROM ROW(1::bigint,1,3::bigint,3::bigint) THEN RAISE EXCEPTION 'IPv4/IPv6 match receipt mismatch: %',result; END IF;
 IF (SELECT count(*) FROM optic_correlation.network_match WHERE observed_field='SOURCE_IP' AND rule_profile='IP_EXACT_V1')<>1
 OR (SELECT count(*) FROM optic_correlation.network_match WHERE observed_field='SOURCE_IP' AND rule_profile='CIDR_CONTAINS_V1')<>1
 OR (SELECT count(*) FROM optic_correlation.network_match WHERE observed_field='DESTINATION_IP' AND rule_profile='CIDR_CONTAINS_V1')<>1 THEN RAISE EXCEPTION 'typed evidence fields differ'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_incremental_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10);
 IF result.sequence<>2 OR result.examined<>1 OR result.matched<>0 OR result.inserted<>0 THEN RAISE EXCEPTION 'null network observation coverage'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_correlation.incremental_cursor WHERE binding_id=b AND completed_sequence=1 AND partial_records=1 AND examined_records=2) THEN RAISE EXCEPTION 'partial window checkpoint mismatch'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_incremental_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10);
 IF result.sequence<>2 OR result.examined<>1 OR result.matched<>0 OR result.inserted<>0 THEN RAISE EXCEPTION 'remaining window coverage'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.correlate_incremental_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10)) OR (SELECT count(*) FROM optic_correlation.network_match)<>3 THEN RAISE EXCEPTION 'completed coverage replay'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_correlation.incremental_cursor WHERE binding_id=b AND completed_sequence=2 AND partial_records=0 AND examined_records=3 AND inserted_matches=3) THEN RAISE EXCEPTION 'final checkpoint mismatch'; END IF;
 IF NOT has_function_privilege('pathfinder_optic','optic_runtime.correlate_incremental_network(text,text,uuid,integer,integer)','EXECUTE') OR has_table_privilege('pathfinder_optic','optic_correlation.network_match','INSERT') OR has_table_privilege('pathfinder_optic','optic_correlation.incremental_cursor','UPDATE') THEN RAISE EXCEPTION 'correlation runtime privilege mismatch'; END IF;
 RAISE NOTICE 'OPTIC native IPv4/IPv6 correlation, match budget rollback, partial coverage and replay: PASS';
 -- New intelligence arrives AFTER A has finished its existing coverage.
 INSERT INTO optic_intelligence.network_range(normalization_profile,network) VALUES('optic-native-v1','192.0.2.0/25') ON CONFLICT DO NOTHING;
 SELECT network_range_id INTO STRICT net FROM optic_intelligence.network_range WHERE normalization_profile='optic-native-v1' AND network='192.0.2.0/25'::cidr;
 INSERT INTO optic_intelligence.assertion(collection_id,source_assertion_key,identity_profile)
 VALUES(9001,'network-fixture-late','test-network-v1') RETURNING assertion_id INTO a;
 INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,revision,classification,mapping_profile,semantic_sha256,validity_basis,network_range_id,semantic_payload)
 VALUES(a,9001,sr,1,'TEST_NETWORK','test-network-v1',sha256(convert_to('network-fixture-late','UTF8')),'UNKNOWN',net,'{}'::jsonb) RETURNING assertion_version_id INTO v;
 INSERT INTO optic_lifecycle.snapshot_member(assertion_id,collection_id,assertion_version_id,first_listed_job,last_listed_job,evaluated_job,listed)
 VALUES(a,9001,v,9001,9001,9001,true);
 INSERT INTO optic_lifecycle.snapshot_transition(job_id,collection_id,assertion_id,current_version_id,transition_kind)
 VALUES(9001,9001,a,v,'FIRST_LISTED');
 BEGIN
  PERFORM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,3,10,0);
  RAISE EXCEPTION 'historical match budget not enforced' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN
  IF SQLERRM NOT LIKE 'historical match budget exceeded%' THEN RAISE; END IF;
 END;
 IF EXISTS(SELECT 1 FROM optic_correlation.historical_run) OR (SELECT count(*) FROM optic_correlation.network_match)<>3 THEN RAISE EXCEPTION 'failed historical budget advanced coverage'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10,10,0);
 IF result.sequence<>1 OR result.examined<>1 OR result.eligible<>1 OR result.matched<>4 OR result.inserted<>1 OR result.finished THEN RAISE EXCEPTION 'historical overlap receipt mismatch: %',result; END IF;
 IF (SELECT count(*) FROM optic_correlation.historical_run_work)<>5 OR (SELECT count(*) FROM optic_correlation.network_match)<>4 OR NOT EXISTS(SELECT 1 FROM optic_correlation.network_match WHERE assertion_version_id=v AND observed_field='SOURCE_IP') THEN RAISE EXCEPTION 'historical grouped work or late match mismatch'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.compact_historical_work('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1)) THEN RAISE EXCEPTION 'active historical run compacted'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10,10,1);
 IF result.sequence<>2 OR result.examined<>1 OR result.eligible<>1 OR result.matched<>0 OR result.finished THEN RAISE EXCEPTION 'historical partial or pinned lookback mismatch'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10,10,1);
 IF result.sequence<>2 OR result.examined<>1 OR NOT result.finished THEN RAISE EXCEPTION 'historical final coverage mismatch'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10,10,0)) OR (SELECT count(*) FROM optic_correlation.network_match)<>4 THEN RAISE EXCEPTION 'historical completion replay'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_correlation.historical_run WHERE binding_id=b AND horizon_sequence=2 AND completed_sequence=2 AND partial_records=0 AND examined_records=3 AND eligible_records=3 AND inserted_matches=1 AND cutoff_ns IS NULL AND completed_at IS NOT NULL) THEN RAISE EXCEPTION 'historical durable run proof'; END IF;
 IF EXISTS(SELECT 1 FROM optic_correlation.work w JOIN optic_correlation.historical_run_work rw USING(work_id) WHERE w.completed_at IS NOT NULL) THEN RAISE EXCEPTION 'historical network work erased other obligations'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.compact_historical_work('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1)) THEN RAISE EXCEPTION 'fresh historical run compacted'; END IF;
 UPDATE optic_correlation.historical_run SET started_at=statement_timestamp()-interval '31 days',completed_at=statement_timestamp()-interval '30 days' WHERE binding_id=b;
 SELECT * INTO STRICT result FROM optic_runtime.compact_historical_work('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',7);
 IF result.removed_work_links<>5 OR EXISTS(SELECT 1 FROM optic_correlation.historical_run_work)
 OR NOT EXISTS(SELECT 1 FROM optic_correlation.historical_run h WHERE h.run_id=result.run_id AND cardinality(h.compacted_work_ids)=5 AND h.examined_records=3 AND h.inserted_matches=1 AND h.compacted_work_ids=ARRAY(SELECT w.work_id FROM optic_correlation.work w JOIN optic_lifecycle.snapshot_transition t ON t.transition_id=w.snapshot_transition_id WHERE t.transition_kind='FIRST_LISTED' ORDER BY w.work_id))
 OR EXISTS(SELECT 1 FROM optic_correlation.work WHERE completed_at IS NOT NULL) THEN RAISE EXCEPTION 'compacted historical coverage mismatch'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.compact_historical_work('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',7))
 OR EXISTS(SELECT 1 FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,10,10,0)) THEN RAISE EXCEPTION 'compacted work replay'; END IF;
 IF NOT has_function_privilege('pathfinder_optic','optic_runtime.compact_historical_work(text,text,uuid,integer)','EXECUTE') OR has_table_privilege('pathfinder_optic','optic_correlation.historical_run','UPDATE') THEN RAISE EXCEPTION 'historical compaction authority'; END IF;
 RAISE NOTICE 'OPTIC completed historical work compaction and replay protection: PASS';
 RAISE NOTICE 'OPTIC historical grouped scan, late intelligence, A/B deduplication, pinned coverage, budget rollback and replay: PASS';
END
$test$;
ROLLBACK;
