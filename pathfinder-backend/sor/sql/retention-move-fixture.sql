-- Disposable PostgreSQL regression only. This is NOT an operational
-- maintenance executor. The production executor must obtain B verification
-- and cohort closure from authoritative state, not an operator assertion.
-- psql -1 -v ON_ERROR_STOP=1 -v day=2026-12-06 -v target=pf_retention_fixture_warm
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='60s';
SELECT set_config('pathfinder.retention_fixture_day', :'day',true),
       set_config('pathfinder.retention_fixture_target', :'target',true);
DO $move$
DECLARE
 d date := current_setting('pathfinder.retention_fixture_day')::date;
 target text := current_setting('pathfinder.retention_fixture_target');
 space_oid oid;
 tbl text;
 leaf text;
 child oid;
 toast_oid oid;
 idx record;
 lo timestamptz;
 hi timestamptz;
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR d IS DISTINCT FROM DATE '2026-12-06'
 OR target NOT IN ('pf_retention_fixture_warm','pf_retention_fixture_cold')
 OR (SELECT count(*) FROM pathfinder.sensor)<>1
 OR NOT EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test'
   AND sensor_id='00000000-0000-0000-0000-000000000011')
 OR (SELECT count(*) FROM pathfinder.sensor_observation)<>2
 THEN RAISE EXCEPTION 'disposable retention fixture required'; END IF;
 SELECT oid INTO STRICT space_oid FROM pg_tablespace WHERE spcname=target;
 lo:=d::timestamp AT TIME ZONE 'UTC'; hi:=(d+1)::timestamp AT TIME ZONE 'UTC';
 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  leaf:=tbl||'_'||to_char(d,'YYYYMMDD');
  SELECT c.oid INTO STRICT child FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid
   JOIN pg_namespace n ON n.oid=c.relnamespace
   WHERE i.inhparent=format('pathfinder.%I',tbl)::regclass AND n.nspname='pathfinder' AND c.relname=leaf
    AND pg_get_expr(c.relpartbound,c.oid)=format('FOR VALUES FROM (%L) TO (%L)',lo,hi);
  EXECUTE format('ALTER TABLE pathfinder.%I SET TABLESPACE %I',leaf,target);
  FOR idx IN SELECT n.nspname,c.relname FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid
   JOIN pg_namespace n ON n.oid=c.relnamespace WHERE i.indrelid=child
  LOOP
   EXECUTE format('ALTER INDEX %I.%I SET TABLESPACE %I',idx.nspname,idx.relname,target);
  END LOOP;
  SELECT reltoastrelid INTO STRICT toast_oid FROM pg_class WHERE oid=child;
  IF EXISTS(SELECT 1 FROM pg_class WHERE oid=child AND reltablespace<>space_oid)
    OR EXISTS(SELECT 1 FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid WHERE i.indrelid=child AND c.reltablespace<>space_oid)
    OR (toast_oid<>0 AND (EXISTS(SELECT 1 FROM pg_class WHERE oid=toast_oid AND reltablespace<>space_oid)
      OR EXISTS(SELECT 1 FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid WHERE i.indrelid=toast_oid AND c.reltablespace<>space_oid)))
  THEN RAISE EXCEPTION 'incomplete tablespace movement: %',leaf; END IF;
 END LOOP;
END
$move$;
SELECT 'RETENTION_FIXTURE_TABLESPACE_MOVE_PASS' AS result;
