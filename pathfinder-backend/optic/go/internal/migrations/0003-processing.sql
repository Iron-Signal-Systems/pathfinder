-- OPTIC 0003: atomic correlation work and bounded processing lineage.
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
    IF (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 2 THEN
        RAISE EXCEPTION 'OPTIC migration 0003 requires revision 2';
    END IF;
END
$revision$;

-- Installation must quiesce OPTIC writers. Lock source tables so backfill
-- and trigger installation have no publication gap.
LOCK TABLE optic_intelligence.assertion_version, optic_lifecycle.event
    IN SHARE ROW EXCLUSIVE MODE;

CREATE FUNCTION optic_correlation.enqueue_assertion_version()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog AS $fn$
BEGIN
    INSERT INTO optic_correlation.work(assertion_version_id, work_kind)
        VALUES (NEW.assertion_version_id, 'NEW_VERSION')
        ON CONFLICT (assertion_version_id, work_kind, lifecycle_event_id) DO NOTHING;
    RETURN NEW;
END
$fn$;

CREATE FUNCTION optic_correlation.enqueue_lifecycle_event()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog AS $fn$
BEGIN
    INSERT INTO optic_correlation.work(assertion_version_id, lifecycle_event_id, work_kind)
        VALUES (NEW.assertion_version_id, NEW.event_id, 'LIFECYCLE_CHANGE')
        ON CONFLICT (assertion_version_id, work_kind, lifecycle_event_id) DO NOTHING;
    RETURN NEW;
END
$fn$;

REVOKE ALL ON FUNCTION optic_correlation.enqueue_assertion_version(),
    optic_correlation.enqueue_lifecycle_event() FROM PUBLIC;

CREATE TRIGGER enqueue_assertion_version AFTER INSERT
    ON optic_intelligence.assertion_version FOR EACH ROW
    EXECUTE FUNCTION optic_correlation.enqueue_assertion_version();
CREATE TRIGGER enqueue_lifecycle_event AFTER INSERT
    ON optic_lifecycle.event FOR EACH ROW
    EXECUTE FUNCTION optic_correlation.enqueue_lifecycle_event();

-- Reconcile earlier development data. Existing completed work stays completed.
INSERT INTO optic_correlation.work(assertion_version_id, work_kind)
    SELECT assertion_version_id, 'NEW_VERSION' FROM optic_intelligence.assertion_version
    ON CONFLICT (assertion_version_id, work_kind, lifecycle_event_id) DO NOTHING;
INSERT INTO optic_correlation.work(assertion_version_id, lifecycle_event_id, work_kind)
    SELECT assertion_version_id, event_id, 'LIFECYCLE_CHANGE' FROM optic_lifecycle.event
    ON CONFLICT (assertion_version_id, work_kind, lifecycle_event_id) DO NOTHING;

ALTER TABLE optic_source.retrieval ADD UNIQUE (retrieval_id, collection_id);

-- Processing job identity is per retrieval and versioned processing contract.
-- A retry creates an attempt, never erases a failed attempt or advances an
-- unrelated source checkpoint. Partial batches are not snapshot acceptance.
CREATE TABLE optic_runtime.processing_job (
    job_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    retrieval_id bigint NOT NULL,
    collection_id bigint NOT NULL,
    process_profile text NOT NULL CHECK (octet_length(process_profile) BETWEEN 1 AND 128),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (retrieval_id, collection_id)
        REFERENCES optic_source.retrieval (retrieval_id, collection_id),
    UNIQUE (retrieval_id, process_profile)
);
CREATE TABLE optic_runtime.processing_attempt (
    attempt_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    job_id bigint NOT NULL REFERENCES optic_runtime.processing_job,
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (attempt_id, job_id)
);
CREATE TABLE optic_runtime.processing_terminal (
    attempt_id bigint PRIMARY KEY REFERENCES optic_runtime.processing_attempt,
    outcome text NOT NULL CHECK (outcome IN ('COMPLETE','FAILED','INTERRUPTED','PARTIAL')),
    reason_code text CHECK (octet_length(reason_code) BETWEEN 1 AND 128),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK ((outcome = 'COMPLETE') = (reason_code IS NULL))
);
-- A receipt records one committed deterministic batch, not a global cursor.
-- The writer must insert the receipt in the same transaction as its
-- semantic changes. Replayed batch keys require identical content digests.
CREATE TABLE optic_runtime.processing_batch (
    job_id bigint NOT NULL REFERENCES optic_runtime.processing_job,
    batch_ordinal bigint NOT NULL CHECK (batch_ordinal >= 0),
    attempt_id bigint NOT NULL,
    batch_sha256 bytea NOT NULL CHECK (octet_length(batch_sha256) = 32),
    record_count integer NOT NULL CHECK (record_count BETWEEN 1 AND 1000000),
    payload_bytes bigint NOT NULL CHECK (payload_bytes BETWEEN 1 AND 1073741824),
    committed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (attempt_id, job_id)
        REFERENCES optic_runtime.processing_attempt (attempt_id, job_id),
    PRIMARY KEY (job_id, batch_ordinal)
);

-- Current job acceptance, contiguous receipt proof, snapshot completeness,
-- withdrawal publication and writer permissions are later contracts. A
-- terminal event alone is NOT authority to withdraw or advance a source cursor.

INSERT INTO optic_runtime.schema_revision (revision) VALUES (3);
COMMIT;
