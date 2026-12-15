-- 0027: reclaim orphan dictionary rows with publication fencing.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 26 THEN RAISE EXCEPTION 'requires OPTIC revision 26'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before observable dictionary retention migration'; END IF;
END
$guard$;
CREATE TABLE optic_runtime.observable_reclamation_queue(
 family text NOT NULL CHECK(family IN ('ENDPOINT','IP_ADDRESS','NETWORK_RANGE','DOMAIN','URL','FILE_HASH','CERTIFICATE','CVE','ASN','EMAIL')),
 observable_id bigint NOT NULL CHECK(observable_id>0),
 queued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(family,observable_id));
CREATE INDEX observable_reclamation_order ON optic_runtime.observable_reclamation_queue(queued_at,family,observable_id);
CREATE INDEX observable_reclamation_family ON optic_runtime.observable_reclamation_queue(family,queued_at,observable_id);
-- One-time backfill recovers candidates orphaned before this revision.
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'ENDPOINT',d.endpoint_id FROM optic_intelligence.endpoint d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.endpoint_id=d.endpoint_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'IP_ADDRESS',d.ip_address_id FROM optic_intelligence.ip_address d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.ip_address_id=d.ip_address_id) AND NOT EXISTS(SELECT 1 FROM optic_intelligence.endpoint e WHERE e.ip_address_id=d.ip_address_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'NETWORK_RANGE',d.network_range_id FROM optic_intelligence.network_range d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.network_range_id=d.network_range_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'DOMAIN',d.domain_id FROM optic_intelligence.domain_name d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.domain_id=d.domain_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'URL',d.url_id FROM optic_intelligence.url d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.url_id=d.url_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'FILE_HASH',d.file_hash_id FROM optic_intelligence.file_hash d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.file_hash_id=d.file_hash_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'CERTIFICATE',d.certificate_id FROM optic_intelligence.certificate_fingerprint d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.certificate_id=d.certificate_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'CVE',d.vulnerability_id FROM optic_intelligence.vulnerability d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.vulnerability_id=d.vulnerability_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'ASN',d.asn_id FROM optic_intelligence.autonomous_system d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.asn_id=d.asn_id)
 ON CONFLICT DO NOTHING;
INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT 'EMAIL',d.email_id FROM optic_intelligence.email_address d
 WHERE NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.email_id=d.email_id)
 ON CONFLICT DO NOTHING;
-- Subsequent expiration queues only the references actually released.
CREATE FUNCTION optic_runtime.queue_expired_observable() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
 SELECT x.family,x.id FROM (VALUES
 ('ENDPOINT',OLD.endpoint_id),
 ('IP_ADDRESS',OLD.ip_address_id),
 ('NETWORK_RANGE',OLD.network_range_id),
 ('DOMAIN',OLD.domain_id),
 ('URL',OLD.url_id),
 ('FILE_HASH',OLD.file_hash_id),
 ('CERTIFICATE',OLD.certificate_id),
 ('CVE',OLD.vulnerability_id),
 ('ASN',OLD.asn_id),
 ('EMAIL',OLD.email_id)
 ) x(family,id) WHERE x.id IS NOT NULL
 ON CONFLICT DO NOTHING;
 RETURN NEW;
END
$fn$;
CREATE TRIGGER queue_expired_observable AFTER UPDATE OF expired_at ON optic_intelligence.assertion_version
 FOR EACH ROW WHEN (OLD.expired_at IS NULL AND NEW.expired_at IS NOT NULL)
 EXECUTE FUNCTION optic_runtime.queue_expired_observable();
