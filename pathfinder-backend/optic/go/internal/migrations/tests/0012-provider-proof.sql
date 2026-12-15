-- Rollback-only owner-side tests; no provider network requests.
BEGIN;
DO $test$
DECLARE
 c bigint;pol bigint;j bigint;r bigint;aid bytea:=decode(repeat('ab',16),'hex');tok bytea:=decode(repeat('cd',16),'hex');
 cfg jsonb;rawcfg bytea;d bytea;raw bytea:=convert_to(E'{"type":"metadata","records":0}\n','UTF8');
 started timestamptz:=statement_timestamp()-interval '2 seconds';released timestamptz:=clock_timestamp()-interval '90 days';
 jd jsonb;rec jsonb;payload bytea; old_art bigint; new_art bigint; result record; new_aid bytea:=decode(repeat('ac',16),'hex'); old_completed timestamptz;
BEGIN
 SELECT cc.collection_id INTO STRICT c FROM optic_source.collection cc JOIN optic_source.provider p USING(provider_id) WHERE p.provider_key='spamhaus' AND cc.collection_key='drop-v4';
 IF (SELECT count(*) FROM optic_runtime.provider_status WHERE provider_key IN ('spamhaus','cisa') AND NOT ready AND NOT approved AND retrieval_freshness='UNVERIFIED' AND release_freshness='UNVERIFIED')<>3 THEN RAISE EXCEPTION 'default provider state unsafe'; END IF;
 INSERT INTO optic_source.collection_policy(collection_id,revision,license_ref,commercial_use,redistribution,handling)
 VALUES(c,1,'https://www.spamhaus.org/blocklists/drop-fair-use-policy/','ALLOWED','UNKNOWN','LOCAL_ONLY') RETURNING policy_id INTO pol;
 cfg:='{"provider":"spamhaus","key":"drop-v4","adapter":"spamhaus-drop-v4","enabled":true,"endpoint":"https://www.spamhaus.org/drop/drop_v4.json","credential_ref":"","policy_ref":"fixture-review","commercial_use":"ALLOWED","redistribution":"UNKNOWN","schedule_seconds":86400,"timeout_seconds":30,"retry_seconds":86400,"max_bytes":1048576,"max_expanded_bytes":1048576}'::jsonb;
 rawcfg:=convert_to(cfg::text,'UTF8');d:=sha256(rawcfg);
 BEGIN
  PERFORM optic_runtime.register_provider_binding(rawcfg,pol,'spamhaus-drop-v4-jsonl-v1','fixture review',172800,172800);
  RAISE EXCEPTION 'unready provider approved' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 UPDATE optic_source.provider_contract SET ready=true,readiness_ref='rollback fixture only' WHERE collection_id=c;
 BEGIN
  PERFORM optic_runtime.register_provider_binding(rawcfg,pol,'wrong-profile','fixture review',172800,172800);
  RAISE EXCEPTION 'wrong parser approved' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 BEGIN
  PERFORM optic_runtime.register_provider_binding(convert_to((cfg||'{"retry_seconds":60}'::jsonb)::text,'UTF8'),pol,'spamhaus-drop-v4-jsonl-v1','fixture review',172800,172800);
  RAISE EXCEPTION 'short cadence approved' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 IF optic_runtime.register_provider_binding(rawcfg,pol,'spamhaus-drop-v4-jsonl-v1','fixture review',172800,172800)<>c THEN RAISE EXCEPTION 'binding failed'; END IF;
 IF NOT optic_runtime.approve_acquisition('spamhaus','drop-v4','spamhaus-drop-v4','fixture-review',d) OR optic_runtime.approve_acquisition('spamhaus','drop-v4','spamhaus-drop-v4','fixture-review',sha256(rawcfg||convert_to(' ','UTF8'))) THEN RAISE EXCEPTION 'exact digest binding failed'; END IF;
 BEGIN
  PERFORM optic_runtime.begin_acquisition(aid,'spamhaus','drop-v4','spamhaus-drop-v4','fixture-review',d,started,86400,60);
  RAISE EXCEPTION 'cadence bypass accepted' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 IF NOT optic_runtime.begin_acquisition(aid,'spamhaus','drop-v4','spamhaus-drop-v4','fixture-review',d,started,86400,86400) THEN RAISE EXCEPTION 'approved attempt denied'; END IF;
 IF NOT optic_runtime.finish_acquisition(aid,d,started,statement_timestamp()-interval '1 second',sha256(raw),octet_length(raw),32,NULL) THEN RAISE EXCEPTION 'retrieval failed'; END IF;
 SELECT job_id,retrieval_id INTO STRICT j,r FROM optic_runtime.acquisition_terminal WHERE attempt_id=aid;
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.claim_processing(tok,ARRAY['spamhaus-drop-v4-jsonl-v1'],120,60,3) q WHERE q.job_id=j) THEN RAISE EXCEPTION 'bound processing denied'; END IF;
 jd:=optic_runtime.stage_job_identity(j);
 rec:=jsonb_build_object('Line',1,'Offset',0,'RawBytes',octet_length(raw),'RawSHA256',(SELECT jsonb_agg(get_byte(sha256(raw),i) ORDER BY i) FROM generate_series(0,31)i),'Disposition','METADATA','Assertion',NULL);
 payload:=convert_to(jsonb_build_object('Job',jd,'Ordinal',0,'Records',jsonb_build_array(rec))::text,'UTF8');
 IF NOT optic_runtime.stage_processing_batch(j,0,payload,sha256(payload)) THEN RAISE EXCEPTION 'stage failed'; END IF;
 IF NOT optic_runtime.seal_processing_stage(j,1,1,0,1,octet_length(raw),sha256(raw)) THEN RAISE EXCEPTION 'legacy seal failed'; END IF;
 BEGIN
  PERFORM optic_runtime.accept_dispatched_job(j,tok,100,1048576);
  RAISE EXCEPTION 'metadata-free provider acceptance' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 IF NOT optic_runtime.seal_provider_stage(j,tok,1,1,0,1,octet_length(raw),sha256(raw),0,released,NULL) THEN RAISE EXCEPTION 'metadata seal failed'; END IF;
 BEGIN
  PERFORM optic_runtime.seal_provider_stage(j,tok,1,1,0,1,octet_length(raw),sha256(raw),0,released+interval '1 day',NULL);
  RAISE EXCEPTION 'conflicting metadata accepted' USING ERRCODE='XX000';
 EXCEPTION WHEN raise_exception THEN NULL;END;
 IF NOT optic_runtime.accept_dispatched_job(j,tok,100,1048576) OR optic_runtime.finish_processing_dispatch(j,tok,'PROCESSING_ACCEPTED')<>'PROCESSING_ACCEPTED' THEN RAISE EXCEPTION 'provider acceptance failed'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.provider_status WHERE provider_key='spamhaus' AND collection_key='drop-v4' AND approved AND retrieval_freshness='FRESH' AND release_freshness='STALE' AND last_accepted_job_id=j AND released_at=released AND source_record_count=0) THEN RAISE EXCEPTION 'freshness attribution failed'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_runtime.reconcile_next_snapshot(ARRAY['spamhaus-drop-v4-jsonl-v1'],100) x WHERE x.job_id=j AND x.member_count=0 AND x.state='SNAPSHOT_RECONCILED') THEN RAISE EXCEPTION 'empty snapshot scheduling failed'; END IF;
 IF optic_lifecycle.reconcile_snapshot(j,100)<>0 THEN RAISE EXCEPTION 'empty snapshot replay failed'; END IF;
 IF (SELECT count(*) FROM optic_lifecycle.snapshot_receipt WHERE job_id=j)<>1 OR EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_transition WHERE job_id=j) THEN RAISE EXCEPTION 'empty snapshot receipt proof failed'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.reconcile_next_snapshot(ARRAY['spamhaus-drop-v4-jsonl-v1'],100)) THEN RAISE EXCEPTION 'reconciled snapshot requeued'; END IF;
 IF EXISTS(SELECT 1 FROM optic_correlation.work w JOIN optic_lifecycle.snapshot_transition t ON t.transition_id=w.snapshot_transition_id WHERE t.job_id=j) THEN RAISE EXCEPTION 'empty snapshot manufactured correlation work'; END IF;
 -- Exercise actual accepted and reconciled artifact generation retirement.
 SELECT artifact_id INTO STRICT old_art FROM optic_source.retrieval WHERE retrieval_id=r;
 IF EXISTS(SELECT 1 FROM optic_runtime.claim_artifact_retirement(7) x WHERE x.artifact_id=old_art) THEN RAISE EXCEPTION 'fresh artifact retirement'; END IF;
 started:=statement_timestamp()-interval '30 days';old_completed:=started+interval '1 second';
 UPDATE optic_runtime.acquisition_attempt SET started_at=started WHERE attempt_id=aid;
 UPDATE optic_source.retrieval SET started_at=started,completed_at=old_completed WHERE retrieval_id=r;
 UPDATE optic_source.artifact SET preserved_at=started WHERE artifact_id=old_art;
 UPDATE optic_runtime.acquisition_schedule SET next_due_at=statement_timestamp()-interval '1 second' WHERE collection_id=c;
 SELECT * INTO STRICT result FROM optic_runtime.claim_artifact_retirement(7);
 IF result.artifact_id<>old_art OR result.state<>'MOVE' OR result.digest<>sha256(raw) THEN RAISE EXCEPTION 'artifact retirement claim'; END IF;
 IF optic_runtime.begin_acquisition(new_aid,'spamhaus','drop-v4','spamhaus-drop-v4','fixture-review',d,statement_timestamp(),86400,86400) THEN RAISE EXCEPTION 'retirement acquisition fence'; END IF;
 IF NOT optic_runtime.advance_artifact_retirement(old_art,sha256(raw),'MOVED') THEN RAISE EXCEPTION 'artifact move receipt'; END IF;
 SELECT * INTO STRICT result FROM optic_runtime.claim_artifact_retirement(7);
 IF result.artifact_id<>old_art OR result.state<>'PURGE' THEN RAISE EXCEPTION 'artifact purge recovery'; END IF;
 IF NOT optic_runtime.advance_artifact_retirement(old_art,sha256(raw),'PURGED') OR NOT optic_runtime.advance_artifact_retirement(old_art,sha256(raw),'PURGED') THEN RAISE EXCEPTION 'artifact purge replay'; END IF;
 IF NOT EXISTS(SELECT 1 FROM optic_source.artifact_availability WHERE artifact_id=old_art AND availability='EXPIRED') THEN RAISE EXCEPTION 'artifact availability state'; END IF;
 IF NOT optic_runtime.finish_acquisition(aid,d,started,old_completed,sha256(raw),octet_length(raw),32,NULL) THEN RAISE EXCEPTION 'historical acquisition replay'; END IF;
 started:=statement_timestamp();
 IF NOT optic_runtime.begin_acquisition(new_aid,'spamhaus','drop-v4','spamhaus-drop-v4','fixture-review',d,started,86400,86400) OR NOT optic_runtime.finish_acquisition(new_aid,d,started,started,sha256(raw),octet_length(raw),33,NULL) THEN RAISE EXCEPTION 'artifact reacquisition'; END IF;
 SELECT rr.artifact_id INTO STRICT new_art FROM optic_runtime.acquisition_terminal t JOIN optic_source.retrieval rr USING(retrieval_id) WHERE t.attempt_id=new_aid;
 IF new_art=old_art OR NOT EXISTS(SELECT 1 FROM optic_source.artifact_availability WHERE artifact_id=new_art AND stored_bytes=33 AND availability='AVAILABLE') OR NOT EXISTS(SELECT 1 FROM optic_source.artifact_availability WHERE artifact_id=old_art AND stored_bytes=32 AND availability='EXPIRED') THEN RAISE EXCEPTION 'artifact generation identity'; END IF;
 RAISE NOTICE 'OPTIC artifact retirement fence, replay and reacquisition generation: PASS';
 UPDATE optic_source.provider_contract SET ready=false WHERE collection_id=c;
 IF optic_runtime.approve_acquisition('spamhaus','drop-v4','spamhaus-drop-v4','fixture-review',d) OR EXISTS(SELECT 1 FROM optic_runtime.provider_status WHERE provider_key='spamhaus' AND collection_key='drop-v4' AND approved) THEN RAISE EXCEPTION 'readiness revoke bypass'; END IF;
 RAISE NOTICE 'OPTIC provider authority and independent freshness: PASS';
END
$test$;
ROLLBACK;
