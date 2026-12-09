-- Isolated candidate: logged reusable A staging, existing typed V6 base
-- projection, no historical indexes, no live migration or grants.
-- Apply in a transaction on disposable pathfinder_c1_clone.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='30s';
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone'
 OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='pathfinder_a_stage')
 OR NOT EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='pathfinder.sensor_observation'::regclass AND attname='wire_kind' AND NOT attisdropped)
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 THEN RAISE EXCEPTION 'empty relational development clone required'; END IF;
END $guard$;
CREATE SCHEMA pathfinder_a_stage;
REVOKE ALL ON SCHEMA pathfinder_a_stage FROM PUBLIC;
DO $stage$
DECLARE
 tbl text;
 src oid;
 dst oid;
 a jsonb;
 b jsonb;
 k record;
 def text;
 keys integer;
BEGIN
 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  src:=format('pathfinder.%I',tbl)::regclass;
  IF EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid=src AND attname='raw_record' AND NOT attisdropped)
   OR EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid=src AND NOT tgisinternal)
   OR EXISTS(SELECT 1 FROM pg_class WHERE oid=src AND (relrowsecurity OR relforcerowsecurity))
   OR EXISTS(SELECT 1 FROM pg_index x WHERE x.indrelid=src AND x.indisunique AND NOT EXISTS(SELECT 1 FROM pg_constraint c WHERE c.conrelid=src AND c.conindid=x.indexrelid AND c.contype IN ('p','u','x')))
  THEN RAISE EXCEPTION 'unsupported source contract %',tbl; END IF;
  EXECUTE format('CREATE TABLE pathfinder_a_stage.%I (LIKE pathfinder.%I INCLUDING ALL EXCLUDING INDEXES)',tbl,tbl);
  dst:=format('pathfinder_a_stage.%I',tbl)::regclass;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum) INTO a FROM pg_attribute WHERE attrelid=src AND attnum>0 AND NOT attisdropped;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum) INTO b FROM pg_attribute WHERE attrelid=dst AND attnum>0 AND NOT attisdropped;
  IF a IS DISTINCT FROM b THEN RAISE EXCEPTION 'column drift %',tbl; END IF;
  keys:=0;
  FOR k IN SELECT conname,contype,convalidated,confrelid,pg_get_constraintdef(oid) AS ddl FROM pg_constraint WHERE conrelid=src AND conparentid=0 ORDER BY CASE contype WHEN 'p' THEN 0 WHEN 'u' THEN 1 ELSE 2 END
  LOOP
   IF NOT k.convalidated THEN RAISE EXCEPTION 'unvalidated source constraint %',k.conname; END IF;
   def:=k.ddl;
   IF k.contype IN ('p','u') THEN
    -- Flat staging can enforce batch-wide ordinal uniqueness directly.
    IF tbl='sensor_observation' AND k.contype='u' THEN
     IF def NOT IN ('UNIQUE (batch_id, record_ordinal, observed_at)','UNIQUE (observed_at, batch_id, record_ordinal)') THEN RAISE EXCEPTION 'unexpected observation uniqueness'; END IF;
     def:='UNIQUE (batch_id, record_ordinal)';
    END IF;
    keys:=keys+1;
   ELSIF k.contype='f' THEN
    IF k.confrelid='pathfinder.sensor_observation'::regclass THEN
     def:=replace(def,'REFERENCES pathfinder.sensor_observation','REFERENCES pathfinder_a_stage.sensor_observation');
     IF position('REFERENCES pathfinder_a_stage.sensor_observation' IN def)=0 THEN RAISE EXCEPTION 'unexpected child reference'; END IF;
    ELSIF k.confrelid<>'pathfinder.sensor_batch'::regclass THEN RAISE EXCEPTION 'unexpected FK %',def;
    END IF;
   ELSIF k.contype IN ('c','n') THEN CONTINUE;
   ELSE RAISE EXCEPTION 'unexpected constraint %',k.conname;
   END IF;
   EXECUTE format('ALTER TABLE pathfinder_a_stage.%I ADD CONSTRAINT %I %s',tbl,k.conname,def);
  END LOOP;
  IF keys<>CASE WHEN tbl='sensor_observation' THEN 2 ELSE 1 END THEN RAISE EXCEPTION 'unexpected integrity key count %',tbl; END IF;
  EXECUTE format('REVOKE ALL ON pathfinder_a_stage.%I FROM PUBLIC',tbl);
 END LOOP;
END $stage$;
SELECT 'A_STAGING_BASE_SCHEMA_CANDIDATE' AS result;
