-- PostgreSQL 18 fixture only. A real typed source observation and DNS child
-- with deliberately distinct null, empty and numeric values.
SET LOCAL timezone='UTC';
INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name)
 VALUES ('00000000-0000-0000-0000-000000000011','retention-test','fixture','Retention fixture');
INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,
 payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 VALUES ('00000000-0000-0000-0000-000000000012','00000000-0000-0000-0000-000000000011',
 'observations','retention-test-001','6',repeat('a',64),123,2,
 '2026-12-06 00:00:00+00','fixture-only','2026-12-06 00:00:00+00','2026-12-06 00:00:01+00');

INSERT INTO pathfinder.sensor_observation(observed_at,observation_id,sensor_id,stream,batch_id,record_ordinal,
 observed_at_ns,timestamp_source,interface_name,source_ip,destination_ip,source_port,destination_port,
 wire_kind,wire_blocks,wire_unknown_text,wire_no_record_text,ethernet_frame_format,
 ethernet_ieee8023_length,ethernet_llc_protocol,ethernet_vlan_id,ethernet_vlan_priority)
 VALUES ('2026-12-06 00:00:00+00','00000000-0000-0000-0000-000000000013',
 '00000000-0000-0000-0000-000000000011','observations','00000000-0000-0000-0000-000000000012',1,
 1796515200000000001,'fixture','eth0','192.0.2.1','192.0.2.2',0,53,
 'dns',0,0,0,'',0,'',0,0);
INSERT INTO pathfinder.sensor_dns_question(observation_at,observation_id,question_ordinal,question_name,question_type)
 VALUES ('2026-12-06 00:00:00+00','00000000-0000-0000-0000-000000000013',0,'retention.invalid','A');
INSERT INTO pathfinder.sensor_dns_record(observation_at,observation_id,section,record_ordinal,name,record_type,record_class,ttl_seconds,value)
 VALUES ('2026-12-06 00:00:00+00','00000000-0000-0000-0000-000000000013','answer',0,'retention.invalid','A','IN',0,'192.0.2.2');
