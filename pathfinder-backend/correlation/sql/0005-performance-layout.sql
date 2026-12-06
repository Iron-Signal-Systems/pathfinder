-- Dedicated correlation projection only; apply as its owner in one transaction.
-- Adopt CORR-RP9's validated layout; no SoR or archive catalog changes.
-- Requires 0001 through 0004 and a stopped correlation runtime.
DROP INDEX correlation.relationship_name_lookup, correlation.relationship_ip_lookup;
ALTER TABLE correlation.relationship
 DROP CONSTRAINT relationship_sensor_id_interface_name_interface_index_vlan__key,
 ADD CONSTRAINT relationship_identity_key UNIQUE(ip,kind,name,sensor_id,interface_name,interface_index,vlan);
CREATE INDEX relationship_name_full_lookup ON correlation.relationship(name,kind,ip,sensor_id,interface_name,interface_index,vlan);
ALTER TABLE correlation.hourly_activity SET (fillfactor=70);
-- Fillfactor is effective for future page allocations; existing pages are
-- not rewritten by this migration. Fresh operational projection preferred.
