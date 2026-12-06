-- 0026: expire obsolete native lookup payloads, preserving version identity.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 25 THEN RAISE EXCEPTION 'requires OPTIC revision 25'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before assertion expiration migration'; END IF;
END
$guard$;
-- The source, immutable revision and lineage identifiers remain. A second
-- independent digest of the canonical jsonb representation validates
-- rehydration after the exact original semantic payload has expired.
DO $constraint$
DECLARE name text;
BEGIN
 SELECT conname INTO STRICT name FROM pg_constraint WHERE conrelid='optic_intelligence.assertion_version'::regclass AND contype='c' AND pg_get_constraintdef(oid) LIKE '%num_nonnulls(ip_address_id,%';
 EXECUTE format('ALTER TABLE optic_intelligence.assertion_version DROP CONSTRAINT %I',name);
END
$constraint$;
ALTER TABLE optic_intelligence.assertion_version
 ALTER COLUMN semantic_payload DROP NOT NULL,
 ADD COLUMN expired_at timestamptz,
 ADD COLUMN expired_semantic_sha512 bytea,
 ADD CONSTRAINT assertion_version_payload_shape CHECK(
 (expired_at IS NULL AND expired_semantic_sha512 IS NULL AND semantic_payload IS NOT NULL AND num_nonnulls(ip_address_id,network_range_id,endpoint_id,domain_id,url_id,file_hash_id,certificate_id,vulnerability_id,asn_id,email_id)=1)
 OR (expired_at IS NOT NULL AND expired_semantic_sha512 IS NOT NULL AND octet_length(expired_semantic_sha512)=64 AND semantic_payload IS NULL AND num_nonnulls(ip_address_id,network_range_id,endpoint_id,domain_id,url_id,file_hash_id,certificate_id,vulnerability_id,asn_id,email_id)=0));
CREATE INDEX assertion_version_expiration_candidates ON optic_intelligence.assertion_version(collection_id,recorded_at,assertion_version_id) WHERE expired_at IS NULL;
CREATE INDEX snapshot_member_version ON optic_lifecycle.snapshot_member(assertion_version_id);
CREATE INDEX snapshot_transition_prior ON optic_lifecycle.snapshot_transition(prior_version_id,job_id) WHERE prior_version_id IS NOT NULL;
CREATE INDEX snapshot_transition_current ON optic_lifecycle.snapshot_transition(current_version_id,job_id);
CREATE INDEX historical_work_reverse ON optic_correlation.historical_run_work(work_id,binding_id);
-- Require a reconciled membership transition away from this version, no
-- current listing, no retained evidence, no unprocessed provider snapshot,
-- and completed historical obligations on every existing nonempty binding.
-- Unsupported observable families and explicit lifecycle work are left
-- intact until their processing contracts can establish completion.
CREATE VIEW optic_runtime.obsolete_assertion_candidate AS
 SELECT v.assertion_version_id,v.collection_id,v.recorded_at,
 greatest(v.recorded_at,
  (SELECT max(sr.reconciled_at) FROM optic_lifecycle.snapshot_transition t JOIN optic_lifecycle.snapshot_receipt sr USING(job_id) WHERE t.prior_version_id=v.assertion_version_id OR t.current_version_id=v.assertion_version_id),
  (SELECT max(sr.reconciled_at) FROM optic_intelligence.assertion_delivery d JOIN optic_source.source_record raw USING(source_record_id,collection_id) JOIN optic_lifecycle.snapshot_receipt sr USING(retrieval_id,collection_id) WHERE d.assertion_version_id=v.assertion_version_id)
 ) AS last_activity
 FROM optic_intelligence.assertion_version v
 WHERE v.expired_at IS NULL
 AND (v.ip_address_id IS NOT NULL OR v.network_range_id IS NOT NULL OR v.domain_id IS NOT NULL OR v.endpoint_id IS NOT NULL)
 AND EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_transition t WHERE t.prior_version_id=v.assertion_version_id AND (t.transition_kind='NOT_LISTED' OR t.current_version_id<>v.assertion_version_id))
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_member m WHERE m.assertion_version_id=v.assertion_version_id AND m.listed)
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_block sb WHERE sb.collection_id=v.collection_id)
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.processing_job pj WHERE pj.collection_id=v.collection_id AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_receipt sr WHERE sr.job_id=pj.job_id))
 AND NOT EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch pd JOIN optic_runtime.processing_job pj USING(job_id) WHERE pj.collection_id=v.collection_id AND pd.terminal IS NULL)
 AND NOT EXISTS(SELECT 1 FROM optic_correlation.network_match m WHERE m.assertion_version_id=v.assertion_version_id)
 AND NOT EXISTS(SELECT 1 FROM optic_lifecycle.event e WHERE e.assertion_version_id=v.assertion_version_id)
 AND NOT EXISTS(SELECT 1 FROM optic_correlation.work w JOIN optic_correlation.historical_run_work rw USING(work_id) JOIN optic_correlation.historical_run h USING(run_id,binding_id) WHERE w.assertion_version_id=v.assertion_version_id AND h.completed_at IS NULL)
 AND NOT EXISTS(SELECT 1 FROM optic_correlation.work w JOIN optic_lifecycle.snapshot_transition t ON t.transition_id=w.snapshot_transition_id CROSS JOIN optic_correlation.projection_binding b
 WHERE w.assertion_version_id=v.assertion_version_id AND t.transition_kind IN ('FIRST_LISTED','VERSION_CHANGED','RELISTED') AND b.last_sequence>0
 AND NOT EXISTS(SELECT 1 FROM optic_correlation.historical_run_work rw JOIN optic_correlation.historical_run h USING(run_id,binding_id) WHERE rw.work_id=w.work_id AND rw.binding_id=b.binding_id AND h.completed_at IS NOT NULL)
 AND NOT EXISTS(SELECT 1 FROM optic_correlation.historical_run h WHERE h.binding_id=b.binding_id AND h.compacted_work_ids IS NOT NULL AND h.compacted_work_ids @> ARRAY[w.work_id]));
