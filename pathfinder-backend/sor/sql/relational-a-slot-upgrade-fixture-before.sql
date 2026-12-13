-- Disposable rollback fixture: preserve a pending legacy A original.
UPDATE pathfinder.sensor_batch SET record_count=1 WHERE wire_batch_id='retention-test-001';
INSERT INTO pathfinder_a_stage.sensor_observation SELECT * FROM pathfinder.sensor_observation;
INSERT INTO pathfinder_a_stage.sensor_dns_question SELECT * FROM pathfinder.sensor_dns_question;
INSERT INTO pathfinder_a_stage.sensor_dns_record SELECT * FROM pathfinder.sensor_dns_record;
INSERT INTO pathfinder_a_stage.batch_completion(batch_id,receipt_proof,source_records)
SELECT batch_id,repeat('a',64),record_count FROM pathfinder.sensor_batch WHERE wire_batch_id='retention-test-001';
CREATE TEMP TABLE slot_upgrade_before AS
SELECT (SELECT jsonb_agg(to_jsonb(b) ORDER BY batch_id) FROM pathfinder.sensor_batch b) batches,
 (SELECT jsonb_agg(to_jsonb(a) ORDER BY batch_id) FROM pathfinder_a_stage.batch_completion a) a_pins,
 (SELECT jsonb_agg(to_jsonb(c) ORDER BY batch_id) FROM pathfinder_c_retained.batch_completion c) c_pins,
 (SELECT jsonb_agg(to_jsonb(o) ORDER BY observation_id) FROM pathfinder_a_stage.sensor_observation o) observations,
 (SELECT jsonb_agg(to_jsonb(q) ORDER BY to_jsonb(q)::text) FROM pathfinder_a_stage.sensor_dns_question q) questions,
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text) FROM pathfinder_a_stage.sensor_dns_record r) records,
 pathfinder_c_retained.retained_contract() contract;
