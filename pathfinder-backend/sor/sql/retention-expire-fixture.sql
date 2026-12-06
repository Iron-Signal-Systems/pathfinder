-- Disposable PostgreSQL regression only. Never deploy this destructive fixture
-- against a running installation. Test the actual FK-safe expiration ordering.
-- psql -1 -v ON_ERROR_STOP=1 -v authorization=I_APPROVE_DISPOSABLE_RETENTION_FIXTURE
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='60s';
SELECT set_config('pathfinder.retention_fixture_expiration', :'authorization',true);
DO $expire$
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR
 current_setting('pathfinder.retention_fixture_expiration')<>'I_APPROVE_DISPOSABLE_RETENTION_FIXTURE'
 OR (SELECT count(*) FROM pathfinder.sensor)<>1
 OR NOT EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test'
 AND sensor_id='00000000-0000-0000-0000-000000000011')
 OR (SELECT count(*) FROM pathfinder.sensor_observation)<>3
 OR (SELECT count(*) FROM pathfinder.sensor_observation_20261206)<>2
 OR (SELECT count(*) FROM pathfinder.sensor_observation_20261207)<>1
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_connection_observation_evidence)
 THEN RAISE EXCEPTION 'disposable retention fixture required'; END IF;
 -- First remove matching child partitions. Detach the observation leaf
 -- through PostgreSQL's FK-aware partition machinery before dropping it.
 -- RESTRICT throughout; no trigger or constraint bypass.
 DROP TABLE pathfinder.sensor_dns_question_20261206 RESTRICT;
 DROP TABLE pathfinder.sensor_dns_record_20261206 RESTRICT;
 DROP TABLE pathfinder.sensor_enrichment_name_20261206 RESTRICT;
 ALTER TABLE pathfinder.sensor_observation DETACH PARTITION pathfinder.sensor_observation_20261206;
 DROP TABLE pathfinder.sensor_observation_20261206 RESTRICT;
 IF (SELECT count(*) FROM pathfinder.sensor_observation)<>1 OR
    (SELECT count(*) FROM pathfinder.sensor_dns_question)<>1 OR
    (SELECT count(*) FROM pathfinder.sensor_dns_record)<>0 OR
    (SELECT count(*) FROM pathfinder.sensor_batch)<>1 OR
    (SELECT count(*) FROM pathfinder_retention_previous.sensor_observation)<>2
 THEN RAISE EXCEPTION 'unexpected expiration effects'; END IF;
END
$expire$;
SELECT 'RETENTION_FIXTURE_EXPIRATION_PASS' AS result;
