-- Fixture only: existing V6 source fixture is loaded AFTER candidate DDL.
-- Verify exact row equivalence and stronger batch ordinal constraint.
INSERT INTO pathfinder_a_stage.sensor_observation SELECT * FROM pathfinder.sensor_observation;
INSERT INTO pathfinder_a_stage.sensor_dns_question SELECT * FROM pathfinder.sensor_dns_question;
INSERT INTO pathfinder_a_stage.sensor_dns_record SELECT * FROM pathfinder.sensor_dns_record;
INSERT INTO pathfinder_a_stage.sensor_enrichment_name SELECT * FROM pathfinder.sensor_enrichment_name;
DO $test$
DECLARE tbl text; mismatch boolean; n integer;
BEGIN
 FOREACH tbl IN ARRAY ARRAY['sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name']
 LOOP
  EXECUTE format('SELECT EXISTS((SELECT * FROM pathfinder.%I EXCEPT ALL SELECT * FROM pathfinder_a_stage.%I) UNION ALL (SELECT * FROM pathfinder_a_stage.%I EXCEPT ALL SELECT * FROM pathfinder.%I))',tbl,tbl,tbl,tbl) INTO mismatch;
  IF mismatch THEN RAISE EXCEPTION 'exact staging mismatch %',tbl; END IF;
  SELECT count(*) INTO n FROM pg_index WHERE indrelid=format('pathfinder_a_stage.%I',tbl)::regclass;
  IF n<>CASE WHEN tbl='sensor_observation' THEN 2 ELSE 1 END THEN RAISE EXCEPTION 'unnecessary index %',tbl; END IF;
 END LOOP;
 IF EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder_a_stage' AND c.relkind='r' AND c.relpersistence<>'p') THEN RAISE EXCEPTION 'staging not durable'; END IF;
 BEGIN
  INSERT INTO pathfinder_a_stage.sensor_observation SELECT (jsonb_populate_record(NULL::pathfinder_a_stage.sensor_observation,to_jsonb(s)||jsonb_build_object('observation_id','00000000-0000-0000-0000-000000000019','observed_at','2026-12-06 00:00:01+00'))).* FROM pathfinder_a_stage.sensor_observation s;
  RAISE EXCEPTION 'duplicate batch ordinal accepted';
 EXCEPTION WHEN unique_violation THEN NULL; END;
 BEGIN
  DELETE FROM pathfinder_a_stage.sensor_observation;
  RAISE EXCEPTION 'staged children orphaned';
 EXCEPTION WHEN foreign_key_violation OR restrict_violation THEN NULL; END;
 BEGIN
  INSERT INTO pathfinder_a_stage.sensor_dns_question(observation_at,observation_id,question_ordinal,question_name,question_type)
  VALUES ('2026-12-06 00:00:00+00','00000000-0000-0000-0000-000000000019',0,'missing.invalid','A');
  RAISE EXCEPTION 'orphan accepted';
 EXCEPTION WHEN foreign_key_violation THEN NULL; END;
END $test$;
SELECT 'A_STAGING_BASE_SCHEMA_FIXTURE_PASS' AS result;
