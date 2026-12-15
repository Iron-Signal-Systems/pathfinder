-- OPTIC 0008: durable PRIVATE processing staging. No accepted assertions,
-- lifecycle events, processing_batch receipts or correlation work are written.
BEGIN;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' THEN RAISE EXCEPTION 'requires dedicated OPTIC database'; END IF;
END
$guard$;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $revision$
BEGIN
 IF (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 7 THEN RAISE EXCEPTION 'requires OPTIC revision 7'; END IF;
END
$revision$;

CREATE TABLE optic_runtime.processing_stage_batch (
 job_id bigint NOT NULL REFERENCES optic_runtime.processing_job,
 batch_ordinal bigint NOT NULL CHECK(batch_ordinal>=0),
 payload bytea NOT NULL CHECK(octet_length(payload) BETWEEN 1 AND 67108864),
 batch_sha256 bytea NOT NULL CHECK(octet_length(batch_sha256)=32 AND batch_sha256=sha256(payload)),
 record_count integer NOT NULL CHECK(record_count BETWEEN 1 AND 1000000),
 claim_count integer NOT NULL CHECK(claim_count BETWEEN 0 AND record_count),
 raw_bytes bigint NOT NULL CHECK(raw_bytes>0),
 end_line bigint NOT NULL CHECK(end_line BETWEEN record_count AND 100000000),
 end_offset bigint NOT NULL CHECK(end_offset BETWEEN raw_bytes AND 1073741824),
 total_claims bigint NOT NULL CHECK(total_claims BETWEEN claim_count AND end_line),
 staged_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(job_id,batch_ordinal)
);
CREATE TABLE optic_runtime.processing_stage_seal (
 job_id bigint PRIMARY KEY REFERENCES optic_runtime.processing_job,
 batch_count bigint NOT NULL CHECK(batch_count>=0),
 record_count bigint NOT NULL CHECK(record_count BETWEEN 0 AND 100000000),
 claim_count bigint NOT NULL CHECK(claim_count BETWEEN 0 AND record_count),
 original_bytes bigint NOT NULL CHECK(original_bytes BETWEEN 0 AND 1073741824),
 stream_sha256 bytea NOT NULL CHECK(octet_length(stream_sha256)=32),
 sealed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(batch_count<=record_count),
 CHECK((record_count=0)=(batch_count=0)),
 CHECK((record_count=0)=(original_bytes=0))
);
-- Internal helper: reconstruct the exact Go job identity from authoritative
-- retrieval lineage; never trust a caller-supplied artifact or collection ID.
CREATE FUNCTION optic_runtime.stage_job_identity(p_job bigint)
RETURNS jsonb LANGUAGE sql STABLE SET search_path=pg_catalog AS $fn$
 SELECT jsonb_build_object('JobID',j.job_id,'RetrievalID',r.retrieval_id,
 'CollectionID',j.collection_id,'ArtifactID',a.artifact_id,
 'ArtifactSHA256',(SELECT jsonb_agg(get_byte(a.sha256,i) ORDER BY i) FROM generate_series(0,31) i),
 'OriginalBytes',a.original_bytes,'ParserProfile',j.process_profile)
 FROM optic_runtime.processing_job j
 JOIN optic_source.retrieval r ON r.retrieval_id=j.retrieval_id AND r.collection_id=j.collection_id
 JOIN optic_source.artifact a ON a.artifact_id=r.artifact_id
 WHERE j.job_id=p_job AND r.outcome IN ('ACQUIRED','UNCHANGED');
$fn$;

CREATE FUNCTION optic_runtime.stage_processing_batch(p_job bigint,p_ordinal bigint,p_payload bytea,p_digest bytea)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE
 v_job jsonb; v_body jsonb;
 v_existing optic_runtime.processing_stage_batch%ROWTYPE;
 v_last optic_runtime.processing_stage_batch%ROWTYPE;
 v_line bigint:=0; v_offset bigint:=0; v_claims bigint:=0;
 v_expected bigint:=0; v_n integer; v_c integer; v_bytes bigint; v_bad bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_job IS NULL OR p_job<1 OR p_ordinal IS NULL OR p_ordinal<0
 OR p_payload IS NULL OR octet_length(p_payload) NOT BETWEEN 1 AND 67108864
 OR p_digest IS NULL OR octet_length(p_digest)<>32 OR sha256(p_payload)<>p_digest THEN
  RAISE EXCEPTION 'invalid staging batch envelope';
 END IF;
 PERFORM 1 FROM optic_runtime.processing_job WHERE job_id=p_job FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown processing job'; END IF;
 SELECT * INTO v_existing FROM optic_runtime.processing_stage_batch WHERE job_id=p_job AND batch_ordinal=p_ordinal;
 IF FOUND THEN
  IF v_existing.batch_sha256 IS DISTINCT FROM p_digest OR v_existing.payload IS DISTINCT FROM p_payload THEN RAISE EXCEPTION 'staging replay conflict'; END IF;
  RETURN true;
 END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.processing_stage_seal WHERE job_id=p_job) THEN RAISE EXCEPTION 'sealed stage is immutable'; END IF;
 v_job:=optic_runtime.stage_job_identity(p_job);
 IF v_job IS NULL THEN RAISE EXCEPTION 'job has no attributable artifact'; END IF;
 v_body:=convert_from(p_payload,'UTF8')::jsonb;
 IF jsonb_typeof(v_body) IS DISTINCT FROM 'object' OR v_body->'Job' IS DISTINCT FROM v_job
 OR v_body->'Ordinal' IS DISTINCT FROM to_jsonb(p_ordinal)
 OR jsonb_typeof(v_body->'Records') IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'staging job identity mismatch'; END IF;
 v_n:=jsonb_array_length(v_body->'Records');
 IF v_n NOT BETWEEN 1 AND 1000000 THEN RAISE EXCEPTION 'invalid staging record count'; END IF;
 SELECT * INTO v_last FROM optic_runtime.processing_stage_batch WHERE job_id=p_job ORDER BY batch_ordinal DESC LIMIT 1;
 IF FOUND THEN
  v_expected:=v_last.batch_ordinal+1;v_line:=v_last.end_line;v_offset:=v_last.end_offset;v_claims:=v_last.total_claims;
 END IF;
 IF p_ordinal<>v_expected THEN RAISE EXCEPTION 'noncontiguous staging ordinal'; END IF;
 -- Validate original record framing and attribution set-wise. The parser,
 -- not the database, proves raw line digests against the original artifact.
 WITH rows AS (
  SELECT e.rec,e.ord,(e.rec->>'Line')::bigint AS line_no,
   (e.rec->>'Offset')::bigint AS byte_offset,(e.rec->>'RawBytes')::bigint AS raw_bytes
  FROM jsonb_array_elements(v_body->'Records') WITH ORDINALITY AS e(rec,ord)
 ), framed AS (
  SELECT *,coalesce(sum(raw_bytes) OVER (ORDER BY ord ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0) AS before_bytes FROM rows
 )
 SELECT count(*) FILTER(WHERE rec->>'Disposition'='CLAIM')::integer,
  coalesce(sum(raw_bytes),0)::bigint,
  count(*) FILTER(WHERE
   jsonb_typeof(rec) IS DISTINCT FROM 'object'
   OR line_no IS DISTINCT FROM v_line+ord
   OR byte_offset IS DISTINCT FROM v_offset+before_bytes
   OR raw_bytes IS NULL OR raw_bytes NOT BETWEEN 1 AND 1048576
   OR CASE WHEN jsonb_typeof(rec->'RawSHA256')='array' THEN
       jsonb_array_length(rec->'RawSHA256')<>32 OR EXISTS(SELECT 1 FROM jsonb_array_elements(rec->'RawSHA256') x WHERE jsonb_typeof(x)<>'number' OR x::text !~ '^[0-9]{1,3}$' OR (x::text)::integer>255)
      ELSE true END
   OR NOT coalesce(
     (rec->>'Disposition'='METADATA' AND rec->'Assertion'='null'::jsonb)
     OR (rec->>'Disposition'='CLAIM' AND jsonb_typeof(rec->'Assertion')='object'
        AND rec#>'{Assertion,Identity,CollectionID}'=v_job->'CollectionID'
        AND rec#>>'{Assertion,Semantic,Profile}'='optic-assertion-v1'),false)
  )
 INTO v_c,v_bytes,v_bad FROM framed;
 IF v_bad<>0 OR v_bytes<=0 OR v_line+v_n>100000000 OR v_offset+v_bytes>(v_job->>'OriginalBytes')::bigint THEN RAISE EXCEPTION 'invalid record framing or attribution'; END IF;
 INSERT INTO optic_runtime.processing_stage_batch(job_id,batch_ordinal,payload,batch_sha256,record_count,claim_count,raw_bytes,end_line,end_offset,total_claims)
 VALUES(p_job,p_ordinal,p_payload,p_digest,v_n,v_c,v_bytes,v_line+v_n,v_offset+v_bytes,v_claims+v_c);
 RETURN true;
END
$fn$;

CREATE FUNCTION optic_runtime.seal_processing_stage(p_job bigint,p_batches bigint,p_records bigint,p_claims bigint,p_metadata bigint,p_bytes bigint,p_digest bytea)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE
 v_job jsonb;v_existing optic_runtime.processing_stage_seal%ROWTYPE;
 v_last optic_runtime.processing_stage_batch%ROWTYPE;
 v_batches bigint:=0;v_records bigint:=0;v_claims bigint:=0;v_bytes bigint:=0;v_digest bytea;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_job IS NULL OR p_job<1 OR p_batches IS NULL OR p_batches<0
 OR p_records IS NULL OR p_records NOT BETWEEN 0 AND 100000000 OR p_claims IS NULL OR p_claims NOT BETWEEN 0 AND p_records
 OR p_metadata IS DISTINCT FROM p_records-p_claims OR p_bytes IS NULL OR p_bytes NOT BETWEEN 0 AND 1073741824
 OR p_digest IS NULL OR octet_length(p_digest)<>32 THEN RAISE EXCEPTION 'invalid stage proof'; END IF;
 PERFORM 1 FROM optic_runtime.processing_job WHERE job_id=p_job FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown processing job'; END IF;
 SELECT * INTO v_existing FROM optic_runtime.processing_stage_seal WHERE job_id=p_job;
 IF FOUND THEN
  IF ROW(v_existing.batch_count,v_existing.record_count,v_existing.claim_count,v_existing.original_bytes,v_existing.stream_sha256)
   IS DISTINCT FROM ROW(p_batches,p_records,p_claims,p_bytes,p_digest) THEN RAISE EXCEPTION 'stage seal replay conflict'; END IF;
  RETURN true;
 END IF;
 v_job:=optic_runtime.stage_job_identity(p_job);
 IF v_job IS NULL THEN RAISE EXCEPTION 'job has no attributable artifact'; END IF;
 SELECT a.sha256 INTO STRICT v_digest FROM optic_source.artifact a WHERE a.artifact_id=(v_job->>'ArtifactID')::bigint;
 SELECT * INTO v_last FROM optic_runtime.processing_stage_batch WHERE job_id=p_job ORDER BY batch_ordinal DESC LIMIT 1;
 IF FOUND THEN v_batches:=v_last.batch_ordinal+1;v_records:=v_last.end_line;v_claims:=v_last.total_claims;v_bytes:=v_last.end_offset; END IF;
 IF ROW(v_batches,v_records,v_claims,v_bytes) IS DISTINCT FROM ROW(p_batches,p_records,p_claims,p_bytes)
 OR p_bytes IS DISTINCT FROM (v_job->>'OriginalBytes')::bigint OR p_digest IS DISTINCT FROM v_digest THEN RAISE EXCEPTION 'incomplete or mismatched stage proof'; END IF;
 INSERT INTO optic_runtime.processing_stage_seal(job_id,batch_count,record_count,claim_count,original_bytes,stream_sha256)
 VALUES(p_job,p_batches,p_records,p_claims,p_bytes,p_digest);
 RETURN true;
END
$fn$;
REVOKE ALL ON TABLE optic_runtime.processing_stage_batch,optic_runtime.processing_stage_seal FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.stage_job_identity(bigint),
 optic_runtime.stage_processing_batch(bigint,bigint,bytea,bytea),
 optic_runtime.seal_processing_stage(bigint,bigint,bigint,bigint,bigint,bigint,bytea) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(8);
COMMIT;
