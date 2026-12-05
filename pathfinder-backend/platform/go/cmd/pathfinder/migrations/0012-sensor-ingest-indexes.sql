-- Explicit isolated development migration; never automatically applied.
-- Preserve the exact uniqueness set and every FK / primary key.
-- Search-oriented indexes are deferred to reporting, not evidence ingestion.
DO $$
DECLARE
 t text;
 c text;
BEGIN
 IF current_database() <> 'pathfinder_c1_clone' THEN
   RAISE EXCEPTION 'isolated development clone required';
 END IF;
 LOCK TABLE pathfinder.sensor_observation, pathfinder.sensor_conntrack_event, pathfinder.sensor_batch IN ACCESS EXCLUSIVE MODE;
 IF EXISTS (SELECT 1 FROM pathfinder.sensor_batch)
 OR EXISTS (SELECT 1 FROM pathfinder.sensor_observation)
 OR EXISTS (SELECT 1 FROM pathfinder.sensor_conntrack_event) THEN
   RAISE EXCEPTION 'empty sensor clone required';
 END IF;
 IF NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid='pathfinder.sensor_observation'::regclass AND attname='wire_kind' AND NOT attisdropped) THEN
   RAISE EXCEPTION 'relational migration 0011 required';
 END IF;
 FOREACH t IN ARRAY ARRAY['sensor_observation','sensor_conntrack_event'] LOOP
   SELECT conname INTO STRICT c FROM pg_constraint
   WHERE conrelid=format('pathfinder.%I',t)::regclass AND contype='u'
     AND pg_get_constraintdef(oid)='UNIQUE (observed_at, batch_id, record_ordinal)';
   EXECUTE format('ALTER TABLE pathfinder.%I DROP CONSTRAINT %I',t,c);
   EXECUTE format('ALTER TABLE pathfinder.%I ADD CONSTRAINT %I UNIQUE (batch_id, record_ordinal, observed_at)',t,t||'_batch_record_time_key');
 END LOOP;
END $$;
DROP INDEX pathfinder.sensor_observation_batch_lookup_idx;
DROP INDEX pathfinder.sensor_conntrack_batch_lookup_idx;
DROP INDEX pathfinder.sensor_observation_tuple_idx;
DROP INDEX pathfinder.sensor_observation_sensor_time_idx;
DROP INDEX pathfinder.sensor_observation_source_time_idx;
DROP INDEX pathfinder.sensor_observation_dest_time_idx;
DROP INDEX pathfinder.sensor_conntrack_sensor_time_idx;
DROP INDEX pathfinder.sensor_conntrack_id_time_idx;
DROP INDEX pathfinder.sensor_conntrack_orig_time_idx;
DROP INDEX pathfinder.sensor_conntrack_reply_time_idx;
-- Keep primary keys, batch identity, timestamp BRIN, DNS and SNI indexes.
-- B still checks every partition for extra evidence, without time filtering.
