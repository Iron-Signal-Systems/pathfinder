-- OPTIC 0006: exact approved schedule restoration, read-only.
BEGIN;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' THEN RAISE EXCEPTION 'requires dedicated OPTIC database'; END IF;
END
$guard$;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $revision$
BEGIN
 IF (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 5 THEN RAISE EXCEPTION 'requires OPTIC revision 5'; END IF;
END
$revision$;
CREATE FUNCTION optic_runtime.acquisition_schedule_state(
 p_provider text,p_collection text,p_adapter text,p_policy_ref text,p_config bytea
) RETURNS TABLE(next_due_at timestamptz,active_attempt_id bytea)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fn$
 SELECT s.next_due_at,s.active_attempt_id
 FROM optic_source.provider p
 JOIN optic_source.collection c USING(provider_id)
 JOIN optic_runtime.acquisition_approval a USING(collection_id)
 JOIN optic_source.collection_policy cp ON cp.policy_id=a.policy_id AND cp.collection_id=a.collection_id
 JOIN optic_runtime.acquisition_schedule s ON s.collection_id=c.collection_id
 WHERE p.provider_key=p_provider AND c.collection_key=p_collection
 AND c.adapter_key=p_adapter AND a.policy_ref=p_policy_ref AND a.config_sha256=p_config
 AND a.enabled AND cp.commercial_use='ALLOWED';
$fn$;
REVOKE ALL ON FUNCTION optic_runtime.acquisition_schedule_state(text,text,text,text,bytea) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(6);
COMMIT;
