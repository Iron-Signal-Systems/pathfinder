# Wireless proposed V1 data map

**Current retained mapping:** Source wire fields below are the field reference. A uses temporary typed native slot tables; C uses individual typed events/children or eligible exact scoped summary facts/windows, not legacy observation writer tables. See [retained data dictionary](../pathfinder-backend/sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md). Summaries preserve first/last/count, not every intermediate time. Exact physical names and types follow the current DDL and COPY roster.

Status: staged SQL roster, not installed on C220 or a generated COPY map. Common window fields are defined in [wire contract](WIRELESS-OBSERVATION-CONTRACT.md). All optional scalar facts preserve absence with NULL; empty bytes, zero and false are valid values. Each ordered list has an explicit presence/count field on its parent (NULL absent, 0 present-empty) plus zero-based child ordinal. Duplicate child values are preserved. No raw JSONB, arbitrary payload or opaque configuration blobs.

## Common relational mapping (all three parent tables)

| Wire / authority | SQL column | PostgreSQL type |
| --- | --- | --- |
| Registered sensor | sensor_id | uuid |
| Original batch | batch_id | uuid |
| Original line | source_ordinal | bigint |
| Deterministic batch+ordinal key | observation_id | uuid |
| window_start_ns | window_start_ns | bigint |
| UTC window date | cohort_day | date |
| window_seconds | window_seconds | integer |
| first_ns, last_ns | first_ns, last_ns | bigint |
| Exact ns and UTC date | first_ns, last_ns, cohort_day | bigint, bigint, date (no duplicate per-row timestamp; batch bounds retain existing timestamp fields) |
| count | report_count | bigint |
| capture_instance | capture_instance | text |
| interface_name, interface_index | interface_name, interface_index | text, integer |
| radio_id | radio_id | text |
| capture_method, timestamp_source | capture_method, timestamp_source | text, text |
| kind, decode_state | kind, decode_state | text, text |
| rssi.count/min/max/sum | rssi_count, rssi_min, rssi_max, rssi_sum | bigint, integer, integer, bigint |
| tx_power.count/min/max/sum | tx_count, tx_min, tx_max, tx_sum | bigint, integer, integer, bigint |
| Exact typed facts reference | fact_id | bigint |

Parent PK (cohort_day, observation_id); unique original ordinal within cohort, validated one original ordinal across entire batch by A/B. Batch identity is shared. Timestamp ns is authoritative; no floating point conversion. Radio/context columns may move to a normalized exact vantage dictionary during SQL design only if fully reversible.

## Wi-Fi

Parent: sensor_wifi_observation. Proposed fact dictionary: sensor_wifi_fact. No generic Ethernet source/destination substitution.

| Fact | SQL column / type |
| --- | --- |
| facts.bssid | bssid macaddr |
| facts.transmitter, receiver | transmitter, receiver macaddr |
| facts.source, destination | source, destination macaddr |
| facts.station | station macaddr (only explicit role in decoded association frame; never inferred from scan) |
| facts.ssid_hex | ssid bytea (0–32 octets; NULL absent, empty distinct) |
| facts.observed_frequency_mhz | observed_frequency_mhz integer |
| facts.advertised_channel | advertised_channel integer |
| facts.observed_channel_width_mhz | observed_channel_width_mhz integer |
| facts.frame_type, subtype | frame_type, frame_subtype integer |
| facts.capability_bits | capability_bits integer |
| facts.status_code | status_code integer |
| facts.listen_interval | listen_interval integer |
| facts.current_ap | current_ap macaddr (explicit reassociation field) |
| facts.rsn_version, rsn_capabilities | rsn_version, rsn_capabilities integer |
| facts.group_cipher_hex, group_management_cipher_hex | group_cipher, group_management_cipher bytea (4 octets when present) |
| facts.pairwise_ciphers[], akm_suites[] | child sensor_wifi_suite: kind text, ordinal integer, selector bytea (4 octets) |
| facts.ie_descriptors[] | child sensor_wifi_ie: ordinal integer, element_id integer, extension_id integer nullable, declared_length integer, decode_state text |

Separate observed frequency/width from advertised channel. Do not fabricate channel or association state. Suite lists are advertised selectors, not authentication success or actual negotiated security. IE descriptors are type/length/decode facts only; unknown content is not retained. Do not infer configuration change from differing tuples.

