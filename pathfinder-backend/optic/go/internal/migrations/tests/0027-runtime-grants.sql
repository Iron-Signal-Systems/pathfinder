-- Run as dedicated OPTIC migration owner after provisioning the separate
-- pathfinder_optic LOGIN role and peer authentication. No role creation,
-- password assignment, or cluster authentication changes occur here.
BEGIN;
DO $guard$
DECLARE r pg_catalog.pg_roles%ROWTYPE;
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 27 THEN RAISE EXCEPTION 'requires OPTIC revision 27'; END IF;
 SELECT * INTO STRICT r FROM pg_catalog.pg_roles WHERE rolname='pathfinder_optic';
 IF NOT r.rolcanlogin OR r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_auth_members WHERE member=r.oid) OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_database WHERE datname=current_database() AND datdba=r.oid) OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_namespace WHERE nspname LIKE 'optic\_%' ESCAPE '\' AND nspowner=r.oid) OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname LIKE 'optic\_%' ESCAPE '\' AND c.relowner=r.oid) OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_proc p JOIN pg_catalog.pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname LIKE 'optic\_%' ESCAPE '\' AND p.proowner=r.oid) THEN
  RAISE EXCEPTION 'unsafe OPTIC runtime role';
 END IF;
END
$guard$;
REVOKE ALL ON DATABASE pathfinder_optic FROM PUBLIC;
GRANT CONNECT ON DATABASE pathfinder_optic TO pathfinder_optic;
REVOKE ALL ON SCHEMA public FROM PUBLIC,pathfinder_optic;
REVOKE ALL ON SCHEMA optic_source,optic_intelligence,optic_runtime,optic_lifecycle,optic_correlation,optic_assessment FROM PUBLIC,pathfinder_optic;
REVOKE ALL ON ALL TABLES IN SCHEMA optic_source,optic_intelligence,optic_runtime,optic_lifecycle,optic_correlation,optic_assessment FROM PUBLIC,pathfinder_optic;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA optic_source,optic_intelligence,optic_runtime,optic_lifecycle,optic_correlation,optic_assessment FROM PUBLIC,pathfinder_optic;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA optic_source,optic_intelligence,optic_runtime,optic_lifecycle,optic_correlation,optic_assessment FROM PUBLIC,pathfinder_optic;
GRANT USAGE ON SCHEMA optic_runtime TO pathfinder_optic;
GRANT EXECUTE ON FUNCTION
 optic_runtime.runtime_revision(),
 optic_runtime.begin_acquisition(bytea,text,text,text,text,bytea,timestamptz,integer,integer),
 optic_runtime.approve_acquisition(text,text,text,text,bytea),
 optic_runtime.finish_acquisition(bytea,bytea,timestamptz,timestamptz,bytea,bigint,bigint,text),
 optic_runtime.acquisition_state(bytea),
 optic_runtime.acquisition_schedule_state(text,text,text,text,bytea),
 optic_runtime.stage_processing_batch(bigint,bigint,bytea,bytea),
 optic_runtime.seal_processing_stage(bigint,bigint,bigint,bigint,bigint,bigint,bytea),
 optic_runtime.claim_processing(bytea,text[],integer,integer,integer),
 optic_runtime.accept_dispatched_job(bigint,bytea,integer,bigint),
 optic_runtime.finish_processing_dispatch(bigint,bytea,text),
 optic_runtime.seal_provider_stage(bigint,bytea,bigint,bigint,bigint,bigint,bigint,bytea,bigint,timestamptz,date),
 optic_runtime.reconcile_next_snapshot(text[],integer),
 optic_runtime.projection_key(text,text,uuid),
 optic_runtime.accept_verified_projection(bytea,bytea,bytea),
 optic_runtime.correlate_incremental_network(text,text,uuid,integer,integer),
 optic_runtime.correlate_historical_network(text,text,uuid,integer,integer,integer,integer),
 optic_runtime.assess_next_evidence(text,text,uuid,integer),
 optic_runtime.aggregate_next_findings(text,text,uuid,integer,integer),
 optic_runtime.reclaim_accepted_stage(integer),
 optic_runtime.compact_historical_work(text,text,uuid,integer),
 optic_runtime.expire_obsolete_assertions(integer,integer),
 optic_runtime.reclaim_observable_dictionary(integer),
 optic_runtime.expire_projection_window(text,text,uuid,integer),
 optic_runtime.expire_finding(text,text,uuid,integer,integer),
 optic_runtime.reclaim_source_history(integer,integer),
 optic_runtime.claim_artifact_retirement(integer),
 optic_runtime.advance_artifact_retirement(bigint,bytea,text)
 TO pathfinder_optic;
COMMIT;
