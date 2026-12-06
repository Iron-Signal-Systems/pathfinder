-- Independent warm correlation database only. Apply in one transaction.
CREATE SCHEMA correlation;
REVOKE ALL ON SCHEMA correlation FROM PUBLIC;
CREATE DOMAIN correlation.sha256 AS text CHECK(VALUE COLLATE "C" ~ '^[0-9a-f]{64}$');
CREATE TABLE correlation.discovery_cursor (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 catalog_id uuid,
 last_id bigint NOT NULL DEFAULT 0 CHECK(last_id>=0),
 last_pin jsonb,
 CHECK ((last_id=0 AND last_pin IS NULL) OR (last_id>0 AND catalog_id IS NOT NULL AND last_pin IS NOT NULL))
);
INSERT INTO correlation.discovery_cursor DEFAULT VALUES;

-- Immutable input identity; pending scheduling is a separate mutable table.
CREATE TABLE correlation.original_candidate (
 discovery_id bigint PRIMARY KEY CHECK(discovery_id>0),
 original_key correlation.sha256 NOT NULL UNIQUE,
 source_pin jsonb NOT NULL,
 discovered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK((jsonb_typeof(source_pin)='object'
  AND (source_pin->>'discovery_id')::bigint=discovery_id
  AND source_pin->>'original_key'=original_key
  AND source_pin->>'stream' IN ('observations','conntrack','identity','health')
  AND length(source_pin->>'sensor_id') BETWEEN 1 AND 128
  AND length(source_pin->>'wire_batch_id') BETWEEN 1 AND 128
  AND length(source_pin->>'schema_version') BETWEEN 1 AND 32
  AND (source_pin->>'record_count')::bigint BETWEEN 1 AND 1000000
  AND (source_pin->>'original_bytes')::bigint BETWEEN (source_pin->>'record_count')::bigint AND 1073741824
  AND (source_pin->>'encoded_bytes')::bigint BETWEEN 1 AND 1090519040
  AND source_pin->>'archive_locator'=left(original_key::text,2)||'/'||original_key::text||'/original.ndjson.zst'
  AND (source_pin->>'original_sha256') COLLATE "C" ~ '^[0-9a-f]{64}$'
  AND (source_pin->>'receipt_sha256') COLLATE "C" ~ '^[0-9a-f]{64}$'
  AND (source_pin->>'manifest_sha256') COLLATE "C" ~ '^[0-9a-f]{64}$'
  AND (source_pin->>'encoded_sha256') COLLATE "C" ~ '^[0-9a-f]{64}$'
  AND (source_pin->>'membership_sha256') COLLATE "C" ~ '^[0-9a-f]{64}$'
  AND (source_pin->>'completion_sha256') COLLATE "C" ~ '^[0-9a-f]{64}$'
  AND (source_pin->>'proof_sha256') COLLATE "C" ~ '^[0-9a-f]{64}$') IS TRUE)
);
CREATE TABLE correlation.pending_original (
 discovery_id bigint PRIMARY KEY REFERENCES correlation.original_candidate,
 next_attempt_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 attempts bigint NOT NULL DEFAULT 0 CHECK(attempts>=0),
 last_outcome text NOT NULL DEFAULT 'discovered'
  CHECK(last_outcome IN ('discovered','awaiting_retirement','unavailable','retryable_error','conflict')),
 last_error text CHECK(octet_length(last_error)<=4096)
);
CREATE INDEX correlation_pending_due ON correlation.pending_original(next_attempt_at,discovery_id);

-- One bounded page, one transaction. Cursor advances only after all
-- candidates and pending rows have been staged. No per-original commits.
CREATE FUNCTION correlation.stage_page(p_catalog uuid,p_expected bigint,p_head bigint,p_anchor jsonb,p_page jsonb)
RETURNS integer LANGUAGE plpgsql SET search_path=pg_catalog,correlation,pg_temp AS $stage$
DECLARE c correlation.discovery_cursor%ROWTYPE; n integer; lo bigint; hi bigint; distinct_ids bigint;
BEGIN
 SELECT * INTO STRICT c FROM correlation.discovery_cursor WHERE singleton FOR UPDATE;
 IF p_catalog IS NULL OR p_expected IS NULL OR p_head IS NULL OR p_expected<>c.last_id
 OR (c.catalog_id IS NOT NULL AND c.catalog_id<>p_catalog)
 OR p_head<c.last_id OR p_anchor IS DISTINCT FROM c.last_pin THEN
  RAISE EXCEPTION 'correlation source identity, rewind, anchor or cursor conflict';
 END IF;
 IF p_page IS NULL OR jsonb_typeof(p_page)<>'array' OR octet_length(p_page::text)>2097152 THEN RAISE EXCEPTION 'invalid discovery page'; END IF;
 n:=jsonb_array_length(p_page);
 IF n>256 OR n<>least(256::bigint,p_head-c.last_id) THEN RAISE EXCEPTION 'incomplete discovery page'; END IF;
 IF n=0 THEN
  UPDATE correlation.discovery_cursor SET catalog_id=p_catalog WHERE singleton;
  RETURN 0;
 END IF;
 SELECT min((v->>'discovery_id')::bigint),max((v->>'discovery_id')::bigint),count(DISTINCT (v->>'discovery_id')::bigint)
 INTO lo,hi,distinct_ids FROM jsonb_array_elements(p_page) v;
 IF lo IS DISTINCT FROM c.last_id+1 OR hi IS DISTINCT FROM c.last_id+n OR distinct_ids<>n THEN RAISE EXCEPTION 'noncontiguous discovery page'; END IF;
 INSERT INTO correlation.original_candidate(discovery_id,original_key,source_pin)
 SELECT (v->>'discovery_id')::bigint,v->>'original_key',v FROM jsonb_array_elements(p_page) v;
 INSERT INTO correlation.pending_original(discovery_id)
 SELECT (v->>'discovery_id')::bigint FROM jsonb_array_elements(p_page) v;
 UPDATE correlation.discovery_cursor SET catalog_id=p_catalog,last_id=hi,
 last_pin=(SELECT source_pin FROM correlation.original_candidate WHERE discovery_id=hi) WHERE singleton;
 RETURN n;
END;
$stage$;

CREATE VIEW correlation.discovery_status AS
 SELECT catalog_id,last_id,last_pin FROM correlation.discovery_cursor WHERE singleton;
REVOKE ALL ON ALL TABLES IN SCHEMA correlation FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA correlation FROM PUBLIC;
