-- Dedicated database runtime readiness function. Grant only via the separate
-- installer-owned role provisioning contract, never to PUBLIC.
BEGIN;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' THEN RAISE EXCEPTION 'requires dedicated OPTIC database'; END IF;
END
$guard$;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $revision$
BEGIN
 IF (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 6 THEN RAISE EXCEPTION 'requires OPTIC revision 6'; END IF;
END
$revision$;
CREATE FUNCTION optic_runtime.runtime_revision() RETURNS integer
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fn$
 SELECT max(revision) FROM optic_runtime.schema_revision;
$fn$;
REVOKE ALL ON FUNCTION optic_runtime.runtime_revision() FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(7);
COMMIT;
