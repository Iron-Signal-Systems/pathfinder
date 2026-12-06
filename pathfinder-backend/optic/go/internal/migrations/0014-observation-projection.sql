-- 0014: bounded native observation projection intake. No SoR connection.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 13 THEN RAISE EXCEPTION 'requires OPTIC revision 13'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before projection migration'; END IF;
END
$guard$;
-- One explicitly enrolled exporter per authority/scope. Rotation/epoch
-- replacement is not implicitly supported; no key from an envelope is trusted.
CREATE TABLE optic_correlation.projection_binding(
 binding_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 authority text NOT NULL CHECK(authority ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$'),
 scope text NOT NULL CHECK(scope ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$'),
 epoch uuid NOT NULL,
 public_key bytea NOT NULL CHECK(octet_length(public_key)=32),
 enabled boolean NOT NULL DEFAULT false,
 review_ref text NOT NULL CHECK(octet_length(review_ref) BETWEEN 1 AND 512 AND btrim(review_ref)<>''),
 last_sequence bigint NOT NULL DEFAULT 0 CHECK(last_sequence>=0),
 last_sha256 bytea NOT NULL DEFAULT decode(repeat('00',32),'hex') CHECK(octet_length(last_sha256)=32),
 CHECK((last_sequence=0)=(last_sha256=decode(repeat('00',32),'hex'))),
 UNIQUE(authority,scope)
);
CREATE TABLE optic_correlation.projection_batch(
 binding_id bigint NOT NULL REFERENCES optic_correlation.projection_binding,
 batch_id uuid NOT NULL,
 sensor_id uuid NOT NULL,
 payload_sha256 bytea NOT NULL CHECK(octet_length(payload_sha256)=32 AND payload_sha256<>decode(repeat('00',32),'hex')),
 record_count bigint NOT NULL CHECK(record_count>0),
 accepted_ordinal bigint NOT NULL DEFAULT 0 CHECK(accepted_ordinal BETWEEN 0 AND record_count),
 PRIMARY KEY(binding_id,batch_id)
);
CREATE TABLE optic_correlation.projection_receipt(
 binding_id bigint NOT NULL,
 sequence bigint NOT NULL CHECK(sequence>0),
 message_sha256 bytea NOT NULL CHECK(octet_length(message_sha256)=32),
 previous_sha256 bytea NOT NULL CHECK(octet_length(previous_sha256)=32),
 signature bytea NOT NULL CHECK(octet_length(signature)=64),
 key_sha256 bytea NOT NULL CHECK(octet_length(key_sha256)=32),
 batch_id uuid NOT NULL,
 first_ordinal bigint NOT NULL CHECK(first_ordinal>0),
 record_count integer NOT NULL CHECK(record_count BETWEEN 1 AND 4096),
 accepted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(binding_id,sequence),
 UNIQUE(binding_id,sequence,batch_id),
 UNIQUE(binding_id,batch_id,first_ordinal),
 FOREIGN KEY(binding_id,batch_id) REFERENCES optic_correlation.projection_batch,
 CHECK((sequence=1)=(previous_sha256=decode(repeat('00',32),'hex')))
);
CREATE TABLE optic_correlation.projected_observation(
 projection_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 binding_id bigint NOT NULL,
 sequence bigint NOT NULL,
 batch_id uuid NOT NULL,
 observation_id uuid NOT NULL,
 ordinal bigint NOT NULL CHECK(ordinal>0),
 observed_ns bigint NOT NULL CHECK(observed_ns>0),
 interface_name text NOT NULL CHECK(octet_length(interface_name) BETWEEN 1 AND 256),
 vlan integer CHECK(vlan BETWEEN 0 AND 4095),
 protocol text CHECK(octet_length(protocol) BETWEEN 1 AND 64 AND protocol NOT IN ('not_known','no_record')),
 source_ip inet CHECK(masklen(source_ip)=CASE family(source_ip) WHEN 4 THEN 32 ELSE 128 END AND NOT (family(source_ip)=6 AND source_ip <<= '::ffff:0:0/96'::inet)),
 destination_ip inet CHECK(masklen(destination_ip)=CASE family(destination_ip) WHEN 4 THEN 32 ELSE 128 END AND NOT (family(destination_ip)=6 AND destination_ip <<= '::ffff:0:0/96'::inet)),
 source_port integer CHECK(source_port BETWEEN 0 AND 65535),
 destination_port integer CHECK(destination_port BETWEEN 0 AND 65535),
 dns_query text CHECK(octet_length(dns_query) BETWEEN 1 AND 1024 AND dns_query NOT IN ('not_known','no_record')),
 tls_sni text CHECK(octet_length(tls_sni) BETWEEN 1 AND 1024 AND tls_sni NOT IN ('not_known','no_record')),
 UNIQUE(binding_id,observation_id),
 UNIQUE(binding_id,batch_id,ordinal),
 FOREIGN KEY(binding_id,sequence,batch_id) REFERENCES optic_correlation.projection_receipt(binding_id,sequence,batch_id)
);
CREATE INDEX projected_observation_time ON optic_correlation.projected_observation(observed_ns,projection_id);
CREATE INDEX projected_observation_source_ip ON optic_correlation.projected_observation(source_ip) WHERE source_ip IS NOT NULL;
CREATE INDEX projected_observation_destination_ip ON optic_correlation.projected_observation(destination_ip) WHERE destination_ip IS NOT NULL;
-- Read only the enrolled key for an explicitly selected binding.
CREATE FUNCTION optic_runtime.projection_key(p_authority text,p_scope text,p_epoch uuid)
RETURNS bytea LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $fn$
 SELECT public_key FROM optic_correlation.projection_binding WHERE authority=p_authority AND scope=p_scope AND epoch=p_epoch AND enabled;
$fn$;
-- This is a narrow capability for the trusted Go signature verifier.
-- PostgreSQL checks the pinned key, digest, bounds and durable identity;
-- Ed25519 verification is performed in Go before calling this function.
CREATE FUNCTION optic_runtime.accept_verified_projection(p_message bytea,p_signature bytea,p_key bytea)
RETURNS TABLE(sequence bigint,record_count integer,replayed boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $fn$
DECLARE
 w jsonb; binding optic_correlation.projection_binding%ROWTYPE;
 batch optic_correlation.projection_batch%ROWTYPE; prior optic_correlation.projection_receipt%ROWTYPE;
 seq bigint; first_ord bigint; total bigint; n integer; last_ord bigint;
 bid uuid; sid uuid; artifact bytea; previous bytea; digest bytea; affected bigint;
BEGIN
 IF current_database()<>'pathfinder_optic' OR p_message IS NULL OR octet_length(p_message) NOT BETWEEN 1 AND 8388608 OR p_signature IS NULL OR octet_length(p_signature)<>64 OR p_key IS NULL OR octet_length(p_key)<>32 THEN RAISE EXCEPTION 'invalid verified projection envelope'; END IF;
 w:=convert_from(p_message,'UTF8')::jsonb;
 IF jsonb_typeof(w) IS DISTINCT FROM 'object' OR (w->>'Version')::integer IS DISTINCT FROM 1 OR w->>'Profile' IS DISTINCT FROM 'pathfinder-accepted-observation-ip-v1' OR jsonb_typeof(w->'Records') IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'unsupported projection profile'; END IF;
 SELECT * INTO STRICT binding FROM optic_correlation.projection_binding b WHERE b.authority=w->>'Authority' AND b.scope=w->>'Scope' AND b.epoch=(w->>'Epoch')::uuid AND b.enabled AND b.public_key=p_key FOR UPDATE;
 seq:=(w->>'Sequence')::bigint; first_ord:=(w->>'FirstOrdinal')::bigint; total:=(w->>'BatchRecords')::bigint;
 bid:=(w->>'BatchID')::uuid; sid:=(w->>'SensorID')::uuid; artifact:=decode(w->>'PayloadSHA256','hex'); previous:=decode(w->>'PreviousSHA256','hex');
 n:=jsonb_array_length(w->'Records'); digest:=sha256(p_message);
 IF seq IS NULL OR seq<1 OR total IS NULL OR total<1 OR first_ord IS NULL OR first_ord<1 OR first_ord>total OR n NOT BETWEEN 1 AND 4096 OR n-1>total-first_ord OR bid IS NULL OR sid IS NULL OR artifact IS NULL OR octet_length(artifact)<>32 OR artifact=decode(repeat('00',32),'hex') OR previous IS NULL OR octet_length(previous)<>32 THEN RAISE EXCEPTION 'invalid projection window bounds'; END IF;
 last_ord:=first_ord+(n-1);
 IF seq<=binding.last_sequence THEN
  SELECT * INTO STRICT prior FROM optic_correlation.projection_receipt r WHERE r.binding_id=binding.binding_id AND r.sequence=seq;
  IF ROW(prior.message_sha256,prior.signature,prior.key_sha256) IS DISTINCT FROM ROW(digest,p_signature,sha256(p_key)) THEN RAISE EXCEPTION 'conflicting projection replay'; END IF;
  RETURN QUERY SELECT seq,prior.record_count,true;
  RETURN;
 END IF;
 IF binding.last_sequence=9223372036854775807 OR seq<>binding.last_sequence+1 OR previous<>binding.last_sha256 THEN RAISE EXCEPTION 'projection sequence gap or chain conflict'; END IF;
 SELECT * INTO batch FROM optic_correlation.projection_batch b WHERE b.binding_id=binding.binding_id AND b.batch_id=bid;
 IF NOT FOUND THEN
  IF first_ord<>1 THEN RAISE EXCEPTION 'initial projection batch ordinal gap'; END IF;
  INSERT INTO optic_correlation.projection_batch(binding_id,batch_id,sensor_id,payload_sha256,record_count)
  VALUES(binding.binding_id,bid,sid,artifact,total);
 ELSE
  IF ROW(batch.sensor_id,batch.payload_sha256,batch.record_count) IS DISTINCT FROM ROW(sid,artifact,total) OR batch.accepted_ordinal>=batch.record_count OR first_ord<>batch.accepted_ordinal+1 THEN RAISE EXCEPTION 'projection batch identity or ordinal conflict'; END IF;
 END IF;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(w->'Records') WITH ORDINALITY AS e(rec,ord)
  WHERE jsonb_typeof(e.rec) IS DISTINCT FROM 'object' OR (e.rec->>'Ordinal')::bigint IS DISTINCT FROM first_ord+(e.ord-1)) THEN RAISE EXCEPTION 'projection record ordinal gap'; END IF;
 INSERT INTO optic_correlation.projection_receipt(binding_id,sequence,message_sha256,previous_sha256,signature,key_sha256,batch_id,first_ordinal,record_count)
 VALUES(binding.binding_id,seq,digest,previous,p_signature,sha256(p_key),bid,first_ord,n);
 INSERT INTO optic_correlation.projected_observation(binding_id,sequence,batch_id,observation_id,ordinal,observed_ns,interface_name,vlan,protocol,source_ip,destination_ip,source_port,destination_port,dns_query,tls_sni)
 SELECT binding.binding_id,seq,bid,(e.rec->>'ID')::uuid,(e.rec->>'Ordinal')::bigint,(e.rec->>'ObservedNS')::bigint,e.rec->>'Interface',(e.rec->>'VLAN')::integer,e.rec->>'Protocol',(e.rec->>'SourceIP')::inet,(e.rec->>'DestinationIP')::inet,(e.rec->>'SourcePort')::integer,(e.rec->>'DestinationPort')::integer,e.rec->>'DNSQuery',e.rec->>'TLSName'
 FROM jsonb_array_elements(w->'Records') WITH ORDINALITY AS e(rec,ord) ORDER BY e.ord;
 GET DIAGNOSTICS affected=ROW_COUNT;
 IF affected<>n THEN RAISE EXCEPTION 'projection cardinality mismatch'; END IF;
 UPDATE optic_correlation.projection_batch b SET accepted_ordinal=last_ord WHERE b.binding_id=binding.binding_id AND b.batch_id=bid;
 UPDATE optic_correlation.projection_binding b SET last_sequence=seq,last_sha256=digest WHERE b.binding_id=binding.binding_id;
 RETURN QUERY SELECT seq,n,false;
END
$fn$;
REVOKE ALL ON TABLE optic_correlation.projection_binding,optic_correlation.projection_batch,optic_correlation.projection_receipt,optic_correlation.projected_observation FROM PUBLIC;
REVOKE ALL ON FUNCTION optic_runtime.projection_key(text,text,uuid),optic_runtime.accept_verified_projection(bytea,bytea,bytea) FROM PUBLIC;
INSERT INTO optic_runtime.schema_revision(revision) VALUES(14);
COMMIT;
