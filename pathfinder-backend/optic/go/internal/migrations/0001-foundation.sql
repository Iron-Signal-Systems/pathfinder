-- OPTIC migration 0001: independent database foundation only.
-- Apply as the OPTIC database migration owner, never to the observation SoR.
BEGIN;
DO $guard$
BEGIN
    IF current_database() <> 'pathfinder_optic' THEN
        RAISE EXCEPTION 'OPTIC migrations require dedicated pathfinder_optic database';
    END IF;
END
$guard$;
CREATE SCHEMA optic_source;
CREATE SCHEMA optic_intelligence;
CREATE SCHEMA optic_runtime;
REVOKE ALL ON SCHEMA optic_source, optic_intelligence, optic_runtime FROM PUBLIC;

CREATE TABLE optic_source.provider (
    provider_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider_key text NOT NULL UNIQUE CHECK (provider_key ~ '^[a-z][a-z0-9_-]{0,127}$'),
    display_name text NOT NULL CHECK (btrim(display_name) <> ''),
    origin text NOT NULL CHECK (origin IN ('EXTERNAL','LOCAL','ISS','COMMUNITY')),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE TABLE optic_source.collection (
    collection_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider_id bigint NOT NULL REFERENCES optic_source.provider,
    collection_key text NOT NULL CHECK (btrim(collection_key) <> ''),
    adapter_key text NOT NULL CHECK (btrim(adapter_key) <> ''),
    UNIQUE (provider_id, collection_key)
);

-- Rights are versioned per collection; unknown rights never grant permission.
CREATE TABLE optic_source.collection_policy (
    policy_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    collection_id bigint NOT NULL REFERENCES optic_source.collection,
    revision bigint NOT NULL CHECK (revision > 0),
    license_ref text,
    commercial_use text NOT NULL CHECK (commercial_use IN ('ALLOWED','DENIED','UNKNOWN')),
    redistribution text NOT NULL CHECK (redistribution IN ('ALLOWED','DENIED','UNKNOWN')),
    handling text NOT NULL CHECK (btrim(handling) <> ''),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (collection_id, revision),
    UNIQUE (policy_id, collection_id)
);

-- Content identity, not source authority. Access to bytes must remain governed
-- by all applicable retrieval policies; no public artifact endpoint.
CREATE TABLE optic_source.artifact (
    artifact_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sha256 bytea NOT NULL UNIQUE CHECK (octet_length(sha256) = 32),
    original_bytes bigint NOT NULL CHECK (original_bytes >= 0),
    stored_bytes bigint NOT NULL CHECK (stored_bytes > 0),
    compression text NOT NULL CHECK (compression = 'ZSTD'),
    preserved_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE TABLE optic_source.retrieval (
    retrieval_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    collection_id bigint NOT NULL REFERENCES optic_source.collection,
    policy_id bigint NOT NULL,
    started_at timestamptz NOT NULL,
    completed_at timestamptz NOT NULL,
    outcome text NOT NULL CHECK (outcome IN ('ACQUIRED','UNCHANGED','FAILED')),
    artifact_id bigint REFERENCES optic_source.artifact,
    failure_class text,
    CHECK (completed_at >= started_at),
    CHECK ((outcome = 'FAILED' AND failure_class IS NOT NULL)
        OR (outcome <> 'FAILED' AND failure_class IS NULL)),
    CHECK (outcome <> 'ACQUIRED' OR artifact_id IS NOT NULL),
    FOREIGN KEY (policy_id, collection_id)
        REFERENCES optic_source.collection_policy (policy_id, collection_id),
    UNIQUE (retrieval_id, artifact_id)
);
CREATE INDEX retrieval_collection_time_idx ON optic_source.retrieval
    (collection_id, completed_at DESC);

-- Record identity is scoped to a retrieval, original artifact and locator.
-- Later processing must distinguish replay from independent corroboration.
CREATE TABLE optic_source.source_record (
    source_record_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    retrieval_id bigint NOT NULL,
    artifact_id bigint NOT NULL,
    record_locator text NOT NULL CHECK (btrim(record_locator) <> ''),
    parser_profile text NOT NULL CHECK (btrim(parser_profile) <> ''),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (retrieval_id, artifact_id)
        REFERENCES optic_source.retrieval (retrieval_id, artifact_id),
    UNIQUE (retrieval_id, record_locator, parser_profile)
);

-- First native observable families. An observable is neutral; assertions,
-- indicators, endpoint and other families arrive in later migrations.
CREATE TABLE optic_intelligence.ip_address (
    ip_address_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    normalization_profile text NOT NULL CHECK (btrim(normalization_profile) <> ''),
    address inet NOT NULL CHECK (
        (family(address) = 4 AND masklen(address) = 32)
        OR (family(address) = 6 AND masklen(address) = 128)
    ),
    UNIQUE (normalization_profile, address)
);
CREATE TABLE optic_intelligence.network_range (
    network_range_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    normalization_profile text NOT NULL CHECK (btrim(normalization_profile) <> ''),
    network cidr NOT NULL,
    UNIQUE (normalization_profile, network)
);
CREATE INDEX network_range_containment_idx ON optic_intelligence.network_range
    USING gist (network inet_ops);

CREATE TABLE optic_runtime.schema_revision (
    revision integer PRIMARY KEY CHECK (revision > 0),
    applied_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
INSERT INTO optic_runtime.schema_revision (revision) VALUES (1);
COMMIT;
