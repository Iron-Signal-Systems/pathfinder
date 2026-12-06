-- Separate warm catalog database; never apply to evidence SoR.
-- Run as catalog owner, in a single transaction, on a new database.
CREATE SCHEMA archive_catalog;
REVOKE ALL ON SCHEMA archive_catalog FROM PUBLIC;
CREATE DOMAIN archive_catalog.sha256 AS text
 CHECK (VALUE COLLATE "C" ~ '^[0-9a-f]{64}$');

CREATE TABLE archive_catalog.archive_original (
 original_key archive_catalog.sha256 PRIMARY KEY,
 sensor_id text NOT NULL CHECK (sensor_id COLLATE "C" ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'),
 stream text NOT NULL CHECK (stream IN ('observations','conntrack','identity','health')),
 wire_batch_id text NOT NULL CHECK (wire_batch_id COLLATE "C" ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'),
 schema_version text NOT NULL CHECK (length(schema_version) BETWEEN 1 AND 32),
 original_sha256 archive_catalog.sha256 NOT NULL,
 original_bytes bigint NOT NULL CHECK (original_bytes BETWEEN 1 AND 1073741824),
 record_count bigint NOT NULL CHECK (record_count BETWEEN 1 AND 1000000 AND record_count <= original_bytes),
 receipt_sha256 archive_catalog.sha256 NOT NULL,
 manifest_sha256 archive_catalog.sha256 NOT NULL,
 encoded_sha256 archive_catalog.sha256 NOT NULL,
 encoded_bytes bigint NOT NULL CHECK (encoded_bytes BETWEEN 1 AND 1090519040),
 codec text NOT NULL CHECK (codec = 'zstd'),
 codec_version text NOT NULL CHECK (length(codec_version) BETWEEN 1 AND 512),
 compression_level smallint NOT NULL CHECK (compression_level BETWEEN 1 AND 22),
 -- Root-relative, derived only from the authenticated original key.
 archive_locator text GENERATED ALWAYS AS
  (left(original_key::text,2) || '/' || original_key::text || '/original.ndjson.zst') STORED,
 preserved_at timestamptz NOT NULL CHECK (isfinite(preserved_at)),
 -- Preserve exact timestamp strings and receipt/manifest/proof bytes.
 -- Do not round nanosecond event times to PostgreSQL microseconds when
 -- assigning hourly membership.
 first_observed_exact text,
 last_observed_exact text,
 manifest_text text NOT NULL CHECK (octet_length(manifest_text) BETWEEN 1 AND 65536),
 completion_text text NOT NULL CHECK (octet_length(completion_text) BETWEEN 1 AND 4096),
 proof_text text NOT NULL CHECK (octet_length(proof_text) BETWEEN 1 AND 65536),
 registered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(sensor_id,stream,wire_batch_id),
 CHECK ((first_observed_exact IS NULL) = (last_observed_exact IS NULL)),
 CHECK (encode(sha256(convert_to(manifest_text,'UTF8')),'hex')=manifest_sha256)
);
CREATE INDEX archive_original_sensor_stream ON archive_catalog.archive_original(sensor_id,stream,registered_at);
CREATE TABLE archive_catalog.evidence_storage_catalog (
 cohort_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 hour_start timestamptz NOT NULL UNIQUE CHECK (isfinite(hour_start) AND hour_start=date_bin('1 hour',hour_start,'2000-01-01 00:00:00+00'::timestamptz)),
 hour_end timestamptz NOT NULL,
 storage_name text NOT NULL UNIQUE,
 -- Discovery creates a reference, NOT a physical online partition.
 online_state text NOT NULL DEFAULT 'unassigned' CHECK
  (online_state IN ('unassigned','open','sealed','moving','warm','held','retiring','archived_only','error')),
 revision bigint NOT NULL DEFAULT 0 CHECK(revision>=0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(hour_end=hour_start+interval '1 hour'),
 CHECK(storage_name='batch-'||to_char(hour_start AT TIME ZONE 'UTC','YYYYMMDD-HH24MI'))
);
CREATE TABLE archive_catalog.cohort_original (
 cohort_id uuid NOT NULL REFERENCES archive_catalog.evidence_storage_catalog,
 original_key archive_catalog.sha256 NOT NULL REFERENCES archive_catalog.archive_original,
 record_count bigint NOT NULL CHECK(record_count BETWEEN 1 AND 1000000),
 PRIMARY KEY(cohort_id,original_key)
);
CREATE INDEX cohort_original_by_original ON archive_catalog.cohort_original(original_key);
-- Membership is a separately verified atomic projection, not inferred from
-- the original's min/max time. Commit marker distinguishes missing coverage.
CREATE TABLE archive_catalog.membership_completion (
 original_key archive_catalog.sha256 PRIMARY KEY REFERENCES archive_catalog.archive_original,
 algorithm text NOT NULL CHECK(algorithm='utc-hour-source-ordinal-v1'),
 membership_sha256 archive_catalog.sha256 NOT NULL,
 source_records bigint NOT NULL CHECK(source_records BETWEEN 1 AND 1000000),
 completed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE archive_catalog.cohort_relation (
 cohort_id uuid NOT NULL REFERENCES archive_catalog.evidence_storage_catalog,
 generation bigint NOT NULL CHECK(generation>0),
 family text NOT NULL CHECK(family IN ('observations','dns_question','dns_record','enrichment_name','conntrack','identity','identity_endpoint','health','health_interface','health_storage','health_lifecycle')),
 relation_schema text NOT NULL CHECK(length(relation_schema) BETWEEN 1 AND 63),
 relation_name text NOT NULL CHECK(length(relation_name) BETWEEN 1 AND 63),
 physical_tier text NOT NULL CHECK(physical_tier IN ('fast','warm')),
 PRIMARY KEY(cohort_id,generation,family),
 UNIQUE(relation_schema,relation_name)
);
-- No runtime transition function/grants yet: physical moves require a
-- separately proven lifecycle gate. Record prior/new states and authority.
CREATE TABLE archive_catalog.cohort_transition (
 transition_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 cohort_id uuid NOT NULL REFERENCES archive_catalog.evidence_storage_catalog,
 revision bigint NOT NULL CHECK(revision>0),
 prior_state text NOT NULL,
 new_state text NOT NULL,
 authority text NOT NULL CHECK(length(authority)>0),
 reason text NOT NULL CHECK(length(reason)>0),
 evidence_ref text NOT NULL CHECK(length(evidence_ref)>0),
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(cohort_id,revision),
 CHECK(prior_state<>new_state),
 CHECK(prior_state IN ('unassigned','open','sealed','moving','warm','held','retiring','archived_only','error')),
 CHECK(new_state IN ('unassigned','open','sealed','moving','warm','held','retiring','archived_only','error'))
);
-- Separate archive availability history; no implicit effect on online tier.
CREATE TABLE archive_catalog.archive_availability_event (
 event_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 original_key archive_catalog.sha256 NOT NULL REFERENCES archive_catalog.archive_original,
 state text NOT NULL CHECK(state IN ('verified','unavailable','corrupt','restored')),
 authority text NOT NULL CHECK(length(authority)>0),
 reason text NOT NULL CHECK(length(reason)>0),
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX archive_availability_latest ON archive_catalog.archive_availability_event(original_key,event_id DESC);

-- Catalog registration validates matching metadata pins. Only a trusted
-- catalog ingester that has read the independent filesystem roots may
-- execute it. SQL cannot itself establish filesystem proof authority.
CREATE FUNCTION archive_catalog.register_original(p_manifest text,p_completion text,p_proof text)
RETURNS boolean
LANGUAGE plpgsql
SET search_path=pg_catalog,archive_catalog
AS $$
DECLARE
 m jsonb; c jsonb; p jsonb; r jsonb;
 k archive_catalog.sha256; mh archive_catalog.sha256;
 prior archive_catalog.archive_original%ROWTYPE;
 inserted boolean;
BEGIN
 IF p_manifest IS NULL OR p_completion IS NULL OR p_proof IS NULL
 OR octet_length(p_manifest) NOT BETWEEN 1 AND 65536
 OR octet_length(p_completion) NOT BETWEEN 1 AND 4096
 OR octet_length(p_proof) NOT BETWEEN 1 AND 65536 THEN RAISE EXCEPTION 'invalid catalog inputs'; END IF;
 m:=p_manifest::jsonb; c:=p_completion::jsonb; p:=p_proof::jsonb; r:=m->'receipt';
 k:=m->>'key'; mh:=encode(sha256(convert_to(p_manifest,'UTF8')),'hex');
 IF (jsonb_typeof(m)='object' AND jsonb_typeof(c)='object' AND jsonb_typeof(p)='object'
 AND m->>'format'='pathfinder-cold-original-v1'
 AND c->>'format'='pathfinder-cold-writer-completion-v1'
 AND p->>'format'='pathfinder-cold-readback-v2'
 AND (p->>'membership_sha256') COLLATE "C" ~ '^[0-9a-f]{64}$'
 AND r->>'format'='pathfinder-receiver-ready-v1'
 AND r->'already_preserved'='false'::jsonb
 AND k=encode(sha256(convert_to('pathfinder-receiver-ready-v1','UTF8')||decode('00','hex')||convert_to(r->>'sensor_id','UTF8')||decode('00','hex')||convert_to(r->>'stream','UTF8')||decode('00','hex')||convert_to(r->>'batch_id','UTF8')),'hex')
 AND c->>'key'=k AND p->>'key'=k
 AND c->>'manifest_sha256'=mh AND p->>'manifest_sha256'=mh
 AND p->>'receipt_sha256'=m->>'receipt_sha256'
 AND p->>'original_sha256'=r->>'sha256'
 AND p->'original_bytes'=r->'payload_bytes' AND p->'records'=r->'record_count'
 AND p->>'encoded_sha256'=m->>'encoded_sha256' AND p->'encoded_bytes'=m->'encoded_bytes') IS NOT TRUE
 THEN RAISE EXCEPTION 'catalog proof mismatch'; END IF;
 INSERT INTO archive_catalog.archive_original(original_key,sensor_id,stream,wire_batch_id,schema_version,original_sha256,original_bytes,record_count,receipt_sha256,manifest_sha256,encoded_sha256,encoded_bytes,codec,codec_version,compression_level,preserved_at,first_observed_exact,last_observed_exact,manifest_text,completion_text,proof_text)
 VALUES(k,r->>'sensor_id',r->>'stream',r->>'batch_id',r->>'schema_version',r->>'sha256',(r->>'payload_bytes')::bigint,(r->>'record_count')::bigint,m->>'receipt_sha256',mh,m->>'encoded_sha256',(m->>'encoded_bytes')::bigint,m->>'codec',m->>'codec_version',(m->>'level')::smallint,(r->>'preserved_at')::timestamptz,r->>'first_observed_at',r->>'last_observed_at',p_manifest,p_completion,p_proof)
 ON CONFLICT(original_key) DO NOTHING;
 inserted:=FOUND;
 IF inserted THEN
  INSERT INTO archive_catalog.archive_availability_event(original_key,state,authority,reason)
  VALUES(k,'verified','independent_archive_readback','registered matching writer completion and readback proof');
 ELSE
  SELECT * INTO STRICT prior FROM archive_catalog.archive_original WHERE original_key=k;
  IF (prior.manifest_text,prior.completion_text,prior.proof_text) IS DISTINCT FROM (p_manifest,p_completion,p_proof)
  THEN RAISE EXCEPTION 'conflicting catalog replay'; END IF;
 END IF;
 RETURN inserted;
END;
$$;

-- Accept a trusted source-ordinal membership projection, not estimated
-- counts. The caller must independently verify exact original bytes and
-- derive each UTC hour from each source record; no such service wired yet.
-- Canonical membership text is a JSON array sorted by UTC hour:
-- [{"hour":"2026-12-30T00:00:00Z","records":123},...].
CREATE FUNCTION archive_catalog.register_membership(p_key archive_catalog.sha256,p_membership text)
RETURNS boolean
LANGUAGE plpgsql
SET search_path=pg_catalog,archive_catalog
AS $$
DECLARE
 o archive_catalog.archive_original%ROWTYPE;
 prior archive_catalog.membership_completion%ROWTYPE;
 item jsonb; items jsonb; h timestamptz; last_h timestamptz; n bigint; total bigint:=0;
 cid uuid; mh archive_catalog.sha256;
BEGIN
 IF p_membership IS NULL OR octet_length(p_membership) NOT BETWEEN 1 AND 67108864 THEN RAISE EXCEPTION 'invalid membership size'; END IF;
 SELECT * INTO STRICT o FROM archive_catalog.archive_original WHERE original_key=p_key FOR UPDATE;
 mh:=encode(sha256(convert_to(p_membership,'UTF8')),'hex');
 IF mh IS DISTINCT FROM (o.proof_text::jsonb->>'membership_sha256') THEN RAISE EXCEPTION 'membership proof mismatch'; END IF;
 SELECT * INTO prior FROM archive_catalog.membership_completion WHERE original_key=p_key;
 IF FOUND THEN
  IF prior.membership_sha256<>mh OR prior.source_records<>o.record_count THEN RAISE EXCEPTION 'conflicting membership replay'; END IF;
  RETURN false;
 END IF;
 items:=p_membership::jsonb;
 IF jsonb_typeof(items)<>'array' OR jsonb_array_length(items) NOT BETWEEN 1 AND o.record_count THEN RAISE EXCEPTION 'invalid membership array'; END IF;
 FOR item IN SELECT value FROM jsonb_array_elements(items) LOOP
  IF (jsonb_typeof(item)='object' AND jsonb_typeof(item->'hour')='string' AND jsonb_typeof(item->'records')='number'
   AND item->>'hour' COLLATE "C" ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:00:00Z$'
   AND item->>'records' COLLATE "C" ~ '^[1-9][0-9]{0,6}$') IS NOT TRUE THEN RAISE EXCEPTION 'invalid hour membership'; END IF;
  h:=(item->>'hour')::timestamptz;
  n:=(item->>'records')::bigint;
  IF h<>date_bin('1 hour',h,'2000-01-01 00:00:00+00'::timestamptz)
   OR (last_h IS NOT NULL AND h<=last_h) OR n>o.record_count-total THEN RAISE EXCEPTION 'invalid membership order/count'; END IF;
  total:=total+n; last_h:=h;
  INSERT INTO archive_catalog.evidence_storage_catalog(hour_start,hour_end,storage_name)
  VALUES(h,h+interval '1 hour','batch-'||to_char(h AT TIME ZONE 'UTC','YYYYMMDD-HH24MI'))
  ON CONFLICT(hour_start) DO NOTHING;
  SELECT cohort_id INTO STRICT cid FROM archive_catalog.evidence_storage_catalog WHERE hour_start=h;
  INSERT INTO archive_catalog.cohort_original(cohort_id,original_key,record_count) VALUES(cid,p_key,n);
 END LOOP;
 IF total<>o.record_count THEN RAISE EXCEPTION 'incomplete original membership'; END IF;
 INSERT INTO archive_catalog.membership_completion(original_key,algorithm,membership_sha256,source_records)
 VALUES(p_key,'utc-hour-source-ordinal-v1',mh,total);
 RETURN true;
END;
$$;

CREATE FUNCTION archive_catalog.register_verified(p_manifest text,p_completion text,p_proof text,p_membership text)
RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog,archive_catalog AS $catalog$
DECLARE inserted boolean; indexed boolean;
BEGIN
 inserted:=archive_catalog.register_original(p_manifest,p_completion,p_proof);
 indexed:=archive_catalog.register_membership((p_manifest::jsonb->>'key')::archive_catalog.sha256,p_membership);
 RETURN inserted OR indexed;
END;
$catalog$;

CREATE VIEW archive_catalog.hourly_archive_inventory AS
SELECT h.cohort_id,h.storage_name,h.hour_start,h.hour_end,h.online_state,
 count(m.original_key) AS original_count,coalesce(sum(m.record_count),0) AS indexed_source_records
FROM archive_catalog.evidence_storage_catalog h LEFT JOIN archive_catalog.cohort_original m USING(cohort_id)
GROUP BY h.cohort_id;
CREATE VIEW archive_catalog.original_lookup AS
SELECT o.original_key,o.sensor_id,o.stream,o.wire_batch_id,o.archive_locator,o.original_sha256,o.record_count,
 o.manifest_sha256,o.encoded_sha256,o.encoded_bytes,
 (m.original_key IS NOT NULL) AS membership_complete,
 a.state AS archive_availability
FROM archive_catalog.archive_original o
LEFT JOIN archive_catalog.membership_completion m USING(original_key)
LEFT JOIN LATERAL (SELECT state FROM archive_catalog.archive_availability_event e WHERE e.original_key=o.original_key ORDER BY event_id DESC LIMIT 1) a ON true;
REVOKE ALL ON ALL TABLES IN SCHEMA archive_catalog FROM PUBLIC;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA archive_catalog FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA archive_catalog FROM PUBLIC;

 AND r->>'format'='pathfinder-receiver-ready-v1'
 AND r->'already_preserved'='false'::jsonb
 AND k=encode(sha256(convert_to('pathfinder-receiver-ready-v1','UTF8')||decode('00','hex')||convert_to(r->>'sensor_id','UTF8')||decode('00','hex')||convert_to(r->>'stream','UTF8')||decode('00','hex')||convert_to(r->>'batch_id','UTF8')),'hex')
 AND c->>'key'=k AND p->>'key'=k
 AND c->>'manifest_sha256'=mh AND p->>'manifest_sha256'=mh
 AND p->>'receipt_sha256'=m->>'receipt_sha256'
 AND p->>'original_sha256'=r->>'sha256'
 AND p->'original_bytes'=r->'payload_bytes' AND p->'records'=r->'record_count'
 AND p->>'encoded_sha256'=m->>'encoded_sha256' AND p->'encoded_bytes'=m->'encoded_bytes') IS NOT TRUE
 THEN RAISE EXCEPTION 'catalog proof mismatch'; END IF;
 INSERT INTO archive_catalog.archive_original(original_key,sensor_id,stream,wire_batch_id,schema_version,original_sha256,original_bytes,record_count,receipt_sha256,manifest_sha256,encoded_sha256,encoded_bytes,codec,codec_version,compression_level,preserved_at,first_observed_exact,last_observed_exact,manifest_text,completion_text,proof_text)
 VALUES(k,r->>'sensor_id',r->>'stream',r->>'batch_id',r->>'schema_version',r->>'sha256',(r->>'payload_bytes')::bigint,(r->>'record_count')::bigint,m->>'receipt_sha256',mh,m->>'encoded_sha256',(m->>'encoded_bytes')::bigint,m->>'codec',m->>'codec_version',(m->>'level')::smallint,(r->>'preserved_at')::timestamptz,r->>'first_observed_at',r->>'last_observed_at',p_manifest,p_completion,p_proof)
 ON CONFLICT(original_key) DO NOTHING;
 inserted:=FOUND;
 IF inserted THEN
  INSERT INTO archive_catalog.archive_availability_event(original_key,state,authority,reason)
  VALUES(k,'verified','independent_archive_readback','registered matching writer completion and readback proof');
 ELSE
  SELECT * INTO STRICT prior FROM archive_catalog.archive_original WHERE original_key=k;
  IF (prior.manifest_text,prior.completion_text,prior.proof_text) IS DISTINCT FROM (p_manifest,p_completion,p_proof)
  THEN RAISE EXCEPTION 'conflicting catalog replay'; END IF;
 END IF;
 RETURN inserted;
END;
$$;

-- Accept a trusted source-ordinal membership projection, not estimated
-- counts. The caller must independently verify exact original bytes and
-- derive each UTC hour from each source record; no such service wired yet.
-- Canonical membership text is a JSON array sorted by UTC hour:
-- [{"hour":"2026-12-30T00:00:00Z","records":123},...].
CREATE FUNCTION archive_catalog.register_membership(p_key archive_catalog.sha256,p_membership text)
RETURNS boolean
LANGUAGE plpgsql
SET search_path=pg_catalog,archive_catalog
AS $$
DECLARE
 o archive_catalog.archive_original%ROWTYPE;
 prior archive_catalog.membership_completion%ROWTYPE;
 item jsonb; items jsonb; h timestamptz; last_h timestamptz; n bigint; total bigint:=0;
 cid uuid; mh archive_catalog.sha256;
BEGIN
 IF p_membership IS NULL OR octet_length(p_membership) NOT BETWEEN 1 AND 134217728 THEN RAISE EXCEPTION 'invalid membership size'; END IF;
 SELECT * INTO STRICT o FROM archive_catalog.archive_original WHERE original_key=p_key FOR UPDATE;
 mh:=encode(sha256(convert_to(p_membership,'UTF8')),'hex');
 SELECT * INTO prior FROM archive_catalog.membership_completion WHERE original_key=p_key;
 IF FOUND THEN
  IF prior.membership_sha256<>mh OR prior.source_records<>o.record_count THEN RAISE EXCEPTION 'conflicting membership replay'; END IF;
  RETURN false;
 END IF;
 items:=p_membership::jsonb;
 IF jsonb_typeof(items)<>'array' OR jsonb_array_length(items) NOT BETWEEN 1 AND o.record_count THEN RAISE EXCEPTION 'invalid membership array'; END IF;
 FOR item IN SELECT value FROM jsonb_array_elements(items) LOOP
  IF (jsonb_typeof(item)='object' AND jsonb_typeof(item->'hour')='string' AND jsonb_typeof(item->'records')='number'
   AND item->>'hour' COLLATE "C" ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:00:00Z$'
   AND item->>'records' COLLATE "C" ~ '^[1-9][0-9]{0,6}$') IS NOT TRUE THEN RAISE EXCEPTION 'invalid hour membership'; END IF;
  h:=(item->>'hour')::timestamptz;
  n:=(item->>'records')::bigint;
  IF h<>date_bin('1 hour',h,'2000-01-01 00:00:00+00'::timestamptz)
   OR (last_h IS NOT NULL AND h<=last_h) OR n>o.record_count-total THEN RAISE EXCEPTION 'invalid membership order/count'; END IF;
  total:=total+n; last_h:=h;
  INSERT INTO archive_catalog.evidence_storage_catalog(hour_start,hour_end,storage_name)
  VALUES(h,h+interval '1 hour','batch-'||to_char(h AT TIME ZONE 'UTC','YYYYMMDD-HH24MI'))
  ON CONFLICT(hour_start) DO NOTHING;
  SELECT cohort_id INTO STRICT cid FROM archive_catalog.evidence_storage_catalog WHERE hour_start=h;
  INSERT INTO archive_catalog.cohort_original(cohort_id,original_key,record_count) VALUES(cid,p_key,n);
 END LOOP;
 IF total<>o.record_count THEN RAISE EXCEPTION 'incomplete original membership'; END IF;
 INSERT INTO archive_catalog.membership_completion(original_key,algorithm,membership_sha256,source_records)
 VALUES(p_key,'utc-hour-source-ordinal-v1',mh,total);
 RETURN true;
END;
$$;

CREATE VIEW archive_catalog.hourly_archive_inventory AS
SELECT h.cohort_id,h.storage_name,h.hour_start,h.hour_end,h.online_state,
 count(m.original_key) AS original_count,coalesce(sum(m.record_count),0) AS indexed_source_records
FROM archive_catalog.evidence_storage_catalog h LEFT JOIN archive_catalog.cohort_original m USING(cohort_id)
GROUP BY h.cohort_id;
CREATE VIEW archive_catalog.original_lookup AS
SELECT o.original_key,o.sensor_id,o.stream,o.wire_batch_id,o.archive_locator,o.original_sha256,o.record_count,
 o.manifest_sha256,o.encoded_sha256,o.encoded_bytes,
 (m.original_key IS NOT NULL) AS membership_complete,
 a.state AS archive_availability
FROM archive_catalog.archive_original o
LEFT JOIN archive_catalog.membership_completion m USING(original_key)
LEFT JOIN LATERAL (SELECT state FROM archive_catalog.archive_availability_event e WHERE e.original_key=o.original_key ORDER BY event_id DESC LIMIT 1) a ON true;
REVOKE ALL ON ALL TABLES IN SCHEMA archive_catalog FROM PUBLIC;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA archive_catalog FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA archive_catalog FROM PUBLIC;
