-- Apply as catalog owner after administrator creates dedicated LOGIN
-- pathfinder_archive_correlation_reader (no ownership, no role membership).
-- Grant database CONNECT separately. No raw SoR permissions.
GRANT USAGE ON SCHEMA archive_catalog TO pathfinder_archive_correlation_reader;
GRANT SELECT ON archive_catalog.correlation_feed_status,
 archive_catalog.correlation_discovery TO pathfinder_archive_correlation_reader;
