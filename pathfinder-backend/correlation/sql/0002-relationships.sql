-- Independent WORK projection only. Apply after 0001 in one transaction.
-- Version 1 is a frozen extraction contract. Rebuild into a new database
-- for a new version; never mix different projection versions in rollups.
CREATE TABLE correlation.projected_original (
 discovery_id bigint PRIMARY KEY REFERENCES correlation.original_candidate,
 projection_version integer NOT NULL CHECK(projection_version=1),
 result_sha256 correlation.sha256 NOT NULL,
 source_records bigint NOT NULL CHECK(source_records BETWEEN 1 AND 1000000),
 coverage text NOT NULL CHECK(coverage IN ('supported','unsupported_stream')),
 contribution_rows integer NOT NULL CHECK(contribution_rows BETWEEN 0 AND 1000000),
 projected_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(coverage='supported' OR contribution_rows=0)
);
CREATE TABLE correlation.relationship (
 relationship_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 sensor_id text NOT NULL CHECK(octet_length(sensor_id) BETWEEN 1 AND 128),
 interface_name text NOT NULL CHECK(octet_length(interface_name)<=128),
 interface_index integer NOT NULL CHECK(interface_index>=0),
 vlan integer NOT NULL CHECK(vlan BETWEEN 0 AND 4095),
 kind text NOT NULL CHECK(kind IN ('sni_destination','dns_answer_a','dns_answer_aaaa')),
 name text COLLATE "C" NOT NULL CHECK(octet_length(name) BETWEEN 1 AND 253 AND name ~ '^[a-z0-9_.-]+$'),
 ip inet NOT NULL CHECK(masklen(ip)=CASE family(ip) WHEN 4 THEN 32 ELSE 128 END),
 CHECK(kind<>'dns_answer_a' OR family(ip)=4),
 CHECK(kind<>'dns_answer_aaaa' OR family(ip)=6),
 UNIQUE(sensor_id,interface_name,interface_index,vlan,kind,name,ip)
);
CREATE INDEX relationship_name_lookup ON correlation.relationship(name,kind);
CREATE INDEX relationship_ip_lookup ON correlation.relationship(ip,kind);
CREATE TABLE correlation.original_contribution (
 discovery_id bigint NOT NULL REFERENCES correlation.projected_original,
 relationship_id bigint NOT NULL REFERENCES correlation.relationship,
 utc_hour bigint NOT NULL,
 observation_count bigint NOT NULL CHECK(observation_count BETWEEN 1 AND 1000000),
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 PRIMARY KEY(discovery_id,relationship_id,utc_hour),
 CHECK(first_ns<=last_ns AND floor(first_ns::numeric/3600000000000)=utc_hour AND floor(last_ns::numeric/3600000000000)=utc_hour)
);
CREATE INDEX original_contribution_evidence ON correlation.original_contribution(relationship_id,utc_hour,discovery_id);
CREATE TABLE correlation.hourly_activity (
 relationship_id bigint NOT NULL REFERENCES correlation.relationship,
 utc_hour bigint NOT NULL,
 observation_count bigint NOT NULL CHECK(observation_count>0),
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 PRIMARY KEY(relationship_id,utc_hour),
 CHECK(first_ns<=last_ns AND floor(first_ns::numeric/3600000000000)=utc_hour AND floor(last_ns::numeric/3600000000000)=utc_hour)
);
CREATE VIEW correlation.relationship_activity AS
 SELECT r.*,sum(h.observation_count) AS observation_count,min(h.first_ns) AS first_ns,max(h.last_ns) AS last_ns
 FROM correlation.relationship r JOIN correlation.hourly_activity h USING(relationship_id)
 GROUP BY r.relationship_id;
CREATE VIEW correlation.projection_coverage AS
 SELECT c.discovery_id,c.original_key,c.source_pin->>'stream' AS stream,
 p.projection_version,p.source_records,p.coverage,p.contribution_rows,p.projected_at,
 q.last_outcome,q.next_attempt_at,q.attempts,q.last_error
 FROM correlation.original_candidate c
 LEFT JOIN correlation.projected_original p USING(discovery_id)
 LEFT JOIN correlation.pending_original q USING(discovery_id);
REVOKE ALL ON ALL TABLES IN SCHEMA correlation FROM PUBLIC;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA correlation FROM PUBLIC;
