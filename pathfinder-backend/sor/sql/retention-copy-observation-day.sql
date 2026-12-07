-- Shadow copy only. psql -X -1 -v ON_ERROR_STOP=1 -v day=YYYY-MM-DD -f ...
-- One UTC day per transaction; no source writes, no live cutover or expiry.
-- Repeatable-read keeps parent/child rows and their validation on one snapshot.
-- Late arrivals after the snapshot require a final reconciliation before cutover.
SET TRANSACTION ISOLATION LEVEL REPEATABLE READ;
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='30min';
SELECT set_config('pathfinder.retention_copy_day', :'day',true);

DO $copy$
DECLARE
 d date := current_setting('pathfinder.retention_copy_day')::date;
 lo timestamptz;
 hi timestamptz;
 tbl text;
 ts text;
 src oid;
 dst oid;
 a jsonb;
 b jsonb;
 cols text;
 sourcecols text;
 join_keys text;
 inserted bigint;
 source_count bigint;
 target_count bigint;
 mismatch boolean;
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR d IS NULL OR NOT isfinite(d)
 THEN RAISE EXCEPTION 'explicit development clone and UTC day required'; END IF;
 lo:=d::timestamp AT TIME ZONE 'UTC';
 hi:=(d+1)::timestamp AT TIME ZONE 'UTC';
 -- Serialize shadow writers only; do not block normal A inserts.
 LOCK TABLE pathfinder_retention_stage.sensor_observation,
 pathfinder_retention_stage.sensor_dns_question,
 pathfinder_retention_stage.sensor_dns_record,
 pathfinder_retention_stage.sensor_enrichment_name IN SHARE ROW EXCLUSIVE MODE;

 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  ts:=CASE WHEN tbl='sensor_observation' THEN 'observed_at' ELSE 'observation_at' END;
  src:=format('pathfinder.%I',tbl)::regclass;
  dst:=format('pathfinder_retention_stage.%I',tbl)::regclass;
  IF (SELECT relkind FROM pg_class WHERE oid=src)<>'r' OR
     (SELECT relkind FROM pg_class WHERE oid=dst)<>'p' OR
     NOT EXISTS(SELECT 1 FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid
        WHERE i.inhparent=dst AND c.relname=tbl||'_'||to_char(d,'YYYYMMDD'))
  THEN RAISE EXCEPTION 'missing source or prepared cohort: %',tbl; END IF;

  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum),
   string_agg(format('%I',attname),',' ORDER BY attnum),
   string_agg(format('s.%I',attname),',' ORDER BY attnum)
   INTO a,cols,sourcecols FROM pg_attribute WHERE attrelid=src AND attnum>0 AND NOT attisdropped;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum)
   INTO b FROM pg_attribute WHERE attrelid=dst AND attnum>0 AND NOT attisdropped;
  IF a IS DISTINCT FROM b OR EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid=src AND attnum>0 AND NOT attisdropped AND (attgenerated<>'' OR attidentity<>''))
  THEN RAISE EXCEPTION 'unsupported column drift: %',tbl; END IF;
  SELECT string_agg(format('s.%I=d.%I',a.attname,a.attname),' AND ' ORDER BY k.ord)
   INTO join_keys FROM pg_constraint c CROSS JOIN LATERAL unnest(c.conkey) WITH ORDINALITY k(attnum,ord)
   JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=k.attnum
   WHERE c.conrelid=src AND c.contype='p' AND c.convalidated;
  IF join_keys IS NULL THEN RAISE EXCEPTION 'missing exact primary key: %',tbl; END IF;

  -- Copy only missing keys; mismatched existing rows are never overwritten.
  EXECUTE format('INSERT INTO pathfinder_retention_stage.%I (%s)
   SELECT %s FROM pathfinder.%I s
   WHERE s.%I >= $1 AND s.%I < $2 AND NOT EXISTS
    (SELECT 1 FROM pathfinder_retention_stage.%I d WHERE d.%I >= $1 AND d.%I < $2 AND %s)',
   tbl,cols,sourcecols,tbl,ts,ts,tbl,ts,ts,join_keys) USING lo,hi;
  GET DIAGNOSTICS inserted=ROW_COUNT;

  EXECUTE format('SELECT count(*) FROM pathfinder.%I WHERE %I >= $1 AND %I < $2',tbl,ts,ts)
   INTO source_count USING lo,hi;
  EXECUTE format('SELECT count(*) FROM pathfinder_retention_stage.%I WHERE %I >= $1 AND %I < $2',tbl,ts,ts)
   INTO target_count USING lo,hi;
  IF source_count<>target_count THEN RAISE EXCEPTION 'cohort count mismatch: % source=% stage=%',tbl,source_count,target_count; END IF;
  -- Equal counts + unique primary keys + exact null-safe field comparison
  -- prove equal rows, including timestamps, arrays and nested child ordinals.
  EXECUTE format('SELECT EXISTS(SELECT 1 FROM pathfinder.%I s
   LEFT JOIN pathfinder_retention_stage.%I d ON (%s) AND d.%I >= $1 AND d.%I < $2
   WHERE s.%I >= $1 AND s.%I < $2
   AND (d.%I IS NULL OR ROW(s.*) IS DISTINCT FROM ROW(d.*)))',tbl,tbl,join_keys,ts,ts,ts,ts,ts)
   INTO mismatch USING lo,hi;
  IF mismatch THEN RAISE EXCEPTION 'cohort field mismatch: %',tbl; END IF;
  RAISE NOTICE 'RETENTION_COPY day=% table=% inserted=% exact_rows=%',d,tbl,inserted,source_count;
 END LOOP;
END
$copy$;
SELECT 'RETENTION_OBSERVATION_DAY_SNAPSHOT_PASS' AS result;
