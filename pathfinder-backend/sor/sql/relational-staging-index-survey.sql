-- Read-only metadata survey: identify physical index cost and usage.
-- Scan counters are advisory since stats reset and do not authorize drops.
BEGIN READ ONLY;
SET LOCAL statement_timeout='30s';
SET LOCAL lock_timeout='2s';
SET LOCAL search_path=pg_catalog,pg_temp;
WITH physical AS (
 SELECT coalesce(pg_partition_root(t.oid),t.oid) AS family,
        coalesce(pg_partition_root(i.oid),i.oid) AS index_family,
        pg_relation_size(i.oid) AS bytes,
        coalesce(st.idx_scan,0) AS scans,
        x.indisunique, x.indisprimary, x.indisvalid,
        EXISTS(SELECT 1 FROM pg_constraint c WHERE c.conindid=i.oid AND c.contype IN ('p','u','x')) AS constraint_backed
 FROM pg_index x JOIN pg_class i ON i.oid=x.indexrelid
 JOIN pg_class t ON t.oid=x.indrelid
 JOIN pg_namespace n ON n.oid=t.relnamespace
 LEFT JOIN pg_stat_all_indexes st ON st.indexrelid=i.oid
 WHERE n.nspname='pathfinder' AND i.relkind='i'
 AND t.relkind='r' AND t.relname LIKE 'sensor_%'
)
SELECT family::regclass AS table_family,index_family::regclass AS index_family,
 count(*) AS leaves,pg_size_pretty(sum(bytes)::bigint) AS allocated,
 sum(scans) AS scans,bool_or(indisunique) AS unique_index,
 bool_or(indisprimary OR constraint_backed) AS integrity_index,
 bool_and(indisvalid) AS valid,
 pg_get_indexdef(index_family) AS definition
FROM physical
GROUP BY family,index_family
ORDER BY sum(bytes) DESC;
SELECT stats_reset FROM pg_stat_database WHERE datname=current_database();
COMMIT;