-- Deletion can invalidate an earlier ON CONFLICT DO NOTHING dictionary
-- lookup. Coordinate globally with all provider publication transactions.
-- Concurrent acquisition and unrelated processing remain independent.
CREATE FUNCTION optic_runtime.reclaim_observable_dictionary(p_limit integer)
RETURNS TABLE(family text,examined bigint,reclaimed bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE k text; tbl text; col text; ids bigint[]; parents bigint[]; n bigint; qn bigint; extra text;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 THEN RAISE EXCEPTION 'invalid observable reclamation limit'; END IF;
 IF NOT pg_try_advisory_xact_lock(1347375689,27) THEN RETURN; END IF;
 SELECT q.family INTO k FROM optic_runtime.observable_reclamation_queue q ORDER BY q.queued_at,q.family,q.observable_id LIMIT 1;
 IF NOT FOUND THEN RETURN; END IF;
 SELECT array_agg(x.observable_id) INTO ids FROM(
 SELECT q.observable_id FROM optic_runtime.observable_reclamation_queue q WHERE q.family=k ORDER BY q.queued_at,q.observable_id LIMIT p_limit FOR UPDATE SKIP LOCKED
 ) x;
 IF ids IS NULL THEN RETURN; END IF;
 CASE k
 WHEN 'ENDPOINT' THEN tbl:='endpoint'; col:='endpoint_id';
 WHEN 'IP_ADDRESS' THEN tbl:='ip_address'; col:='ip_address_id';
 WHEN 'NETWORK_RANGE' THEN tbl:='network_range'; col:='network_range_id';
 WHEN 'DOMAIN' THEN tbl:='domain_name'; col:='domain_id';
 WHEN 'URL' THEN tbl:='url'; col:='url_id';
 WHEN 'FILE_HASH' THEN tbl:='file_hash'; col:='file_hash_id';
 WHEN 'CERTIFICATE' THEN tbl:='certificate_fingerprint'; col:='certificate_id';
 WHEN 'CVE' THEN tbl:='vulnerability'; col:='vulnerability_id';
 WHEN 'ASN' THEN tbl:='autonomous_system'; col:='asn_id';
 WHEN 'EMAIL' THEN tbl:='email_address'; col:='email_id';
 ELSE RAISE EXCEPTION 'unknown observable family';
 END CASE;
 IF k='ENDPOINT' THEN
  WITH removed AS(
   DELETE FROM optic_intelligence.endpoint d WHERE d.endpoint_id=ANY(ids)
   AND NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.endpoint_id=d.endpoint_id)
   RETURNING d.ip_address_id
  ) SELECT count(*),array_agg(DISTINCT ip_address_id) INTO n,parents FROM removed;
  -- An endpoint may have been the last remaining reference to its IP.
  INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id)
  SELECT 'IP_ADDRESS',x FROM unnest(parents) x ON CONFLICT DO NOTHING;
 ELSE
  extra:=CASE WHEN k='IP_ADDRESS' THEN ' AND NOT EXISTS(SELECT 1 FROM optic_intelligence.endpoint e WHERE e.ip_address_id=d.ip_address_id)' ELSE '' END;
  EXECUTE format('DELETE FROM optic_intelligence.%I d WHERE d.%I=ANY($1) AND NOT EXISTS(SELECT 1 FROM optic_intelligence.assertion_version v WHERE v.%I=d.%I)%s',tbl,col,col,col,extra) USING ids;
  GET DIAGNOSTICS n=ROW_COUNT;
 END IF;
 -- A still-shared candidate is safely consumed: its next assertion
 -- expiration or endpoint deletion queues it again. A crash rolls back
 -- both dictionary deletion and queue acknowledgement.
 DELETE FROM optic_runtime.observable_reclamation_queue q WHERE q.family=k AND q.observable_id=ANY(ids);
 GET DIAGNOSTICS qn=ROW_COUNT;
 IF qn<>cardinality(ids) OR n>qn THEN RAISE EXCEPTION 'observable reclamation coverage mismatch'; END IF;
 RETURN QUERY SELECT k,qn,n;
END
$fn$;
CREATE OR REPLACE FUNCTION optic_runtime.expire_obsolete_assertions(p_days integer,p_limit integer)
RETURNS TABLE(collection_id bigint,expired_versions bigint,reclaimed_semantic_bytes bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE c bigint; ids bigint[]; n bigint; bytes bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_days IS NULL OR p_days NOT BETWEEN 1 AND 36500 OR p_limit IS NULL OR p_limit NOT BETWEEN 1 AND 4096 THEN RAISE EXCEPTION 'invalid assertion retention'; END IF;
 -- Match dictionary cleanup's transaction fence before touching version
 -- or candidate queue rows. This also avoids queue/FK lock inversion.
 IF NOT pg_try_advisory_xact_lock_shared(1347375689,27) THEN RETURN; END IF;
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
 -- Multiple publishers may coexist; cleanup alone takes the exclusive fence.
 PERFORM pg_advisory_xact_lock_shared(1347375689,27);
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
REVOKE ALL ON TABLE optic_runtime.observable_reclamation_queue FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.queue_expired_observable(),optic_runtime.reclaim_observable_dictionary(integer) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(27);
COMMIT;
