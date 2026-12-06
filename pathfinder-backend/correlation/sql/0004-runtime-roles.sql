-- Dedicated target DB only. Administrator precreates LOGIN roles without
-- membership or ownership; schema owner is a separate NOLOGIN role.
-- Database CONNECT/TEMP grants and PUBLIC database revocation are done
-- by the administrator outside this schema migration.
GRANT USAGE ON SCHEMA correlation TO pathfinder_correlation_runtime,pathfinder_correlation_reader;
GRANT SELECT ON correlation.discovery_status TO pathfinder_correlation_runtime;
GRANT EXECUTE ON FUNCTION correlation.stage_page(uuid,bigint,bigint,jsonb,jsonb),
 correlation.finish_pending(bigint) TO pathfinder_correlation_runtime;
GRANT SELECT ON correlation.original_candidate,correlation.pending_original,
 correlation.projected_original,correlation.relationship,correlation.original_contribution,
 correlation.hourly_activity TO pathfinder_correlation_runtime;
GRANT UPDATE(next_attempt_at,attempts,last_outcome,last_error)
 ON correlation.pending_original TO pathfinder_correlation_runtime;
GRANT INSERT ON correlation.projected_original,correlation.relationship,
 correlation.original_contribution,correlation.hourly_activity TO pathfinder_correlation_runtime;
GRANT UPDATE(observation_count,first_ns,last_ns) ON correlation.hourly_activity TO pathfinder_correlation_runtime;
GRANT USAGE ON SEQUENCE correlation.relationship_relationship_id_seq TO pathfinder_correlation_runtime;
GRANT SELECT ON correlation.relationship_activity,correlation.projection_coverage TO pathfinder_correlation_reader;
-- No direct candidate/cursor mutation, pending deletion, evidence update
-- or delete, TRUNCATE, schema creation, or raw SoR privilege.
