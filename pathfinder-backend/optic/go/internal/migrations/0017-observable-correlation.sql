-- 0017: extend shared correlation with exact DNS/SNI and endpoint evidence.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 16 THEN RAISE EXCEPTION 'requires OPTIC revision 16'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before observable correlation migration'; END IF;
END
$guard$;
ALTER TABLE optic_correlation.network_match
 DROP CONSTRAINT network_match_observed_field_check,
 DROP CONSTRAINT network_match_rule_profile_check,
 ADD CONSTRAINT network_match_field_rule_check CHECK(
 (observed_field IN ('SOURCE_IP','DESTINATION_IP') AND rule_profile IN ('IP_EXACT_V1','CIDR_CONTAINS_V1'))
 OR (observed_field IN ('DNS_QUERY','TLS_SNI') AND rule_profile='DOMAIN_EXACT_V1')
 OR (observed_field IN ('SOURCE_ENDPOINT','DESTINATION_ENDPOINT') AND rule_profile='ENDPOINT_EXACT_V1'));
-- Same ASCII identity rules as observable.NormalizeDomain. No suffix,
-- wildcard, IP-literal, IDNA or URL inference.
CREATE FUNCTION optic_correlation.observed_domain(p_name text)
RETURNS text LANGUAGE plpgsql IMMUTABLE STRICT SET search_path=pg_catalog AS $fn$
DECLARE n text; label text;
BEGIN
 IF octet_length(p_name) NOT BETWEEN 1 AND 254 OR p_name COLLATE "C" !~ '^[A-Za-z0-9.-]+$' THEN RETURN NULL; END IF;
 n:=lower(regexp_replace(p_name COLLATE "C",'\.$',''));
 IF octet_length(n) NOT BETWEEN 1 AND 253 OR replace(n,'.','') ~ '^[0-9]+$' THEN RETURN NULL; END IF;
 FOREACH label IN ARRAY string_to_array(n,'.') LOOP
  IF octet_length(label) NOT BETWEEN 1 AND 63 OR label !~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$' OR label LIKE 'xn--%' THEN RETURN NULL; END IF;
 END LOOP;
 RETURN n;
END
$fn$;
-- Native transport numbers are explicit; an unknown observed transport
-- never supplies endpoint evidence. Provider -1 means unspecified TCP/UDP.
CREATE FUNCTION optic_correlation.observed_transport(p_protocol text)
RETURNS smallint LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog AS $fn$
 SELECT CASE p_protocol WHEN 'tcp' THEN 6::smallint WHEN 'udp' THEN 17::smallint ELSE NULL::smallint END;
