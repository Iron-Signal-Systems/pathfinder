-- Disposable PostgreSQL 18 fixture, following observation cutover and expiry.
SET LOCAL timezone='UTC';
INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,
 payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
VALUES
 ('00000000-0000-0000-0000-000000000031','00000000-0000-0000-0000-000000000011','identity','retention-identity-001','1',repeat('b',64),100,2,'2026-12-07','fixture-only','2026-12-06','2026-12-07'),
 ('00000000-0000-0000-0000-000000000032','00000000-0000-0000-0000-000000000011','health','retention-health-001','2',repeat('c',64),100,2,'2026-12-07','fixture-only','2026-12-06','2026-12-07');

INSERT INTO pathfinder.sensor_identity_snapshot(snapshot_id,sensor_id,stream,batch_id,record_ordinal,observed_at,observed_at_ns,expected_interval_seconds,identity_source,identity_source_path,endpoints_null)
SELECT ('00000000-0000-0000-0000-00000000004'||n)::uuid,'00000000-0000-0000-0000-000000000011','identity','00000000-0000-0000-0000-000000000031',n,
 '2026-12-06'::timestamptz+(n-1)*interval '1 day',1796515200000000000+(n-1)*86400000000000,60,'fixture','fixture-only',false
FROM generate_series(1,2) n;
INSERT INTO pathfinder.sensor_identity_endpoint(snapshot_id,endpoint_ordinal,ip,hostname,source_text_state)
SELECT snapshot_id,0,'192.0.2.1','fixture.invalid',0 FROM pathfinder.sensor_identity_snapshot;

INSERT INTO pathfinder.sensor_health(health_id,sensor_id,stream,batch_id,record_ordinal,observed_at,observed_at_ns,capture_started_at,expected_interval_seconds,final,observations_written,observations_discarded,capture_write_failures,conntrack_enabled,conntrack_events_received,conntrack_receive_overruns,
 capture_started_nanosecond,capture_queue_capacity,capture_queue_high_water,capture_interfaces_null,conntrack_started_at,conntrack_started_nanosecond,conntrack_datagrams_truncated,conntrack_destroy_events,conntrack_events_written,conntrack_messages_ignored,conntrack_new_events,conntrack_parse_rejected,conntrack_receive_errors,conntrack_update_events,conntrack_write_failures,conntrack_socket_buffer_bytes,conntrack_socket_buffer_mode,conntrack_socket_buffer_requested,identity_enabled,identity_interval_seconds,identity_last_snapshot_at,identity_read_failures,identity_snapshots_written,identity_write_failures,storage_enabled,lifecycle_present)
SELECT ('00000000-0000-0000-0000-00000000005'||n)::uuid,'00000000-0000-0000-0000-000000000011','health','00000000-0000-0000-0000-000000000032',n,
 '2026-12-06'::timestamptz+(n-1)*interval '1 day',1796515200000000000+(n-1)*86400000000000,'2026-12-06',60,false,1,0,0,false,0,0,
 0,1,0,false,'2026-12-06',0,0,0,0,0,0,0,0,0,0,0,'fixture',0,false,60,'',0,0,0,false,true
FROM generate_series(1,2) n;

INSERT INTO pathfinder.sensor_health_interface(health_id,interface_ordinal,interface_name,decode_rejected,kernel_drops,kernel_packets,kernel_statistics_status,kernel_timestamped_frames,observations_decoded,observations_queued,socket_receive_buffer_bytes,socket_receive_buffer_mode,socket_receive_buffer_requested,timestamp_control_failures,timestamp_mode,userspace_frames,userspace_timestamp_fallback_frames)
SELECT health_id,0,'eth0',0,0,0,'fixture',0,0,0,0,'fixture',0,0,'fixture',0,0 FROM pathfinder.sensor_health;
INSERT INTO pathfinder.sensor_health_storage(health_id,storage_kind,active_bytes,completed_bytes,completed_segments,compressed_segments,compression_active,compression_backlog,compression_completed,compression_failures,compression_mode,raw_completed_segments,retention_deletes)
SELECT health_id,1,0,0,0,0,0,0,0,0,'fixture',0,0 FROM pathfinder.sensor_health;
INSERT INTO pathfinder.sensor_health_lifecycle(health_id,lifecycle_ordinal,stream,state,since_at,since_nanosecond,pressure_retries,pressure_expired)
SELECT health_id,0,'observations','running','2026-12-06',0,0,0 FROM pathfinder.sensor_health;
