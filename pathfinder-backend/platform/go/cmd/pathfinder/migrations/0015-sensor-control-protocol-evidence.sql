-- V7 candidate typed protocol extension. Explicit, unregistered clone step.
-- Do not enable sensor_batch schema 7 or change READY admission here.
-- Run in a transaction; no changes to existing base observations.
DO $v7$
BEGIN
 IF current_database() <> 'pathfinder_c1_clone' THEN
  RAISE EXCEPTION 'isolated development clone required';
 END IF;
 IF (SELECT relkind FROM pg_class WHERE oid='pathfinder.sensor_observation'::regclass)<>'p'
 OR NOT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass AND tgname='sensor_batch_retention_admission' AND tgenabled IN ('O','A'))
 OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspname IN ('pathfinder_retention_previous','pathfinder_retention_stage'))
 THEN RAISE EXCEPTION 'observation retention cutover and admission fence required'; END IF;
 IF NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid='pathfinder.sensor_observation'::regclass AND attname='wire_blocks' AND NOT attisdropped)
 OR EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid='pathfinder.sensor_observation'::regclass AND attname='raw_record' AND NOT attisdropped)
 THEN RAISE EXCEPTION 'relational observation base required'; END IF;
END
$v7$;

CREATE TABLE pathfinder.sensor_observation_control (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    frame_state text CHECK (frame_state IN ('truncated','malformed','unsupported')),
    vlan_count integer NOT NULL CHECK (vlan_count BETWEEN 0 AND 8),
    fragment_present boolean NOT NULL,
    protocol_kind text CHECK (protocol_kind IN ('stp','cdp','lldp','dhcp_v4','dhcp_v6','nd','eapol','radius','llmnr','nbns','eigrp','ospf','igmp','lacp')),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation(observed_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_vlan_tag (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    tpid integer NOT NULL CHECK (tpid BETWEEN 0 AND 65535),
    tci integer NOT NULL CHECK (tci BETWEEN 0 AND 65535),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_fragment (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    offset_units integer NOT NULL CHECK (offset_units BETWEEN 0 AND 65535),
    more boolean NOT NULL,
    identification bigint NOT NULL CHECK (identification BETWEEN 0 AND 4294967295),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_stp (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    encapsulation text NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    header_present boolean NOT NULL,
    header_protocol_id integer CHECK (header_protocol_id BETWEEN 0 AND 65535),
    header_version integer CHECK (header_version BETWEEN 0 AND 255),
    header_type integer CHECK (header_type BETWEEN 0 AND 255),
    configuration_present boolean NOT NULL,
    configuration_flags integer CHECK (configuration_flags BETWEEN 0 AND 255),
    configuration_root_priority_system_id integer CHECK (configuration_root_priority_system_id BETWEEN 0 AND 65535),
    configuration_root_mac macaddr,
    configuration_root_path_cost bigint CHECK (configuration_root_path_cost BETWEEN 0 AND 4294967295),
    configuration_bridge_priority_system_id integer CHECK (configuration_bridge_priority_system_id BETWEEN 0 AND 65535),
    configuration_bridge_mac macaddr,
    configuration_port_id integer CHECK (configuration_port_id BETWEEN 0 AND 65535),
    configuration_message_age_256s integer CHECK (configuration_message_age_256s BETWEEN 0 AND 65535),
    configuration_max_age_256s integer CHECK (configuration_max_age_256s BETWEEN 0 AND 65535),
    configuration_hello_time_256s integer CHECK (configuration_hello_time_256s BETWEEN 0 AND 65535),
    configuration_forward_delay_256s integer CHECK (configuration_forward_delay_256s BETWEEN 0 AND 65535),
    version1_length integer CHECK (version1_length BETWEEN 0 AND 255),
    mstp_present boolean NOT NULL,
    mstp_version3_length integer CHECK (mstp_version3_length BETWEEN 0 AND 65535),
    mstp_format_selector integer CHECK (mstp_format_selector BETWEEN 0 AND 255),
    mstp_configuration_name_hex bytea,
    mstp_revision integer CHECK (mstp_revision BETWEEN 0 AND 65535),
    mstp_digest_hex bytea,
    mstp_internal_root_path_cost bigint CHECK (mstp_internal_root_path_cost BETWEEN 0 AND 4294967295),
    mstp_cist_bridge_priority_system_id integer CHECK (mstp_cist_bridge_priority_system_id BETWEEN 0 AND 65535),
    mstp_cist_bridge_mac macaddr,
    mstp_remaining_hops integer CHECK (mstp_remaining_hops BETWEEN 0 AND 255),
    mstp_instances_count integer CHECK (mstp_instances_count >= 0),
    originating_vlan integer CHECK (originating_vlan BETWEEN 0 AND 65535),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_stp_mstp_instances (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    flags integer NOT NULL CHECK (flags BETWEEN 0 AND 255),
    regional_root_priority_system_id integer NOT NULL CHECK (regional_root_priority_system_id BETWEEN 0 AND 65535),
    regional_root_mac macaddr NOT NULL,
    internal_root_path_cost bigint NOT NULL CHECK (internal_root_path_cost BETWEEN 0 AND 4294967295),
    bridge_priority integer NOT NULL CHECK (bridge_priority BETWEEN 0 AND 255),
    port_priority integer NOT NULL CHECK (port_priority BETWEEN 0 AND 255),
    remaining_hops integer NOT NULL CHECK (remaining_hops BETWEEN 0 AND 255),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_stp(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_cdp (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    header_present boolean NOT NULL,
    header_version integer CHECK (header_version BETWEEN 0 AND 255),
    header_ttl_seconds integer CHECK (header_ttl_seconds BETWEEN 0 AND 255),
    header_checksum integer CHECK (header_checksum BETWEEN 0 AND 65535),
    tlvs_count integer CHECK (tlvs_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_cdp_tlvs (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    type integer NOT NULL CHECK (type BETWEEN 0 AND 65535),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 65535),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    text bytea,
    text_hex bytea,
    capabilities bigint CHECK (capabilities BETWEEN 0 AND 4294967295),
    native_vlan integer CHECK (native_vlan BETWEEN 0 AND 65535),
    duplex integer CHECK (duplex BETWEEN 0 AND 255),
    mtu bigint CHECK (mtu BETWEEN 0 AND 4294967295),
    address_count bigint CHECK (address_count BETWEEN 0 AND 4294967295),
    addresses_count integer NOT NULL CHECK (addresses_count >= 0),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_cdp(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_cdp_tlvs_addresses (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    ordinal_2 integer NOT NULL CHECK (ordinal_2 >= 0),
    protocol_type integer NOT NULL CHECK (protocol_type BETWEEN 0 AND 255),
    protocol_hex bytea NOT NULL,
    address_length integer NOT NULL CHECK (address_length BETWEEN 0 AND 65535),
    ip inet,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    PRIMARY KEY (observation_at, observation_id, ordinal_1, ordinal_2),
    FOREIGN KEY (observation_at, observation_id, ordinal_1) REFERENCES pathfinder.sensor_observation_cdp_tlvs(observation_at, observation_id, ordinal_1) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_lldp (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    tlvs_count integer CHECK (tlvs_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_lldp_tlvs (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    type integer NOT NULL CHECK (type BETWEEN 0 AND 255),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 65535),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    identifier_present boolean NOT NULL,
    identifier_subtype integer CHECK (identifier_subtype BETWEEN 0 AND 255),
    identifier_value_hex bytea,
    identifier_mac macaddr,
    identifier_ip inet,
    identifier_text bytea,
    text bytea,
    text_hex bytea,
    ttl_seconds integer CHECK (ttl_seconds BETWEEN 0 AND 65535),
    capabilities_present boolean NOT NULL,
    capabilities_supported integer CHECK (capabilities_supported BETWEEN 0 AND 65535),
    capabilities_enabled integer CHECK (capabilities_enabled BETWEEN 0 AND 65535),
    management_present boolean NOT NULL,
    management_address_family integer CHECK (management_address_family BETWEEN 0 AND 255),
    management_address_hex bytea,
    management_ip inet,
    management_interface_subtype integer CHECK (management_interface_subtype BETWEEN 0 AND 255),
    management_interface_number bigint CHECK (management_interface_number BETWEEN 0 AND 4294967295),
    management_oid_hex bytea,
    organization_present boolean NOT NULL,
    organization_oui bigint CHECK (organization_oui BETWEEN 0 AND 4294967295),
    organization_subtype integer CHECK (organization_subtype BETWEEN 0 AND 255),
    organization_port_vlan integer CHECK (organization_port_vlan BETWEEN 0 AND 65535),
    organization_med_capabilities integer CHECK (organization_med_capabilities BETWEEN 0 AND 65535),
    organization_med_device_class integer CHECK (organization_med_device_class BETWEEN 0 AND 255),
    organization_med_policy_present boolean,
    organization_med_policy_application integer CHECK (organization_med_policy_application BETWEEN 0 AND 255),
    organization_med_policy_unknown boolean,
    organization_med_policy_tagged boolean,
    organization_med_policy_reserved boolean,
    organization_med_policy_vlan integer CHECK (organization_med_policy_vlan BETWEEN 0 AND 65535),
    organization_med_policy_priority integer CHECK (organization_med_policy_priority BETWEEN 0 AND 255),
    organization_med_policy_dscp integer CHECK (organization_med_policy_dscp BETWEEN 0 AND 255),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_lldp(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_dhcp_v4 (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    header_present boolean NOT NULL,
    header_operation integer CHECK (header_operation BETWEEN 0 AND 255),
    header_hardware_type integer CHECK (header_hardware_type BETWEEN 0 AND 255),
    header_hardware_length integer CHECK (header_hardware_length BETWEEN 0 AND 255),
    header_hops integer CHECK (header_hops BETWEEN 0 AND 255),
    header_transaction_id bigint CHECK (header_transaction_id BETWEEN 0 AND 4294967295),
    header_seconds integer CHECK (header_seconds BETWEEN 0 AND 65535),
    header_flags integer CHECK (header_flags BETWEEN 0 AND 65535),
    header_client_ip inet,
    header_your_ip inet,
    header_server_ip inet,
    header_relay_ip inet,
    header_hardware_address_hex bytea,
    options_count integer CHECK (options_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_dhcp_v4_options (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    area text NOT NULL,
    code integer NOT NULL CHECK (code BETWEEN 0 AND 255),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 255),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    number bigint CHECK (number BETWEEN 0 AND 4294967295),
    addresses inet[],
    text bytea,
    text_hex bytea,
    identifier_hex bytea,
    requested_options bytea,
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_dhcp_v4(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_nd (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    type integer NOT NULL CHECK (type BETWEEN 0 AND 255),
    code integer CHECK (code BETWEEN 0 AND 255),
    checksum integer CHECK (checksum BETWEEN 0 AND 65535),
    reserved bigint CHECK (reserved BETWEEN 0 AND 4294967295),
    target inet,
    destination inet,
    router_present boolean NOT NULL,
    router_current_hop_limit integer CHECK (router_current_hop_limit BETWEEN 0 AND 255),
    router_flags integer CHECK (router_flags BETWEEN 0 AND 255),
    router_router_lifetime_seconds integer CHECK (router_router_lifetime_seconds BETWEEN 0 AND 65535),
    router_reachable_time_ms bigint CHECK (router_reachable_time_ms BETWEEN 0 AND 4294967295),
    router_retrans_timer_ms bigint CHECK (router_retrans_timer_ms BETWEEN 0 AND 4294967295),
    advertisement_flags bigint CHECK (advertisement_flags BETWEEN 0 AND 4294967295),
    options_count integer CHECK (options_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_nd_options (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    type integer NOT NULL CHECK (type BETWEEN 0 AND 255),
    length_units integer NOT NULL CHECK (length_units BETWEEN 0 AND 255),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    link_address_hex bytea,
    prefix inet,
    prefix_length integer CHECK (prefix_length BETWEEN 0 AND 255),
    flags integer CHECK (flags BETWEEN 0 AND 255),
    valid_lifetime bigint CHECK (valid_lifetime BETWEEN 0 AND 4294967295),
    preferred_lifetime bigint CHECK (preferred_lifetime BETWEEN 0 AND 4294967295),
    lifetime bigint CHECK (lifetime BETWEEN 0 AND 4294967295),
    mtu bigint CHECK (mtu BETWEEN 0 AND 4294967295),
    addresses inet[],
    names bytea[],
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_nd(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_eapol (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    version integer CHECK (version BETWEEN 0 AND 255),
    packet_type integer CHECK (packet_type BETWEEN 0 AND 255),
    body_length integer CHECK (body_length BETWEEN 0 AND 65535),
    eap_present boolean NOT NULL,
    eap_code integer CHECK (eap_code BETWEEN 0 AND 255),
    eap_identifier integer CHECK (eap_identifier BETWEEN 0 AND 255),
    eap_length integer CHECK (eap_length BETWEEN 0 AND 65535),
    eap_method integer CHECK (eap_method BETWEEN 0 AND 255),
    eap_expanded_vendor_id bigint CHECK (eap_expanded_vendor_id BETWEEN 0 AND 4294967295),
    eap_expanded_vendor_type bigint CHECK (eap_expanded_vendor_type BETWEEN 0 AND 4294967295),
    eap_identity_length integer CHECK (eap_identity_length BETWEEN 0 AND 65535),
    key_descriptor_type integer CHECK (key_descriptor_type BETWEEN 0 AND 255),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_radius (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    header_present boolean NOT NULL,
    header_code integer CHECK (header_code BETWEEN 0 AND 255),
    header_identifier integer CHECK (header_identifier BETWEEN 0 AND 255),
    header_length integer CHECK (header_length BETWEEN 0 AND 65535),
    attributes_count integer CHECK (attributes_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_radius_attributes (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    type integer NOT NULL CHECK (type BETWEEN 0 AND 255),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 255),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    text bytea,
    text_hex bytea,
    number bigint CHECK (number BETWEEN 0 AND 4294967295),
    address inet,
    vendor_id bigint CHECK (vendor_id BETWEEN 0 AND 4294967295),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_radius(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_llmnr (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    protocol text NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    header_present boolean NOT NULL,
    header_id integer CHECK (header_id BETWEEN 0 AND 65535),
    header_flags integer CHECK (header_flags BETWEEN 0 AND 65535),
    header_question_count integer CHECK (header_question_count BETWEEN 0 AND 65535),
    header_answer_count integer CHECK (header_answer_count BETWEEN 0 AND 65535),
    header_authority_count integer CHECK (header_authority_count BETWEEN 0 AND 65535),
    header_additional_count integer CHECK (header_additional_count BETWEEN 0 AND 65535),
    questions_count integer NOT NULL CHECK (questions_count >= 0),
    records_count integer NOT NULL CHECK (records_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_llmnr_questions (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    name bytea NOT NULL,
    type integer NOT NULL CHECK (type BETWEEN 0 AND 65535),
    class integer NOT NULL CHECK (class BETWEEN 0 AND 65535),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_llmnr(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_llmnr_records (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    section text NOT NULL,
    name bytea NOT NULL,
    type integer NOT NULL CHECK (type BETWEEN 0 AND 65535),
    class integer NOT NULL CHECK (class BETWEEN 0 AND 65535),
    ttl bigint NOT NULL CHECK (ttl BETWEEN 0 AND 4294967295),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 65535),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    addresses inet[],
    target bytea,
    nb_addresses_count integer NOT NULL CHECK (nb_addresses_count >= 0),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_llmnr(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_llmnr_records_nb_addresses (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    ordinal_2 integer NOT NULL CHECK (ordinal_2 >= 0),
    flags integer NOT NULL CHECK (flags BETWEEN 0 AND 65535),
    ip inet NOT NULL,
    PRIMARY KEY (observation_at, observation_id, ordinal_1, ordinal_2),
    FOREIGN KEY (observation_at, observation_id, ordinal_1) REFERENCES pathfinder.sensor_observation_llmnr_records(observation_at, observation_id, ordinal_1) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_nbns (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    protocol text NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    header_present boolean NOT NULL,
    header_id integer CHECK (header_id BETWEEN 0 AND 65535),
    header_flags integer CHECK (header_flags BETWEEN 0 AND 65535),
    header_question_count integer CHECK (header_question_count BETWEEN 0 AND 65535),
    header_answer_count integer CHECK (header_answer_count BETWEEN 0 AND 65535),
    header_authority_count integer CHECK (header_authority_count BETWEEN 0 AND 65535),
    header_additional_count integer CHECK (header_additional_count BETWEEN 0 AND 65535),
    questions_count integer NOT NULL CHECK (questions_count >= 0),
    records_count integer NOT NULL CHECK (records_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_nbns_questions (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    name bytea NOT NULL,
    type integer NOT NULL CHECK (type BETWEEN 0 AND 65535),
    class integer NOT NULL CHECK (class BETWEEN 0 AND 65535),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_nbns(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_nbns_records (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    section text NOT NULL,
    name bytea NOT NULL,
    type integer NOT NULL CHECK (type BETWEEN 0 AND 65535),
    class integer NOT NULL CHECK (class BETWEEN 0 AND 65535),
    ttl bigint NOT NULL CHECK (ttl BETWEEN 0 AND 4294967295),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 65535),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    addresses inet[],
    target bytea,
    nb_addresses_count integer NOT NULL CHECK (nb_addresses_count >= 0),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_nbns(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_nbns_records_nb_addresses (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    ordinal_2 integer NOT NULL CHECK (ordinal_2 >= 0),
    flags integer NOT NULL CHECK (flags BETWEEN 0 AND 65535),
    ip inet NOT NULL,
    PRIMARY KEY (observation_at, observation_id, ordinal_1, ordinal_2),
    FOREIGN KEY (observation_at, observation_id, ordinal_1) REFERENCES pathfinder.sensor_observation_nbns_records(observation_at, observation_id, ordinal_1) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_eigrp (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    header_present boolean NOT NULL,
    header_version integer CHECK (header_version BETWEEN 0 AND 255),
    header_opcode integer CHECK (header_opcode BETWEEN 0 AND 255),
    header_checksum integer CHECK (header_checksum BETWEEN 0 AND 65535),
    header_flags bigint CHECK (header_flags BETWEEN 0 AND 4294967295),
    header_sequence bigint CHECK (header_sequence BETWEEN 0 AND 4294967295),
    header_acknowledgment bigint CHECK (header_acknowledgment BETWEEN 0 AND 4294967295),
    header_virtual_router_id integer CHECK (header_virtual_router_id BETWEEN 0 AND 65535),
    header_autonomous_system integer CHECK (header_autonomous_system BETWEEN 0 AND 65535),
    tlvs_count integer CHECK (tlvs_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_eigrp_tlvs (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    type integer NOT NULL CHECK (type BETWEEN 0 AND 65535),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 65535),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    metric_coefficients bytea,
    hold_seconds integer CHECK (hold_seconds BETWEEN 0 AND 65535),
    software_version bytea,
    multicast_sequence bigint CHECK (multicast_sequence BETWEEN 0 AND 4294967295),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_eigrp(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_ospf (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    header_present boolean NOT NULL,
    header_version integer CHECK (header_version BETWEEN 0 AND 255),
    header_type integer CHECK (header_type BETWEEN 0 AND 255),
    header_length integer CHECK (header_length BETWEEN 0 AND 65535),
    header_router_id inet,
    header_area_id inet,
    header_checksum integer CHECK (header_checksum BETWEEN 0 AND 65535),
    header_authentication_type integer CHECK (header_authentication_type BETWEEN 0 AND 65535),
    header_instance_id integer CHECK (header_instance_id BETWEEN 0 AND 255),
    hello_present boolean NOT NULL,
    hello_network_mask inet,
    hello_interface_id bigint CHECK (hello_interface_id BETWEEN 0 AND 4294967295),
    hello_hello_interval integer CHECK (hello_hello_interval BETWEEN 0 AND 65535),
    hello_dead_interval bigint CHECK (hello_dead_interval BETWEEN 0 AND 4294967295),
    hello_options bigint CHECK (hello_options BETWEEN 0 AND 4294967295),
    hello_priority integer CHECK (hello_priority BETWEEN 0 AND 255),
    hello_designated_router inet,
    hello_backup_designated_router inet,
    hello_neighbors inet[],
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_igmp (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    type integer CHECK (type BETWEEN 0 AND 255),
    code integer CHECK (code BETWEEN 0 AND 255),
    checksum integer CHECK (checksum BETWEEN 0 AND 65535),
    group_address inet,
    query_flags integer CHECK (query_flags BETWEEN 0 AND 255),
    query_interval_code integer CHECK (query_interval_code BETWEEN 0 AND 255),
    sources inet[],
    groups_count integer NOT NULL CHECK (groups_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_igmp_groups (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    type integer NOT NULL CHECK (type BETWEEN 0 AND 255),
    address inet NOT NULL,
    auxiliary_words integer NOT NULL CHECK (auxiliary_words BETWEEN 0 AND 255),
    sources inet[],
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_igmp(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_lacp (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    subtype integer CHECK (subtype BETWEEN 0 AND 255),
    version integer CHECK (version BETWEEN 0 AND 255),
    tlvs_count integer NOT NULL CHECK (tlvs_count >= 0),
    PRIMARY KEY (observation_at, observation_id),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_lacp_tlvs (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    ordinal_1 integer NOT NULL CHECK (ordinal_1 >= 0),
    type integer NOT NULL CHECK (type BETWEEN 0 AND 255),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 255),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    participant_present boolean NOT NULL,
    participant_system_priority integer CHECK (participant_system_priority BETWEEN 0 AND 65535),
    participant_system_mac macaddr,
    participant_key integer CHECK (participant_key BETWEEN 0 AND 65535),
    participant_port_priority integer CHECK (participant_port_priority BETWEEN 0 AND 65535),
    participant_port integer CHECK (participant_port BETWEEN 0 AND 65535),
    participant_state integer CHECK (participant_state BETWEEN 0 AND 255),
    collector_max_delay integer CHECK (collector_max_delay BETWEEN 0 AND 65535),
    PRIMARY KEY (observation_at, observation_id, ordinal_1),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_lacp(observation_at, observation_id) ON DELETE RESTRICT
) PARTITION BY RANGE (observation_at);

-- Runtime grants are intentionally deferred to the reviewed A/B deployment
-- contract. No reporting indexes, trigger-based fanout or extra workers.
