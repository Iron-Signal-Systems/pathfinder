-- OPTIC 0009: bounded all-or-nothing typed intelligence publication.
BEGIN;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 8 THEN RAISE EXCEPTION 'requires OPTIC revision 8'; END IF;
END
$guard$;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
-- Pre-release migration: no legacy semantic payloads can be inferred.
DO $guard$
BEGIN
 IF EXISTS(SELECT 1 FROM optic_intelligence.assertion_version) OR EXISTS(SELECT 1 FROM optic_source.source_record) OR EXISTS(SELECT 1 FROM optic_runtime.processing_batch) THEN RAISE EXCEPTION 'legacy publication requires explicit reconciliation'; END IF;
END
$guard$;
ALTER TABLE optic_source.source_record ADD COLUMN raw_offset bigint NOT NULL CHECK(raw_offset>=0),
 ADD COLUMN raw_bytes integer NOT NULL CHECK(raw_bytes BETWEEN 1 AND 1048576),
 ADD COLUMN raw_sha256 bytea NOT NULL CHECK(octet_length(raw_sha256)=32);
ALTER TABLE optic_intelligence.assertion_version ADD COLUMN semantic_payload jsonb NOT NULL,
 ADD UNIQUE(assertion_id,semantic_sha256);
CREATE TABLE optic_runtime.processing_acceptance(
 job_id bigint PRIMARY KEY REFERENCES optic_runtime.processing_job,
 attempt_id bigint NOT NULL UNIQUE,
 batch_count bigint NOT NULL CHECK(batch_count>=0),
 record_count bigint NOT NULL CHECK(record_count>=0),
 claim_count bigint NOT NULL CHECK(claim_count BETWEEN 0 AND record_count),
 accepted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(attempt_id,job_id) REFERENCES optic_runtime.processing_attempt(attempt_id,job_id)
);
CREATE TYPE optic_runtime.publication_row AS(
 line_no bigint,raw_offset bigint,raw_bytes integer,raw_sha bytea,
 assertion_key text,identity_profile text,semantic jsonb,semantic_sha bytea,
 kind text,canonical text,endpoint_address inet,endpoint_port integer,endpoint_protocol smallint
);
CREATE FUNCTION optic_runtime.digest_array(p jsonb) RETURNS bytea
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $fn$
DECLARE result bytea;
BEGIN
 IF jsonb_typeof(p) IS DISTINCT FROM 'array' OR jsonb_array_length(p)<>32 THEN RAISE EXCEPTION 'invalid digest array'; END IF;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(p) e WHERE jsonb_typeof(e)<>'number' OR e::text !~ '^[0-9]{1,3}$' OR (e::text)::integer>255) THEN RAISE EXCEPTION 'invalid digest byte'; END IF;
 SELECT decode(string_agg(lpad(to_hex((e.value::text)::integer),2,'0'),'' ORDER BY e.ord),'hex') INTO result FROM jsonb_array_elements(p) WITH ORDINALITY e(value,ord);
 RETURN result;
END
$fn$;

