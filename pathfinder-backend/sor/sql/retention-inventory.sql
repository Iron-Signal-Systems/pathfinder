-- Read-only live schema inventory for tiered storage planning.
-- Execute against pathfinder_c1_clone, not a fixture database.
-- No row counts or full observation scans. Estimates are labeled.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='15s';
SET LOCAL lock_timeout='2s';
SET LOCAL timezone='UTC';
SELECT current_database(),current_setting('server_version'),now();
SELECT spcname,pg_tablespace_location(oid) AS location
FROM pg_tablespace ORDER BY spcname;
SELECT c.relname,c.relkind,coalesce(t.spcname,'database default') AS tablespace,
 CASE WHEN c.relkind='p' THEN pg_get_partkeydef(c.oid) END AS partition_key,
 pg_total_relation_size(c.oid) AS local_bytes,
 s.n_live_tup AS estimated_rows,s.n_dead_tup AS estimated_dead_rows
FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
LEFT JOIN pg_tablespace t ON t.oid=c.reltablespace
LEFT JOIN pg_stat_user_tables s ON s.relid=c.oid
WHERE n.nspname='pathfinder' AND c.relname LIKE 'sensor_%'
 AND c.relkind IN ('r','p') AND NOT c.relispartition
ORDER BY c.relname;

SELECT p.relname AS parent,c.relname AS child,
 pg_get_expr(c.relpartbound,c.oid) AS bounds,
 coalesce(t.spcname,'database default') AS tablespace,
 pg_total_relation_size(c.oid) AS bytes,
 s.n_live_tup AS estimated_rows
FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhparent
JOIN pg_namespace n ON n.oid=p.relnamespace
JOIN pg_class c ON c.oid=i.inhrelid
LEFT JOIN pg_tablespace t ON t.oid=c.reltablespace
LEFT JOIN pg_stat_user_tables s ON s.relid=c.oid
WHERE n.nspname='pathfinder' AND p.relname LIKE 'sensor_%'
 AND c.relkind IN ('r','p')
ORDER BY p.relname,c.relname;

SELECT c.relname,con.conname,con.contype,con.convalidated,
 pg_get_constraintdef(con.oid) AS definition
FROM pg_constraint con JOIN pg_class c ON c.oid=con.conrelid
JOIN pg_namespace n ON n.oid=c.relnamespace
WHERE n.nspname='pathfinder' AND c.relname LIKE 'sensor_%'
 AND NOT c.relispartition AND con.conparentid=0
 AND con.contype IN ('p','u','f','x')
ORDER BY c.relname,con.conname;

SELECT c.relname AS relation,i.relname AS index,
 ix.indisvalid,ix.indisunique,pg_get_indexdef(i.oid) AS definition
FROM pg_index ix JOIN pg_class c ON c.oid=ix.indrelid
JOIN pg_namespace n ON n.oid=c.relnamespace
JOIN pg_class i ON i.oid=ix.indexrelid
WHERE n.nspname='pathfinder' AND c.relname LIKE 'sensor_%'
 AND NOT c.relispartition
ORDER BY c.relname,i.relname;

SELECT c.relname,t.tgname,pg_get_triggerdef(t.oid) AS definition
FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid
JOIN pg_namespace n ON n.oid=c.relnamespace
WHERE n.nspname='pathfinder' AND c.relname LIKE 'sensor_%'
 AND NOT t.tgisinternal AND NOT c.relispartition
ORDER BY c.relname,t.tgname;

SELECT c.relname,pg_get_userbyid(c.relowner) AS owner,c.relacl
FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
WHERE n.nspname='pathfinder' AND c.relname LIKE 'sensor_%'
 AND c.relkind IN ('r','p') AND NOT c.relispartition
ORDER BY c.relname;
COMMIT;
