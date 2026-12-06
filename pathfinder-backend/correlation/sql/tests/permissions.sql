-- CI only; executed by disposable administrator.
BEGIN;
SET LOCAL ROLE pathfinder_correlation_runtime;
DO $test$
BEGIN
 IF has_table_privilege(current_user,'correlation.original_candidate','INSERT,UPDATE,DELETE,TRUNCATE')
 OR has_table_privilege(current_user,'correlation.discovery_cursor','SELECT,INSERT,UPDATE,DELETE')
 OR has_table_privilege(current_user,'correlation.pending_original','DELETE,TRUNCATE')
 OR has_table_privilege(current_user,'correlation.original_contribution','UPDATE,DELETE,TRUNCATE')
 OR has_table_privilege(current_user,'correlation.projected_original','UPDATE,DELETE,TRUNCATE')
 OR has_schema_privilege(current_user,'correlation','CREATE')
 OR has_database_privilege(current_user,current_database(),'CREATE') THEN
  RAISE EXCEPTION 'runtime overprivileged';
 END IF;
 BEGIN
  PERFORM correlation.finish_pending(1);
  RAISE EXCEPTION 'unprojected pending removal accepted' USING ERRCODE='ZX001';
 EXCEPTION WHEN SQLSTATE 'ZX001' THEN RAISE; WHEN OTHERS THEN NULL; END;
END;
$test$;
RESET ROLE;
SET LOCAL ROLE pathfinder_correlation_reader;
DO $test$
BEGIN
 IF NOT has_table_privilege(current_user,'correlation.relationship_activity','SELECT')
 OR NOT has_table_privilege(current_user,'correlation.projection_coverage','SELECT')
 OR has_table_privilege(current_user,'correlation.original_candidate','SELECT')
 OR has_table_privilege(current_user,'correlation.relationship','INSERT,UPDATE,DELETE')
 OR has_function_privilege(current_user,'correlation.finish_pending(bigint)','EXECUTE')
 OR has_function_privilege(current_user,'correlation.stage_page(uuid,bigint,bigint,jsonb,jsonb)','EXECUTE') THEN
  RAISE EXCEPTION 'reporting role boundary violation';
 END IF;
END;
$test$;
ROLLBACK;
