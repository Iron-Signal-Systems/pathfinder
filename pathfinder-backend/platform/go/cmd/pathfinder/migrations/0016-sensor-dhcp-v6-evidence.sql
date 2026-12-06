-- Candidate DHCPv6 typed tree. Unregistered isolated-clone step after 0015.
-- Keep source ordering and nullability; no batch-schema or runtime grant change.
DO $dhcpv6$
BEGIN
 IF current_database() <> 'pathfinder_c1_clone' THEN
  RAISE EXCEPTION 'isolated development clone required';
 END IF;
 IF to_regclass('pathfinder.sensor_observation_control') IS NULL THEN
  RAISE EXCEPTION 'candidate control schema required';
 END IF;
END
$dhcpv6$;

CREATE TABLE pathfinder.sensor_observation_dhcp_v6 (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    message_ordinal integer NOT NULL CHECK (message_ordinal >= 0),
    parent_message_ordinal integer CHECK (parent_message_ordinal >= 0),
    parent_option_ordinal integer CHECK (parent_option_ordinal >= 0),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    message_type integer CHECK (message_type BETWEEN 0 AND 255),
    transaction_id integer CHECK (transaction_id BETWEEN 0 AND 16777215),
    relay_present boolean NOT NULL,
    relay_hop_count integer CHECK (relay_hop_count BETWEEN 0 AND 255),
    relay_link_address inet CHECK (relay_link_address IS NULL OR family(relay_link_address) = 6),
    relay_peer_address inet CHECK (relay_peer_address IS NULL OR family(relay_peer_address) = 6),
    option_count integer CHECK (option_count >= 0),
    PRIMARY KEY (observation_at, observation_id, message_ordinal),
    FOREIGN KEY (observation_at, observation_id) REFERENCES pathfinder.sensor_observation_control(observation_at, observation_id) ON DELETE RESTRICT,
    CHECK ((message_ordinal = 0 AND parent_message_ordinal IS NULL AND parent_option_ordinal IS NULL) OR (message_ordinal > 0 AND parent_message_ordinal IS NOT NULL AND parent_message_ordinal < message_ordinal AND parent_option_ordinal IS NOT NULL)),
    CHECK ((relay_present AND relay_hop_count IS NOT NULL AND relay_link_address IS NOT NULL AND relay_peer_address IS NOT NULL) OR (NOT relay_present AND relay_hop_count IS NULL AND relay_link_address IS NULL AND relay_peer_address IS NULL)),
    CHECK (NOT relay_present OR (message_type IS NOT NULL AND message_type IN (12,13) AND transaction_id IS NULL))
) PARTITION BY RANGE (observation_at);

CREATE TABLE pathfinder.sensor_observation_dhcp_v6_option (
    observation_at timestamptz NOT NULL,
    observation_id uuid NOT NULL,
    message_ordinal integer NOT NULL CHECK (message_ordinal >= 0),
    option_ordinal integer NOT NULL CHECK (option_ordinal >= 0),
    parent_option_ordinal integer CHECK (parent_option_ordinal >= 0),
    sibling_ordinal integer NOT NULL CHECK (sibling_ordinal >= 0),
    code integer NOT NULL CHECK (code BETWEEN 0 AND 65535),
    length integer NOT NULL CHECK (length BETWEEN 0 AND 65535),
    state text NOT NULL CHECK (state IN ('complete','truncated','malformed','unsupported')),
    identifier_hex bytea,
    iaid bigint CHECK (iaid BETWEEN 0 AND 4294967295),
    t1 bigint CHECK (t1 BETWEEN 0 AND 4294967295),
    t2 bigint CHECK (t2 BETWEEN 0 AND 4294967295),
    preferred_lifetime bigint CHECK (preferred_lifetime BETWEEN 0 AND 4294967295),
    valid_lifetime bigint CHECK (valid_lifetime BETWEEN 0 AND 4294967295),
    prefix_length integer CHECK (prefix_length BETWEEN 0 AND 128),
    addresses inet[],
    status_code integer CHECK (status_code BETWEEN 0 AND 65535),
    requested_options integer[],
    child_count integer NOT NULL CHECK (child_count >= 0),
    relay_message_present boolean NOT NULL,
    PRIMARY KEY (observation_at, observation_id, message_ordinal, option_ordinal),
    FOREIGN KEY (observation_at, observation_id, message_ordinal) REFERENCES pathfinder.sensor_observation_dhcp_v6(observation_at, observation_id, message_ordinal) ON DELETE RESTRICT,
    FOREIGN KEY (observation_at, observation_id, message_ordinal, parent_option_ordinal) REFERENCES pathfinder.sensor_observation_dhcp_v6_option(observation_at, observation_id, message_ordinal, option_ordinal) ON DELETE RESTRICT,
    CHECK (parent_option_ordinal IS NULL OR parent_option_ordinal < option_ordinal),
    CHECK (NOT relay_message_present OR (code = 9 AND child_count = 0))
) PARTITION BY RANGE (observation_at);

-- Messages are bulk inserted before options. Only the relay back-reference
-- needs a deferred existence check. A/B independently prove exact sibling
-- order, counts, root existence, relay presence and no extra rows.
ALTER TABLE pathfinder.sensor_observation_dhcp_v6
 ADD CONSTRAINT sensor_dhcp_v6_relay_parent_fk
 FOREIGN KEY (observation_at, observation_id, parent_message_ordinal, parent_option_ordinal)
 REFERENCES pathfinder.sensor_observation_dhcp_v6_option(observation_at, observation_id, message_ordinal, option_ordinal)
 ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED;

-- Retention deletes all affected DHCPv6 options/messages in one transaction,
-- descendants before the control and base rows; relay FK checks at commit.
-- No secondary reporting indexes; no automatic application or grants.
