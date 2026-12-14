-- 0015: incremental native network correlation. Candidate evidence only.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 14 THEN RAISE EXCEPTION 'requires OPTIC revision 14'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before correlation migration'; END IF;
END
$guard$;
CREATE TABLE optic_correlation.network_match(
 projection_id bigint NOT NULL REFERENCES optic_correlation.projected_observation,
 assertion_version_id bigint NOT NULL REFERENCES optic_intelligence.assertion_version,
 observed_field text NOT NULL CHECK(observed_field IN ('SOURCE_IP','DESTINATION_IP')),
 rule_profile text NOT NULL CHECK(rule_profile IN ('IP_EXACT_V1','CIDR_CONTAINS_V1')),
 first_matched_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(projection_id,assertion_version_id,observed_field,rule_profile)
);
CREATE INDEX network_match_version ON optic_correlation.network_match(assertion_version_id,projection_id);
-- A match is a typed relationship, not a conclusion about validity,
-- historical membership, compromise, severity or enforcement.
CREATE TABLE optic_correlation.incremental_cursor(
 binding_id bigint PRIMARY KEY REFERENCES optic_correlation.projection_binding,
 completed_sequence bigint NOT NULL DEFAULT 0 CHECK(completed_sequence>=0),
 partial_records integer NOT NULL DEFAULT 0 CHECK(partial_records BETWEEN 0 AND 4095),
 examined_records bigint NOT NULL DEFAULT 0 CHECK(examined_records>=0),
 inserted_matches bigint NOT NULL DEFAULT 0 CHECK(inserted_matches>=0),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX projected_observation_window ON optic_correlation.projected_observation(binding_id,sequence,ordinal);
-- Engine A and future Engine B share the native address rules. The
-- assertion membership filter is evaluated separately from address equality.
CREATE FUNCTION optic_correlation.network_candidates(p_address inet)
RETURNS TABLE(assertion_version_id bigint,rule_profile text)
LANGUAGE sql STABLE SET search_path=pg_catalog AS $fn$
 SELECT v.assertion_version_id,'IP_EXACT_V1'::text
 FROM optic_intelligence.ip_address ip
 JOIN optic_intelligence.assertion_version v USING(ip_address_id)
 WHERE ip.normalization_profile='optic-native-v1' AND ip.address=p_address
 UNION ALL
 SELECT v.assertion_version_id,'CIDR_CONTAINS_V1'::text
 FROM optic_intelligence.network_range n
 JOIN optic_intelligence.assertion_version v USING(network_range_id)
 WHERE n.normalization_profile='optic-native-v1' AND n.network >>= p_address;
$fn$;
CREATE FUNCTION optic_runtime.correlate_incremental_network(p_authority text,p_scope text,p_epoch uuid,p_records integer,p_matches integer)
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
 WITH observations AS MATERIALIZED(
  SELECT o.projection_id,o.source_ip,o.destination_ip FROM optic_correlation.projected_observation o
  WHERE o.binding_id=b.binding_id AND o.sequence=r.sequence AND o.ordinal BETWEEN lo AND hi
 ), fields AS MATERIALIZED(
  SELECT o.projection_id,'SOURCE_IP'::text AS field,o.source_ip AS address FROM observations o WHERE o.source_ip IS NOT NULL
  UNION ALL SELECT o.projection_id,'DESTINATION_IP',o.destination_ip FROM observations o WHERE o.destination_ip IS NOT NULL
 ), addresses AS MATERIALIZED(SELECT DISTINCT address FROM fields),
 candidates AS MATERIALIZED(
  SELECT a.address,v.assertion_version_id,v.rule_profile FROM addresses a
  CROSS JOIN LATERAL optic_correlation.network_candidates(a.address) v
  JOIN optic_lifecycle.snapshot_member m ON m.assertion_version_id=v.assertion_version_id AND m.listed
  JOIN optic_runtime.acquisition_approval ap ON ap.collection_id=m.collection_id AND ap.enabled
  WHERE optic_runtime.bound_provider(ap.collection_id,ap.policy_id,ap.config_sha256,ap.policy_ref,ap.process_profile)
 ), bounded AS MATERIALIZED(
  SELECT f.projection_id,v.assertion_version_id,f.field,v.rule_profile FROM fields f JOIN candidates v USING(address)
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
REVOKE ALL ON TABLE optic_correlation.network_match,optic_correlation.incremental_cursor FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_correlation.network_candidates(inet),optic_runtime.correlate_incremental_network(text,text,uuid,integer,integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(15);
COMMIT;
