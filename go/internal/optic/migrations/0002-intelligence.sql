-- OPTIC 0002: typed observables, attributable assertions and lifecycle lineage.
-- No observation SoR objects or connections are used.
BEGIN;
DO $guard$
BEGIN
    IF current_database() <> 'pathfinder_optic' THEN
        RAISE EXCEPTION 'OPTIC migrations require dedicated pathfinder_optic database';
    END IF;
END
$guard$;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $revision$
BEGIN
    IF (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 1 THEN
        RAISE EXCEPTION 'OPTIC migration 0002 requires revision 1';
    END IF;
END
$revision$;

CREATE SCHEMA optic_lifecycle;
CREATE SCHEMA optic_correlation;
REVOKE ALL ON SCHEMA optic_lifecycle, optic_correlation FROM PUBLIC;

-- Strengthen source-record authority with a composite FK; backfill only
-- existing OPTIC records. Repeated deliveries remain separately attributable.
ALTER TABLE optic_source.retrieval ADD UNIQUE (retrieval_id, artifact_id, collection_id);
ALTER TABLE optic_source.source_record ADD COLUMN collection_id bigint;
UPDATE optic_source.source_record s SET collection_id = r.collection_id
FROM optic_source.retrieval r WHERE r.retrieval_id = s.retrieval_id;
ALTER TABLE optic_source.source_record
    ALTER COLUMN collection_id SET NOT NULL,
    ADD FOREIGN KEY (retrieval_id, artifact_id, collection_id)
        REFERENCES optic_source.retrieval (retrieval_id, artifact_id, collection_id),
    ADD UNIQUE (source_record_id, collection_id);

CREATE TABLE optic_intelligence.endpoint (
    endpoint_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ip_address_id bigint NOT NULL REFERENCES optic_intelligence.ip_address,
    port integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
    -- -1 denotes an unspecified transport, not a fabricated protocol number.
    protocol smallint NOT NULL CHECK (protocol BETWEEN -1 AND 255),
    UNIQUE (ip_address_id, port, protocol)
);

CREATE TABLE optic_intelligence.domain_name (
    domain_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    normalization_profile text NOT NULL CHECK (octet_length(normalization_profile) BETWEEN 1 AND 128),
    canonical_name text COLLATE "C" NOT NULL CHECK (
        octet_length(canonical_name) BETWEEN 1 AND 253
        AND canonical_name ~ '^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$'
        AND canonical_name NOT LIKE '%..%'
    ),
    UNIQUE (normalization_profile, canonical_name)
);
-- Full DNS label/IDNA validation is a normalization responsibility.
CREATE TABLE optic_intelligence.url (
    url_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    normalization_profile text NOT NULL CHECK (octet_length(normalization_profile) BETWEEN 1 AND 128),
    canonical_url text COLLATE "C" NOT NULL CHECK (octet_length(canonical_url) BETWEEN 1 AND 16384),
    canonical_sha256 bytea NOT NULL CHECK (
        octet_length(canonical_sha256) = 32
        AND canonical_sha256 = sha256(convert_to(canonical_url, 'UTF8'))
    ),
    UNIQUE (normalization_profile, canonical_sha256)
);
-- On digest collision the writer must compare the entire value and reject
-- unequal strings; the digest alone never establishes identity.

CREATE TABLE optic_intelligence.file_hash (
    file_hash_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    algorithm text NOT NULL CHECK (algorithm IN ('MD5','SHA1','SHA256','SHA512')),
    digest bytea NOT NULL CHECK (
        octet_length(digest) = CASE algorithm WHEN 'MD5' THEN 16 WHEN 'SHA1' THEN 20
            WHEN 'SHA256' THEN 32 WHEN 'SHA512' THEN 64 END
    ),
    UNIQUE (algorithm, digest)
);
CREATE TABLE optic_intelligence.certificate_fingerprint (
    certificate_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sha256 bytea NOT NULL UNIQUE CHECK (octet_length(sha256) = 32)
);
CREATE TABLE optic_intelligence.vulnerability (
    vulnerability_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    cve_id text COLLATE "C" NOT NULL UNIQUE CHECK (
        octet_length(cve_id) <= 64 AND cve_id ~ '^CVE-[0-9]{4}-[0-9]{4,}$'
    )
);
CREATE TABLE optic_intelligence.autonomous_system (
    asn_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    asn bigint NOT NULL UNIQUE CHECK (asn BETWEEN 0 AND 4294967295)
);
CREATE TABLE optic_intelligence.email_address (
    email_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    normalization_profile text NOT NULL CHECK (octet_length(normalization_profile) BETWEEN 1 AND 128),
    canonical_address text COLLATE "C" NOT NULL CHECK (octet_length(canonical_address) BETWEEN 3 AND 320),
    UNIQUE (normalization_profile, canonical_address)
);

-- Source-scoped assertion identity is not an observable identity. Adapter
-- profiles define stable provider keys; a repeated delivery is not a new claim.
CREATE TABLE optic_intelligence.assertion (
    assertion_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    collection_id bigint NOT NULL REFERENCES optic_source.collection,
    source_assertion_key text NOT NULL CHECK (octet_length(source_assertion_key) BETWEEN 1 AND 512),
    identity_profile text NOT NULL CHECK (octet_length(identity_profile) BETWEEN 1 AND 128),
    UNIQUE (collection_id, identity_profile, source_assertion_key),
    UNIQUE (assertion_id, collection_id)
);

-- First slice supports one typed subject per assertion revision. Compound
-- predicates and multi-subject semantics remain unsupported, not flattened.
CREATE TABLE optic_intelligence.assertion_version (
    assertion_version_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    assertion_id bigint NOT NULL,
    collection_id bigint NOT NULL,
    source_record_id bigint NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    classification text NOT NULL CHECK (octet_length(classification) BETWEEN 1 AND 128),
    mapping_profile text NOT NULL CHECK (octet_length(mapping_profile) BETWEEN 1 AND 128),
    semantic_sha256 bytea NOT NULL CHECK (octet_length(semantic_sha256) = 32),
    source_first_seen_at timestamptz,
    source_last_seen_at timestamptz,
    source_published_at timestamptz,
    valid_from timestamptz,
    valid_until timestamptz,
    validity_basis text NOT NULL CHECK (validity_basis IN ('PROVIDER','LOCAL_POLICY','UNKNOWN')),
    validity_policy_version text,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    ip_address_id bigint REFERENCES optic_intelligence.ip_address,
    network_range_id bigint REFERENCES optic_intelligence.network_range,
    endpoint_id bigint REFERENCES optic_intelligence.endpoint,
    domain_id bigint REFERENCES optic_intelligence.domain_name,
    url_id bigint REFERENCES optic_intelligence.url,
    file_hash_id bigint REFERENCES optic_intelligence.file_hash,
    certificate_id bigint REFERENCES optic_intelligence.certificate_fingerprint,
    vulnerability_id bigint REFERENCES optic_intelligence.vulnerability,
    asn_id bigint REFERENCES optic_intelligence.autonomous_system,
    email_id bigint REFERENCES optic_intelligence.email_address,
    FOREIGN KEY (assertion_id, collection_id)
        REFERENCES optic_intelligence.assertion (assertion_id, collection_id),
    FOREIGN KEY (source_record_id, collection_id)
        REFERENCES optic_source.source_record (source_record_id, collection_id),
    CHECK (num_nonnulls(ip_address_id, network_range_id, endpoint_id,
        domain_id, url_id, file_hash_id, certificate_id, vulnerability_id,
        asn_id, email_id) = 1),
    CHECK (source_first_seen_at IS NULL OR source_last_seen_at IS NULL
        OR source_first_seen_at <= source_last_seen_at),
    CHECK (valid_from IS NULL OR valid_until IS NULL OR valid_from < valid_until),
    CHECK ((validity_basis = 'LOCAL_POLICY' AND validity_policy_version IS NOT NULL
        AND valid_from IS NOT NULL AND valid_until IS NOT NULL)
        OR (validity_basis <> 'LOCAL_POLICY' AND validity_policy_version IS NULL)),
    CHECK (validity_basis <> 'UNKNOWN' OR (valid_from IS NULL AND valid_until IS NULL)),
    CHECK (validity_basis <> 'PROVIDER' OR num_nonnulls(valid_from, valid_until) > 0),
    UNIQUE (assertion_id, revision),
    UNIQUE (assertion_version_id, collection_id)
);
CREATE INDEX assertion_expiry_idx ON optic_intelligence.assertion_version (valid_until)
    WHERE valid_until IS NOT NULL;
-- Partial indexes keep native-family candidate lookups small.
CREATE INDEX assertion_ip_idx ON optic_intelligence.assertion_version (ip_address_id) WHERE ip_address_id IS NOT NULL;
CREATE INDEX assertion_range_idx ON optic_intelligence.assertion_version (network_range_id) WHERE network_range_id IS NOT NULL;
CREATE INDEX assertion_endpoint_idx ON optic_intelligence.assertion_version (endpoint_id) WHERE endpoint_id IS NOT NULL;
CREATE INDEX assertion_domain_idx ON optic_intelligence.assertion_version (domain_id) WHERE domain_id IS NOT NULL;
CREATE INDEX assertion_url_idx ON optic_intelligence.assertion_version (url_id) WHERE url_id IS NOT NULL;
CREATE INDEX assertion_hash_idx ON optic_intelligence.assertion_version (file_hash_id) WHERE file_hash_id IS NOT NULL;
CREATE INDEX assertion_cert_idx ON optic_intelligence.assertion_version (certificate_id) WHERE certificate_id IS NOT NULL;
CREATE INDEX assertion_cve_idx ON optic_intelligence.assertion_version (vulnerability_id) WHERE vulnerability_id IS NOT NULL;
CREATE INDEX assertion_asn_idx ON optic_intelligence.assertion_version (asn_id) WHERE asn_id IS NOT NULL;
CREATE INDEX assertion_email_idx ON optic_intelligence.assertion_version (email_id) WHERE email_id IS NOT NULL;

-- Additional unchanged deliveries may corroborate source lineage, never
-- independent source count. Do not rewrite the original assertion revision.
CREATE TABLE optic_intelligence.assertion_delivery (
    assertion_version_id bigint NOT NULL,
    source_record_id bigint NOT NULL,
    collection_id bigint NOT NULL,
    FOREIGN KEY (assertion_version_id, collection_id)
        REFERENCES optic_intelligence.assertion_version (assertion_version_id, collection_id),
    FOREIGN KEY (source_record_id, collection_id)
        REFERENCES optic_source.source_record (source_record_id, collection_id),
    PRIMARY KEY (assertion_version_id, source_record_id)
);

CREATE TABLE optic_lifecycle.event (
    event_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    assertion_version_id bigint NOT NULL,
    collection_id bigint NOT NULL,
    event_key text NOT NULL CHECK (octet_length(event_key) BETWEEN 1 AND 512),
    event_type text NOT NULL CHECK (event_type IN
        ('ACTIVE','AGING','EXPIRED','WITHDRAWN','REVOKED','SUPERSEDED','DISPUTED','CONFLICTED')),
    effective_at timestamptz,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    policy_version text NOT NULL CHECK (octet_length(policy_version) BETWEEN 1 AND 128),
    reason_code text NOT NULL CHECK (octet_length(reason_code) BETWEEN 1 AND 128),
    source_record_id bigint,
    FOREIGN KEY (assertion_version_id, collection_id)
        REFERENCES optic_intelligence.assertion_version (assertion_version_id, collection_id),
    FOREIGN KEY (source_record_id, collection_id)
        REFERENCES optic_source.source_record (source_record_id, collection_id),
    UNIQUE (assertion_version_id, event_key),
    UNIQUE (event_id, assertion_version_id)
);

-- Durable historical-correlation work. Writers must publish this in the
-- same transaction as an accepted revision/lifecycle change. No sequence
-- allocation order is a committed coverage watermark.
CREATE TABLE optic_correlation.work (
    work_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    assertion_version_id bigint NOT NULL REFERENCES optic_intelligence.assertion_version,
    lifecycle_event_id bigint,
    work_kind text NOT NULL CHECK (work_kind IN ('NEW_VERSION','LIFECYCLE_CHANGE')),
    queued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    completed_at timestamptz,
    FOREIGN KEY (lifecycle_event_id, assertion_version_id)
        REFERENCES optic_lifecycle.event (event_id, assertion_version_id),
    CHECK ((work_kind = 'LIFECYCLE_CHANGE') = (lifecycle_event_id IS NOT NULL)),
    CHECK (completed_at IS NULL OR completed_at >= queued_at),
    UNIQUE NULLS NOT DISTINCT (assertion_version_id, work_kind, lifecycle_event_id)
);
CREATE INDEX correlation_pending_idx ON optic_correlation.work (work_id) WHERE completed_at IS NULL;

INSERT INTO optic_runtime.schema_revision (revision) VALUES (2);
COMMIT;
