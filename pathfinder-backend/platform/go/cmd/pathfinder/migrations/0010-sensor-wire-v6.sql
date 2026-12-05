-- Forward-only extension of the sensor batch wire schema constraint.
-- Preserve migrations 0008/0009 and existing source rows unchanged.
DO $v6$
DECLARE
    old_name text;
    old_count integer;
BEGIN
    SELECT count(*), min(c.conname::text) INTO old_count, old_name
    FROM pg_constraint c
    WHERE c.conrelid = 'pathfinder.sensor_batch'::regclass
      AND c.contype = 'c' AND c.convalidated
      AND c.conkey @> ARRAY[
        (SELECT attnum FROM pg_attribute WHERE attrelid=c.conrelid AND attname='stream' AND NOT attisdropped),
        (SELECT attnum FROM pg_attribute WHERE attrelid=c.conrelid AND attname='schema_version' AND NOT attisdropped)
      ]::smallint[]
      AND cardinality(c.conkey)=2;
    IF old_count <> 1 THEN
        RAISE EXCEPTION 'expected exactly one validated original sensor batch schema constraint';
    END IF;
    ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_wire_schema_v6_check CHECK (
        (stream = 'observations' AND schema_version IN ('5','6')) OR
        (stream = 'conntrack' AND schema_version = '1') OR
        (stream = 'identity' AND schema_version = '1') OR
        (stream = 'health' AND schema_version = '2')
    );
    EXECUTE format('ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT %I', old_name);
END
$v6$;