CREATE FUNCTION optic_runtime.expire_obsolete_assertions(p_days integer,p_limit integer)
RETURNS TABLE(collection_id bigint,expired_versions bigint,reclaimed_semantic_bytes bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE c bigint; ids bigint[]; n bigint; bytes bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_days IS NULL OR p_days NOT BETWEEN 1 AND 36500 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 THEN RAISE EXCEPTION 'invalid assertion retention'; END IF;
 -- Do not wait behind acquisition/correlation. Freeze binding registration
 -- and take the same binding locks as A/B before rechecking dependencies.
 BEGIN
  LOCK TABLE optic_correlation.projection_binding IN SHARE MODE NOWAIT;
  PERFORM 1 FROM optic_correlation.projection_binding ORDER BY binding_id FOR UPDATE NOWAIT;
 EXCEPTION WHEN lock_not_available THEN RETURN;
 END;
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
CREATE OR REPLACE FUNCTION optic_runtime.publish_staged_batch(p_job bigint,p_attempt bigint,p_ordinal bigint)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
DECLARE
 v_job optic_runtime.processing_job%ROWTYPE;v_stage optic_runtime.processing_stage_batch%ROWTYPE;
 v_artifact bigint;v_rows optic_runtime.publication_row[];
 v_bad bigint;v_claims bigint;v_count bigint;
BEGIN
 SELECT * INTO STRICT v_job FROM optic_runtime.processing_job WHERE job_id=p_job;
 SELECT r.artifact_id INTO STRICT v_artifact FROM optic_source.retrieval r WHERE r.retrieval_id=v_job.retrieval_id;
 SELECT * INTO STRICT v_stage FROM optic_runtime.processing_stage_batch WHERE job_id=p_job AND batch_ordinal=p_ordinal;
 -- Preserve the exact JSON lexical semantic bytes for SHA-256 verification.
 -- The canonical JSON encoder is the versioned parser trust boundary.
 WITH raw AS(
  SELECT e AS rec,e->'Assertion'->'Semantic' AS sem
  FROM json_array_elements(convert_from(v_stage.payload,'UTF8')::json->'Records') e
 ), decoded AS(
  SELECT (rec->>'Line')::bigint AS line_no,(rec->>'Offset')::bigint AS raw_offset,(rec->>'RawBytes')::integer AS raw_bytes,
   optic_runtime.digest_array((rec->'RawSHA256')::jsonb) AS raw_sha,
   CASE WHEN rec->>'Disposition'='CLAIM' THEN rec#>>'{Assertion,Identity,Key}' END AS assertion_key,
   CASE WHEN rec->>'Disposition'='CLAIM' THEN rec#>>'{Assertion,Identity,IdentityProfile}' END AS identity_profile,
   CASE WHEN rec->>'Disposition'='CLAIM' THEN sem::jsonb END AS semantic,
   CASE WHEN rec->>'Disposition'='CLAIM' THEN optic_runtime.digest_array((rec#>'{Assertion,SHA256}')::jsonb) END AS semantic_sha,
   CASE WHEN rec->>'Disposition'='CLAIM' THEN sem#>>'{Subject,Kind}' END AS kind,
   CASE WHEN rec->>'Disposition'='CLAIM' THEN sem#>>'{Subject,Canonical}' END AS canonical,
   CASE WHEN rec->>'Disposition'='CLAIM' THEN sha256(convert_to(sem::text,'UTF8')) END AS actual_sha,
   rec->>'Disposition' AS disposition,
   CASE WHEN sem#>>'{Subject,Kind}'='ENDPOINT' THEN regexp_match(sem#>>'{Subject,Canonical}','^(\[[^]]+\]|[0-9.]+):([0-9]+)/(-?[0-9]+)$') END AS ep
  FROM raw
 )
 SELECT array_agg(ROW(line_no,raw_offset,raw_bytes,raw_sha,assertion_key,identity_profile,semantic,semantic_sha,kind,canonical,
  trim(both '[]' from ep[1])::inet,ep[2]::integer,ep[3]::smallint)::optic_runtime.publication_row ORDER BY line_no),
  count(*) FILTER(WHERE disposition='CLAIM'),
  count(*) FILTER(WHERE disposition='CLAIM' AND (
    semantic_sha IS DISTINCT FROM actual_sha OR semantic->>'Profile' IS DISTINCT FROM 'optic-assertion-v1'
    OR semantic#>>'{Subject,Profile}' IS DISTINCT FROM 'optic-native-v1'
    OR NOT coalesce(kind IN ('IP_ADDRESS','NETWORK_RANGE','ENDPOINT','DOMAIN','URL','FILE_HASH','CERTIFICATE_SHA256','CVE','ASN','EMAIL'),false)
    OR canonical IS NULL OR octet_length(canonical) NOT BETWEEN 1 AND 16384
    OR assertion_key IS NULL OR octet_length(assertion_key) NOT BETWEEN 1 AND 512
    OR identity_profile IS NULL OR octet_length(identity_profile) NOT BETWEEN 1 AND 128
    OR (kind='ENDPOINT' AND ep IS NULL)
    OR (kind='FILE_HASH' AND canonical !~ '^(MD5|SHA1|SHA256|SHA512):[0-9a-f]+$')
    OR (kind='CERTIFICATE_SHA256' AND canonical !~ '^SHA256:[0-9a-f]{64}$')
    OR (kind='ASN' AND canonical !~ '^(0|[1-9][0-9]{0,9})$')
  ))
 INTO v_rows,v_claims,v_bad FROM decoded;
 IF coalesce(cardinality(v_rows),0)<>v_stage.record_count OR v_claims<>v_stage.claim_count OR v_bad<>0 THEN RAISE EXCEPTION 'invalid staged semantic proof'; END IF;

 INSERT INTO optic_source.source_record(retrieval_id,artifact_id,collection_id,record_locator,parser_profile,raw_offset,raw_bytes,raw_sha256)
 SELECT v_job.retrieval_id,v_artifact,v_job.collection_id,'line:'||q.line_no,v_job.process_profile,q.raw_offset,q.raw_bytes,q.raw_sha
 FROM unnest(v_rows) q ORDER BY q.line_no;
 -- Family-wise inserts: no network round trips or no-op UPDATE on duplicates.
 INSERT INTO optic_intelligence.ip_address(normalization_profile,address)
 SELECT DISTINCT 'optic-native-v1',q.canonical::inet FROM unnest(v_rows) q WHERE q.kind='IP_ADDRESS' ORDER BY 1,2 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.network_range(normalization_profile,network)
 SELECT DISTINCT 'optic-native-v1',q.canonical::cidr FROM unnest(v_rows) q WHERE q.kind='NETWORK_RANGE' ORDER BY 1,2 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.domain_name(normalization_profile,canonical_name)
 SELECT DISTINCT 'optic-native-v1',q.canonical FROM unnest(v_rows) q WHERE q.kind='DOMAIN' ORDER BY 1,2 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.url(normalization_profile,canonical_url,canonical_sha256)
 SELECT DISTINCT 'optic-native-v1',q.canonical,sha256(convert_to(q.canonical,'UTF8')) FROM unnest(v_rows) q WHERE q.kind='URL' ORDER BY 1,2,3 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.file_hash(algorithm,digest)
 SELECT DISTINCT split_part(q.canonical,':',1),decode(split_part(q.canonical,':',2),'hex') FROM unnest(v_rows) q WHERE q.kind='FILE_HASH' ORDER BY 1,2 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.certificate_fingerprint(sha256)
 SELECT DISTINCT decode(split_part(q.canonical,':',2),'hex') FROM unnest(v_rows) q WHERE q.kind='CERTIFICATE_SHA256' ORDER BY 1 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.vulnerability(cve_id)
 SELECT DISTINCT q.canonical FROM unnest(v_rows) q WHERE q.kind='CVE' ORDER BY 1 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.autonomous_system(asn)
 SELECT DISTINCT q.canonical::bigint FROM unnest(v_rows) q WHERE q.kind='ASN' ORDER BY 1 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.email_address(normalization_profile,canonical_address)
 SELECT DISTINCT 'optic-native-v1',q.canonical FROM unnest(v_rows) q WHERE q.kind='EMAIL' ORDER BY 1,2 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.ip_address(normalization_profile,address)
 SELECT DISTINCT 'optic-native-v1',q.endpoint_address FROM unnest(v_rows) q WHERE q.kind='ENDPOINT' ORDER BY 1,2 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.endpoint(ip_address_id,port,protocol)
 SELECT DISTINCT ip.ip_address_id,q.endpoint_port,q.endpoint_protocol FROM unnest(v_rows) q JOIN optic_intelligence.ip_address ip ON ip.normalization_profile='optic-native-v1' AND ip.address=q.endpoint_address WHERE q.kind='ENDPOINT' ORDER BY 1,2,3 ON CONFLICT DO NOTHING;
 INSERT INTO optic_intelligence.assertion(collection_id,source_assertion_key,identity_profile)
 SELECT DISTINCT v_job.collection_id,q.assertion_key,q.identity_profile FROM unnest(v_rows) q WHERE q.kind IS NOT NULL
 ORDER BY 2,3 ON CONFLICT DO NOTHING;
 -- Reject equal digests with different exact semantic content, both within
 -- this batch and against historical versions. No latest-wins inference.
 IF EXISTS(SELECT 1 FROM unnest(v_rows) q WHERE q.kind IS NOT NULL GROUP BY q.assertion_key,q.identity_profile,q.semantic_sha HAVING count(DISTINCT q.semantic)>1)
 OR EXISTS(SELECT 1 FROM unnest(v_rows) q JOIN optic_intelligence.assertion a ON a.collection_id=v_job.collection_id AND a.identity_profile=q.identity_profile AND a.source_assertion_key=q.assertion_key
 JOIN optic_intelligence.assertion_version v ON v.assertion_id=a.assertion_id AND v.semantic_sha256=q.semantic_sha WHERE (v.expired_at IS NULL AND v.semantic_payload IS DISTINCT FROM q.semantic)
 OR (v.expired_at IS NOT NULL AND v.expired_semantic_sha512 IS DISTINCT FROM sha512(convert_to(q.semantic::text,'UTF8'))))
 THEN RAISE EXCEPTION 'semantic digest collision'; END IF;
 -- Collection row lock in the outer function serializes revision allocation.
 -- Distinct semantic content receives a new historical revision; a repeated
 -- historical semantic version is a delivery, not a new current-state claim.
 WITH candidates AS(
  SELECT DISTINCT ON(a.assertion_id,q.semantic_sha) a.assertion_id,q.*,sr.source_record_id
  FROM unnest(v_rows) q
  JOIN optic_intelligence.assertion a ON a.collection_id=v_job.collection_id AND a.identity_profile=q.identity_profile AND a.source_assertion_key=q.assertion_key
  JOIN optic_source.source_record sr ON sr.retrieval_id=v_job.retrieval_id AND sr.parser_profile=v_job.process_profile AND sr.record_locator='line:'||q.line_no
  WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.assertion_id=a.assertion_id AND v.semantic_sha256=q.semantic_sha AND v.expired_at IS NULL)
  ORDER BY a.assertion_id,q.semantic_sha,q.line_no
 ), numbered AS(
  SELECT q.*,coalesce((SELECT v.revision FROM optic_intelligence.assertion_version v WHERE v.assertion_id=q.assertion_id AND v.semantic_sha256=q.semantic_sha),
   coalesce((SELECT max(v.revision) FROM optic_intelligence.assertion_version v WHERE v.assertion_id=q.assertion_id),0)
   + count(*) FILTER(WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version old WHERE old.assertion_id=q.assertion_id AND old.semantic_sha256=q.semantic_sha)) OVER(PARTITION BY q.assertion_id ORDER BY q.line_no,q.semantic_sha ROWS UNBOUNDED PRECEDING)) AS revision
  FROM candidates q
 )
 INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,revision,classification,mapping_profile,semantic_sha256,semantic_payload,
 source_first_seen_at,source_last_seen_at,source_published_at,valid_from,valid_until,validity_basis,validity_policy_version,ip_address_id,network_range_id,domain_id,url_id,file_hash_id,certificate_id,vulnerability_id,asn_id,email_id,endpoint_id)
 SELECT q.assertion_id,v_job.collection_id,q.source_record_id,q.revision,q.semantic->>'Classification',q.semantic->>'MappingProfile',q.semantic_sha,q.semantic,
 (q.semantic->>'FirstSeen')::timestamptz,(q.semantic->>'LastSeen')::timestamptz,(q.semantic->>'Published')::timestamptz,(q.semantic->>'ValidFrom')::timestamptz,(q.semantic->>'ValidUntil')::timestamptz,q.semantic->>'Basis',nullif(q.semantic->>'PolicyVersion',''),
 CASE WHEN q.kind='IP_ADDRESS' THEN (SELECT o.ip_address_id FROM optic_intelligence.ip_address o WHERE o.normalization_profile='optic-native-v1' AND o.address=q.canonical::inet) END,
 CASE WHEN q.kind='NETWORK_RANGE' THEN (SELECT o.network_range_id FROM optic_intelligence.network_range o WHERE o.normalization_profile='optic-native-v1' AND o.network=q.canonical::cidr) END,
 CASE WHEN q.kind='DOMAIN' THEN (SELECT o.domain_id FROM optic_intelligence.domain_name o WHERE o.normalization_profile='optic-native-v1' AND o.canonical_name=q.canonical) END,
 CASE WHEN q.kind='URL' THEN (SELECT o.url_id FROM optic_intelligence.url o WHERE o.normalization_profile='optic-native-v1' AND o.canonical_sha256=sha256(convert_to(q.canonical,'UTF8')) AND o.canonical_url=q.canonical) END,
 CASE WHEN q.kind='FILE_HASH' THEN (SELECT o.file_hash_id FROM optic_intelligence.file_hash o WHERE o.algorithm=split_part(q.canonical,':',1) AND o.digest=decode(split_part(q.canonical,':',2),'hex')) END,
 CASE WHEN q.kind='CERTIFICATE_SHA256' THEN (SELECT o.certificate_id FROM optic_intelligence.certificate_fingerprint o WHERE o.sha256=decode(split_part(q.canonical,':',2),'hex')) END,
 CASE WHEN q.kind='CVE' THEN (SELECT o.vulnerability_id FROM optic_intelligence.vulnerability o WHERE o.cve_id=q.canonical) END,
 CASE WHEN q.kind='ASN' THEN (SELECT o.asn_id FROM optic_intelligence.autonomous_system o WHERE o.asn=q.canonical::bigint) END,
 CASE WHEN q.kind='EMAIL' THEN (SELECT o.email_id FROM optic_intelligence.email_address o WHERE o.normalization_profile='optic-native-v1' AND o.canonical_address=q.canonical) END,
 CASE WHEN q.kind='ENDPOINT' THEN (SELECT o.endpoint_id FROM optic_intelligence.endpoint o WHERE o.ip_address_id=(SELECT ip_address_id FROM optic_intelligence.ip_address WHERE normalization_profile='optic-native-v1' AND address=q.endpoint_address) AND o.port=q.endpoint_port AND o.protocol=q.endpoint_protocol) END
 FROM numbered q ORDER BY q.assertion_id,q.revision
 ON CONFLICT(assertion_id,semantic_sha256) DO UPDATE SET
 semantic_payload=excluded.semantic_payload,expired_at=NULL,expired_semantic_sha512=NULL,
 ip_address_id=excluded.ip_address_id,
 network_range_id=excluded.network_range_id,
 endpoint_id=excluded.endpoint_id,
 domain_id=excluded.domain_id,
 url_id=excluded.url_id,
 file_hash_id=excluded.file_hash_id,
 certificate_id=excluded.certificate_id,
 vulnerability_id=excluded.vulnerability_id,
 asn_id=excluded.asn_id,
 email_id=excluded.email_id
 WHERE optic_intelligence.assertion_version.expired_at IS NOT NULL;
 INSERT INTO optic_intelligence.assertion_delivery(assertion_version_id,source_record_id,collection_id)
 SELECT v.assertion_version_id,sr.source_record_id,v_job.collection_id FROM unnest(v_rows) q
 JOIN optic_intelligence.assertion a ON a.collection_id=v_job.collection_id AND a.identity_profile=q.identity_profile AND a.source_assertion_key=q.assertion_key
 JOIN optic_intelligence.assertion_version v ON v.assertion_id=a.assertion_id AND v.semantic_sha256=q.semantic_sha AND v.semantic_payload=q.semantic
 JOIN optic_source.source_record sr ON sr.retrieval_id=v_job.retrieval_id AND sr.parser_profile=v_job.process_profile AND sr.record_locator='line:'||q.line_no;
 GET DIAGNOSTICS v_count=ROW_COUNT;
 IF v_count<>v_stage.claim_count THEN RAISE EXCEPTION 'incomplete assertion delivery publication'; END IF;
 INSERT INTO optic_runtime.processing_batch(job_id,batch_ordinal,attempt_id,batch_sha256,record_count,payload_bytes)
 VALUES(p_job,p_ordinal,p_attempt,v_stage.batch_sha256,v_stage.record_count,octet_length(v_stage.payload));
END
$fn$;
REVOKE ALL ON optic_runtime.obsolete_assertion_candidate FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.expire_obsolete_assertions(integer,integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(26);
COMMIT;
