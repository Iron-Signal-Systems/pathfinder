-- Read-only development diagnostic. Parent facts only; NOT an equivalence
-- predicate or authorization to delete anything. Bounded recent samples.
BEGIN READ ONLY;
SET LOCAL statement_timeout='30s';
SET LOCAL lock_timeout='2s';
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;

WITH selected AS MATERIALIZED (
 SELECT b.batch_id,b.sensor_id,b.schema_version,b.first_observed_at,b.last_observed_at
 FROM pathfinder.sensor_batch b
 JOIN pathfinder.sensor_batch_index_completion i USING(batch_id)
 JOIN pathfinder_correlation.batch_coverage c USING(batch_id)
 WHERE b.stream='observations' AND i.indexed_record_count=b.record_count
 AND c.source_records=b.record_count
 ORDER BY b.preserved_at DESC,b.batch_id LIMIT 8
), sample AS MATERIALIZED (
 SELECT b.schema_version,o.sensor_id,o.observed_at_ns,
  to_jsonb(o)-ARRAY['observed_at','observed_at_ns','observation_id','batch_id',
                    'record_ordinal','segment_record_ordinal']::text[] AS parent_fact
 FROM selected b
 CROSS JOIN LATERAL (
  SELECT o.* FROM pathfinder.sensor_observation o
  WHERE o.batch_id=b.batch_id AND o.observed_at BETWEEN b.first_observed_at AND b.last_observed_at
  ORDER BY o.record_ordinal LIMIT 4096
 ) o
)
SELECT s.sensor_key,q.schema_version,count(*) AS sampled_occurrences,
 count(DISTINCT q.parent_fact) AS distinct_parent_facts,
 count(DISTINCT (floor(q.observed_at_ns::numeric/300000000000),q.parent_fact)) AS distinct_5min_parent_keys,
 count(*)-count(DISTINCT q.parent_fact) AS repeated_parent_occurrences
FROM sample q JOIN pathfinder.sensor s USING(sensor_id)
GROUP BY s.sensor_key,q.schema_version ORDER BY s.sensor_key,q.schema_version;
COMMIT;
