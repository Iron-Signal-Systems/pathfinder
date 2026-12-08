# Wireless evidence data dictionary — isolated candidate

Source: `pathfinder-backend/sor/sql/wireless-candidate-admission.sql` and `wire/wireless/record.go`. Both families are schema 1. They are typed evidence, not device inventory or correlation. Wi-Fi cache observations do not establish a new RF sighting; Bluetooth discovery events are not unique physical devices. No raw JSON or JSONB is stored. Original radio bytes and ordered decoded values are retained; null differs from an empty array or zero.

## `pathfinder.sensor_wifi_bss`

| Column | SQL type | Nullability | Source meaning |
|---|---|---|---|
| `record_id` | `uuid` | Required | Deterministic original batch and record ordinal UUID. |
| `sensor_id` | `uuid` | Required | Registered authenticated sensor UUID. |
| `batch_id` | `uuid` | Required | Original immutable batch UUID. |
| `record_ordinal` | `integer` | Required | One-based original record ordinal. |
| `segment_record_ordinal` | `bigint` | Required | One-based segment ordinal. |
| `observed_at` | `timestamptz` | Required | UTC radio acquisition/read timestamp (microsecond storage). |
| `observed_at_ns` | `bigint` | Required | Exact UTC Unix nanoseconds. |
| `boot_id` | `text` | Required | Source boot identity. |
| `acquisition_id` | `text` | Required | Scan cycle or native discovery event identity. |
| `source` | `text` | Required | Native acquisition source. |
| `interface_name` | `text` | Required | Native Wi-Fi interface name. |
| `interface_index` | `bigint` | Required | Kernel interface index. |
| `bssid` | `macaddr` | Required | BSS MAC address. |
| `frequency_mhz` | `bigint` | Nullable | Kernel channel center frequency in MHz. |
| `tsf_us` | `numeric(20,0)` | Nullable | Reported BSS timing synchronization value, microseconds. |
| `beacon_interval_tu` | `integer` | Nullable | Beacon interval in time units. |
| `capability` | `integer` | Nullable | Reported capability bitmask. |
| `signal_mbm` | `integer` | Nullable | Kernel signal in hundredths of dBm. |
| `signal_unspecified` | `integer` | Nullable | Kernel unspecified signal value, not dBm. |
| `status` | `bigint` | Nullable | Kernel BSS status. |
| `seen_ms_ago` | `bigint` | Nullable | Kernel cache age in milliseconds. |
| `last_seen_boot_ns` | `numeric(20,0)` | Nullable | Kernel last-seen boot-relative nanoseconds. |
| `channel_width` | `bigint` | Nullable | Reported channel width enum. |
| `probe_response_data` | `boolean` | Required | Kernel marks IEs from probe response. |
| `raw_bss` | `bytea` | Required | Original nested nl80211 BSS attributes. |
| `ie_raw` | `bytea` | Nullable | Original information-element bytes. |
| `ie_state` | `text` | Nullable | Information element parsing state. |
| `ie_ids` | `integer[]` | Nullable | Ordered element IDs, duplicates retained. |
| `ie_values` | `bytea[]` | Nullable | Ordered element payload bytes. |
| `beacon_raw` | `bytea` | Nullable | Original beacon IE bytes. |
| `beacon_state` | `text` | Nullable | Beacon IE parse state. |
| `beacon_ids` | `integer[]` | Nullable | Ordered beacon element IDs. |
| `beacon_values` | `bytea[]` | Nullable | Ordered beacon element payloads. |
| `stream` | `text` | Required | Fixed stream family, composite foreign key member. |

Primary key `(record_id,observed_at)`, unique `(batch_id,record_ordinal,observed_at)`, composite FK `(batch_id,sensor_id,stream)` to `sensor_batch`. Sensor/time index supports bounded evidence queries. Schema and record type are fixed by the stream contract.

## `pathfinder.sensor_bluetooth_discovery`

| Column | SQL type | Nullability | Source meaning |
|---|---|---|---|
| `record_id` | `uuid` | Required | Deterministic original batch and record ordinal UUID. |
| `sensor_id` | `uuid` | Required | Registered authenticated sensor UUID. |
| `batch_id` | `uuid` | Required | Original immutable batch UUID. |
| `record_ordinal` | `integer` | Required | One-based original record ordinal. |
| `segment_record_ordinal` | `bigint` | Required | One-based segment ordinal. |
| `observed_at` | `timestamptz` | Required | UTC radio acquisition/read timestamp (microsecond storage). |
| `observed_at_ns` | `bigint` | Required | Exact UTC Unix nanoseconds. |
| `boot_id` | `text` | Required | Source boot identity. |
| `acquisition_id` | `text` | Required | Scan cycle or native discovery event identity. |
| `source` | `text` | Required | Native acquisition source. |
| `controller_index` | `integer` | Required | Native Bluetooth controller index. |
| `timestamp_source` | `text` | Required | Userspace receive timestamp source. |
| `address` | `macaddr` | Required | Reported Bluetooth address. |
| `address_type` | `integer` | Required | Native Bluetooth address type. |
| `transport` | `text` | Required | Native transport classification. |
| `rssi_raw` | `integer` | Required | Raw signed RSSI byte; 127 denotes unavailable. |
| `rssi_dbm` | `integer` | Nullable | Nullable decoded dBm value. |
| `flags` | `bigint` | Required | Management Device Found flags. |
| `eir` | `bytea` | Required | Original EIR bytes. |
| `element_state` | `text` | Required | EIR parsing state. |
| `element_types` | `integer[]` | Required | Ordered EIR element types. |
| `element_values` | `bytea[]` | Required | Ordered EIR payload bytes. |
| `stream` | `text` | Required | Fixed stream family, composite foreign key member. |

Primary key `(record_id,observed_at)`, unique `(batch_id,record_ordinal,observed_at)`, composite FK `(batch_id,sensor_id,stream)` to `sensor_batch`. Sensor/time index supports bounded evidence queries. Schema and record type are fixed by the stream contract.

## Lifecycle

Receiver original custody can be reclaimed after exact independent B proof, only with the explicit wireless verified-retirement gate on B and receiver. Retired receipt preserves replay identity. Daily UTC partitions, automatic current/future provisioning and sparse historical demand are integrated with the existing maintenance service. Verified closed partitions use the existing FAST/WARM/COLD relocation transaction. Database age-based expiration remains disabled for these candidate tables; the wireless admission floors stay at negative infinity until separate maintenance acceptance. No mixed or expired wireless disposition is authorized in this revision.
