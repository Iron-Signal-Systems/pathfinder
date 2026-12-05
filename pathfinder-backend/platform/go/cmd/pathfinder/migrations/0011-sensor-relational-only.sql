-- Fresh development clone only. Apply after 0008-0010 on empty sensor tables.
-- Deliberately not registered in the automatic migration list until the
-- native writer and independent verifier support the new catalog.
DO $$
BEGIN
 IF current_database() <> 'pathfinder_c1_clone' THEN
    RAISE EXCEPTION 'relational sensor development clone required';
 END IF;
 IF EXISTS (SELECT 1 FROM pathfinder.sensor_batch)
 OR EXISTS (SELECT 1 FROM pathfinder.sensor_observation)
 OR EXISTS (SELECT 1 FROM pathfinder.sensor_conntrack_event)
 OR EXISTS (SELECT 1 FROM pathfinder.sensor_identity_snapshot)
 OR EXISTS (SELECT 1 FROM pathfinder.sensor_health) THEN
    RAISE EXCEPTION 'fresh empty sensor SoR required; no conversion of legacy evidence';
 END IF;
END $$;

-- Preserve existing identities, daily partitions, foreign keys, common typed
-- columns and COPY ordering. Add only source facts formerly hidden in JSONB.
ALTER TABLE pathfinder.sensor_observation
 DROP COLUMN raw_record,
 ADD COLUMN wire_kind text NOT NULL,
 ADD COLUMN wire_blocks integer NOT NULL CHECK (wire_blocks BETWEEN 0 AND 511),
 ADD COLUMN wire_unknown_text bigint NOT NULL CHECK (wire_unknown_text BETWEEN 0 AND 134217727),
 ADD COLUMN wire_no_record_text bigint NOT NULL CHECK (wire_no_record_text BETWEEN 0 AND 134217727),
 ADD CHECK ((wire_unknown_text & wire_no_record_text) = 0),
 ADD COLUMN ethernet_frame_format text NOT NULL,
 ADD COLUMN ethernet_ieee8023_length integer NOT NULL,
 ADD COLUMN ethernet_llc_protocol text NOT NULL,
 ADD COLUMN ethernet_vlan_id integer NOT NULL,
 ADD COLUMN ethernet_vlan_priority integer NOT NULL,
 ADD COLUMN ip_dscp integer,
 ADD COLUMN ip_ecn integer,
 ADD COLUMN ip_fragmented boolean,
 ADD COLUMN ip_hop_limit integer,
 ADD COLUMN ip_length bigint,
 ADD COLUMN tcp_flags text[],
 ADD COLUMN icmp_type integer,
 ADD COLUMN icmp_code integer,
 ADD COLUMN residual_source_port integer,
 ADD COLUMN residual_destination_port integer,
 ADD COLUMN residual_tcp_flags text[],
 ADD COLUMN residual_icmp_type integer,
 ADD COLUMN residual_icmp_code integer,
 ADD COLUMN arp_sender_ip inet,
 ADD COLUMN arp_sender_mac macaddr,
 ADD COLUMN arp_target_ip inet,
 ADD COLUMN arp_target_mac macaddr,
 ADD COLUMN dns_authoritative boolean,
 ADD COLUMN dns_recursion_available boolean,
 ADD COLUMN dns_recursion_desired boolean,
 ADD COLUMN dns_truncated boolean,
 ADD COLUMN dns_response_code text,
 ADD COLUMN dns_transaction_id text,
 ADD COLUMN dns_response_addresses text[],
 ADD COLUMN dns_response_names text[],
 ADD COLUMN dns_collection_null_mask integer,
 ADD COLUMN dns_edns_present boolean,
 ADD COLUMN dns_edns_dnssec_ok boolean,
 ADD COLUMN dns_edns_extended_rcode integer,
 ADD COLUMN dns_edns_option_count integer,
 ADD COLUMN dns_edns_udp_size integer,
 ADD COLUMN dns_edns_version integer,
 ADD COLUMN enrichment_collection_null_mask integer;
ALTER TABLE pathfinder.sensor_dns_record DROP COLUMN raw_record;

CREATE TABLE pathfinder.sensor_enrichment_name (
 observation_at timestamptz NOT NULL,
 observation_id uuid NOT NULL,
 name_side integer NOT NULL CHECK (name_side IN (1,2)),
 name_ordinal integer NOT NULL CHECK (name_ordinal >= 0),
 name_observed_at timestamptz NOT NULL,
 name_observed_nanosecond integer NOT NULL CHECK (name_observed_nanosecond BETWEEN 0 AND 999999999),
 name_source text NOT NULL,
 name_value text NOT NULL,
 PRIMARY KEY (observation_at,observation_id,name_side,name_ordinal),
 FOREIGN KEY (observation_at,observation_id) REFERENCES pathfinder.sensor_observation
);

ALTER TABLE pathfinder.sensor_conntrack_event
 DROP COLUMN raw_record,
 ADD COLUMN unreplied boolean NOT NULL,
 ADD COLUMN original_protocol_number integer NOT NULL,
 ADD COLUMN original_icmp_id integer NOT NULL,
 ADD COLUMN original_icmp_type integer NOT NULL,
 ADD COLUMN original_icmp_code integer NOT NULL,
 ADD COLUMN reply_protocol_number integer NOT NULL,
 ADD COLUMN reply_icmp_id integer NOT NULL,
 ADD COLUMN reply_icmp_type integer NOT NULL,
 ADD COLUMN reply_icmp_code integer NOT NULL,
 ADD COLUMN source_text_state bigint NOT NULL,
 ALTER COLUMN original_packets TYPE numeric(20,0),
 ALTER COLUMN original_bytes TYPE numeric(20,0),
 ALTER COLUMN reply_packets TYPE numeric(20,0),
 ALTER COLUMN reply_bytes TYPE numeric(20,0);

