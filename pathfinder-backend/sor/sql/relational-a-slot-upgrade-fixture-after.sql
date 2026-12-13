DO $preservation$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_temp.slot_upgrade_before f WHERE
 f.batches IS DISTINCT FROM (SELECT jsonb_agg(to_jsonb(b) ORDER BY batch_id) FROM pathfinder.sensor_batch b)
 OR f.a_pins IS DISTINCT FROM (SELECT jsonb_agg(to_jsonb(a) ORDER BY batch_id) FROM pathfinder_a_stage.batch_completion a)
 OR f.c_pins IS DISTINCT FROM (SELECT jsonb_agg(to_jsonb(c) ORDER BY batch_id) FROM pathfinder_c_retained.batch_completion c)
 OR f.observations IS DISTINCT FROM (SELECT jsonb_agg(to_jsonb(o) ORDER BY observation_id) FROM pathfinder_a_stage.sensor_observation o)
 OR f.questions IS DISTINCT FROM (SELECT jsonb_agg(to_jsonb(q) ORDER BY to_jsonb(q)::text) FROM pathfinder_a_stage.sensor_dns_question q)
 OR f.records IS DISTINCT FROM (SELECT jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text) FROM pathfinder_a_stage.sensor_dns_record r)
 OR f.contract IS DISTINCT FROM pathfinder_c_retained.retained_contract())
 OR EXISTS(SELECT 1 FROM pathfinder_slot_lab.member)
 OR (SELECT count(*) FROM pathfinder_slot_lab.slot)<>16
 OR (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled)<>8
 THEN RAISE EXCEPTION 'additive slot upgrade changed existing evidence or allocation'; END IF;
END $preservation$;
SELECT 'PATHFINDER_POPULATED_SLOT_UPGRADE_PASS' AS result;