## Bluetooth Classic

Parent: sensor_bt_classic_observation; dictionary sensor_bt_classic_fact.

| Fact | SQL column / type |
| --- | --- |
| facts.address.kind | address_kind text (classic_bdaddr or platform_id) |
| facts.address.value_hex | address_value bytea (6 octets for classic_bdaddr; platform ID opaque bytes with source namespace) |
| facts.address.namespace | address_namespace text (required for platform ID; source-defined scope) |
| facts.name_hex | reported_name bytea |
| facts.class_of_device | class_of_device integer (unsigned 24-bit) |
| facts.page_scan_repetition_mode | page_scan_repetition_mode integer |
| facts.clock_offset | clock_offset integer |
| facts.company_identifier | company_identifier integer |
| facts.connection_event | connection_event text (locally reported event kind) |
| facts.status_code | status_code integer |
| facts.reason_code | reason_code integer |
| facts.services[] | child sensor_bt_classic_service: ordinal integer, uuid_width integer, uuid_bytes bytea |
| facts.eir_descriptors[] | child sensor_bt_classic_eir: ordinal integer, ad_type integer, declared_length integer, decode_state text |

Platform identity namespace includes the issuing adapter/OS authority; never coerce an OS identifier to hardware address. Class of Device is a reported bit field, not an assigned device category. Services are reported identifiers, not proof of use or permission.

## Bluetooth LE

Parent: sensor_ble_observation; dictionary sensor_ble_fact.

| Fact | SQL column / type |
| --- | --- |
| facts.address.kind | address_kind text (public, random, public_identity, random_identity, anonymous, unspecified, platform_id; only as reported) |
| facts.address.value_hex | address_value bytea (6 octets for exposed hardware address; NULL if absent/anonymous) |
| facts.address.namespace | address_namespace text (required for platform ID) |
| facts.name_hex | reported_name bytea |
| facts.appearance | appearance integer |
| facts.flags | flags integer |
| facts.event_bits | event_bits integer |
| facts.primary_phy, secondary_phy | primary_phy, secondary_phy integer |
| facts.advertising_sid | advertising_sid integer |
| facts.periodic_interval_units | periodic_interval_units integer |
| facts.data_status | data_status integer |
| facts.connection_event | connection_event text |
| facts.status_code, reason_code | status_code, reason_code integer |
| facts.services[] | child sensor_ble_service: ordinal integer, uuid_width integer, uuid_bytes bytea |
| facts.manufacturer_ids[] | child sensor_ble_manufacturer: ordinal integer, company_identifier integer |
| facts.ad_descriptors[] | child sensor_ble_ad: ordinal integer, ad_type integer, declared_length integer, decode_state text |

Store UUID width 16/32/128 and exact canonical network-order bytes; adapters must document source endianness and tested conversion. Preserve address type as exposed; do not resolve rotating addresses or merge address types. Anonymous reports have no address relationship key; their other exact facts can be grouped only under the full observation scope and must never be displayed as a single device. Manufacturer/service payloads, GATT values and pairing material are excluded from V1. A local stack connection event is not passive visibility into third-party connections.

## Fact dictionary mechanics

Typed immutable scalar values and ordered typed child rows define equality. A canonical versioned digest may accelerate lookup but cannot be the only equality check: collision or contradictory child tuple fails closed. Resolve distinct tuples in bounded staging sets; never per-source-record round trips. Concurrent identical resolution must return one identity. A and B validate reconstructed values, never only digest or surrogate ID. B detects unexpected/missing child rows, including NULL vs empty and list multiplicity. Reclaim only dictionaries with no retained observation or derived relationship reference under safe FK/lock authority.

Staged DDL is in [wireless-v1-stage.sql](../pathfinder-backend/sor/sql/wireless-v1-stage.sql). Each parent includes a constant stream and composite batch FK. Child-list counts are pairwise_cipher_count, akm_count, ie_count, service_count, eir_count, manufacturer_count and ad_count as applicable. Digest uniqueness is a lookup gate, not independent equality proof; complete scalar and ordered child comparison, field-level semantic constraints, generated COPY roster and independent map checker remain implementation gates; this is not a claim of complete 802.11 or Bluetooth coverage.
