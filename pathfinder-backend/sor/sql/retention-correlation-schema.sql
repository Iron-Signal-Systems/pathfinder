-- Development only, explicitly apply to the authorized SoR clone.
-- No separate database, archive dependency, original payload or
-- per-observation contribution table.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' THEN
  RAISE EXCEPTION 'authorized SoR clone required';
 END IF;
END
$guard$;
CREATE SCHEMA pathfinder_correlation;
REVOKE ALL ON SCHEMA pathfinder_correlation FROM PUBLIC;

-- One row per scoped name/address/hour, not per packet. Null vantage
-- fields are distinct from valid zero. Keep full-key reporting indexes,
-- not the RP6 narrow indexes that amplified concurrent writes.
CREATE TABLE pathfinder_correlation.hourly_relationship (
 hour_start timestamptz NOT NULL,
 sensor_id uuid NOT NULL REFERENCES pathfinder.sensor(sensor_id),
 interface_name text NOT NULL,
 interface_index integer,
 vlan_id integer,
 kind text NOT NULL CHECK(kind IN ('sni_destination','dns_answer_a','dns_answer_aaaa')),
 name text NOT NULL,
 ip inet NOT NULL,
 sightings bigint NOT NULL CHECK(sightings>0),
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL CHECK(last_ns>=first_ns),
 UNIQUE NULLS NOT DISTINCT(hour_start,ip,kind,name,sensor_id,interface_name,interface_index,vlan_id),
 CHECK(masklen(ip)=CASE family(ip) WHEN 4 THEN 32 ELSE 128 END)
) PARTITION BY RANGE(hour_start);
CREATE INDEX hourly_relationship_name_full ON pathfinder_correlation.hourly_relationship
 (name,kind,ip,sensor_id,interface_name,interface_index,vlan_id,hour_start);
CREATE INDEX hourly_relationship_ip_full ON pathfinder_correlation.hourly_relationship
 (ip,kind,name,sensor_id,interface_name,interface_index,vlan_id,hour_start);

-- One small idempotency/coverage row per original batch. No copies of
-- source records or per-original relationship contribution sets.
CREATE TABLE pathfinder_correlation.batch_coverage (
 batch_id uuid PRIMARY KEY REFERENCES pathfinder.sensor_batch(batch_id),
 source_records bigint NOT NULL CHECK(source_records>0),
 relationship_keys bigint NOT NULL CHECK(relationship_keys>=0),
 relationship_sightings bigint NOT NULL CHECK(relationship_sightings>=0),
 completed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 projection_version integer NOT NULL CHECK(projection_version=1)
);
REVOKE ALL ON ALL TABLES IN SCHEMA pathfinder_correlation FROM PUBLIC;

-- Match RP9's direct relationships. DNS owner labels may include
-- underscore, SNI labels may not. ASCII only, single trailing dot.
CREATE FUNCTION pathfinder_correlation.normalize_name(value text,is_dns boolean)
RETURNS text LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path=pg_catalog,pg_temp
AS $name$
 SELECT CASE WHEN octet_length(n) BETWEEN 1 AND 253
  AND n NOT IN ('no_record','not_known')
  AND n ~ CASE WHEN is_dns
   THEN '^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?)(\.([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?))*$'
   ELSE '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?))*$' END
 THEN n END FROM (SELECT regexp_replace(lower(value COLLATE "C"),'\.$','') n) normalized
$name$;

CREATE FUNCTION pathfinder_correlation.host_address(value text)
RETURNS inet LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE
SET search_path=pg_catalog,pg_temp
AS $ip$
DECLARE parsed inet;
BEGIN
 IF position('/' in value)<>0 OR position('%' in value)<>0
 OR NOT pg_input_is_valid(value,'inet') THEN RETURN NULL; END IF;
 parsed:=value::inet;
 IF masklen(parsed)<>(CASE family(parsed) WHEN 4 THEN 32 ELSE 128 END)
 OR (family(parsed)=4 AND value !~ '^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$')
 THEN RETURN NULL; END IF;
 RETURN parsed;
END
$ip$;

-- The caller supplies exact batch identity and inclusive observed bounds
-- from the canonical metadata. Partition pruning and batch keys restrict
-- work; no archive read and no repeated JSON decode.
CREATE FUNCTION pathfinder_correlation.extract_batch(
 wanted uuid, first_at timestamptz,last_at timestamptz)
RETURNS TABLE(hour_start timestamptz,sensor_id uuid,interface_name text,
 interface_index integer,vlan_id integer,kind text,name text,ip inet,
 sightings bigint,first_ns bigint,last_ns bigint)
LANGUAGE sql STABLE
SET search_path=pg_catalog,pg_temp
AS $extract$
 WITH source AS MATERIALIZED (
  SELECT observed_at,observation_id,observed_at_ns,sensor_id,interface_name,
   interface_index,vlan_id,tls_client_hello_observed,tls_sni,destination_ip,dns_message_type
  FROM pathfinder.sensor_observation
  WHERE batch_id=wanted AND observed_at BETWEEN first_at AND last_at
 ), relationships AS (
  SELECT s.observed_at,s.observation_id,s.observed_at_ns,s.sensor_id,s.interface_name,s.interface_index,s.vlan_id,
   'sni_destination'::text kind,pathfinder_correlation.normalize_name(s.tls_sni,false) name,s.destination_ip ip
  FROM source s WHERE s.tls_client_hello_observed AND s.destination_ip IS NOT NULL
  UNION ALL
  SELECT DISTINCT s.observed_at,s.observation_id,s.observed_at_ns,s.sensor_id,s.interface_name,s.interface_index,s.vlan_id,
   CASE upper(d.record_type) WHEN 'A' THEN 'dns_answer_a' ELSE 'dns_answer_aaaa' END,
   pathfinder_correlation.normalize_name(d.name,true),parsed.ip
  FROM source s JOIN pathfinder.sensor_dns_record d ON d.observation_at=s.observed_at AND d.observation_id=s.observation_id
  CROSS JOIN LATERAL (SELECT pathfinder_correlation.host_address(d.value) ip) parsed
  WHERE lower(s.dns_message_type)='response' AND d.section='answer' AND upper(d.record_class)='IN'
   AND ((upper(d.record_type)='A' AND family(parsed.ip)=4) OR (upper(d.record_type)='AAAA' AND family(parsed.ip)=6))
 )
 SELECT to_timestamp((floor(r.observed_at_ns::numeric/3600000000000)*3600)::double precision),
  r.sensor_id,r.interface_name,r.interface_index,r.vlan_id,r.kind,r.name,r.ip,
  count(*),min(r.observed_at_ns),max(r.observed_at_ns)
 FROM relationships r WHERE r.name IS NOT NULL AND r.ip IS NOT NULL
 AND masklen(r.ip)=CASE family(r.ip) WHEN 4 THEN 32 ELSE 128 END
 GROUP BY 1,2,3,4,5,6,7,8
$extract$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA pathfinder_correlation FROM PUBLIC;
SELECT 'SOR_CORRELATION_SCHEMA_PREPARED' AS result;
