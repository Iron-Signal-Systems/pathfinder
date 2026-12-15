-- Disposable CI only. Recreate the already-installed V7 admission constraint
-- without the unrelated sparse control migration; production must use V7.
CREATE ROLE pf_wireless_test_a NOLOGIN;
CREATE ROLE pf_wireless_test_b NOLOGIN;
GRANT USAGE ON SCHEMA pathfinder TO pf_wireless_test_a,pf_wireless_test_b;
GRANT SELECT,INSERT ON pathfinder.sensor_segment,pathfinder.sensor_batch,pathfinder.sensor_batch_index_completion TO pf_wireless_test_a;
GRANT SELECT ON pathfinder.sensor,pathfinder.sensor_segment,pathfinder.sensor_batch,pathfinder.sensor_batch_index_completion TO pf_wireless_test_b;
GRANT SELECT ON pathfinder.sensor TO pf_wireless_test_a;
ALTER TABLE pathfinder.sensor_batch RENAME CONSTRAINT sensor_batch_wire_schema_v6_check TO sensor_batch_wire_schema_v7_check;
