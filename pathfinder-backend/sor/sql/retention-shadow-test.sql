-- Disposable PostgreSQL 18 regression checks; not a deployment script.
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;
DO $test$
DECLARE
 tbl text;
 src oid;
 dst oid;
 a text[];
 b text[];
BEGIN
 IF current_database()<>'pathfinder_c1_clone' THEN RAISE EXCEPTION 'fixture DB required'; END IF;
 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  src:=format('pathfinder.%I',tbl)::regclass;
  dst:=format('pathfinder_retention_stage.%I',tbl)::regclass;
  IF (SELECT relkind FROM pg_class WHERE oid=src)<>'r' OR
     (SELECT relkind FROM pg_class WHERE oid=dst)<>'p' OR
     (SELECT count(*) FROM pg_inherits WHERE inhparent=dst)<>3
  THEN RAISE EXCEPTION 'unexpected source or destination topology: %',tbl; END IF;
  SELECT array_agg(pg_get_constraintdef(oid) ORDER BY pg_get_constraintdef(oid))
    INTO a FROM pg_constraint WHERE conrelid=src AND contype IN ('p','u','c');
  SELECT array_agg(pg_get_constraintdef(oid) ORDER BY pg_get_constraintdef(oid))
    INTO b FROM pg_constraint WHERE conrelid=dst AND contype IN ('p','u','c');
  IF a IS DISTINCT FROM b THEN RAISE EXCEPTION 'key/check mismatch: %',tbl; END IF;
  IF EXISTS(SELECT 1 FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhrelid
    WHERE i.inhparent=dst AND pg_get_expr(p.relpartbound,p.oid)='DEFAULT')
  THEN RAISE EXCEPTION 'unbounded default partition'; END IF;
  IF has_schema_privilege('pathfinder_app','pathfinder_retention_stage','USAGE')
  THEN RAISE EXCEPTION 'stage unexpectedly accessible to live writer'; END IF;
 END LOOP;
 IF (SELECT count(*) FROM pg_constraint WHERE contype='f' AND conparentid=0 AND convalidated
  AND confrelid='pathfinder_retention_stage.sensor_observation'::regclass)<>3
 THEN RAISE EXCEPTION 'missing validated shadow child FKs'; END IF;
 BEGIN
  INSERT INTO pathfinder_retention_stage.sensor_dns_question(observation_at,observation_id,question_ordinal,question_name,question_type)
   VALUES ('2026-12-06 00:00:00+00','00000000-0000-0000-0000-000000000001',0,'test.invalid','A');
  RAISE EXCEPTION 'orphan accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL;
 END;
 BEGIN
  INSERT INTO pathfinder_retention_stage.sensor_dns_question(observation_at,observation_id,question_ordinal,question_name,question_type)
   VALUES ('2026-12-08 00:00:00+00','00000000-0000-0000-0000-000000000001',0,'test.invalid','A');
  RAISE EXCEPTION 'out of range accepted';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
END
$test$;
SELECT 'RETENTION_SHADOW_SCHEMA_PASS' AS result;
