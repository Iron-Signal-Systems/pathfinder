-- Read-only permanent relations; session-local temp stage only. Run against
-- a completed isolated RP2 projection database, never a live database.
\set ON_ERROR_STOP on
SET jit=off;
BEGIN;
DO $guard$
BEGIN
 IF current_database() !~ '^pathfinder_correlation_test_rp2_w(1|2|4|6|8)$'
 OR (SELECT count(*) FROM correlation.projected_original)<>201
 OR EXISTS(SELECT 1 FROM correlation.pending_original) THEN
  RAISE EXCEPTION 'requires completed isolated RP2 database';
 END IF;
END;
$guard$;
SELECT discovery_id AS sample_id FROM correlation.projected_original
WHERE contribution_rows=2040 ORDER BY discovery_id DESC LIMIT 1 \gset
CREATE TEMP TABLE correlation_stage (
 sensor_id text NOT NULL,interface_name text NOT NULL,interface_index integer NOT NULL,vlan integer NOT NULL,
 kind text NOT NULL,name text COLLATE "C" NOT NULL,ip text NOT NULL,utc_hour bigint NOT NULL,
 observation_count bigint NOT NULL,first_ns bigint NOT NULL,last_ns bigint NOT NULL
) ON COMMIT DROP;
INSERT INTO pg_temp.correlation_stage
SELECT r.sensor_id,r.interface_name,r.interface_index,r.vlan,r.kind,r.name,host(r.ip),c.utc_hour,
 c.observation_count,c.first_ns,c.last_ns
FROM correlation.original_contribution c JOIN correlation.relationship r USING(relationship_id)
WHERE c.discovery_id=:sample_id;
\echo ===== ORIGINAL STAGE WITHOUT STATISTICS =====
EXPLAIN (ANALYZE, BUFFERS, SETTINGS, TIMING OFF)
SELECT r.relationship_id,s.utc_hour,s.observation_count,s.first_ns,s.last_ns
FROM pg_temp.correlation_stage s JOIN correlation.relationship r
 ON (r.sensor_id,r.interface_name,r.interface_index,r.vlan,r.kind,r.name,r.ip)=(s.sensor_id,s.interface_name,s.interface_index,s.vlan,s.kind,s.name,s.ip::inet)
ORDER BY r.relationship_id,s.utc_hour;
ANALYZE pg_temp.correlation_stage;
\echo ===== SAME JOIN WITH ACTUAL STAGE STATISTICS =====
EXPLAIN (ANALYZE, BUFFERS, SETTINGS, TIMING OFF)
SELECT r.relationship_id,s.utc_hour,s.observation_count,s.first_ns,s.last_ns
FROM pg_temp.correlation_stage s JOIN correlation.relationship r
 ON (r.sensor_id,r.interface_name,r.interface_index,r.vlan,r.kind,r.name,r.ip)=(s.sensor_id,s.interface_name,s.interface_index,s.vlan,s.kind,s.name,s.ip::inet)
ORDER BY r.relationship_id,s.utc_hour;
\echo ===== PARAMETERIZED UNIQUE KEY LOOKUP CANDIDATE =====
EXPLAIN (ANALYZE, BUFFERS, SETTINGS, TIMING OFF)
SELECT r.relationship_id,s.utc_hour,s.observation_count,s.first_ns,s.last_ns
FROM pg_temp.correlation_stage s CROSS JOIN LATERAL (
 SELECT relationship_id FROM correlation.relationship r
 WHERE (r.sensor_id,r.interface_name,r.interface_index,r.vlan,r.kind,r.name,r.ip)=(s.sensor_id,s.interface_name,s.interface_index,s.vlan,s.kind,s.name,s.ip::inet)
 OFFSET 0
) r
ORDER BY r.relationship_id,s.utc_hour;
\echo ===== CONTRIBUTION TO HOURLY INPUT =====
EXPLAIN (ANALYZE, BUFFERS, SETTINGS, TIMING OFF)
SELECT relationship_id,utc_hour,observation_count,first_ns,last_ns
FROM correlation.original_contribution WHERE discovery_id=:sample_id ORDER BY relationship_id,utc_hour;
ROLLBACK;
