-- Isolated, empty development clone only. Execute with psql -X -1
-- -v ON_ERROR_STOP=1. No CASCADE, no evidence conversion, no trigger
-- bypass. Old schema is restored automatically on any transaction error.
DO $flat$
DECLARE
 old_oid oid := 'pathfinder.sensor_observation'::regclass;
 old_owner oid;
 old_column_contract jsonb;
 new_column_contract jsonb;
 owner_name text;
 table_comment text;
 keys text[] := ARRAY[]::text[];
 indexes text[] := ARRAY[]::text[];
 outbound text[] := ARRAY[]::text[];
 inbound text[] := ARRAY[]::text[];
 grants text[] := ARRAY[]::text[];
 item record;
 ddl text;
BEGIN
 IF current_database() <> 'pathfinder_c1_clone' THEN
  RAISE EXCEPTION 'isolated development clone required';
 END IF;
 LOCK TABLE pathfinder.sensor_batch, pathfinder.sensor_observation,
 pathfinder.sensor_dns_question, pathfinder.sensor_dns_record,
 pathfinder.sensor_enrichment_name, pathfinder.sensor_connection_observation_evidence
 IN ACCESS EXCLUSIVE MODE;
 IF EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_observation)
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_dns_question)
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_dns_record)
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_enrichment_name)
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_connection_observation_evidence)
 THEN RAISE EXCEPTION 'empty sensor clone required; no evidence conversion'; END IF;
 IF (SELECT relkind FROM pg_class WHERE oid=old_oid)<>'p'
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_managed_record_count_check' AND convalidated)
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid=old_oid AND conname='sensor_observation_batch_record_time_key' AND contype='u' AND convalidated)
 OR (SELECT count(*) FROM pg_constraint WHERE confrelid=old_oid AND contype='f' AND conparentid=0 AND convalidated)<>4
 OR EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid=old_oid AND NOT tgisinternal)
 OR EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid=old_oid AND attacl IS NOT NULL)
 OR EXISTS(SELECT 1 FROM pg_class WHERE oid=old_oid AND (relrowsecurity OR relforcerowsecurity))
 THEN RAISE EXCEPTION 'unexpected observation schema or permissions'; END IF;
 SELECT relowner,obj_description(oid,'pg_class') INTO STRICT old_owner,table_comment FROM pg_class WHERE oid=old_oid;
 SELECT rolname INTO STRICT owner_name FROM pg_roles WHERE oid=old_owner;

 -- Record exact constraints and standalone index definitions before
 -- dropping the empty partition hierarchy. No key is replaced by a hint.
 FOR item IN SELECT conname,contype,pg_get_constraintdef(oid) AS def
 FROM pg_constraint WHERE conrelid=old_oid AND conparentid=0
 LOOP
  IF item.contype IN ('p','u') THEN
   keys:=array_append(keys,format('ALTER TABLE pathfinder.sensor_observation ADD CONSTRAINT %I %s',item.conname,item.def));
  ELSIF item.contype='f' THEN
   outbound:=array_append(outbound,format('ALTER TABLE pathfinder.sensor_observation ADD CONSTRAINT %I %s',item.conname,item.def));
  ELSIF item.contype NOT IN ('c','n') THEN RAISE EXCEPTION 'unexpected constraint %',item.conname; END IF;
 END LOOP;
 IF cardinality(keys)<>2 OR cardinality(outbound)<>1 THEN RAISE EXCEPTION 'unexpected parent keys'; END IF;
 FOR item IN SELECT c.relname,i.indexrelid,i.indisunique,i.indisvalid
 FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid
 WHERE i.indrelid=old_oid AND NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conindid=i.indexrelid AND conrelid=old_oid)
 LOOP
  IF NOT item.indisvalid THEN RAISE EXCEPTION 'invalid source index'; END IF;
  IF item.relname IN ('sensor_observation_dns_time_idx','sensor_observation_sni_time_idx') THEN
   IF item.indisunique THEN RAISE EXCEPTION 'unexpected unique reporting index'; END IF;
  ELSE
   -- PostgreSQL deparses partitioned index definitions with ONLY.
   indexes:=array_append(indexes,replace(pg_get_indexdef(item.indexrelid),' ON ONLY ',' ON '));
  END IF;
 END LOOP;
 FOR item IN SELECT conrelid::regclass::text AS rel,conname,pg_get_constraintdef(oid) AS def
 FROM pg_constraint WHERE confrelid=old_oid AND contype='f' AND conparentid=0
 LOOP
  inbound:=array_append(inbound,format('ALTER TABLE %s ADD CONSTRAINT %I %s',item.rel,item.conname,item.def));
  EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I',item.rel,item.conname);
 END LOOP;
 -- Capture role grants, not assumptions about the target jail role names.
 FOR item IN SELECT x.grantee,x.grantor,x.privilege_type,x.is_grantable,r.rolname
 FROM pg_class c CROSS JOIN LATERAL aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) x
 LEFT JOIN pg_roles r ON r.oid=x.grantee WHERE c.oid=old_oid AND x.grantee<>old_owner
 LOOP
  IF item.grantee=0 OR item.grantor<>old_owner OR item.rolname IS NULL
  OR item.privilege_type NOT IN ('SELECT','INSERT') OR item.is_grantable
  THEN RAISE EXCEPTION 'unexpected observation grant'; END IF;
  grants:=array_append(grants,format('GRANT %s ON pathfinder.sensor_observation TO %I',item.privilege_type,item.rolname));
 END LOOP;
 -- PostgreSQL 18 represents NOT NULL as named constraints. LIKE copies
 -- nullability and CHECKs; compare the resulting column contract explicitly.
 SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum) INTO old_column_contract FROM pg_attribute WHERE attrelid=old_oid AND attnum>0 AND NOT attisdropped;
 CREATE TABLE pathfinder.sensor_observation_flat (LIKE pathfinder.sensor_observation INCLUDING ALL EXCLUDING INDEXES);
 SELECT jsonb_agg(jsonb_build_array(attname,atttypid,atttypmod,attnotnull,attcollation,attidentity,attgenerated) ORDER BY attnum) INTO new_column_contract FROM pg_attribute WHERE attrelid='pathfinder.sensor_observation_flat'::regclass AND attnum>0 AND NOT attisdropped;
 IF old_column_contract IS DISTINCT FROM new_column_contract THEN RAISE EXCEPTION 'replacement column contract differs'; END IF;
 DROP TABLE pathfinder.sensor_observation RESTRICT;
 ALTER TABLE pathfinder.sensor_observation_flat RENAME TO sensor_observation;
 FOREACH ddl IN ARRAY keys LOOP EXECUTE ddl; END LOOP;
 FOREACH ddl IN ARRAY indexes LOOP EXECUTE ddl; END LOOP;
 FOREACH ddl IN ARRAY outbound LOOP EXECUTE ddl; END LOOP;
 FOREACH ddl IN ARRAY inbound LOOP EXECUTE ddl; END LOOP;
 EXECUTE format('ALTER TABLE pathfinder.sensor_observation OWNER TO %I',owner_name);
 -- Reject unexpected default ACLs instead of silently granting access.
 IF EXISTS(SELECT 1 FROM pg_class c CROSS JOIN LATERAL aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) x WHERE c.oid='pathfinder.sensor_observation'::regclass AND x.grantee<>c.relowner) THEN
  RAISE EXCEPTION 'unexpected replacement table default privileges';
 END IF;
 FOREACH ddl IN ARRAY grants LOOP EXECUTE ddl; END LOOP;
 EXECUTE format('COMMENT ON TABLE pathfinder.sensor_observation IS %L',table_comment);
 IF (SELECT count(*) FROM pg_constraint WHERE confrelid='pathfinder.sensor_observation'::regclass AND contype='f' AND convalidated)<>4
 THEN RAISE EXCEPTION 'missing validated observation child FK'; END IF;
END
$flat$;
