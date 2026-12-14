-- Explicit SoR owner operation. Never apply to the OPTIC database.
-- psql -X -v ON_ERROR_STOP=1 -v publisher_database=REVIEWED_DB -f publisher-grants.sql
BEGIN;
SELECT set_config('optic.publisher_expected_database', :'publisher_database', true);
DO $guard$
BEGIN
 IF current_database()<>current_setting('optic.publisher_expected_database') OR current_database() IN ('pathfinder_optic','postgres','template0','template1') THEN RAISE EXCEPTION 'wrong publisher source database'; END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='pathfinder_optic_publisher') THEN RAISE EXCEPTION 'publisher login already exists; inspect existing authority rather than replace'; END IF;
END
$guard$;
CREATE ROLE pathfinder_optic_publisher LOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 1 PASSWORD NULL;
DO $grant$
BEGIN
 EXECUTE format('GRANT CONNECT ON DATABASE %I TO pathfinder_optic_publisher',current_database());
END
$grant$;
GRANT USAGE ON SCHEMA pathfinder TO pathfinder_optic_publisher;
GRANT SELECT (sensor_id,sensor_key) ON pathfinder.sensor TO pathfinder_optic_publisher;
GRANT SELECT (batch_id,sensor_id,payload_sha256,record_count,payload_bytes,preserved_at,stream,schema_version,wire_batch_id) ON pathfinder.sensor_batch TO pathfinder_optic_publisher;
GRANT SELECT (batch_id,indexed_record_count) ON pathfinder.sensor_batch_index_completion TO pathfinder_optic_publisher;
GRANT SELECT (observation_id,record_ordinal,observed_at_ns,interface_name,vlan_id,protocol,source_ip,destination_ip,source_port,destination_port,dns_query_name,tls_sni,batch_id,sensor_id) ON pathfinder.sensor_observation TO pathfinder_optic_publisher;
-- Verify effective privileges, including inherited PUBLIC access. Do not
-- modify PUBLIC or existing roles to make this check pass.
DO $verify$
DECLARE r oid:='pathfinder_optic_publisher'::regrole;
BEGIN
 IF has_database_privilege(r,current_database(),'CREATE') OR has_schema_privilege(r,'pathfinder','CREATE')
 OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname='pathfinder' AND c.relkind IN ('r','p','v','m','f')
 AND (c.relowner=r OR has_table_privilege(r,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,TRIGGER') OR has_any_column_privilege(r,c.oid,'INSERT,UPDATE')))
 OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace JOIN pg_attribute a ON a.attrelid=c.oid
 WHERE n.nspname='pathfinder' AND c.relkind IN ('r','p','v','m','f') AND a.attnum>0 AND NOT a.attisdropped
 AND has_column_privilege(r,c.oid,a.attnum,'SELECT') AND NOT ((c.relname='sensor' AND a.attname IN ('sensor_id','sensor_key'))
 OR (c.relname='sensor_batch' AND a.attname IN ('batch_id','sensor_id','payload_sha256','record_count','payload_bytes','preserved_at','stream','schema_version','wire_batch_id'))
 OR (c.relname='sensor_batch_index_completion' AND a.attname IN ('batch_id','indexed_record_count'))
 OR (c.relname='sensor_observation' AND a.attname IN ('observation_id','record_ordinal','observed_at_ns','interface_name','vlan_id','protocol','source_ip','destination_ip','source_port','destination_port','dns_query_name','tls_sni','batch_id','sensor_id'))))
 THEN RAISE EXCEPTION 'publisher has excess effective source privileges'; END IF;
END
$verify$;
COMMIT;
