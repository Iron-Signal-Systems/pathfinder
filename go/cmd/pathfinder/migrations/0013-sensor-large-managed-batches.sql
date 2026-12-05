-- Explicit forward-only development migration. Preserve 0008–0012,
-- existing evidence, FK/unique constraints and completion semantics.
-- Apply with psql -X -1 -v ON_ERROR_STOP=1 in the isolated clone only.
DO $large$
DECLARE
    old_name text;
    old_count integer;
    old_expression text;
    count_att smallint;
BEGIN
    IF current_database() <> 'pathfinder_c1_clone' THEN
        RAISE EXCEPTION 'isolated development clone required';
    END IF;
    LOCK TABLE pathfinder.sensor_batch IN ACCESS EXCLUSIVE MODE;
    IF NOT EXISTS (
        SELECT 1 FROM pg_attribute
        WHERE attrelid='pathfinder.sensor_observation'::regclass
          AND attname='wire_kind' AND NOT attisdropped
    ) OR NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid='pathfinder.sensor_observation'::regclass
          AND conname='sensor_observation_batch_record_time_key'
          AND contype='u' AND convalidated
    ) THEN
        RAISE EXCEPTION 'relational and reduced-index migrations 0011/0012 required';
    END IF;
    SELECT attnum INTO STRICT count_att
    FROM pg_attribute
    WHERE attrelid='pathfinder.sensor_batch'::regclass
      AND attname='record_count' AND NOT attisdropped
      AND atttypid='bigint'::regtype AND attnotnull;
    SELECT count(*), min(conname::text),
           min(regexp_replace(pg_get_expr(conbin,conrelid),'[[:space:]()]','','g'))
      INTO old_count,old_name,old_expression
    FROM pg_constraint
    WHERE conrelid='pathfinder.sensor_batch'::regclass
      AND contype='c' AND convalidated
      AND conkey=ARRAY[count_att]::smallint[];
    IF old_count<>1 OR old_expression IS DISTINCT FROM 'record_count>=1ANDrecord_count<=25000' THEN
        RAISE EXCEPTION 'exact original 1..25000 record count constraint required: %', old_expression;
    END IF;
    ALTER TABLE pathfinder.sensor_batch
        ADD CONSTRAINT sensor_batch_managed_record_count_check
        CHECK (record_count BETWEEN 1 AND 1000000);
    EXECUTE format('ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT %I',old_name);
END
$large$;
