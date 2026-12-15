-- 0022: bounded finding and matched observation reclamation.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 21 THEN RAISE EXCEPTION 'requires OPTIC revision 21'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before finding retention migration'; END IF;
END
$guard$;
ALTER TABLE optic_assessment.finding ADD COLUMN retiring_at timestamptz;
ALTER TABLE optic_correlation.network_match ADD COLUMN retired_at timestamptz;
ALTER TABLE optic_correlation.projection_receipt ADD COLUMN retiring_at timestamptz;
CREATE UNIQUE INDEX finding_one_retiring ON optic_assessment.finding(binding_id) WHERE retiring_at IS NOT NULL;
CREATE UNIQUE INDEX projection_one_retiring ON optic_correlation.projection_receipt(binding_id) WHERE retiring_at IS NOT NULL AND expired_at IS NULL;
-- Keep the exact match identity as a deduplication tombstone until its
-- observation is reclaimed. Retiring findings have frozen counters; linked
-- rows decrease during the bounded purge, not a new investigation revision.
CREATE FUNCTION optic_runtime.expire_finding(p_authority text,p_scope text,p_epoch uuid,p_days integer,p_limit integer)
RETURNS TABLE(finding_id bigint,evidence_removed bigint,decisions_removed bigint,finished boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE b bigint; f optic_assessment.finding%ROWTYPE; cut timestamptz; n bigint; retired bigint; erased bigint; decisions bigint; done boolean; keys jsonb;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_days IS NULL OR p_days NOT BETWEEN 1 AND 36500 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 THEN RAISE EXCEPTION 'invalid finding retention bounds'; END IF;
 SELECT k.binding_id INTO b FROM optic_correlation.projection_binding k WHERE k.authority=p_authority AND k.scope=p_scope AND k.epoch=p_epoch AND k.enabled FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
 SELECT * INTO f FROM optic_assessment.finding k WHERE k.binding_id=b AND k.retiring_at IS NOT NULL FOR UPDATE;
 IF NOT FOUND THEN
  cut:=statement_timestamp()-make_interval(days=>p_days);
  SELECT * INTO f FROM optic_assessment.finding k WHERE k.binding_id=b AND k.retiring_at IS NULL
   AND k.investigation_status<>'INVESTIGATING' AND k.updated_at<cut
   AND k.last_seen_ns::numeric<extract(epoch FROM cut)*1000000000
  ORDER BY k.updated_at,k.finding_id LIMIT 1 FOR UPDATE;
  IF NOT FOUND THEN RETURN; END IF;
  UPDATE optic_assessment.finding k SET retiring_at=clock_timestamp() WHERE k.finding_id=f.finding_id;
 END IF;
 WITH todo AS MATERIALIZED(
  SELECT l.projection_id,l.assertion_version_id,l.observed_field,l.rule_profile
  FROM optic_assessment.finding_evidence l WHERE l.finding_id=f.finding_id
  ORDER BY l.projection_id,l.assertion_version_id,l.observed_field,l.rule_profile LIMIT p_limit
 ), marked AS(
  UPDATE optic_correlation.network_match m SET retired_at=clock_timestamp()
  FROM todo t WHERE ROW(m.projection_id,m.assertion_version_id,m.observed_field,m.rule_profile)=ROW(t.projection_id,t.assertion_version_id,t.observed_field,t.rule_profile)
  AND m.retired_at IS NULL RETURNING m.projection_id,m.assertion_version_id,m.observed_field,m.rule_profile
 ), unlinked AS(
  DELETE FROM optic_assessment.finding_evidence l USING marked m
  WHERE ROW(l.projection_id,l.assertion_version_id,l.observed_field,l.rule_profile)=ROW(m.projection_id,m.assertion_version_id,m.observed_field,m.rule_profile)
  RETURNING l.projection_id,l.assertion_version_id,l.observed_field,l.rule_profile
 )
 SELECT (SELECT count(*) FROM todo),(SELECT count(*) FROM marked),(SELECT count(*) FROM unlinked),(SELECT coalesce(jsonb_agg(to_jsonb(u)),'[]'::jsonb) FROM unlinked u) INTO n,retired,erased,keys;
 IF n<>retired OR n<>erased THEN RAISE EXCEPTION 'finding retirement identity mismatch'; END IF;
 -- Separate statements ensure referencing links are gone before FK checks.
 DELETE FROM optic_assessment.evidence e USING jsonb_to_recordset(keys) AS t(projection_id bigint,assertion_version_id bigint,observed_field text,rule_profile text)
 WHERE ROW(e.projection_id,e.assertion_version_id,e.observed_field,e.rule_profile)=ROW(t.projection_id,t.assertion_version_id,t.observed_field,t.rule_profile);
 GET DIAGNOSTICS erased=ROW_COUNT;
 IF erased<>n THEN RAISE EXCEPTION 'finding assessment retirement mismatch'; END IF;
 decisions:=0;
 IF NOT EXISTS(SELECT 1 FROM optic_assessment.finding_evidence l WHERE l.finding_id=f.finding_id) THEN
  WITH todo AS(SELECT d.revision FROM optic_assessment.finding_decision d WHERE d.finding_id=f.finding_id ORDER BY d.revision LIMIT p_limit)
  DELETE FROM optic_assessment.finding_decision d USING todo t WHERE d.finding_id=f.finding_id AND d.revision=t.revision;
  GET DIAGNOSTICS decisions=ROW_COUNT;
 END IF;
 done:=NOT EXISTS(SELECT 1 FROM optic_assessment.finding_evidence l WHERE l.finding_id=f.finding_id)
 AND NOT EXISTS(SELECT 1 FROM optic_assessment.finding_decision d WHERE d.finding_id=f.finding_id);
 IF done THEN DELETE FROM optic_assessment.finding k WHERE k.finding_id=f.finding_id; END IF;
 RETURN QUERY SELECT f.finding_id,n,decisions,done;
END
$fn$;
-- Existing aggregation and decision code cannot modify a retiring finding.
CREATE OR REPLACE FUNCTION optic_runtime.aggregate_next_findings(p_authority text,p_scope text,p_epoch uuid,p_limit integer,p_hours integer)
RETURNS TABLE(assigned bigint,findings bigint,new_observations bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE b bigint; n bigint; linked_count bigint; removed bigint; groups_count bigint; obs_count bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 OR p_hours IS NULL OR p_hours NOT BETWEEN 1 AND 8760 THEN RAISE EXCEPTION 'invalid finding bounds'; END IF;
 SELECT k.binding_id INTO b FROM optic_correlation.projection_binding k WHERE k.authority=p_authority AND k.scope=p_scope AND k.epoch=p_epoch AND k.enabled FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
 IF EXISTS(SELECT 1 FROM optic_assessment.finding k WHERE k.binding_id=b AND k.retiring_at IS NOT NULL) THEN RETURN; END IF;
 INSERT INTO optic_assessment.finding_policy(binding_id,grouping_hours) VALUES(b,p_hours) ON CONFLICT DO NOTHING;
 IF NOT EXISTS(SELECT 1 FROM optic_assessment.finding_policy k WHERE k.binding_id=b AND k.grouping_hours=p_hours) THEN RAISE EXCEPTION 'finding grouping policy changed; explicit regrouping required'; END IF;
 WITH todo AS MATERIALIZED(
  SELECT q.* FROM optic_assessment.finding_pending q
  JOIN optic_correlation.projected_observation o ON o.projection_id=q.projection_id
  WHERE o.binding_id=b ORDER BY q.projection_id,q.assertion_version_id,q.observed_field,q.rule_profile
  LIMIT p_limit FOR UPDATE OF q SKIP LOCKED
 ), facts AS MATERIALIZED(
  SELECT q.*,o.observed_ns,o.interface_name,o.vlan,pb.sensor_id,
   optic_assessment.finding_value(o,q.observed_field) AS observed_value,
   o.observed_ns/(p_hours::bigint*3600000000000) AS bucket
  FROM todo q JOIN optic_correlation.projected_observation o USING(projection_id)
  JOIN optic_correlation.projection_batch pb ON pb.binding_id=o.binding_id AND pb.batch_id=o.batch_id
 ), prior AS MATERIALIZED(
  SELECT x.*,f.finding_id AS prior_id FROM facts x LEFT JOIN optic_assessment.finding f
  ON f.binding_id=b AND f.sensor_id=x.sensor_id AND f.interface_name=x.interface_name AND f.vlan IS NOT DISTINCT FROM x.vlan
  AND f.observed_field=x.observed_field AND f.rule_profile=x.rule_profile AND f.observed_value=x.observed_value
  AND f.grouping_hours=p_hours AND f.bucket=x.bucket
 ), counts AS MATERIALIZED(
  SELECT x.sensor_id,x.interface_name,x.vlan,x.observed_field,x.rule_profile,x.observed_value,x.bucket,
   min(x.observed_ns) AS first_ns,max(x.observed_ns) AS last_ns,count(*) AS evidence_n,
   count(DISTINCT x.projection_id) FILTER(WHERE NOT EXISTS(
    SELECT 1 FROM optic_assessment.finding_evidence e WHERE e.finding_id=x.prior_id AND e.projection_id=x.projection_id
   )) AS obs_n
  FROM prior x GROUP BY x.sensor_id,x.interface_name,x.vlan,x.observed_field,x.rule_profile,x.observed_value,x.bucket
 ), updated AS(
  -- Existing groups may receive evidence for an observation already counted.
  UPDATE optic_assessment.finding f SET first_seen_ns=least(f.first_seen_ns,x.first_ns),last_seen_ns=greatest(f.last_seen_ns,x.last_ns),
   observation_count=f.observation_count+x.obs_n,evidence_count=f.evidence_count+x.evidence_n,updated_at=clock_timestamp()
  FROM counts x WHERE f.binding_id=b AND f.sensor_id=x.sensor_id AND f.interface_name=x.interface_name AND f.vlan IS NOT DISTINCT FROM x.vlan
   AND f.observed_field=x.observed_field AND f.rule_profile=x.rule_profile AND f.observed_value=x.observed_value
   AND f.grouping_hours=p_hours AND f.bucket=x.bucket
  RETURNING f.finding_id,f.sensor_id,f.interface_name,f.vlan,f.observed_field,f.rule_profile,f.observed_value,f.bucket
 ), created AS(
  INSERT INTO optic_assessment.finding(binding_id,sensor_id,interface_name,vlan,observed_field,rule_profile,observed_value,grouping_hours,bucket,first_seen_ns,last_seen_ns,observation_count,evidence_count)
  SELECT b,x.sensor_id,x.interface_name,x.vlan,x.observed_field,x.rule_profile,x.observed_value,p_hours,x.bucket,x.first_ns,x.last_ns,x.obs_n,x.evidence_n
  FROM counts x WHERE NOT EXISTS(SELECT 1 FROM updated u WHERE u.sensor_id=x.sensor_id AND u.interface_name=x.interface_name AND u.vlan IS NOT DISTINCT FROM x.vlan
   AND u.observed_field=x.observed_field AND u.rule_profile=x.rule_profile AND u.observed_value=x.observed_value AND u.bucket=x.bucket)
  RETURNING finding_id,sensor_id,interface_name,vlan,observed_field,rule_profile,observed_value,bucket
 ), destinations AS MATERIALIZED(SELECT * FROM updated UNION ALL SELECT * FROM created),
 linked AS(
  INSERT INTO optic_assessment.finding_evidence(finding_id,projection_id,assertion_version_id,observed_field,rule_profile)
  SELECT d.finding_id,x.projection_id,x.assertion_version_id,x.observed_field,x.rule_profile FROM facts x JOIN destinations d
   ON d.sensor_id=x.sensor_id AND d.interface_name=x.interface_name AND d.vlan IS NOT DISTINCT FROM x.vlan
   AND d.observed_field=x.observed_field AND d.rule_profile=x.rule_profile AND d.observed_value=x.observed_value AND d.bucket=x.bucket
  RETURNING projection_id,assertion_version_id,observed_field,rule_profile
 ), retired AS(
  DELETE FROM optic_assessment.finding_pending q USING linked l
  WHERE ROW(q.projection_id,q.assertion_version_id,q.observed_field,q.rule_profile)=ROW(l.projection_id,l.assertion_version_id,l.observed_field,l.rule_profile)
  RETURNING 1
 )
 SELECT (SELECT count(*) FROM todo),(SELECT count(*) FROM linked),(SELECT count(*) FROM retired),
  (SELECT count(*) FROM destinations),(SELECT coalesce(sum(obs_n),0)::bigint FROM counts)
 INTO n,linked_count,removed,groups_count,obs_count;
 IF n<>linked_count OR n<>removed THEN RAISE EXCEPTION 'finding evidence reconciliation mismatch'; END IF;
 IF n>0 THEN RETURN QUERY SELECT n,groups_count,obs_count; END IF;
END
$fn$;
CREATE OR REPLACE FUNCTION optic_assessment.decide_finding(p_finding bigint,p_expected_revision bigint,p_request uuid,p_next text,p_reason text)
RETURNS bigint LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
DECLARE f optic_assessment.finding%ROWTYPE; old optic_assessment.finding_decision%ROWTYPE; next_rev bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_finding IS NULL OR p_finding<1 OR p_expected_revision IS NULL OR p_expected_revision<0 OR p_request IS NULL OR p_next IS NULL OR p_next NOT IN ('INVESTIGATING','RESOLVED','DISMISSED') OR p_reason IS NULL OR octet_length(p_reason) NOT BETWEEN 1 AND 2048 OR btrim(p_reason)='' THEN RAISE EXCEPTION 'invalid finding decision'; END IF;
 SELECT * INTO STRICT f FROM optic_assessment.finding WHERE finding_id=p_finding FOR UPDATE;
 IF f.retiring_at IS NOT NULL THEN RAISE EXCEPTION 'finding is retiring'; END IF;
 SELECT * INTO old FROM optic_assessment.finding_decision WHERE request_id=p_request;
 IF FOUND THEN
  IF ROW(old.finding_id,old.revision-1,old.next_status,old.reason,old.actor) IS DISTINCT FROM ROW(p_finding,p_expected_revision,p_next,p_reason,session_user::name) THEN RAISE EXCEPTION 'conflicting finding decision replay'; END IF;
  RETURN old.revision;
 END IF;
 IF f.investigation_revision<>p_expected_revision THEN RAISE EXCEPTION 'stale investigation revision'; END IF;
 IF NOT ((f.investigation_status='NEW' AND p_next IN ('INVESTIGATING','DISMISSED'))
 OR (f.investigation_status='INVESTIGATING' AND p_next IN ('RESOLVED','DISMISSED'))
 OR (f.investigation_status IN ('RESOLVED','DISMISSED') AND p_next='INVESTIGATING')) THEN RAISE EXCEPTION 'invalid investigation transition'; END IF;
 next_rev:=f.investigation_revision+1;
 INSERT INTO optic_assessment.finding_decision(finding_id,revision,request_id,prior_status,next_status,actor,reason,observation_count,evidence_count,last_seen_ns)
 VALUES(p_finding,next_rev,p_request,f.investigation_status,p_next,session_user,p_reason,f.observation_count,f.evidence_count,f.last_seen_ns);
 UPDATE optic_assessment.finding SET investigation_status=p_next,investigation_revision=next_rev,updated_at=clock_timestamp() WHERE finding_id=p_finding;
 RETURN next_rev;
END
$fn$;
CREATE OR REPLACE FUNCTION optic_runtime.correlate_historical_network(p_authority text,p_scope text,p_epoch uuid,p_records integer,p_matches integer,p_work integer,p_days integer)
RETURNS TABLE(run_id bigint,sequence bigint,examined integer,eligible integer,matched bigint,inserted bigint,finished boolean,expired integer)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE b optic_correlation.projection_binding%ROWTYPE; j optic_correlation.historical_run%ROWTYPE;
 r optic_correlation.projection_receipt%ROWTYPE; ids bigint[]; n integer; lo bigint; hi bigint;
 actual bigint; selected_count bigint; hits bigint; added bigint; done boolean; cut bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_records IS NULL OR p_records NOT BETWEEN 1 AND 4096 OR p_matches IS NULL OR p_matches NOT BETWEEN 1 AND 1000000 OR p_work IS NULL OR p_work NOT BETWEEN 1 AND 4096 OR p_days IS NULL OR p_days NOT BETWEEN 0 AND 36500 THEN RAISE EXCEPTION 'invalid historical correlation bounds'; END IF;
 -- Serialize against intake and incremental checkpoint advancement. A
 -- stable accepted sequence horizon, not an allocated identity, bounds B.
 SELECT * INTO b FROM optic_correlation.projection_binding k WHERE k.authority=p_authority AND k.scope=p_scope AND k.epoch=p_epoch AND k.enabled FOR UPDATE;
 IF NOT FOUND OR b.last_sequence=0 THEN RETURN; END IF;
 SELECT * INTO j FROM optic_correlation.historical_run h WHERE h.binding_id=b.binding_id AND h.completed_at IS NULL FOR UPDATE;
 IF NOT FOUND THEN
  SELECT array_agg(q.work_id ORDER BY q.work_id) INTO ids FROM(
   SELECT w.work_id FROM optic_correlation.work w
   JOIN optic_lifecycle.snapshot_transition t ON t.transition_id=w.snapshot_transition_id
   JOIN optic_intelligence.assertion_version v ON v.assertion_version_id=w.assertion_version_id
   JOIN optic_runtime.acquisition_approval ap ON ap.collection_id=v.collection_id AND ap.enabled
   WHERE w.work_kind='SNAPSHOT_CHANGE' AND t.transition_kind IN ('FIRST_LISTED','VERSION_CHANGED','RELISTED')
   AND (v.ip_address_id IS NOT NULL OR v.network_range_id IS NOT NULL OR v.domain_id IS NOT NULL OR v.endpoint_id IS NOT NULL)
   AND optic_runtime.bound_provider(ap.collection_id,ap.policy_id,ap.config_sha256,ap.policy_ref,ap.process_profile)
   AND NOT EXISTS(SELECT 1 FROM optic_correlation.historical_run_work rw WHERE rw.binding_id=b.binding_id AND rw.work_id=w.work_id)
   ORDER BY w.work_id LIMIT p_work
  ) q;
  IF ids IS NULL THEN RETURN; END IF;
  cut:=CASE WHEN p_days=0 THEN NULL ELSE (extract(epoch FROM statement_timestamp()-make_interval(days=>p_days))*1000000000)::bigint END;
  INSERT INTO optic_correlation.historical_run(binding_id,horizon_sequence,cutoff_ns)
  VALUES(b.binding_id,b.last_sequence,cut) RETURNING * INTO j;
  INSERT INTO optic_correlation.historical_run_work(run_id,binding_id,work_id)
  SELECT j.run_id,b.binding_id,x FROM unnest(ids) x;
 END IF;
 -- Never extend a run's target horizon or change its original lookback
 -- on restart. New work and observations are handled by later runs / A.
 IF j.horizon_sequence>b.last_sequence OR j.completed_sequence>=j.horizon_sequence THEN RAISE EXCEPTION 'historical coverage horizon conflict'; END IF;
 -- Revoked provider authority pauses this run instead of silently consuming
 -- work or continuing under a no-longer-approved policy.
 IF EXISTS(SELECT 1 FROM optic_correlation.historical_run_work rw
 JOIN optic_correlation.work w USING(work_id)
 JOIN optic_intelligence.assertion_version v ON v.assertion_version_id=w.assertion_version_id
 LEFT JOIN optic_runtime.acquisition_approval ap ON ap.collection_id=v.collection_id
 WHERE rw.run_id=j.run_id AND NOT coalesce(ap.enabled AND optic_runtime.bound_provider(ap.collection_id,ap.policy_id,ap.config_sha256,ap.policy_ref,ap.process_profile),false)) THEN
  RAISE EXCEPTION 'historical run provider authorization changed';
 END IF;
 SELECT * INTO STRICT r FROM optic_correlation.projection_receipt k WHERE k.binding_id=b.binding_id AND k.sequence=j.completed_sequence+1;
 IF r.retiring_at IS NOT NULL AND r.expired_at IS NULL THEN RETURN; END IF;
 IF r.expired_at IS NOT NULL THEN
  IF j.partial_records<>0 OR EXISTS(SELECT 1 FROM optic_correlation.projected_observation o WHERE o.binding_id=b.binding_id AND o.sequence=r.sequence) THEN RAISE EXCEPTION 'expired historical receipt conflict'; END IF;
  done:=r.sequence=j.horizon_sequence;
  UPDATE optic_correlation.historical_run k SET completed_sequence=r.sequence,expired_records=k.expired_records+r.record_count,completed_at=CASE WHEN done THEN clock_timestamp() ELSE NULL END WHERE k.run_id=j.run_id;
  RETURN QUERY SELECT j.run_id,r.sequence,0,0,0::bigint,0::bigint,done,r.record_count;
  RETURN;
 END IF;
 IF j.partial_records>=r.record_count THEN RAISE EXCEPTION 'invalid historical partial checkpoint'; END IF;
 n:=least(p_records,r.record_count-j.partial_records);
 lo:=r.first_ordinal+j.partial_records; hi:=lo+(n-1);
 SELECT count(*),count(*) FILTER(WHERE j.cutoff_ns IS NULL OR o.observed_ns>=j.cutoff_ns) INTO actual,selected_count
 FROM optic_correlation.projected_observation o WHERE o.binding_id=b.binding_id AND o.sequence=r.sequence AND o.ordinal BETWEEN lo AND hi;
 IF actual<>n THEN RAISE EXCEPTION 'historical observation coverage incomplete'; END IF;
 WITH versions AS MATERIALIZED(
  SELECT DISTINCT w.assertion_version_id FROM optic_correlation.historical_run_work rw JOIN optic_correlation.work w USING(work_id) WHERE rw.run_id=j.run_id
 ), bounded AS MATERIALIZED(
  SELECT c.projection_id,c.assertion_version_id,c.field,c.rule_profile
  FROM optic_correlation.window_candidates(b.binding_id,r.sequence,lo,hi,j.cutoff_ns) c
  JOIN versions x USING(assertion_version_id)
  LIMIT p_matches+1
 ), tally AS MATERIALIZED(SELECT count(*) AS total FROM bounded),
 written AS(
  INSERT INTO optic_correlation.network_match(projection_id,assertion_version_id,observed_field,rule_profile)
  SELECT x.projection_id,x.assertion_version_id,x.field,x.rule_profile FROM bounded x CROSS JOIN tally t WHERE t.total<=p_matches
  ON CONFLICT DO NOTHING RETURNING 1
 )
 SELECT t.total,(SELECT count(*) FROM written) INTO hits,added FROM tally t;
 IF hits>p_matches THEN RAISE EXCEPTION 'historical match budget exceeded; reduce window or increase match limit'; END IF;
 done:=j.partial_records+n=r.record_count AND r.sequence=j.horizon_sequence;
 UPDATE optic_correlation.historical_run k SET
 completed_sequence=CASE WHEN j.partial_records+n=r.record_count THEN r.sequence ELSE j.completed_sequence END,
 partial_records=CASE WHEN j.partial_records+n=r.record_count THEN 0 ELSE j.partial_records+n END,
 examined_records=k.examined_records+n,eligible_records=k.eligible_records+selected_count,
 inserted_matches=k.inserted_matches+added,completed_at=CASE WHEN done THEN clock_timestamp() ELSE NULL END
 WHERE k.run_id=j.run_id;
 RETURN QUERY SELECT j.run_id,r.sequence,n,selected_count::integer,hits,added,done,0;
END
$fn$;

DROP FUNCTION optic_runtime.expire_projection_window(text,text,uuid,integer);
CREATE FUNCTION optic_runtime.expire_projection_window(p_authority text,p_scope text,p_epoch uuid,p_days integer)
RETURNS TABLE(sequence bigint,expired_records integer,reclaimed_matches bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE b bigint; r optic_correlation.projection_receipt%ROWTYPE; cutoff timestamptz; cut_ns numeric; actual bigint; deleted bigint; matches bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_days IS NULL OR p_days NOT BETWEEN 1 AND 36500 THEN RAISE EXCEPTION 'invalid projection retention'; END IF;
 SELECT k.binding_id INTO b FROM optic_correlation.projection_binding k WHERE k.authority=p_authority AND k.scope=p_scope AND k.epoch=p_epoch AND k.enabled FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
 SELECT k.* INTO r FROM optic_correlation.projection_receipt k WHERE k.binding_id=b AND k.retiring_at IS NOT NULL AND k.expired_at IS NULL FOR UPDATE;
 IF NOT FOUND THEN
  cutoff:=statement_timestamp()-make_interval(days=>p_days);
  cut_ns:=extract(epoch FROM cutoff)*1000000000;
  SELECT k.* INTO r FROM optic_correlation.projection_receipt k
  JOIN optic_correlation.incremental_cursor a ON a.binding_id=k.binding_id AND k.sequence<=a.completed_sequence
  WHERE k.binding_id=b AND k.expired_at IS NULL AND k.retiring_at IS NULL AND k.accepted_at<cutoff
  AND NOT EXISTS(SELECT 1 FROM optic_correlation.historical_run h WHERE h.binding_id=b AND h.completed_at IS NULL AND k.sequence>h.completed_sequence AND k.sequence<=h.horizon_sequence)
  AND NOT EXISTS(SELECT 1 FROM optic_correlation.projected_observation o WHERE o.binding_id=b AND o.sequence=k.sequence AND o.observed_ns::numeric>=cut_ns)
  AND NOT EXISTS(SELECT 1 FROM optic_correlation.projected_observation o JOIN optic_correlation.network_match m USING(projection_id) WHERE o.binding_id=b AND o.sequence=k.sequence AND m.retired_at IS NULL)
  ORDER BY k.accepted_at,k.sequence LIMIT 1 FOR UPDATE OF k;
  IF NOT FOUND THEN RETURN; END IF;
  UPDATE optic_correlation.projection_receipt k SET retiring_at=clock_timestamp() WHERE k.binding_id=b AND k.sequence=r.sequence;
 END IF;
 WITH todo AS MATERIALIZED(
  SELECT m.projection_id,m.assertion_version_id,m.observed_field,m.rule_profile
  FROM optic_correlation.projected_observation o JOIN optic_correlation.network_match m USING(projection_id)
  WHERE o.binding_id=b AND o.sequence=r.sequence AND m.retired_at IS NOT NULL
  ORDER BY m.projection_id,m.assertion_version_id,m.observed_field,m.rule_profile LIMIT 4096
 )
 DELETE FROM optic_correlation.network_match m USING todo t
 WHERE ROW(m.projection_id,m.assertion_version_id,m.observed_field,m.rule_profile)=ROW(t.projection_id,t.assertion_version_id,t.observed_field,t.rule_profile);
 GET DIAGNOSTICS matches=ROW_COUNT;
 IF EXISTS(SELECT 1 FROM optic_correlation.projected_observation o JOIN optic_correlation.network_match m USING(projection_id) WHERE o.binding_id=b AND o.sequence=r.sequence) THEN
  IF matches=0 THEN RAISE EXCEPTION 'retiring window has unretired match'; END IF;
  RETURN QUERY SELECT r.sequence,0,matches; RETURN;
 END IF;
 SELECT count(*) INTO actual FROM optic_correlation.projected_observation o WHERE o.binding_id=b AND o.sequence=r.sequence;
 IF actual<>r.record_count THEN RAISE EXCEPTION 'projection expiration coverage mismatch'; END IF;
 DELETE FROM optic_correlation.projected_observation o WHERE o.binding_id=b AND o.sequence=r.sequence;
 GET DIAGNOSTICS deleted=ROW_COUNT;
 IF deleted<>r.record_count THEN RAISE EXCEPTION 'projection expiration delete mismatch'; END IF;
 UPDATE optic_correlation.projection_receipt k SET expired_at=clock_timestamp() WHERE k.binding_id=b AND k.sequence=r.sequence;
 RETURN QUERY SELECT r.sequence,r.record_count,matches;
END
$fn$;
REVOKE ALL ON FUNCTION optic_runtime.expire_finding(text,text,uuid,integer,integer),optic_runtime.expire_projection_window(text,text,uuid,integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(22);
COMMIT;
