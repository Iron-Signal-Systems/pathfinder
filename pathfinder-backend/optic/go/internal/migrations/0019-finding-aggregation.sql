-- 0019: scoped, time-bucketed findings with exact evidence attribution.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 18 THEN RAISE EXCEPTION 'requires OPTIC revision 18'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before finding migration'; END IF;
END
$guard$;
CREATE TABLE optic_assessment.finding(
 finding_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 binding_id bigint NOT NULL REFERENCES optic_correlation.projection_binding,
 sensor_id uuid NOT NULL,
 interface_name text NOT NULL,
 vlan integer,
 observed_field text NOT NULL,
 rule_profile text NOT NULL,
 observed_value text COLLATE "C" NOT NULL CHECK(octet_length(observed_value) BETWEEN 1 AND 1024),
 grouping_hours integer NOT NULL CHECK(grouping_hours BETWEEN 1 AND 8760),
 bucket bigint NOT NULL CHECK(bucket>=0),
 first_seen_ns bigint NOT NULL CHECK(first_seen_ns>0),
 last_seen_ns bigint NOT NULL CHECK(last_seen_ns>=first_seen_ns),
 observation_count bigint NOT NULL CHECK(observation_count>0),
 evidence_count bigint NOT NULL CHECK(evidence_count>=observation_count),
 investigation_status text NOT NULL DEFAULT 'NEW' CHECK(investigation_status IN ('NEW','INVESTIGATING','RESOLVED','DISMISSED')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CONSTRAINT finding_identity UNIQUE NULLS NOT DISTINCT(binding_id,sensor_id,interface_name,vlan,observed_field,rule_profile,observed_value,grouping_hours,bucket),
 CHECK(first_seen_ns/(grouping_hours::bigint*3600000000000)=bucket AND last_seen_ns/(grouping_hours::bigint*3600000000000)=bucket)
);
CREATE INDEX finding_recent ON optic_assessment.finding(binding_id,last_seen_ns DESC,finding_id);
CREATE TABLE optic_assessment.finding_evidence(
 finding_id bigint NOT NULL REFERENCES optic_assessment.finding,
 projection_id bigint NOT NULL,
 assertion_version_id bigint NOT NULL,
 observed_field text NOT NULL,
 rule_profile text NOT NULL,
 PRIMARY KEY(projection_id,assertion_version_id,observed_field,rule_profile),
 FOREIGN KEY(projection_id,assertion_version_id,observed_field,rule_profile)
 REFERENCES optic_assessment.evidence
);
CREATE INDEX finding_evidence_group ON optic_assessment.finding_evidence(finding_id,projection_id);
CREATE TABLE optic_assessment.finding_pending(
 projection_id bigint NOT NULL,
 assertion_version_id bigint NOT NULL,
 observed_field text NOT NULL,
 rule_profile text NOT NULL,
 PRIMARY KEY(projection_id,assertion_version_id,observed_field,rule_profile),
 FOREIGN KEY(projection_id,assertion_version_id,observed_field,rule_profile)
 REFERENCES optic_assessment.evidence
);
CREATE FUNCTION optic_assessment.enqueue_finding_evidence()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 INSERT INTO optic_assessment.finding_pending SELECT projection_id,assertion_version_id,observed_field,rule_profile FROM new_evidence ON CONFLICT DO NOTHING;
 RETURN NULL;
END
$fn$;
LOCK TABLE optic_assessment.evidence IN SHARE ROW EXCLUSIVE MODE;
CREATE TRIGGER enqueue_finding AFTER INSERT ON optic_assessment.evidence
 REFERENCING NEW TABLE AS new_evidence FOR EACH STATEMENT EXECUTE FUNCTION optic_assessment.enqueue_finding_evidence();
INSERT INTO optic_assessment.finding_pending SELECT projection_id,assertion_version_id,observed_field,rule_profile FROM optic_assessment.evidence;
-- Separate observed value from provider assertions. This is network context,
-- not a device identifier. No inferred direction, URL, or asset attribution.
CREATE FUNCTION optic_assessment.finding_value(p optic_correlation.projected_observation,p_field text)
RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog AS $fn$
 SELECT CASE p_field
 WHEN 'SOURCE_IP' THEN host(p.source_ip)
 WHEN 'DESTINATION_IP' THEN host(p.destination_ip)
 WHEN 'DNS_QUERY' THEN optic_correlation.observed_domain(p.dns_query)
 WHEN 'TLS_SNI' THEN optic_correlation.observed_domain(p.tls_sni)
 WHEN 'SOURCE_ENDPOINT' THEN host(p.source_ip)||'/'||p.source_port::text||'/'||optic_correlation.observed_transport(p.protocol)::text
 WHEN 'DESTINATION_ENDPOINT' THEN host(p.destination_ip)||'/'||p.destination_port::text||'/'||optic_correlation.observed_transport(p.protocol)::text END;
$fn$;
-- Pin grouping per binding once. A configuration change requires a reviewed
-- regrouping policy, not implicit split/merge of already assigned evidence.
CREATE TABLE optic_assessment.finding_policy(
 binding_id bigint PRIMARY KEY REFERENCES optic_correlation.projection_binding,
 grouping_hours integer NOT NULL CHECK(grouping_hours BETWEEN 1 AND 8760)
);
CREATE FUNCTION optic_runtime.aggregate_next_findings(p_authority text,p_scope text,p_epoch uuid,p_limit integer,p_hours integer)
RETURNS TABLE(assigned bigint,findings bigint,new_observations bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE b bigint; n bigint; linked_count bigint; removed bigint; groups_count bigint; obs_count bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 OR p_hours IS NULL OR p_hours NOT BETWEEN 1 AND 8760 THEN RAISE EXCEPTION 'invalid finding bounds'; END IF;
 SELECT k.binding_id INTO b FROM optic_correlation.projection_binding k WHERE k.authority=p_authority AND k.scope=p_scope AND k.epoch=p_epoch AND k.enabled FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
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
-- Provider identity is not upstream independence. Report provider count
-- explicitly, and leave independent corroboration unknown.
CREATE VIEW optic_assessment.finding_sources AS
 SELECT fe.finding_id,count(DISTINCT c.provider_id) AS provider_count,
 count(DISTINCT v.collection_id) AS collection_count,
 NULL::bigint AS independent_source_count
 FROM optic_assessment.finding_evidence fe JOIN optic_intelligence.assertion_version v USING(assertion_version_id)
 JOIN optic_source.collection c USING(collection_id) GROUP BY fe.finding_id;
REVOKE ALL ON TABLE optic_assessment.finding,optic_assessment.finding_evidence,optic_assessment.finding_pending,optic_assessment.finding_policy,optic_assessment.finding_sources FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_assessment.enqueue_finding_evidence(),optic_assessment.finding_value(optic_correlation.projected_observation,text),optic_runtime.aggregate_next_findings(text,text,uuid,integer,integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(19);
COMMIT;
