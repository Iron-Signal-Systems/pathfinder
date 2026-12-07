-- Explicit offline development-clone cutover. psql -X -1 -v ON_ERROR_STOP=1
-- -v authorization=I_APPROVE_OFFLINE_OBSERVATION_CUTOVER -f ...
-- Stop A/B and all observation writers first; retain receiver custody.
-- No deletion. The previous tables are retained in a private rollback schema.
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='45min';
SELECT set_config('pathfinder.retention_cutover_authorization', :'authorization',true);
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR
 current_setting('pathfinder.retention_cutover_authorization')<>'I_APPROVE_OFFLINE_OBSERVATION_CUTOVER' OR
 EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='pathfinder_retention_previous')
 THEN RAISE EXCEPTION 'explicit offline development cutover required'; END IF;
END
$guard$;
LOCK TABLE pathfinder.sensor_observation,pathfinder.sensor_dns_question,
 pathfinder.sensor_dns_record,pathfinder.sensor_enrichment_name,
 pathfinder.sensor_connection_observation_evidence,
 pathfinder_retention_stage.sensor_observation,pathfinder_retention_stage.sensor_dns_question,
 pathfinder_retention_stage.sensor_dns_record,pathfinder_retention_stage.sensor_enrichment_name
 IN ACCESS EXCLUSIVE MODE;
CREATE SCHEMA pathfinder_retention_previous;
REVOKE ALL ON SCHEMA pathfinder_retention_previous FROM PUBLIC;
DO $cutover$
DECLARE
 tbl text;
 src oid;
 dst oid;
 ts text;
 keys text;
 mismatch boolean;
 n bigint;
 m bigint;
 a jsonb;
 b jsonb;
 f record;
 g record;
 part record;
 linkname text;
 linkdef text;
BEGIN
 IF EXISTS(SELECT 1 FROM pathfinder.sensor_connection_observation_evidence) THEN
  RAISE EXCEPTION 'derived observation link must be empty for this cutover';
 END IF;
 SELECT conname,pg_get_constraintdef(oid) INTO STRICT linkname,linkdef
 FROM pg_constraint WHERE conrelid='pathfinder.sensor_connection_observation_evidence'::regclass
 AND confrelid='pathfinder.sensor_observation'::regclass AND contype='f' AND convalidated AND conparentid=0;

 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  src:=format('pathfinder.%I',tbl)::regclass;
  dst:=format('pathfinder_retention_stage.%I',tbl)::regclass;
  IF (SELECT relkind FROM pg_class WHERE oid=src)<>'r' OR
     (SELECT relkind FROM pg_class WHERE oid=dst)<>'p' OR
     (SELECT relowner FROM pg_class WHERE oid=src)<>(SELECT relowner FROM pg_class WHERE oid=dst)
  THEN RAISE EXCEPTION 'source/stage topology or owner mismatch: %',tbl; END IF;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum)
    INTO a FROM pg_attribute WHERE attrelid=src AND attnum>0 AND NOT attisdropped;
  SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum)
    INTO b FROM pg_attribute WHERE attrelid=dst AND attnum>0 AND NOT attisdropped;
  IF a IS DISTINCT FROM b THEN RAISE EXCEPTION 'column drift: %',tbl; END IF;
  SELECT string_agg(format('s.%I=d.%I',a.attname,a.attname),' AND ' ORDER BY k.ord)
    INTO keys FROM pg_constraint c CROSS JOIN LATERAL unnest(c.conkey) WITH ORDINALITY k(attnum,ord)
    JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=k.attnum
    WHERE c.conrelid=src AND c.contype='p' AND c.convalidated;
  IF keys IS NULL THEN RAISE EXCEPTION 'missing source primary key'; END IF;
  ts:=CASE WHEN tbl='sensor_observation' THEN 'observed_at' ELSE 'observation_at' END;
  EXECUTE format('SELECT count(*) FROM pathfinder.%I',tbl) INTO n;
  EXECUTE format('SELECT count(*) FROM pathfinder_retention_stage.%I',tbl) INTO m;
  IF n<>m THEN RAISE EXCEPTION 'final count mismatch: % source=% stage=%',tbl,n,m; END IF;
  -- Full equality gate. Locks guarantee no late rows arrive between comparison and swap.
  EXECUTE format('SELECT EXISTS(SELECT 1 FROM pathfinder.%I s LEFT JOIN pathfinder_retention_stage.%I d ON %s
     WHERE d.%I IS NULL OR ROW(s.*) IS DISTINCT FROM ROW(d.*))',tbl,tbl,keys,ts) INTO mismatch;
  IF mismatch THEN RAISE EXCEPTION 'final field mismatch: %',tbl; END IF;
  RAISE NOTICE 'RETENTION_CUTOVER_EXACT table=% rows=%',tbl,n;

  -- Exact non-owner table grants only. Existing role/owner remains unchanged.
  FOR g IN SELECT x.grantee,x.grantor,x.privilege_type,x.is_grantable,r.rolname
   FROM pg_class c CROSS JOIN LATERAL aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) x
   LEFT JOIN pg_roles r ON r.oid=x.grantee WHERE c.oid=src AND x.grantee<>c.relowner
  LOOP
   IF g.grantee=0 OR g.rolname IS NULL OR g.grantor<>(SELECT relowner FROM pg_class WHERE oid=src)
    OR g.is_grantable OR g.privilege_type NOT IN ('SELECT','INSERT')
   THEN RAISE EXCEPTION 'unsupported grant: %',tbl; END IF;
   EXECUTE format('GRANT %s ON pathfinder_retention_stage.%I TO %I',g.privilege_type,tbl,g.rolname);
   EXECUTE format('REVOKE %s ON pathfinder.%I FROM %I',g.privilege_type,tbl,g.rolname);
  END LOOP;
 END LOOP;

 EXECUTE format('ALTER TABLE pathfinder.sensor_connection_observation_evidence DROP CONSTRAINT %I',linkname);
 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  EXECUTE format('ALTER TABLE pathfinder.%I SET SCHEMA pathfinder_retention_previous',tbl);
 END LOOP;
 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  -- SET SCHEMA moves indexes, not table partitions. Move every leaf explicitly.
  FOR part IN SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid
   WHERE i.inhparent=format('pathfinder_retention_stage.%I',tbl)::regclass
  LOOP
   EXECUTE format('ALTER TABLE pathfinder_retention_stage.%I SET SCHEMA pathfinder',part.relname);
  END LOOP;
  EXECUTE format('ALTER TABLE pathfinder_retention_stage.%I SET SCHEMA pathfinder',tbl);
 END LOOP;
 EXECUTE format('ALTER TABLE pathfinder.sensor_connection_observation_evidence ADD CONSTRAINT %I %s',linkname,linkdef);
 IF (SELECT count(*) FROM pg_constraint WHERE confrelid='pathfinder.sensor_observation'::regclass
   AND contype='f' AND conparentid=0 AND convalidated)<>4
 THEN RAISE EXCEPTION 'missing canonical child dependencies'; END IF;
END
$cutover$;
DROP SCHEMA pathfinder_retention_stage RESTRICT;
SELECT 'RETENTION_OBSERVATION_CUTOVER_PASS_PREVIOUS_RETAINED' AS result;
