-- Explicit test/operator wrapper around the shared maintenance provisioner.
-- Apply 0015..0018 first. Execute with psql -X -1.
SELECT pathfinder.ensure_sensor_control_cohort(:'day'::date, :'fast_space', string_to_array(:'members',','));
SELECT 'CONTROL_COHORT_PREPARED' AS result;
