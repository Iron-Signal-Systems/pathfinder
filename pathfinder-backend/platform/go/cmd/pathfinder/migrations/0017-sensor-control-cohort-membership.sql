-- Unregistered candidate-only membership metadata. One row per explicitly
-- provisioned UTC observation day; no per-record metadata or evidence copies.
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_c1_clone'
 OR to_regclass('pathfinder.sensor_observation_dhcp_v6_option') IS NULL
 OR to_regclass('pathfinder.sensor_retention_floor') IS NULL
 THEN RAISE EXCEPTION 'candidate retention prerequisites required'; END IF;
END
$guard$;

CREATE TABLE pathfinder.sensor_control_cohort (
    cohort_day date NOT NULL PRIMARY KEY,
    members text[] NOT NULL,
    CHECK (isfinite(cohort_day)),
    CHECK (cardinality(members)<=34),
    CHECK (array_position(members,NULL::text) IS NULL)
);
REVOKE ALL ON pathfinder.sensor_control_cohort FROM PUBLIC;
-- Only the separate maintenance role may mutate membership, in the same
-- transaction as DDL. Runtime writer/receiver must not receive that grant.
