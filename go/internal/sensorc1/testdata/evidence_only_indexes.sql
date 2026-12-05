-- Disposable CI experiment. Remove only named nonunique observation
-- reporting indexes. Keep exact identity, verification and FK indexes,
-- BRIN for maintenance, and every other table unchanged.
DO $guard$
DECLARE idx text;
BEGIN
 IF current_database() <> 'pathfinder_c1_clone' OR
 (SELECT relkind FROM pg_class WHERE oid='pathfinder.sensor_observation'::regclass)<>'r'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch) THEN
  RAISE EXCEPTION 'empty flat disposable clone required';
 END IF;
 FOREACH idx IN ARRAY ARRAY['sensor_observation_dns_time_idx','sensor_observation_sni_time_idx'] LOOP
  IF NOT EXISTS (SELECT 1 FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid
   JOIN pg_namespace n ON n.oid=c.relnamespace
   WHERE n.nspname='pathfinder' AND c.relname=idx
   AND i.indrelid='pathfinder.sensor_observation'::regclass
   AND NOT i.indisunique AND NOT i.indisprimary
   AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conindid=i.indexrelid))
  THEN RAISE EXCEPTION 'unexpected index identity: %',idx; END IF;
  EXECUTE format('DROP INDEX pathfinder.%I',idx);
 END LOOP;
END $guard$;
