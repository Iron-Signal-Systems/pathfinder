-- Shadow-only UTC daily cohort creation. psql -1 -v ON_ERROR_STOP=1
-- -v first_day=YYYY-MM-DD -v end_day=YYYY-MM-DD (exclusive).
-- Explicitly supplied tablespaces are a separate provisioning step.
-- This stage uses the database default; no live storage is moved.
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='60s';
SELECT set_config('pathfinder.retention_first_day', :'first_day',true),
       set_config('pathfinder.retention_end_day', :'end_day',true);
DO $cohorts$
DECLARE
 first_day date := current_setting('pathfinder.retention_first_day')::date;
 end_day date := current_setting('pathfinder.retention_end_day')::date;
 d date;
 tbl text;
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR
    first_day IS NULL OR end_day IS NULL OR NOT isfinite(first_day) OR NOT isfinite(end_day) OR
    end_day<=first_day OR end_day-first_day>32
 THEN RAISE EXCEPTION 'explicit bounded UTC cohort range required (1..32 days)'; END IF;
 d:=first_day;
 WHILE d<end_day LOOP
  FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
  LOOP
   EXECUTE format('CREATE TABLE pathfinder_retention_stage.%I PARTITION OF pathfinder_retention_stage.%I FOR VALUES FROM (%L) TO (%L)',
    tbl||'_'||to_char(d,'YYYYMMDD'),tbl,d::timestamp AT TIME ZONE 'UTC',(d+1)::timestamp AT TIME ZONE 'UTC');
  END LOOP;
  d:=d+1;
 END LOOP;
END
$cohorts$;
SELECT 'RETENTION_OBSERVATION_COHORTS_PREPARED' AS result;
