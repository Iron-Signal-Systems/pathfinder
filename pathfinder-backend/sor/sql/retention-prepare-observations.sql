-- Development shadow-schema preparation only. No copy, cutover or expiry.
-- Run in a transaction, against a disposable clone first.
-- Existing observation parent and dependent tables are not modified.
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='30s';
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;

DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR
  (SELECT relkind FROM pg_class WHERE oid='pathfinder.sensor_observation'::regclass)<>'r'
 THEN RAISE EXCEPTION 'expected flat observation development clone'; END IF;
 IF EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='pathfinder_retention_stage')
 THEN RAISE EXCEPTION 'retention stage already exists; inspect rather than replace'; END IF;
 IF (SELECT count(*) FROM pg_constraint WHERE confrelid='pathfinder.sensor_observation'::regclass AND contype='f' AND conparentid=0 AND convalidated)<>4
 THEN RAISE EXCEPTION 'unexpected observation dependencies'; END IF;
END
$guard$;

CREATE SCHEMA pathfinder_retention_stage;
REVOKE ALL ON SCHEMA pathfinder_retention_stage FROM PUBLIC;

-- LIKE carries every source column, default, check and index. Foreign keys
-- are not copied by LIKE, so reconstruct exact validated source definitions.
CREATE TABLE pathfinder_retention_stage.sensor_observation
 (LIKE pathfinder.sensor_observation INCLUDING ALL)
 PARTITION BY RANGE(observed_at);
CREATE TABLE pathfinder_retention_stage.sensor_dns_question
 (LIKE pathfinder.sensor_dns_question INCLUDING ALL)
 PARTITION BY RANGE(observation_at);
CREATE TABLE pathfinder_retention_stage.sensor_dns_record
 (LIKE pathfinder.sensor_dns_record INCLUDING ALL)
 PARTITION BY RANGE(observation_at);
CREATE TABLE pathfinder_retention_stage.sensor_enrichment_name
 (LIKE pathfinder.sensor_enrichment_name INCLUDING ALL)
 PARTITION BY RANGE(observation_at);

DO $contract$
DECLARE
 tbl text;
 src oid;
 dst oid;
 a jsonb;
 b jsonb;
 f record;
BEGIN
 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  src:=format('pathfinder.%I',tbl)::regclass;
  dst:=format('pathfinder_retention_stage.%I',tbl)::regclass;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum)
   INTO a FROM pg_attribute WHERE attrelid=src AND attnum>0 AND NOT attisdropped;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum)
   INTO b FROM pg_attribute WHERE attrelid=dst AND attnum>0 AND NOT attisdropped;
  IF a IS DISTINCT FROM b THEN RAISE EXCEPTION 'column contract mismatch: %',tbl; END IF;
  IF EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid=src AND NOT tgisinternal) OR
     EXISTS(SELECT 1 FROM pg_class WHERE oid=src AND (relrowsecurity OR relforcerowsecurity))
  THEN RAISE EXCEPTION 'unsupported source trigger or row security: %',tbl; END IF;
  FOR f IN SELECT conname,confrelid,convalidated,pg_get_constraintdef(oid) AS def
   FROM pg_constraint WHERE conrelid=src AND contype='f' AND conparentid=0
  LOOP
   IF NOT f.convalidated THEN RAISE EXCEPTION 'unvalidated source foreign key'; END IF;
   IF f.confrelid='pathfinder.sensor_observation'::regclass THEN
    f.def:=replace(f.def,'REFERENCES pathfinder.sensor_observation','REFERENCES pathfinder_retention_stage.sensor_observation');
    IF position('REFERENCES pathfinder_retention_stage.sensor_observation' IN f.def)=0 THEN RAISE EXCEPTION 'unexpected FK deparse'; END IF;
   ELSIF f.confrelid<>'pathfinder.sensor_batch'::regclass THEN
    RAISE EXCEPTION 'unexpected dependency: %',f.def;
   END IF;
   EXECUTE format('ALTER TABLE pathfinder_retention_stage.%I ADD CONSTRAINT %I %s',tbl,f.conname,f.def);
  END LOOP;
  EXECUTE format('REVOKE ALL ON pathfinder_retention_stage.%I FROM PUBLIC',tbl);
 END LOOP;
END
$contract$;

-- No default partition: uncovered time ranges must fail visibly rather
-- than accumulating an unbounded fallback. Explicit cohort creation and
-- guarded copy/cutover are separate steps.
-- The empty derived connection link is deliberately not altered.
-- Its incoming FK must be rebound during separately accepted cutover.
SELECT 'RETENTION_OBSERVATION_SHADOW_PREPARED' AS result;