$fn$;
CREATE FUNCTION optic_correlation.window_candidates(p_binding bigint,p_sequence bigint,p_lo bigint,p_hi bigint,p_cutoff bigint)
RETURNS TABLE(projection_id bigint,assertion_version_id bigint,field text,rule_profile text)
LANGUAGE sql STABLE SET search_path=pg_catalog AS $fn$
 WITH observations AS MATERIALIZED(
  SELECT o.projection_id,o.source_ip,o.destination_ip,o.source_port,o.destination_port,
   optic_correlation.observed_transport(o.protocol) AS transport,
   optic_correlation.observed_domain(o.dns_query) AS dns_name,
   optic_correlation.observed_domain(o.tls_sni) AS sni_name
  FROM optic_correlation.projected_observation o
  WHERE o.binding_id=p_binding AND o.sequence=p_sequence AND o.ordinal BETWEEN p_lo AND p_hi
  AND (p_cutoff IS NULL OR o.observed_ns>=p_cutoff)
 ), ip_fields AS MATERIALIZED(
  SELECT o.projection_id,'SOURCE_IP'::text AS field,o.source_ip AS address FROM observations o WHERE o.source_ip IS NOT NULL
  UNION ALL SELECT o.projection_id,'DESTINATION_IP',o.destination_ip FROM observations o WHERE o.destination_ip IS NOT NULL
 ), ip_keys AS MATERIALIZED(SELECT DISTINCT address FROM ip_fields),
 ip_hits AS MATERIALIZED(
  SELECT k.address,v.assertion_version_id,v.rule_profile FROM ip_keys k CROSS JOIN LATERAL optic_correlation.network_candidates(k.address) v
 ), name_fields AS MATERIALIZED(
  SELECT o.projection_id,'DNS_QUERY'::text AS field,o.dns_name AS name FROM observations o WHERE o.dns_name IS NOT NULL
  UNION ALL SELECT o.projection_id,'TLS_SNI',o.sni_name FROM observations o WHERE o.sni_name IS NOT NULL
 ), name_keys AS MATERIALIZED(SELECT DISTINCT name FROM name_fields),
 name_hits AS MATERIALIZED(
  SELECT k.name,v.assertion_version_id FROM name_keys k
  JOIN optic_intelligence.domain_name d ON d.normalization_profile='optic-native-v1' AND d.canonical_name=k.name COLLATE "C"
  JOIN optic_intelligence.assertion_version v USING(domain_id)
 ), endpoint_fields AS MATERIALIZED(
  SELECT o.projection_id,'SOURCE_ENDPOINT'::text AS field,o.source_ip AS address,o.source_port AS port,o.transport
  FROM observations o WHERE o.source_ip IS NOT NULL AND o.source_port BETWEEN 1 AND 65535 AND o.transport IS NOT NULL
  UNION ALL SELECT o.projection_id,'DESTINATION_ENDPOINT',o.destination_ip,o.destination_port,o.transport
  FROM observations o WHERE o.destination_ip IS NOT NULL AND o.destination_port BETWEEN 1 AND 65535 AND o.transport IS NOT NULL
 ), endpoint_keys AS MATERIALIZED(SELECT DISTINCT address,port,transport FROM endpoint_fields),
 endpoint_hits AS MATERIALIZED(
  SELECT k.address,k.port,k.transport,v.assertion_version_id FROM endpoint_keys k
  JOIN optic_intelligence.ip_address ip ON ip.normalization_profile='optic-native-v1' AND ip.address=k.address
  JOIN optic_intelligence.endpoint e ON e.ip_address_id=ip.ip_address_id AND e.port=k.port AND e.protocol IN (-1,k.transport)
  JOIN optic_intelligence.assertion_version v USING(endpoint_id)
 )
 SELECT f.projection_id,h.assertion_version_id,f.field,h.rule_profile FROM ip_fields f JOIN ip_hits h USING(address)
 UNION ALL SELECT f.projection_id,h.assertion_version_id,f.field,'DOMAIN_EXACT_V1'::text FROM name_fields f JOIN name_hits h USING(name)
 UNION ALL SELECT f.projection_id,h.assertion_version_id,f.field,'ENDPOINT_EXACT_V1'::text FROM endpoint_fields f JOIN endpoint_hits h USING(address,port,transport);
