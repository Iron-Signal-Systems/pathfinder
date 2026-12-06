-- New dedicated archive catalog DB only; execute as schema owner.
-- Administrator creates the NOLOGIN owner and distinct LOGIN
-- pathfinder_archive_ingester before applying this file. No SoR grants.
BEGIN;
DO $guard$
BEGIN
 IF current_user<>'pathfinder_archive_catalog_owner' OR EXISTS
 (SELECT 1 FROM pg_roles WHERE rolname=current_user AND (rolsuper OR rolcanlogin OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls))
 THEN RAISE EXCEPTION 'dedicated non-login catalog owner required'; END IF;
END;
$guard$;
ALTER FUNCTION archive_catalog.register_verified(text,text,text,text) SECURITY DEFINER;
ALTER FUNCTION archive_catalog.register_verified(text,text,text,text)
 SET search_path TO pg_catalog,archive_catalog,pg_temp;
REVOKE ALL ON FUNCTION archive_catalog.register_verified(text,text,text,text) FROM PUBLIC;
GRANT USAGE ON SCHEMA archive_catalog TO pathfinder_archive_ingester;
GRANT EXECUTE ON FUNCTION archive_catalog.register_verified(text,text,text,text) TO pathfinder_archive_ingester;
COMMIT;
