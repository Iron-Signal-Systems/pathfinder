-- Owner-only archival readiness inventory; never modifies database state.
-- Estimates are capacity diagnostics, not a custody completeness proof.
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='30s';
SET LOCAL lock_timeout='3s';
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_optic' OR optic_runtime.runtime_revision()<>29 THEN RAISE EXCEPTION 'requires OPTIC revision 29'; END IF;
END $guard$;
SELECT clock_timestamp() AS inventory_at,current_database(),optic_runtime.runtime_revision() AS revision;
SELECT n.nspname AS schema_name,c.relname,c.relkind,
 pg_total_relation_size(c.oid) AS total_bytes,coalesce(s.n_live_tup,0) AS estimated_live_rows
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 LEFT JOIN pg_stat_user_tables s ON s.relid=c.oid
 WHERE n.nspname IN ('optic_correlation','optic_assessment') AND c.relkind IN ('r','p','m')
 ORDER BY 1,2;
-- Explicit incoming/outgoing foreign keys, including evidence references.
SELECT src.nspname AS from_schema,cl.relname AS from_relation,k.conname,
 dst.nspname AS to_schema,rc.relname AS to_relation,pg_get_constraintdef(k.oid) AS definition
 FROM pg_constraint k JOIN pg_class cl ON cl.oid=k.conrelid JOIN pg_namespace src ON src.oid=cl.relnamespace
 JOIN pg_class rc ON rc.oid=k.confrelid JOIN pg_namespace dst ON dst.oid=rc.relnamespace
 WHERE k.contype='f' AND ((src.nspname IN ('optic_correlation','optic_assessment'))<>(dst.nspname IN ('optic_correlation','optic_assessment')))
 ORDER BY 1,2,3;
-- Catalog-recorded incoming dependencies; include rewrite rules and types.
SELECT DISTINCT obj.type AS object_type,obj.identity AS dependent_object,
 ref.type AS reference_type,ref.identity AS retired_reference,d.deptype
 FROM pg_depend d
 CROSS JOIN LATERAL pg_identify_object(d.classid,d.objid,d.objsubid) obj
 CROSS JOIN LATERAL pg_identify_object(d.refclassid,d.refobjid,d.refobjsubid) ref
 WHERE ref.schema IN ('optic_correlation','optic_assessment')
 AND (obj.schema IS NULL OR obj.schema NOT IN ('optic_correlation','optic_assessment'))
 ORDER BY 1,2,3,4,5;
-- PL/pgSQL and quoted SQL bodies may not have catalog dependency edges.
-- Textual matches are review candidates, not a complete dependency proof.
SELECT n.nspname,p.proname,pg_get_function_identity_arguments(p.oid) AS arguments,
 has_function_privilege('pathfinder_optic',p.oid,'EXECUTE') AS runtime_execute
 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE n.nspname LIKE 'optic_%' AND n.nspname NOT IN ('optic_correlation','optic_assessment')
 AND p.prosrc ~ 'optic_(correlation|assessment)[.]'
 ORDER BY 1,2,3;
SELECT count(*) AS enabled_retired_bindings FROM optic_correlation.projection_binding WHERE enabled;
SELECT count(*) AS pinned_assertion_versions FROM optic_runtime.retired_evidence_pin;
COMMIT;
