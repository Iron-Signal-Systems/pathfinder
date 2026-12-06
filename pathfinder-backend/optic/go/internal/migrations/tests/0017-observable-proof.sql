-- Rollback-only proof using the actual signed projection fixture.
BEGIN;
DO $test$
DECLARE a bigint; v bigint; ip bigint; ep bigint; dn bigint; sr bigint; b bigint; i integer; result record; fid bigint; rev bigint; original text;
BEGIN
 IF optic_correlation.observed_domain('Example.ORG.') IS DISTINCT FROM 'example.org'
 OR optic_correlation.observed_domain('EXAMPLE.org') IS DISTINCT FROM 'example.org'
 OR optic_correlation.observed_domain('example.org..') IS NOT NULL
 OR optic_correlation.observed_domain('*.example.org') IS NOT NULL
 OR optic_correlation.observed_domain('192.0.2.1') IS NOT NULL
 OR optic_correlation.observed_domain('999.999.999.999') IS NOT NULL
 OR optic_correlation.observed_domain('xn--test.org') IS NOT NULL
 OR optic_correlation.observed_domain('a_b.example.org') IS NOT NULL
 OR optic_correlation.observed_domain(repeat('a',64)||'.org') IS NOT NULL
 OR optic_correlation.observed_transport('tcp') IS DISTINCT FROM 6::smallint
 OR optic_correlation.observed_transport('udp') IS DISTINCT FROM 17::smallint
 OR optic_correlation.observed_transport('not_known') IS NOT NULL THEN
  RAISE EXCEPTION 'observed normalization mismatch';
 END IF;
 SELECT binding_id INTO STRICT b FROM optic_correlation.projection_binding WHERE authority='projection-fixture' AND scope='ci-optic';
 SELECT source_record_id INTO STRICT sr FROM optic_source.source_record WHERE retrieval_id=9001 AND record_locator='line:2';
 INSERT INTO optic_lifecycle.snapshot_receipt(job_id,collection_id,retrieval_id,retrieved_at,member_count,changed_count,absent_count)
 SELECT 9001,9001,9001,completed_at,6,6,0 FROM optic_source.retrieval WHERE retrieval_id=9001;
 INSERT INTO optic_intelligence.ip_address(normalization_profile,address) VALUES('optic-native-v1','2001:db8::1') ON CONFLICT DO NOTHING;
 SELECT ip_address_id INTO STRICT ip FROM optic_intelligence.ip_address WHERE normalization_profile='optic-native-v1' AND address='2001:db8::1'::inet;
 FOR i IN 1..8 LOOP
  ep:=NULL;dn:=NULL;
  IF i IN (1,2,7) THEN
   INSERT INTO optic_intelligence.domain_name(normalization_profile,canonical_name)
   VALUES('optic-native-v1',CASE WHEN i=2 THEN 'org' ELSE 'example.org' END) ON CONFLICT DO NOTHING;
   SELECT domain_id INTO STRICT dn FROM optic_intelligence.domain_name WHERE normalization_profile='optic-native-v1' AND canonical_name=CASE WHEN i=2 THEN 'org' ELSE 'example.org' END;
  ELSE
   INSERT INTO optic_intelligence.endpoint(ip_address_id,port,protocol)
   VALUES(ip,CASE WHEN i=6 THEN 444 ELSE 443 END,CASE WHEN i=4 THEN -1 WHEN i=5 THEN 17 ELSE 6 END) ON CONFLICT DO NOTHING;
   SELECT endpoint_id INTO STRICT ep FROM optic_intelligence.endpoint WHERE ip_address_id=ip AND port=CASE WHEN i=6 THEN 444 ELSE 443 END AND protocol=CASE WHEN i=4 THEN -1 WHEN i=5 THEN 17 ELSE 6 END;
  END IF;
  INSERT INTO optic_intelligence.assertion(collection_id,source_assertion_key,identity_profile)
  VALUES(9001,'observable-fixture-'||i,'test-observable-v1') RETURNING assertion_id INTO a;
  INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,revision,classification,mapping_profile,semantic_sha256,validity_basis,domain_id,endpoint_id,semantic_payload)
  VALUES(a,9001,sr,1,'TEST_OBSERVABLE','test-observable-v1',sha256(convert_to('observable-fixture-'||i,'UTF8')),'UNKNOWN',dn,ep,'{}'::jsonb) RETURNING assertion_version_id INTO v;
  INSERT INTO optic_lifecycle.snapshot_member(assertion_id,collection_id,assertion_version_id,first_listed_job,last_listed_job,evaluated_job,listed)
  VALUES(a,9001,v,9001,9001,9001,true);
  INSERT INTO optic_lifecycle.snapshot_transition(job_id,collection_id,assertion_id,current_version_id,transition_kind)
  VALUES(9001,9001,a,v,'FIRST_LISTED');
  -- A evaluates the first six indicators. The last two arrive after its
  -- entire accepted observation horizon, so only B can add their matches.
  IF i=6 THEN
   SELECT * INTO STRICT result FROM optic_runtime.correlate_incremental_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096,100);
   IF result.sequence<>1 OR result.matched<>4 OR result.inserted<>4 THEN RAISE EXCEPTION 'observable A receipt mismatch: %',result; END IF;
   SELECT * INTO STRICT result FROM optic_runtime.correlate_incremental_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096,100);
   IF result.sequence<>2 OR result.examined<>2 OR result.matched<>0 OR result.inserted<>0 THEN RAISE EXCEPTION 'observable A null coverage mismatch'; END IF;
  END IF;
 END LOOP;
 IF (SELECT count(*) FROM optic_correlation.network_match WHERE observed_field='DNS_QUERY' AND rule_profile='DOMAIN_EXACT_V1')<>1
 OR (SELECT count(*) FROM optic_correlation.network_match WHERE observed_field='TLS_SNI' AND rule_profile='DOMAIN_EXACT_V1')<>1
 OR (SELECT count(*) FROM optic_correlation.network_match WHERE observed_field='DESTINATION_ENDPOINT' AND rule_profile='ENDPOINT_EXACT_V1')<>2
 OR EXISTS(SELECT 1 FROM optic_correlation.network_match WHERE observed_field='SOURCE_ENDPOINT') THEN RAISE EXCEPTION 'observable A typed fields mismatch'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096,100,20,0);
 IF result.sequence<>1 OR result.matched<>7 OR result.inserted<>3 OR result.finished THEN RAISE EXCEPTION 'observable B overlap mismatch: %',result; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096,100,20,0);
 IF result.sequence<>2 OR result.examined<>2 OR result.matched<>0 OR NOT result.finished THEN RAISE EXCEPTION 'observable B completion mismatch'; END IF;
 IF (SELECT count(*) FROM optic_correlation.network_match)<>7 OR (SELECT count(*) FROM optic_correlation.historical_run_work)<>8 THEN RAISE EXCEPTION 'observable A/B deduplication or grouped work mismatch'; END IF;
 IF EXISTS(SELECT 1 FROM optic_correlation.network_match m JOIN optic_intelligence.assertion_version av USING(assertion_version_id) JOIN optic_intelligence.assertion a USING(assertion_id,collection_id) WHERE a.source_assertion_key IN ('observable-fixture-2','observable-fixture-5','observable-fixture-6')) THEN RAISE EXCEPTION 'unsupported suffix, protocol or port matched'; END IF;
 RAISE NOTICE 'OPTIC DNS/SNI/endpoint exact rules, negative cases, A/B overlap and late intelligence: PASS';
 IF (SELECT count(*) FROM optic_assessment.pending)<>7 THEN RAISE EXCEPTION 'assessment exact work coverage'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.assess_next_evidence('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',3);
 IF result.assessed<>3 OR (SELECT count(*) FROM optic_assessment.pending)<>4 OR (SELECT count(*) FROM optic_assessment.evidence)<>3 THEN RAISE EXCEPTION 'assessment bounded acceptance'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.assess_next_evidence('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096);
 IF result.assessed<>4 OR EXISTS(SELECT 1 FROM optic_assessment.pending) OR (SELECT count(*) FROM optic_assessment.evidence)<>7 THEN RAISE EXCEPTION 'assessment final acceptance'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.assess_next_evidence('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096)) OR EXISTS(SELECT 1 FROM optic_assessment.evidence WHERE NOT authorized OR membership<>'LISTED' OR validity_basis<>'UNKNOWN' OR event_validity<>'UNKNOWN' OR release_freshness<>'UNVERIFIED' OR disposition NOT IN ('SOURCE_FRESHNESS_UNVERIFIED','SOURCE_STALE')) THEN RAISE EXCEPTION 'assessment replay or unsupported inference'; END IF;
 IF NOT has_function_privilege('pathfinder_optic','optic_runtime.assess_next_evidence(text,text,uuid,integer)','EXECUTE') OR has_table_privilege('pathfinder_optic','optic_assessment.evidence','INSERT') THEN RAISE EXCEPTION 'assessment role authority'; END IF;
 RAISE NOTICE 'OPTIC bounded evidence assessment, unknown validity, exact work and replay: PASS';
 IF (SELECT count(*) FROM optic_assessment.finding_pending)<>7 THEN RAISE EXCEPTION 'finding queue coverage'; END IF;
 FOR i IN 1..7 LOOP
  SELECT * INTO STRICT result FROM optic_runtime.aggregate_next_findings('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,24);
  IF result.assigned<>1 OR result.findings<>1 OR result.new_observations NOT BETWEEN 0 AND 1 THEN RAISE EXCEPTION 'finding bounded receipt'; END IF;
 END LOOP;
 IF EXISTS(SELECT 1 FROM optic_assessment.finding_pending) OR (SELECT count(*) FROM optic_assessment.finding_evidence)<>7
 OR (SELECT count(*) FROM optic_assessment.finding)<>3
 OR (SELECT sum(evidence_count) FROM optic_assessment.finding)<>7
 OR (SELECT sum(observation_count) FROM optic_assessment.finding)<>3
 OR EXISTS(SELECT 1 FROM optic_assessment.finding WHERE first_seen_ns<>1796570000000000001 OR last_seen_ns<>first_seen_ns OR investigation_status<>'NEW')
 OR EXISTS(SELECT 1 FROM optic_assessment.finding_sources WHERE provider_count<>1 OR collection_count<>1 OR independent_source_count IS NOT NULL)
 THEN RAISE EXCEPTION 'finding attribution or unique observation count'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.aggregate_next_findings('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096,24)) THEN RAISE EXCEPTION 'finding replay'; END IF;
 BEGIN
  PERFORM optic_runtime.aggregate_next_findings('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,12);
  RAISE EXCEPTION 'finding grouping change accepted' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN
  IF SQLERRM NOT LIKE 'finding grouping policy changed%' THEN RAISE; END IF;
 END;
 IF NOT has_function_privilege('pathfinder_optic','optic_runtime.aggregate_next_findings(text,text,uuid,integer,integer)','EXECUTE') OR has_table_privilege('pathfinder_optic','optic_assessment.finding','UPDATE') THEN RAISE EXCEPTION 'finding runtime role authority'; END IF;
 RAISE NOTICE 'OPTIC finding aggregation, distinct observation counts, provider attribution and replay: PASS';
 SELECT finding_id INTO STRICT fid FROM optic_assessment.finding WHERE observed_field='DNS_QUERY';
 IF optic_assessment.decide_finding(fid,0,'00000000-0000-4000-8000-000000000101','INVESTIGATING','review evidence')<>1 THEN RAISE EXCEPTION 'investigation start'; END IF;
 IF optic_assessment.decide_finding(fid,1,'00000000-0000-4000-8000-000000000102','RESOLVED','review completed')<>2 THEN RAISE EXCEPTION 'investigation resolve'; END IF;
 IF optic_assessment.decide_finding(fid,0,'00000000-0000-4000-8000-000000000101','INVESTIGATING','review evidence')<>1 OR (SELECT count(*) FROM optic_assessment.finding_decision WHERE finding_id=fid)<>2 THEN RAISE EXCEPTION 'investigation exact replay'; END IF;
 BEGIN
  PERFORM optic_assessment.decide_finding(fid,1,'00000000-0000-4000-8000-000000000103','INVESTIGATING','stale revision');
  RAISE EXCEPTION 'accepted stale revision' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN IF SQLERRM<>'stale investigation revision' THEN RAISE; END IF; END;
 BEGIN
  PERFORM optic_assessment.decide_finding(fid,0,'00000000-0000-4000-8000-000000000101','INVESTIGATING','conflicting reason');
  RAISE EXCEPTION 'accepted conflicting replay' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN IF SQLERRM<>'conflicting finding decision replay' THEN RAISE; END IF; END;
 -- A source update is visible immediately, but does not rewrite initial
 -- assessments or change the resolved investigation.
 UPDATE optic_lifecycle.snapshot_member SET listed=false WHERE collection_id=9001;
 IF (SELECT count(*) FROM optic_assessment.finding_current_evidence WHERE finding_id=fid AND current_disposition='MEMBERSHIP_NOT_CURRENT' AND original_disposition IN ('SOURCE_FRESHNESS_UNVERIFIED','SOURCE_STALE'))<>2 THEN RAISE EXCEPTION 'current membership not reflected'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_assessment.finding_investigation WHERE finding_id=fid AND investigation_status='RESOLVED' AND investigation_revision=2 AND observations_since_closure=0 AND evidence_since_closure=0 AND NOT later_event_since_closure) THEN RAISE EXCEPTION 'provider change modified investigation'; END IF;
 UPDATE optic_lifecycle.snapshot_member SET listed=true WHERE collection_id=9001;
 UPDATE optic_lifecycle.snapshot_receipt SET retrieved_at=statement_timestamp()-interval '90 days',released_at=statement_timestamp()-interval '90 days' WHERE job_id=9001;
 IF (SELECT count(*) FROM optic_assessment.current_evidence WHERE current_disposition='SOURCE_STALE' AND membership='LISTED')<>7 THEN RAISE EXCEPTION 'current freshness not reflected'; END IF;
 UPDATE optic_runtime.acquisition_approval SET enabled=false WHERE collection_id=9001;
 IF (SELECT count(*) FROM optic_assessment.current_evidence WHERE current_disposition='AUTHORITY_UNVERIFIED')<>7 THEN RAISE EXCEPTION 'current authorization not reflected'; END IF;
 IF optic_assessment.decide_finding(fid,2,'00000000-0000-4000-8000-000000000104','INVESTIGATING','explicit reopening')<>3 THEN RAISE EXCEPTION 'investigation reopen'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_assessment.finding WHERE finding_id=fid AND investigation_status='INVESTIGATING' AND investigation_revision=3) OR (SELECT count(*) FROM optic_assessment.finding_decision WHERE finding_id=fid AND actor=session_user)<>3 OR EXISTS(SELECT 1 FROM optic_assessment.evidence WHERE membership<>'LISTED' OR NOT authorized) THEN RAISE EXCEPTION 'decision audit or original assessment changed'; END IF;
 IF has_function_privilege('pathfinder_optic','optic_assessment.decide_finding(bigint,bigint,uuid,text,text)','EXECUTE') OR has_table_privilege('pathfinder_optic','optic_assessment.finding_decision','INSERT') OR has_table_privilege('pathfinder_optic','optic_assessment.finding_current_evidence','SELECT') THEN RAISE EXCEPTION 'investigation owner authority'; END IF;
 RAISE NOTICE 'OPTIC current reassessment, original evidence preservation, audited decisions and explicit reopen: PASS';
 -- Disposable owner fixture makes two already completed windows old.
 -- The first has evidence references; only the second is eligible.
 UPDATE optic_correlation.projection_receipt SET accepted_at=statement_timestamp()-interval '100 days' WHERE binding_id=b;
 UPDATE optic_correlation.projected_observation SET observed_ns=(extract(epoch FROM statement_timestamp()-interval '100 days')*1000000000)::bigint WHERE binding_id=b;
 SELECT * INTO STRICT result FROM optic_runtime.expire_projection_window('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',90);
 IF result.sequence<>2 OR result.expired_records<>2 OR (SELECT count(*) FROM optic_correlation.projected_observation WHERE binding_id=b)<>1 OR (SELECT count(*) FROM optic_correlation.projection_receipt WHERE binding_id=b AND expired_at IS NOT NULL)<>1 THEN RAISE EXCEPTION 'projection retention coverage'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.expire_projection_window('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',90)) OR (SELECT count(*) FROM optic_assessment.finding_evidence)<>7 THEN RAISE EXCEPTION 'referenced observation expiration'; END IF;
 -- Requeue historical obligations in this rollback-only test; prove B
 -- scans the retained window and accounts for the expired receipt.
 DELETE FROM optic_correlation.historical_run_work;
 DELETE FROM optic_correlation.historical_run;
 UPDATE optic_runtime.acquisition_approval SET enabled=true WHERE collection_id=9001;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096,100,20,0);
 IF result.sequence<>1 OR result.examined<>1 OR result.expired<>0 OR result.inserted<>0 THEN RAISE EXCEPTION 'retained historical coverage'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',1,100,20,0);
 IF result.sequence<>2 OR result.examined<>0 OR result.expired<>2 OR NOT result.finished OR NOT EXISTS(SELECT 1 FROM optic_correlation.historical_run WHERE binding_id=b AND examined_records=1 AND expired_records=2 AND completed_at IS NOT NULL) THEN RAISE EXCEPTION 'expired historical coverage'; END IF;
 UPDATE optic_runtime.processing_acceptance SET accepted_at=statement_timestamp()-interval '100 days' WHERE job_id=9001;
 SELECT * INTO STRICT result FROM optic_runtime.reclaim_accepted_stage(7);
 IF result.job_id<>9001 OR result.reclaimed_bytes<=0 OR NOT EXISTS(SELECT 1 FROM optic_runtime.processing_batch WHERE job_id=9001 AND batch_ordinal=result.batch_ordinal) OR EXISTS(SELECT 1 FROM optic_runtime.processing_stage_batch WHERE job_id=9001 AND batch_ordinal=result.batch_ordinal) THEN RAISE EXCEPTION 'accepted stage reclamation'; END IF;
 IF NOT optic_runtime.accept_processing_job(9001,100,1048576) THEN RAISE EXCEPTION 'acceptance replay after reclamation'; END IF;
 RAISE NOTICE 'OPTIC retention, protected evidence, historical expired coverage and accepted stage reclamation: PASS';
 -- Keep a finding in investigation; make other findings eligible.
 UPDATE optic_assessment.finding SET updated_at=statement_timestamp()-interval '100 days';
 -- Finding timestamps retain their original grouping identity. Force only
 -- the test cutoff via an old last-update and one-day retention; the signed
 -- fixture event can be in the future on the CI clock, so move group bucket
 -- and times consistently in this disposable rollback fixture.
 UPDATE optic_assessment.finding SET first_seen_ns=(extract(epoch FROM statement_timestamp()-interval '100 days')*1000000000)::bigint,
 last_seen_ns=(extract(epoch FROM statement_timestamp()-interval '100 days')*1000000000)::bigint,
 bucket=((extract(epoch FROM statement_timestamp()-interval '100 days')*1000000000)::bigint)/(grouping_hours::bigint*3600000000000);
 FOR i IN 1..20 LOOP
  SELECT * INTO result FROM optic_runtime.expire_finding('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',90,1);
  EXIT WHEN NOT FOUND;
  IF result.evidence_removed>1 OR result.decisions_removed>1 THEN RAISE EXCEPTION 'finding purge bounds'; END IF;
 END LOOP;
 IF (SELECT count(*) FROM optic_assessment.finding)<>1 OR NOT EXISTS(SELECT 1 FROM optic_assessment.finding WHERE finding_id=fid AND investigation_status='INVESTIGATING') OR (SELECT count(*) FROM optic_correlation.network_match WHERE retired_at IS NOT NULL)<>5 OR (SELECT count(*) FROM optic_assessment.evidence)<>2 THEN RAISE EXCEPTION 'finding retention or investigation protection'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.expire_projection_window('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',90)) THEN RAISE EXCEPTION 'active investigation window reclaimed'; END IF;
 IF optic_assessment.decide_finding(fid,3,'00000000-0000-4000-8000-000000000105','RESOLVED','retention fixture closure')<>4 THEN RAISE EXCEPTION 'close retention fixture'; END IF;
 UPDATE optic_assessment.finding SET updated_at=statement_timestamp()-interval '100 days' WHERE finding_id=fid;
 FOR i IN 1..20 LOOP
  SELECT * INTO result FROM optic_runtime.expire_finding('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',90,1);
  EXIT WHEN NOT FOUND;
 END LOOP;
 IF EXISTS(SELECT 1 FROM optic_assessment.finding) OR EXISTS(SELECT 1 FROM optic_assessment.finding_decision) OR EXISTS(SELECT 1 FROM optic_assessment.evidence) OR (SELECT count(*) FROM optic_correlation.network_match WHERE retired_at IS NOT NULL)<>7 THEN RAISE EXCEPTION 'closed finding reclamation'; END IF;
 -- Exact match tombstones prevent B from recreating removed assessments.
 DELETE FROM optic_correlation.historical_run_work; DELETE FROM optic_correlation.historical_run;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096,100,20,0);
 IF result.inserted<>0 OR EXISTS(SELECT 1 FROM optic_assessment.pending) THEN RAISE EXCEPTION 'retired match resurrected'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.correlate_historical_network('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',4096,100,20,0);
 IF NOT result.finished THEN RAISE EXCEPTION 'retention historical completion'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.expire_projection_window('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',90);
 IF result.sequence<>1 OR result.expired_records<>1 OR result.reclaimed_matches<>7 OR EXISTS(SELECT 1 FROM optic_correlation.projected_observation WHERE binding_id=b) OR EXISTS(SELECT 1 FROM optic_correlation.network_match) THEN RAISE EXCEPTION 'matched window reclamation'; END IF;
 RAISE NOTICE 'OPTIC bounded finding retirement, active investigation protection, match replay and matched-window reclamation: PASS';
 -- Current snapshot and original source records must not be reclaimable,
 -- even after moving the receipt outside the configured retention period.
 UPDATE optic_lifecycle.snapshot_receipt SET reconciled_at=statement_timestamp()-interval '100 days' WHERE job_id=9001;
 IF EXISTS(SELECT 1 FROM optic_runtime.reclaim_source_history(90,1) WHERE job_id=9001) THEN RAISE EXCEPTION 'current source snapshot reclaimed'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_source.source_record WHERE source_record_id=sr)
 OR NOT EXISTS(SELECT 1 FROM optic_runtime.artifact_retention_inventory WHERE has_source_records)
 OR NOT has_function_privilege('pathfinder_optic','optic_runtime.reclaim_source_history(integer,integer)','EXECUTE')
 OR has_table_privilege('pathfinder_optic','optic_runtime.artifact_retention_inventory','SELECT') THEN RAISE EXCEPTION 'source retention lineage or role'; END IF;
 RAISE NOTICE 'OPTIC protected current source history and artifact inventory authority: PASS';
END
$test$;
ROLLBACK;