ALTER TABLE pathfinder.sensor_identity_snapshot
 DROP COLUMN raw_record,
 ADD COLUMN endpoints_null boolean NOT NULL;
ALTER TABLE pathfinder.sensor_identity_endpoint
 DROP COLUMN raw_endpoint,
 ADD COLUMN source_text_state integer NOT NULL,
 ADD COLUMN lease_expires_nanosecond integer;

ALTER TABLE pathfinder.sensor_health
 DROP COLUMN raw_record,
 ADD COLUMN capture_started_nanosecond integer NOT NULL,
 ADD COLUMN capture_queue_capacity integer NOT NULL,
 ADD COLUMN capture_queue_high_water integer NOT NULL,
 ADD COLUMN capture_interfaces_null boolean NOT NULL,
 ADD COLUMN conntrack_started_at timestamptz NOT NULL,
 ADD COLUMN conntrack_started_nanosecond integer NOT NULL,
 ADD COLUMN conntrack_datagrams_truncated numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_destroy_events numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_events_written numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_messages_ignored numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_new_events numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_parse_rejected numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_receive_errors numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_update_events numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_write_failures numeric(20,0) NOT NULL,
 ADD COLUMN conntrack_socket_buffer_bytes integer NOT NULL,
 ADD COLUMN conntrack_socket_buffer_mode text NOT NULL,
 ADD COLUMN conntrack_socket_buffer_requested integer NOT NULL,
 ADD COLUMN identity_enabled boolean NOT NULL,
 ADD COLUMN identity_interval_seconds bigint NOT NULL,
 ADD COLUMN identity_last_snapshot_at text NOT NULL,
 ADD COLUMN identity_read_failures numeric(20,0) NOT NULL,
 ADD COLUMN identity_snapshots_written numeric(20,0) NOT NULL,
 ADD COLUMN identity_write_failures numeric(20,0) NOT NULL,
 ADD COLUMN storage_enabled boolean NOT NULL,
 ADD COLUMN lifecycle_present boolean NOT NULL,
 ALTER COLUMN observations_written TYPE numeric(20,0),
 ALTER COLUMN observations_discarded TYPE numeric(20,0),
 ALTER COLUMN capture_write_failures TYPE numeric(20,0),
 ALTER COLUMN conntrack_events_received TYPE numeric(20,0),
 ALTER COLUMN conntrack_receive_overruns TYPE numeric(20,0);
CREATE TABLE pathfinder.sensor_health_interface (
 health_id uuid NOT NULL REFERENCES pathfinder.sensor_health,
 interface_ordinal integer NOT NULL CHECK (interface_ordinal >= 0),
 interface_name text NOT NULL,
 decode_rejected numeric(20,0) NOT NULL,
 kernel_drops numeric(20,0) NOT NULL,
 kernel_packets numeric(20,0) NOT NULL,
 kernel_statistics_status text NOT NULL,
 kernel_timestamped_frames numeric(20,0) NOT NULL,
 observations_decoded numeric(20,0) NOT NULL,
 observations_queued numeric(20,0) NOT NULL,
 socket_receive_buffer_bytes integer NOT NULL,
 socket_receive_buffer_mode text NOT NULL,
 socket_receive_buffer_requested integer NOT NULL,
 timestamp_control_failures numeric(20,0) NOT NULL,
 timestamp_mode text NOT NULL,
 userspace_frames numeric(20,0) NOT NULL,
 userspace_timestamp_fallback_frames numeric(20,0) NOT NULL,
 PRIMARY KEY (health_id,interface_ordinal)
);
CREATE TABLE pathfinder.sensor_health_storage (
 health_id uuid NOT NULL REFERENCES pathfinder.sensor_health,
 storage_kind integer NOT NULL CHECK (storage_kind BETWEEN 1 AND 3),
 active_bytes numeric(20,0) NOT NULL,
 completed_bytes numeric(20,0) NOT NULL,
 completed_segments integer NOT NULL,
 compressed_segments integer NOT NULL,
 compression_active integer NOT NULL,
 compression_backlog integer NOT NULL,
 compression_completed numeric(20,0) NOT NULL,
 compression_failures numeric(20,0) NOT NULL,
 compression_mode text NOT NULL,
 raw_completed_segments integer NOT NULL,
 retention_deletes numeric(20,0) NOT NULL,
 PRIMARY KEY (health_id,storage_kind)
);
CREATE TABLE pathfinder.sensor_health_lifecycle (
 health_id uuid NOT NULL REFERENCES pathfinder.sensor_health,
 lifecycle_ordinal integer NOT NULL CHECK (lifecycle_ordinal >= 0),
 stream text NOT NULL,
 state text NOT NULL,
 since_at timestamptz NOT NULL,
 since_nanosecond integer NOT NULL,
 pressure_retries numeric(20,0) NOT NULL,
 pressure_expired numeric(20,0) NOT NULL,
 PRIMARY KEY (health_id,lifecycle_ordinal)
);

-- Existing writer/verifier grants are applied by the disposable deployment
-- to these new children; B receives SELECT only. Do not grant to PUBLIC.
