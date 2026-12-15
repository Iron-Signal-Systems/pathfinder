-- 0028: isolate the provider repository; preserve experimental evidence.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 27 THEN RAISE EXCEPTION 'requires OPTIC revision 27'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before threat-only migration'; END IF;
 IF EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND backend_type='client backend') THEN RAISE EXCEPTION 'disconnect all other OPTIC clients'; END IF;
END
$guard$;
LOCK TABLE optic_correlation.projection_binding IN ACCESS EXCLUSIVE MODE;
-- The operator must already have stopped the publisher and disabled bindings.
ALTER TABLE optic_correlation.projection_binding ADD CONSTRAINT threat_only_no_projection CHECK(NOT enabled);
-- Freeze existing evidence references once, so routine retention does not
-- scan or lock any projection/correlation table. Preserve all legacy rows.
CREATE TABLE optic_runtime.retired_evidence_pin(
 assertion_version_id bigint PRIMARY KEY REFERENCES optic_intelligence.assertion_version(assertion_version_id));
INSERT INTO optic_runtime.retired_evidence_pin
 SELECT DISTINCT assertion_version_id FROM optic_correlation.network_match;
REVOKE ALL ON TABLE optic_runtime.retired_evidence_pin FROM PUBLIC;
DROP TRIGGER enqueue_assertion_version ON optic_intelligence.assertion_version;
DROP TRIGGER enqueue_lifecycle_event ON optic_lifecycle.event;
DROP TRIGGER enqueue_snapshot_transition ON optic_lifecycle.snapshot_transition;
CREATE OR REPLACE VIEW optic_runtime.obsolete_assertion_candidate AS
 SELECT v.assertion_version_id,v.collection_id,v.recorded_at,
 greatest(v.recorded_at,
  (SELECT max(sr.reconciled_at) FROM optic_lifecycle.snapshot_transition t JOIN optic_lifecycle.snapshot_receipt sr USING(job_id) WHERE t.prior_version_id=v.assertion_version_id OR t.current_version_id=v.assertion_version_id),
  (SELECT max(sr.reconciled_at) FROM optic_intelligence.assertion_delivery d JOIN optic_source.source_record raw USING(source_record_id,collection_id) JOIN optic_lifecycle.snapshot_receipt sr USING(retrieval_id,collection_id) WHERE d.assertion_version_id=v.assertion_version_id)
 ) AS last_activity
 FROM optic_intelligence.assertion_version v
 WHERE v.expired_at IS NULL
 AND EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_transition t WHERE t.prior_version_id=v.assertion_version_id AND (t.transition_kind='NOT_LISTED' OR t.current_version_id<>v.assertion_version_id))
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_member m WHERE m.assertion_version_id=v.assertion_version_id AND m.listed)
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_block sb WHERE sb.collection_id=v.collection_id)
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.processing_job pj WHERE pj.collection_id=v.collection_id AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt sr WHERE sr.job_id=pj.job_id))
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch pd JOIN optic_runtime.processing_job pj USING(job_id) WHERE pj.collection_id=v.collection_id AND pd.terminal IS NULL)
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.retired_evidence_pin m WHERE m.assertion_version_id=v.assertion_version_id)
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.event e WHERE e.assertion_version_id=v.assertion_version_id);
CREATE OR REPLACE FUNCTION optic_runtime.expire_obsolete_assertions(p_days integer,p_limit integer)
RETURNS TABLE(collection_id bigint,expired_versions bigint,reclaimed_semantic_bytes bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE c bigint; ids bigint[]; n bigint; bytes bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_days IS NULL OR p_days NOT BETWEEN 1 AND 36500 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 THEN RAISE EXCEPTION 'invalid assertion retention'; END IF;
 -- Match dictionary cleanup's transaction fence before touching version
 -- or candidate queue rows. This also avoids queue/FK lock inversion.
 IF NOT pg_try_advisory_xact_lock_shared(1347375689,27) THEN RETURN; END IF;
 SELECT col.collection_id INTO c FROM optic_source.collection col
 WHERE EXISTS(SELECT 1 FROM optic_runtime.obsolete_assertion_candidate q WHERE q.collection_id=col.collection_id AND q.last_activity<statement_timestamp()-make_interval(days=>p_days))
 ORDER BY col.collection_id LIMIT 1 FOR UPDATE OF col SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 SELECT array_agg(q.assertion_version_id),sum(q.bytes) INTO ids,bytes FROM(
 SELECT v.assertion_version_id,pg_column_size(v.semantic_payload)::bigint AS bytes
 FROM optic_intelligence.assertion_version v JOIN optic_runtime.obsolete_assertion_candidate a USING(assertion_version_id)
 WHERE v.collection_id=c AND a.last_activity<statement_timestamp()-make_interval(days=>p_days)
 ORDER BY a.last_activity,v.assertion_version_id LIMIT p_limit FOR UPDATE OF v
 ) q;
 IF ids IS NULL THEN RETURN; END IF;
 UPDATE optic_intelligence.assertion_version v SET expired_at=clock_timestamp(),
 expired_semantic_sha512=sha512(convert_to(v.semantic_payload::text,'UTF8')),semantic_payload=NULL,
 ip_address_id=NULL,network_range_id=NULL,endpoint_id=NULL,domain_id=NULL,url_id=NULL,file_hash_id=NULL,certificate_id=NULL,vulnerability_id=NULL,asn_id=NULL,email_id=NULL
 WHERE v.assertion_version_id=ANY(ids);
 GET DIAGNOSTICS n=ROW_COUNT;
 IF n<>cardinality(ids) THEN RAISE EXCEPTION 'assertion expiration coverage mismatch'; END IF;
 RETURN QUERY SELECT c,n,bytes;
END
$fn$;
REVOKE EXECUTE ON FUNCTION optic_runtime.projection_key(text,text,uuid),
 optic_runtime.accept_verified_projection(bytea,bytea,bytea),
 optic_runtime.correlate_incremental_network(text,text,uuid,integer,integer),
 optic_runtime.correlate_historical_network(text,text,uuid,integer,integer,integer,integer),
 optic_runtime.assess_next_evidence(text,text,uuid,integer),
 optic_runtime.aggregate_next_findings(text,text,uuid,integer,integer),
 optic_runtime.compact_historical_work(text,text,uuid,integer),
 optic_runtime.expire_projection_window(text,text,uuid,integer),
 optic_runtime.expire_finding(text,text,uuid,integer,integer) FROM PUBLIC;
DO $revoke$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='pathfinder_optic') THEN
  EXECUTE 'REVOKE EXECUTE ON FUNCTION optic_runtime.projection_key(text,text,uuid), optic_runtime.accept_verified_projection(bytea,bytea,bytea), optic_runtime.correlate_incremental_network(text,text,uuid,integer,integer), optic_runtime.correlate_historical_network(text,text,uuid,integer,integer,integer,integer), optic_runtime.assess_next_evidence(text,text,uuid,integer), optic_runtime.aggregate_next_findings(text,text,uuid,integer,integer), optic_runtime.compact_historical_work(text,text,uuid,integer), optic_runtime.expire_projection_window(text,text,uuid,integer), optic_runtime.expire_finding(text,text,uuid,integer,integer) FROM pathfinder_optic';
 END IF;
END
$revoke$;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(28);
COMMIT;
