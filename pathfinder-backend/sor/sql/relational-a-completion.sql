-- Candidate only; no live permissions, notifications or retention authority.
CREATE TABLE pathfinder_a_stage.batch_completion (
 batch_id uuid PRIMARY KEY REFERENCES pathfinder.sensor_batch(batch_id) ON DELETE RESTRICT,
 receipt_proof text NOT NULL CHECK(receipt_proof ~ '^[0-9a-f]{64}$'),
 source_records bigint NOT NULL CHECK(source_records>0),
 committed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON pathfinder_a_stage.batch_completion FROM PUBLIC;