$fn$;
REVOKE ALL ON FUNCTION optic_correlation.observed_domain(text),optic_correlation.observed_transport(text),optic_correlation.window_candidates(bigint,bigint,bigint,bigint,bigint) FROM PUBLIC;
-- Previous incremental coverage was network-only. Explicitly reset the
-- incremental scan for all retained observations; preserve existing matches
-- and historical receipts. Unique match keys make replay idempotent.
UPDATE optic_correlation.incremental_cursor SET completed_sequence=0,partial_records=0,examined_records=0,inserted_matches=0,updated_at=clock_timestamp();
CREATE OR REPLACE FUNCTION optic_runtime.correlate_incremental_network(p_authority text,p_scope text,p_epoch uuid,p_records integer,p_matches integer)
RETURNS TABLE(sequence bigint,examined integer,matched bigint,inserted bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE b optic_correlation.projection_binding%ROWTYPE; c optic_correlation.incremental_cursor%ROWTYPE;
 r optic_correlation.projection_receipt%ROWTYPE; n integer; lo bigint; hi bigint; actual bigint; hits bigint; added bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_records IS NULL OR p_records NOT BETWEEN 1 AND 4096 OR p_matches IS NULL OR p_matches NOT BETWEEN 1 AND 1000000 THEN RAISE EXCEPTION 'invalid incremental correlation bounds'; END IF;
 SELECT * INTO b FROM optic_correlation.projection_binding k WHERE k.authority=p_authority AND k.scope=p_scope AND k.epoch=p_epoch AND k.enabled FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
 INSERT INTO optic_correlation.incremental_cursor(binding_id) VALUES(b.binding_id) ON CONFLICT DO NOTHING;
 SELECT * INTO STRICT c FROM optic_correlation.incremental_cursor k WHERE k.binding_id=b.binding_id FOR UPDATE;
 IF c.completed_sequence=b.last_sequence AND c.partial_records=0 THEN RETURN; END IF;
 IF c.completed_sequence>=b.last_sequence THEN RAISE EXCEPTION 'incremental checkpoint exceeds accepted coverage'; END IF;
 SELECT * INTO STRICT r FROM optic_correlation.projection_receipt k WHERE k.binding_id=b.binding_id AND k.sequence=c.completed_sequence+1;
 IF c.partial_records>=r.record_count THEN RAISE EXCEPTION 'invalid partial correlation checkpoint'; END IF;
 n:=least(p_records,r.record_count-c.partial_records);
 lo:=r.first_ordinal+c.partial_records; hi:=lo+(n-1);
 SELECT count(*) INTO actual FROM optic_correlation.projected_observation o
 WHERE o.binding_id=b.binding_id AND o.sequence=r.sequence AND o.ordinal BETWEEN lo AND hi;
 IF actual<>n THEN RAISE EXCEPTION 'projected observation coverage incomplete'; END IF;
 -- Resolve each distinct address once per bounded window, then expand
 -- only matches to the original evidence fields. Keep current listed
 -- versions, including stale-source candidates; freshness/validity are
 -- separate assessment inputs, never inferred from matching.
 WITH bounded AS MATERIALIZED(
  SELECT candidate.projection_id,candidate.assertion_version_id,candidate.field,candidate.rule_profile
  FROM optic_correlation.window_candidates(b.binding_id,r.sequence,lo,hi,NULL) candidate
  JOIN optic_lifecycle.snapshot_member m ON m.assertion_version_id=candidate.assertion_version_id AND m.listed
  JOIN optic_runtime.acquisition_approval ap ON ap.collection_id=m.collection_id AND ap.enabled
  WHERE optic_runtime.bound_provider(ap.collection_id,ap.policy_id,ap.config_sha256,ap.policy_ref,ap.process_profile)
  LIMIT p_matches+1
 ), tally AS MATERIALIZED(SELECT count(*) AS total FROM bounded),
 written AS(
  INSERT INTO optic_correlation.network_match(projection_id,assertion_version_id,observed_field,rule_profile)
  SELECT x.projection_id,x.assertion_version_id,x.field,x.rule_profile FROM bounded x CROSS JOIN tally t WHERE t.total<=p_matches
  ON CONFLICT DO NOTHING RETURNING 1
 )
 SELECT t.total,(SELECT count(*) FROM written) INTO hits,added FROM tally t;
 IF hits>p_matches THEN RAISE EXCEPTION 'incremental match budget exceeded; reduce window or increase match limit'; END IF;
 UPDATE optic_correlation.incremental_cursor k SET
 completed_sequence=CASE WHEN c.partial_records+n=r.record_count THEN r.sequence ELSE c.completed_sequence END,
 partial_records=CASE WHEN c.partial_records+n=r.record_count THEN 0 ELSE c.partial_records+n END,
 examined_records=k.examined_records+n,inserted_matches=k.inserted_matches+added,updated_at=clock_timestamp()
 WHERE k.binding_id=b.binding_id;
 RETURN QUERY SELECT r.sequence,n,hits,added;
END
$fn$;
CREATE OR REPLACE FUNCTION optic_runtime.correlate_historical_network(p_authority text,p_scope text,p_epoch uuid,p_records integer,p_matches integer,p_work integer,p_days integer)
RETURNS TABLE(run_id bigint,sequence bigint,examined integer,eligible integer,matched bigint,inserted bigint,finished boolean)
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
 RETURN QUERY SELECT j.run_id,r.sequence,n,selected_count::integer,hits,added,done;
END
$fn$;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(17);
COMMIT;
