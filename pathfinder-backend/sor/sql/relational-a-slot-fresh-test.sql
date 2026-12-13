DO $fresh$
BEGIN
 IF has_function_privilege('pf_retained_reclaim','pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint)','EXECUTE')
 OR (SELECT count(*) FROM pathfinder_slot_lab.slot)<>16
 OR (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled)<>8
 OR EXISTS(SELECT 1 FROM pathfinder_slot_lab.member)
 OR EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion)
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 THEN RAISE EXCEPTION 'fresh native operational epoch mismatch'; END IF;
END $fresh$;
SELECT 'NATIVE_ONLY_FRESH_EPOCH_PASS' result;