-- Internal helper, callable only by the migration owner or enclosing function.
-- One staged batch becomes native rows, delivery lineage and an atomic receipt.
CREATE FUNCTION optic_runtime.publish_staged_batch(p_job bigint,p_attempt bigint,p_ordinal bigint)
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
 JOIN optic_intelligence.assertion_version v ON v.assertion_id=a.assertion_id AND v.semantic_sha256=q.semantic_sha WHERE v.semantic_payload IS DISTINCT FROM q.semantic)
 THEN RAISE EXCEPTION 'semantic digest collision'; END IF;
 -- Collection row lock in the outer function serializes revision allocation.
 -- Distinct semantic content receives a new historical revision; a repeated
 -- historical semantic version is a delivery, not a new current-state claim.
 WITH candidates AS(
  SELECT DISTINCT ON(a.assertion_id,q.semantic_sha) a.assertion_id,q.*,sr.source_record_id
  FROM unnest(v_rows) q
  JOIN optic_intelligence.assertion a ON a.collection_id=v_job.collection_id AND a.identity_profile=q.identity_profile AND a.source_assertion_key=q.assertion_key
  JOIN optic_source.source_record sr ON sr.retrieval_id=v_job.retrieval_id AND sr.parser_profile=v_job.process_profile AND sr.record_locator='line:'||q.line_no
  WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.assertion_id=a.assertion_id AND v.semantic_sha256=q.semantic_sha)
  ORDER BY a.assertion_id,q.semantic_sha,q.line_no
 ), numbered AS(
  SELECT q.*,coalesce((SELECT max(v.revision) FROM optic_intelligence.assertion_version v WHERE v.assertion_id=q.assertion_id),0)
   + row_number() OVER(PARTITION BY q.assertion_id ORDER BY q.line_no,q.semantic_sha) AS revision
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
 FROM numbered q ORDER BY q.assertion_id,q.revision;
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

CREATE FUNCTION optic_runtime.accept_processing_job(p_job bigint,p_max_records integer,p_max_payload_bytes bigint)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE
 v_job optic_runtime.processing_job%ROWTYPE;v_seal optic_runtime.processing_stage_seal%ROWTYPE;
 v_attempt bigint;v_ordinal bigint;v_payload_bytes bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_job IS NULL OR p_job<1
 OR p_max_records IS NULL OR p_max_records NOT BETWEEN 1 AND 1000000
 OR p_max_payload_bytes IS NULL OR p_max_payload_bytes NOT BETWEEN 1 AND 1073741824 THEN RAISE EXCEPTION 'invalid publication bounds'; END IF;
 SELECT * INTO STRICT v_job FROM optic_runtime.processing_job WHERE job_id=p_job FOR UPDATE;
 IF EXISTS(SELECT 1 FROM optic_runtime.processing_acceptance WHERE job_id=p_job) THEN RETURN true; END IF;
 SELECT * INTO STRICT v_seal FROM optic_runtime.processing_stage_seal WHERE job_id=p_job;
 IF v_seal.record_count>p_max_records THEN RAISE EXCEPTION 'publication record budget exceeded'; END IF;
 SELECT coalesce(sum(octet_length(payload)),0) INTO v_payload_bytes FROM optic_runtime.processing_stage_batch WHERE job_id=p_job;
 IF v_payload_bytes>p_max_payload_bytes THEN RAISE EXCEPTION 'publication byte budget exceeded'; END IF;
 -- Serialize only publication of the same collection. No active-state or
 -- withdrawal event is emitted, including for an empty accepted artifact.
 PERFORM 1 FROM optic_source.collection WHERE collection_id=v_job.collection_id FOR UPDATE;
 INSERT INTO optic_runtime.processing_attempt(job_id) VALUES(p_job) RETURNING attempt_id INTO v_attempt;
 FOR v_ordinal IN SELECT batch_ordinal FROM optic_runtime.processing_stage_batch WHERE job_id=p_job ORDER BY batch_ordinal LOOP
  PERFORM optic_runtime.publish_staged_batch(p_job,v_attempt,v_ordinal);
 END LOOP;
 IF (SELECT count(*) FROM optic_runtime.processing_batch WHERE job_id=p_job)<>v_seal.batch_count THEN RAISE EXCEPTION 'incomplete publication receipt coverage'; END IF;
 INSERT INTO optic_runtime.processing_terminal(attempt_id,outcome) VALUES(v_attempt,'COMPLETE');
 INSERT INTO optic_runtime.processing_acceptance(job_id,attempt_id,batch_count,record_count,claim_count)
 VALUES(p_job,v_attempt,v_seal.batch_count,v_seal.record_count,v_seal.claim_count);
 RETURN true;
END
$fn$;
REVOKE ALL ON TABLE optic_runtime.processing_acceptance FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.digest_array(jsonb),optic_runtime.publish_staged_batch(bigint,bigint,bigint),optic_runtime.accept_processing_job(bigint,integer,bigint) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(9);
COMMIT;
