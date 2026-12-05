-- CI diagnostic only. Never apply to deployed databases.
-- All diagnostic tables and writes roll back; no FK/trigger is disabled.
BEGIN;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' THEN RAISE EXCEPTION 'disposable clone required'; END IF;
 IF (SELECT count(*) FROM pathfinder.sensor_observation o JOIN pathfinder.sensor s ON s.sensor_id=o.sensor_id WHERE s.sensor_key='ci-large-managed')<>25001 THEN
  RAISE EXCEPTION 'exact large-original fixture required';
 END IF;
END $guard$;

-- Stable, identical child rows for all comparisons.
CREATE TEMP TABLE pf_dns_fixture ON COMMIT DROP AS
SELECT d.observation_at,d.observation_id,d.question_ordinal,d.question_name,d.question_type
FROM pathfinder.sensor_dns_question d JOIN pathfinder.sensor_observation o
 ON (o.observed_at,o.observation_id)=(d.observation_at,d.observation_id)
JOIN pathfinder.sensor s ON s.sensor_id=o.sensor_id
WHERE s.sensor_key='ci-large-managed';
ANALYZE pf_dns_fixture;
CREATE TABLE pathfinder.ci_dns_flat_parent(
 observed_at timestamptz NOT NULL, observation_id uuid NOT NULL,
 PRIMARY KEY(observed_at,observation_id)
);
INSERT INTO pathfinder.ci_dns_flat_parent SELECT DISTINCT observation_at,observation_id FROM pf_dns_fixture;
ANALYZE pathfinder.ci_dns_flat_parent;
-- Identical table definitions and PKs; only the target of the FK differs.
CREATE TABLE pathfinder.ci_dns_partitioned_fk(LIKE pathfinder.sensor_dns_question INCLUDING ALL);
ALTER TABLE pathfinder.ci_dns_partitioned_fk ADD CONSTRAINT ci_partitioned_parent_fk
 FOREIGN KEY(observation_at,observation_id) REFERENCES pathfinder.sensor_observation(observed_at,observation_id) ON DELETE RESTRICT;
CREATE TABLE pathfinder.ci_dns_flat_fk(LIKE pathfinder.sensor_dns_question INCLUDING ALL);
ALTER TABLE pathfinder.ci_dns_flat_fk ADD CONSTRAINT ci_flat_parent_fk
 FOREIGN KEY(observation_at,observation_id) REFERENCES pathfinder.ci_dns_flat_parent(observed_at,observation_id) ON DELETE RESTRICT;
-- Diagnostic-only control: an isolated scratch table with no FK.
-- Never used by the runtime, never part of canonical acceptance.
CREATE TABLE pathfinder.ci_dns_pk_only(LIKE pathfinder.sensor_dns_question INCLUDING ALL);
SELECT 'PF_DNS_FK_DIAGNOSTIC fixture_rows' AS metric,count(*) FROM pf_dns_fixture;
SELECT 'PF_DNS_FK_DIAGNOSTIC partition_count' AS metric,count(*) FROM pg_inherits WHERE inhparent='pathfinder.sensor_observation'::regclass;
\echo PF_DNS_FK_PARTITIONED
EXPLAIN (ANALYZE,BUFFERS,WAL,TIMING OFF,SUMMARY ON) INSERT INTO pathfinder.ci_dns_partitioned_fk SELECT * FROM pf_dns_fixture;
\echo PF_DNS_FK_FLAT
EXPLAIN (ANALYZE,BUFFERS,WAL,TIMING OFF,SUMMARY ON) INSERT INTO pathfinder.ci_dns_flat_fk SELECT * FROM pf_dns_fixture;
\echo PF_DNS_PK_ONLY_CONTROL
EXPLAIN (ANALYZE,BUFFERS,WAL,TIMING OFF,SUMMARY ON) INSERT INTO pathfinder.ci_dns_pk_only SELECT * FROM pf_dns_fixture;
-- Repeat with warm data and reverse ordering, retaining the same constraints.
TRUNCATE pathfinder.ci_dns_partitioned_fk,pathfinder.ci_dns_flat_fk,pathfinder.ci_dns_pk_only;
\echo PF_DNS_PK_ONLY_WARM
EXPLAIN (ANALYZE,BUFFERS,WAL,TIMING OFF,SUMMARY ON) INSERT INTO pathfinder.ci_dns_pk_only SELECT * FROM pf_dns_fixture;
\echo PF_DNS_FK_FLAT_WARM
EXPLAIN (ANALYZE,BUFFERS,WAL,TIMING OFF,SUMMARY ON) INSERT INTO pathfinder.ci_dns_flat_fk SELECT * FROM pf_dns_fixture;
\echo PF_DNS_FK_PARTITIONED_WARM
EXPLAIN (ANALYZE,BUFFERS,WAL,TIMING OFF,SUMMARY ON) INSERT INTO pathfinder.ci_dns_partitioned_fk SELECT * FROM pf_dns_fixture;
ROLLBACK;
