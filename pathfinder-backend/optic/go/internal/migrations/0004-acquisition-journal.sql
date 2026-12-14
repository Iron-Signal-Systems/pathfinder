-- OPTIC 0004: durable acquisition identity and terminal registration.
-- Writer transactions and recovery must follow the journal contract; the
-- schema alone does not implement a runtime journal.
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
    IF (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 3 THEN
        RAISE EXCEPTION 'OPTIC migration 0004 requires revision 3';
    END IF;
END
$revision$;

CREATE TABLE optic_runtime.acquisition_attempt (
    attempt_id bytea PRIMARY KEY CHECK (octet_length(attempt_id) = 16),
    collection_id bigint NOT NULL REFERENCES optic_source.collection,
    policy_id bigint NOT NULL,
    started_at timestamptz NOT NULL,
    -- The exact approved execution configuration is versioned by digest;
    -- configuration and policy provenance must be retained by the writer.
    config_sha256 bytea NOT NULL CHECK (octet_length(config_sha256) = 32),
    schedule_seconds integer NOT NULL CHECK (schedule_seconds BETWEEN 60 AND 2592000),
    retry_seconds integer NOT NULL CHECK (retry_seconds BETWEEN 1 AND schedule_seconds),
    FOREIGN KEY (policy_id, collection_id)
        REFERENCES optic_source.collection_policy (policy_id, collection_id),
    UNIQUE (attempt_id, collection_id),
    UNIQUE (attempt_id, collection_id, policy_id)
);
ALTER TABLE optic_source.retrieval ADD UNIQUE (retrieval_id, collection_id, policy_id);
ALTER TABLE optic_runtime.processing_job ADD UNIQUE (job_id, retrieval_id);

CREATE TABLE optic_runtime.acquisition_terminal (
    attempt_id bytea PRIMARY KEY,
    collection_id bigint NOT NULL,
    policy_id bigint NOT NULL,
    retrieval_id bigint NOT NULL UNIQUE,
    job_id bigint,
    outcome text NOT NULL CHECK (outcome IN ('REGISTERED','FAILED')),
    next_due_at timestamptz NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (attempt_id, collection_id, policy_id)
        REFERENCES optic_runtime.acquisition_attempt (attempt_id, collection_id, policy_id),
    FOREIGN KEY (retrieval_id, collection_id, policy_id)
        REFERENCES optic_source.retrieval (retrieval_id, collection_id, policy_id),
    FOREIGN KEY (job_id, retrieval_id)
        REFERENCES optic_runtime.processing_job (job_id, retrieval_id),
    CHECK ((outcome = 'REGISTERED') = (job_id IS NOT NULL)),
    UNIQUE (attempt_id, collection_id)
);

-- One slot per collection. Begin locks the slot, proves due/approval and
-- inserts an attempt before releasing the lock. Finish locks the same slot,
-- verifies its active ID, registers retrieval/artifact/job/terminal and
-- advances the due time in one transaction. Unresolved slots block only
-- their own collection. Restart must reconcile them before clearing.
CREATE TABLE optic_runtime.acquisition_schedule (
    collection_id bigint PRIMARY KEY REFERENCES optic_source.collection,
    next_due_at timestamptz NOT NULL,
    active_attempt_id bytea,
    last_terminal_id bytea,
    FOREIGN KEY (active_attempt_id, collection_id)
        REFERENCES optic_runtime.acquisition_attempt (attempt_id, collection_id),
    FOREIGN KEY (last_terminal_id, collection_id)
        REFERENCES optic_runtime.acquisition_terminal (attempt_id, collection_id),
    CHECK (active_attempt_id IS NULL OR active_attempt_id IS DISTINCT FROM last_terminal_id)
);
CREATE INDEX acquisition_due_idx ON optic_runtime.acquisition_schedule (next_due_at)
    WHERE active_attempt_id IS NULL;

-- Failure must be classified by the journal; it cannot imply withdrawal.
-- Before exposing REGISTERED, prove the exact artifact metadata, successful
-- retrieval, matching processing job and terminal receipt. Enforce privileges
-- and cross-row outcome/timing checks in the journal transaction.
INSERT INTO optic_runtime.schema_revision (revision) VALUES (4);
COMMIT;
