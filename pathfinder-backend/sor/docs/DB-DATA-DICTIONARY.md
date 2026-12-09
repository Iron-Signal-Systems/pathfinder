# Pathfinder SoR Database Data Dictionary

**Scope:** Embedded migration column roster (0001–0018) for the isolated C220 V7 development SoR `pathfinder_c1_clone`. The V7 control schema is deployed in the reported lab. Additional guarded retention and correlation SQL is documented in the [active overlay dictionary](RETENTION-CORRELATION-DATA-DICTIONARY.md). This dictionary includes retained foundation and physically present inactive tables; they are not evidence writer targets. Reporting/view definitions are separate. The explicit wireless V1 SQL overlay (not embedded migrations) is documented in the [canonical wireless data map](../../../docs/WIRELESS-DATA-MAP.md). Its three typed observation families were admitted on the C220 lab on 2026-12-09. A uses database TEMPORARY for bounded staging; B remains independently read-only.

**Authoritative source:** `pathfinder-backend/platform/go/cmd/pathfinder/migrations/*.sql`, 0001–0010 registered by `pathfinder-backend/platform/go/cmd/pathfinder/migrations.go`; 0011–0014 explicit guarded clone steps; 0015–0018 explicitly guarded V7 control schema, cohort membership and demand steps. This dictionary documents intended types, nullability, purpose and sensor field mappings; physical DDL is the final authority.

## Data model boundaries

The threat-intelligence foundation (0001–0007) is separate from sensor evidence. The active sensor path stores only source-provided typed evidence and batch provenance; source bytes remain in READY until independent B verification and exact retirement proof. Retired receipts retain replay identity. Observations (schemas 6/7), conntrack (schema 1), identity (schema 1) and health (schema 2) are bound to authenticated sensor identity. Unused connection/correlation tables are physically present but are not current evidence targets. Scheduled relationship correlation resides in a separate derived schema in the same SoR; general reporting requires governed access.

**Conventions:** Required means SQL NOT NULL or PRIMARY KEY; nullable means absence / unknown may remain SQL NULL. Numeric zero, boolean false and VLAN 0 are valid values, not missing. JSON source strings no_record/not_known must map to NULL when the target type is inet/macaddr/timestamptz, without altering custody. PostgreSQL timestamptz preserves microseconds, so the *observed_at_ns* bigint field separately preserves original nanoseconds. Batch/segment ordinals are one-based; nested array ordinals zero-based. Observation and conntrack identity keys include observed_at; observation and conntrack now use daily partitions in the active retention overlay. All new evidence tables have runtime SELECT/INSERT but not UPDATE/DELETE privileges.

## Logical relationships

```text
sensor --< sensor_segment
sensor --< sensor_batch --1:0..1--> sensor_batch_index_completion
sensor_batch --< sensor_observation --< sensor_dns_question / sensor_dns_record / sensor_enrichment_name
sensor_batch --< sensor_conntrack_event
sensor_batch --< sensor_identity_snapshot --< sensor_identity_endpoint
sensor_batch --< sensor_health --< sensor_health_interface / sensor_health_storage / sensor_health_lifecycle
sensor --< sensor_connection
sensor_connection --< sensor_connection_observation_evidence --> sensor_observation
sensor_connection --< sensor_connection_conntrack_evidence --> sensor_conntrack_event
```

## Column dictionaries

### `pathfinder.schema_migration` — migration 0001

Foundation table defined in migration 1.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `version` | `bigint` | Required | version |
| `name` | `text` | Required | name |
| `sha256` | `character(64)` | Required | sha256 |
| `applied_at` | `timestamp with time zone` | Required | applied at |
| `applied_by` | `text` | Required | applied by |

### `pathfinder.source` — migration 0001

Threat-intelligence provider identity, not a network sensor.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `source_id` | `uuid` | Required | source id |
| `name` | `text` | Required | name |
| `source_type` | `text` | Required | source type |
| `provider_identity` | `text` | Required | provider identity |
| `description` | `text` | Required | description |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.source_collection` — migration 0001

Collection configured under an intelligence source.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `source_collection_id` | `uuid` | Required | source collection id |
| `source_id` | `uuid` | Required | source id |
| `name` | `text` | Required | name |
| `collection_type` | `text` | Required | collection type |
| `external_collection_identifier` | `text` | Required | external collection identifier |
| `transport_type` | `text` | Required | transport type |
| `expected_format` | `text` | Required | expected format |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.retrieval_event` — migration 0001

Source retrieval attempt and result.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `retrieval_event_id` | `uuid` | Required | retrieval event id |
| `source_id` | `uuid` | Required | source id |
| `source_collection_id` | `uuid` | Required | source collection id |
| `started_at` | `timestamp with time zone` | Required | started at |
| `completion_state` | `text` | Required | completion state |
| `completed_at` | `timestamp with time zone` | Required | completed at |
| `operation_result` | `text` | Required | operation result |
| `artifacts_received` | `bigint` | Required | artifacts received |
| `records_reported_state` | `text` | Required | records reported state |
| `records_reported` | `bigint` | Required | records reported |
| `error_class` | `text` | Required | error class |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.source_artifact` — migration 0002

Preserved source evidence metadata for intelligence feeds.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `source_artifact_id` | `uuid` | Required | source artifact id |
| `source_id` | `uuid` | Required | source id |
| `source_collection_id` | `uuid` | Required | source collection id |
| `retrieval_event_id` | `uuid` | Required | retrieval event id |
| `received_at` | `timestamp with time zone` | Required | received at |
| `source_location` | `text` | Required | source location |
| `media_type` | `text` | Required | media type |
| `content_encoding` | `text` | Required | content encoding |
| `byte_length` | `bigint` | Required | byte length |
| `sha256` | `text` | Required | sha256 |
| `preservation_state` | `text` | Required | preservation state |
| `integrity_state` | `text` | Required | integrity state |
| `availability_state` | `text` | Required | availability state |
| `storage_reference` | `text` | Required | storage reference |
| `handling_profile` | `text` | Required | handling profile |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.source_record` — migration 0003

Source-record locator within a preserved intelligence artifact.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `source_record_id` | `uuid` | Required | source record id |
| `source_artifact_id` | `uuid` | Required | source artifact id |
| `source_id` | `uuid` | Required | source id |
| `source_collection_id` | `uuid` | Required | source collection id |
| `external_record_id` | `text` | Required | external record id |
| `source_locator` | `text` | Required | source locator |
| `source_marking` | `text` | Required | source marking |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.processing_run` — migration 0004

Versioned intelligence source-processing run.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `processing_run_id` | `uuid` | Required | processing run id |
| `source_id` | `uuid` | Required | source id |
| `source_collection_id` | `uuid` | Required | source collection id |
| `retrieval_event_id` | `uuid` | Required | retrieval event id |
| `source_artifact_id` | `uuid` | Required | source artifact id |
| `process_name` | `text` | Required | process name |
| `process_version` | `text` | Required | process version |
| `started_at` | `timestamp with time zone` | Required | started at |

### `pathfinder.processing_event` — migration 0004

Outcome/state event for an intelligence processing run.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `processing_event_id` | `uuid` | Required | processing event id |
| `processing_run_id` | `uuid` | Required | processing run id |
| `event_type` | `text` | Required | event type |
| `error_class` | `text` | Required | error class |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.source_record_processing` — migration 0004

Per-source-record processing result.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `source_record_processing_id` | `uuid` | Required | source record processing id |
| `processing_run_id` | `uuid` | Required | processing run id |
| `source_record_id` | `uuid` | Required | source record id |
| `source_artifact_id` | `uuid` | Required | source artifact id |
| `source_collection_id` | `uuid` | Required | source collection id |
| `source_id` | `uuid` | Required | source id |
| `validation_state` | `text` | Required | validation state |
| `processing_state` | `text` | Required | processing state |
| `processing_error_class` | `text` | Required | processing error class |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.vulnerability` — migration 0005

Canonical CVE identity.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `vulnerability_id` | `uuid` | Required | vulnerability id |
| `identifier_namespace` | `text` | Required | identifier namespace |
| `identifier_value` | `text` | Required | identifier value |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.assertion` — migration 0006

Versioned original vulnerability assertion.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `assertion_id` | `uuid` | Required | assertion id |
| `source_record_processing_id` | `uuid` | Required | source record processing id |
| `vulnerability_id` | `uuid` | Required | vulnerability id |
| `subject_type` | `text` | Required | subject type |
| `assertion_type` | `text` | Required | assertion type |
| `asserted_value` | `text` | Required | asserted value |
| `extraction_method` | `text` | Required | extraction method |
| `extraction_version` | `text` | Required | extraction version |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.collector_checkpoint` — migration 0007

Source feed collector checkpoint, NOT sensor checkpoint.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `collector_checkpoint_id` | `uuid` | Required | collector checkpoint id |
| `processing_run_id` | `uuid` | Required | processing run id |
| `processing_event_type` | `text` | Required | processing event type |
| `source_artifact_id` | `uuid` | Required | source artifact id |
| `process_name` | `text` | Required | process name |
| `process_version` | `text` | Required | process version |
| `checkpoint_kind` | `text` | Required | checkpoint kind |
| `source_checkpoint_value` | `text` | Required | source checkpoint value |
| `created_at` | `timestamp with time zone` | Required | Server-side creation time |

### `pathfinder.sensor` — migration 0008

Authenticated, registered sensor identity (administrative registration).

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `sensor_id` | `uuid` | Required | Registered sensor UUID; must match batch |
| `sensor_key` | `text` | Required | sensor key |
| `sensor_type` | `text` | Required | sensor type |
| `display_name` | `text` | Required | display name |
| `registered_at` | `timestamptz` | Required | Server-side registration time |

### `pathfinder.sensor_segment` — migration 0008

Exact captured-file provenance and its immutable external custody reference.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `segment_id` | `uuid` | Required | Optional original segment UUID |
| `sensor_id` | `uuid` | Required | Registered sensor UUID; must match batch |
| `stream` | `text` | Required | One of four source streams |
| `source_filename` | `text` | Required | Original captured segment basename |
| `stored_sha256` | `character(64)` | Required | SHA-256 of exact stored frozen file bytes |
| `stored_bytes` | `bigint` | Required | Frozen stored-file length |
| `record_count` | `bigint` | Required | Record count claimed / verified by ingest transaction |
| `custody_reference` | `text` | Required | Server-controlled immutable external file locator |
| `registered_at` | `timestamptz` | Required | Server-side registration time |

### `pathfinder.sensor_batch` — migration 0008

Immutable source batch identity, digest, custody reference, and declared record range.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `batch_id` | `uuid` | Required | Internal batch UUID / foreign key |
| `sensor_id` | `uuid` | Required | Registered sensor UUID; must match batch |
| `stream` | `text` | Required | One of four source streams |
| `wire_batch_id` | `text` | Required | Stable sender retry identity scoped by sensor and stream |
| `schema_version` | `text` | Required | Version of supported stream schema (live observations 6; conntrack/identity 1; health 2) |
| `payload_sha256` | `character(64)` | Required | SHA-256 of original JSONL batch bytes |
| `payload_bytes` | `bigint` | Required | Batch uncompressed JSONL length |
| `record_count` | `bigint` | Required | Original count 1–1,000,000, verified in same transaction |
| `preserved_at` | `timestamptz` | Required | Server durable custody timestamp |
| `custody_reference` | `text` | Required | Server-controlled immutable external file locator |
| `segment_id` | `uuid` | Nullable | Optional original segment UUID |
| `first_observed_at` | `timestamptz` | Required | Earliest associated observation time |
| `last_observed_at` | `timestamptz` | Required | Latest associated observation time |
| `created_at` | `timestamptz` | Required | Server-side creation time |

### `pathfinder.sensor_batch_index_completion` — migration 0008

Indexing completion marker committed atomically with all records.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `batch_id` | `uuid` | Required | Internal batch UUID / foreign key |
| `indexed_record_count` | `bigint` | Required | Rows indexed, verified against batch record_count |
| `indexer_version` | `text` | Required | Indexed projection version |
| `indexed_at` | `timestamptz` | Required | Server database indexing time |

### `pathfinder.sensor_observation` — migration 0008

Immutable typed packet/ARP/DNS/TLS/network metadata; daily range-partitioned observation parent in the active retention overlay.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observed_at` | `timestamptz` | Required | observed_at (timestamp; PostgreSQL µs) |
| `observation_id` | `uuid` | Required | observation id |
| `sensor_id` | `uuid` | Required | authenticated batch sensor; body sensor_id must match |
| `stream` | `text` | Required | One of four source streams |
| `batch_id` | `uuid` | Required | Internal batch UUID / foreign key |
| `record_ordinal` | `integer` | Required | One-based row position within batch |
| `segment_record_ordinal` | `bigint` | Nullable | Optional one-based position in frozen capture file |
| `observed_at_ns` | `bigint` | Required | observed_at (Unix nanoseconds) |
| `timestamp_source` | `text` | Required | timestamp_source |
| `interface_name` | `text` | Required | observed.interface |
| `interface_index` | `integer` | Nullable | observed.interface_index |
| `direction` | `text` | Nullable | context.direction |
| `vlan_id` | `integer` | Nullable | context.vlan_id |
| `zone` | `text` | Nullable | context.zone |
| `network_name` | `text` | Nullable | context.network_name |
| `svi` | `text` | Nullable | context.svi |
| `network_family` | `text` | Nullable | observed.network.family |
| `protocol` | `text` | Nullable | observed.network.protocol |
| `source_ip` | `inet` | Nullable | observed.network.source_ip |
| `destination_ip` | `inet` | Nullable | observed.network.destination_ip |
| `source_port` | `integer` | Nullable | observed.transport.source_port |
| `destination_port` | `integer` | Nullable | observed.transport.destination_port |
| `source_mac` | `macaddr` | Nullable | observed.ethernet.source_mac |
| `destination_mac` | `macaddr` | Nullable | observed.ethernet.destination_mac |
| `ethertype` | `text` | Nullable | observed.ethernet.ethertype |
| `captured_length` | `integer` | Nullable | observed.captured_length |
| `dns_message_type` | `text` | Nullable | observed.dns.message_type |
| `dns_query_name` | `text` | Nullable | observed.dns.query_name |
| `dns_query_type` | `text` | Nullable | observed.dns.query_type |
| `tls_client_hello_observed` | `boolean` | Required | observed.tls.client_hello_observed |
| `tls_sni` | `text` | Nullable | observed.tls.sni |
| `arp_operation` | `text` | Nullable | observed.arp.operation |
| `kernel_offload_suspected` | `boolean` | Required | context.kernel_offload_suspected |
| `wire_kind` | `text` | Required | Native observation record kind |
| `wire_blocks` | `integer` | Required | Presence bitmask for native observation blocks |
| `wire_unknown_text` | `bigint` | Required | Bitmask of unknown source text fields |
| `wire_no_record_text` | `bigint` | Required | Bitmask of no-record source text fields |
| `ethernet_frame_format` | `text` | Required | Source ethernet frame format |
| `ethernet_ieee8023_length` | `integer` | Required | Source ethernet ieee8023 length |
| `ethernet_llc_protocol` | `text` | Required | Source ethernet llc protocol |
| `ethernet_vlan_id` | `integer` | Required | Source ethernet vlan id |
| `ethernet_vlan_priority` | `integer` | Required | Source ethernet vlan priority |
| `ip_dscp` | `integer` | Nullable | Source ip dscp |
| `ip_ecn` | `integer` | Nullable | Source ip ecn |
| `ip_fragmented` | `boolean` | Nullable | Source ip fragmented |
| `ip_hop_limit` | `integer` | Nullable | Source ip hop limit |
| `ip_length` | `bigint` | Nullable | Source ip length |
| `tcp_flags` | `text[]` | Nullable | Source tcp flags |
| `icmp_type` | `integer` | Nullable | Source icmp type |
| `icmp_code` | `integer` | Nullable | Source icmp code |
| `residual_source_port` | `integer` | Nullable | Source-provided residual transport source port |
| `residual_destination_port` | `integer` | Nullable | Source-provided residual transport destination port |
| `residual_tcp_flags` | `text[]` | Nullable | Source residual tcp flags |
| `residual_icmp_type` | `integer` | Nullable | Source residual icmp type |
| `residual_icmp_code` | `integer` | Nullable | Source residual icmp code |
| `arp_sender_ip` | `inet` | Nullable | Source arp sender ip |
| `arp_sender_mac` | `macaddr` | Nullable | Source arp sender mac |
| `arp_target_ip` | `inet` | Nullable | Source arp target ip |
| `arp_target_mac` | `macaddr` | Nullable | Source arp target mac |
| `dns_authoritative` | `boolean` | Nullable | Source dns authoritative |
| `dns_recursion_available` | `boolean` | Nullable | Source dns recursion available |
| `dns_recursion_desired` | `boolean` | Nullable | Source dns recursion desired |
| `dns_truncated` | `boolean` | Nullable | Source dns truncated |
| `dns_response_code` | `text` | Nullable | Source dns response code |
| `dns_transaction_id` | `text` | Nullable | Source dns transaction id |
| `dns_response_addresses` | `text[]` | Nullable | Source dns response addresses |
| `dns_response_names` | `text[]` | Nullable | Source dns response names |
| `dns_collection_null_mask` | `integer` | Nullable | DNS collection null-state bitmask |
| `dns_edns_present` | `boolean` | Nullable | Source dns edns present |
| `dns_edns_dnssec_ok` | `boolean` | Nullable | Source dns edns dnssec ok |
| `dns_edns_extended_rcode` | `integer` | Nullable | Source dns edns extended rcode |
| `dns_edns_option_count` | `integer` | Nullable | Source dns edns option count |
| `dns_edns_udp_size` | `integer` | Nullable | Source dns edns udp size |
| `dns_edns_version` | `integer` | Nullable | Source dns edns version |
| `enrichment_collection_null_mask` | `integer` | Nullable | Source enrichment collection null-state bitmask |

### `pathfinder.sensor_dns_question` — migration 0008

Ordered DNS question child linked to its original packet observation.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | observation at |
| `observation_id` | `uuid` | Required | observation id |
| `question_ordinal` | `integer` | Required | question ordinal |
| `question_name` | `text` | Required | observed.dns.questions[].name |
| `question_type` | `text` | Required | observed.dns.questions[].type |

### `pathfinder.sensor_dns_record` — migration 0008

Ordered DNS answer/authority/additional child with preserved source record.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | observation at |
| `observation_id` | `uuid` | Required | observation id |
| `section` | `text` | Required | section |
| `record_ordinal` | `integer` | Required | One-based row position within batch |
| `name` | `text` | Required | observed.dns.{section}[].name |
| `record_type` | `text` | Required | observed.dns.{section}[].type |
| `record_class` | `text` | Nullable | observed.dns.{section}[].class |
| `ttl_seconds` | `bigint` | Nullable | observed.dns.{section}[].ttl |
| `value` | `text` | Nullable | observed.dns.{section}[].value |

### `pathfinder.sensor_conntrack_event` — migration 0008

Immutable conntrack original/reply tuples, lifecycle, flags, counters and NAT, time-partitioned.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observed_at` | `timestamptz` | Required | observed_at |
| `event_id` | `uuid` | Required | event id |
| `sensor_id` | `uuid` | Required | Registered sensor UUID; must match batch |
| `stream` | `text` | Required | One of four source streams |
| `batch_id` | `uuid` | Required | Internal batch UUID / foreign key |
| `record_ordinal` | `integer` | Required | One-based row position within batch |
| `segment_record_ordinal` | `bigint` | Nullable | Optional one-based position in frozen capture file |
| `observed_at_ns` | `bigint` | Required | observed_at (Unix nanoseconds) |
| `timestamp_source` | `text` | Required | timestamp_source |
| `conntrack_id` | `bigint` | Required | id; NOT globally unique |
| `event_type` | `text` | Required | event_type |
| `original_family` | `text` | Nullable | original.family |
| `original_protocol` | `text` | Nullable | original.protocol |
| `original_source_ip` | `inet` | Nullable | original.source_ip |
| `original_destination_ip` | `inet` | Nullable | original.destination_ip |
| `original_source_port` | `integer` | Nullable | original.source_port |
| `original_destination_port` | `integer` | Nullable | original.destination_port |
| `reply_family` | `text` | Nullable | reply.family |
| `reply_protocol` | `text` | Nullable | reply.protocol |
| `reply_source_ip` | `inet` | Nullable | reply.source_ip |
| `reply_destination_ip` | `inet` | Nullable | reply.destination_ip |
| `reply_source_port` | `integer` | Nullable | reply.source_port |
| `reply_destination_port` | `integer` | Nullable | reply.destination_port |
| `source_nat` | `boolean` | Required | source_nat flag |
| `destination_nat` | `boolean` | Required | destination_nat flag |
| `tcp_state` | `text` | Nullable | tcp_state |
| `assured` | `boolean` | Required | assured flag |
| `confirmed` | `boolean` | Required | confirmed flag |
| `seen_reply` | `boolean` | Required | seen_reply flag |
| `dying` | `boolean` | Required | dying flag |
| `offload` | `boolean` | Required | offload flag |
| `hardware_offload` | `boolean` | Required | hardware_offload flag |
| `timeout_seconds` | `bigint` | Nullable | timeout_seconds |
| `conntrack_status` | `bigint` | Nullable | status |
| `mark` | `bigint` | Nullable | mark |
| `original_counters_present` | `boolean` | Required | original_counters.present |
| `original_packets` | `numeric(20,0)` | Nullable | original_counters.packets |
| `original_bytes` | `numeric(20,0)` | Nullable | original_counters.bytes |
| `reply_counters_present` | `boolean` | Required | reply_counters.present |
| `reply_packets` | `numeric(20,0)` | Nullable | reply_counters.packets |
| `reply_bytes` | `numeric(20,0)` | Nullable | reply_counters.bytes |
| `unreplied` | `boolean` | Required | Source unreplied |
| `original_protocol_number` | `integer` | Required | Source original protocol number |
| `original_icmp_id` | `integer` | Required | Source original icmp id |
| `original_icmp_type` | `integer` | Required | Source original icmp type |
| `original_icmp_code` | `integer` | Required | Source original icmp code |
| `reply_protocol_number` | `integer` | Required | Source reply protocol number |
| `reply_icmp_id` | `integer` | Required | Source reply icmp id |
| `reply_icmp_type` | `integer` | Required | Source reply icmp type |
| `reply_icmp_code` | `integer` | Required | Source reply icmp code |
| `source_text_state` | `bigint` | Required | Packed source text-state flags preserving absence/unknown distinctions |

### `pathfinder.sensor_identity_snapshot` — migration 0008

Historical point-in-time identity snapshot, not current endpoint state.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `snapshot_id` | `uuid` | Required | snapshot id |
| `sensor_id` | `uuid` | Required | Registered sensor UUID; must match batch |
| `stream` | `text` | Required | One of four source streams |
| `batch_id` | `uuid` | Required | Internal batch UUID / foreign key |
| `record_ordinal` | `integer` | Required | One-based row position within batch |
| `segment_record_ordinal` | `bigint` | Nullable | Optional one-based position in frozen capture file |
| `observed_at` | `timestamptz` | Required | observed_at |
| `observed_at_ns` | `bigint` | Required | observed_at (Unix nanoseconds) |
| `expected_interval_seconds` | `bigint` | Required | expected_interval_seconds |
| `identity_source` | `text` | Required | source |
| `identity_source_path` | `text` | Required | source_path |
| `endpoints_null` | `boolean` | Required | True if original endpoint collection is null |

### `pathfinder.sensor_identity_endpoint` — migration 0008

Ordered endpoint entry of an identity snapshot.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `snapshot_id` | `uuid` | Required | snapshot id |
| `endpoint_ordinal` | `integer` | Required | endpoint ordinal |
| `ip` | `inet` | Nullable | endpoints[].ip |
| `mac` | `macaddr` | Nullable | endpoints[].mac |
| `hostname` | `text` | Nullable | endpoints[].hostname |
| `fqdn` | `text` | Nullable | endpoints[].fqdn |
| `lease_expires_at` | `timestamptz` | Nullable | endpoints[].lease_expires_at |
| `source_text_state` | `integer` | Required | Packed source text-state flags preserving absence/unknown distinctions |
| `lease_expires_nanosecond` | `integer` | Nullable | Source lease expiry nanosecond component |

### `pathfinder.sensor_health` — migration 0008

Historical sensor, kernel, conntrack, storage and capture health snapshot.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `health_id` | `uuid` | Required | health id |
| `sensor_id` | `uuid` | Required | Registered sensor UUID; must match batch |
| `stream` | `text` | Required | One of four source streams |
| `batch_id` | `uuid` | Required | Internal batch UUID / foreign key |
| `record_ordinal` | `integer` | Required | One-based row position within batch |
| `segment_record_ordinal` | `bigint` | Nullable | Optional one-based position in frozen capture file |
| `observed_at` | `timestamptz` | Required | observed_at |
| `observed_at_ns` | `bigint` | Required | observed_at (Unix nanoseconds) |
| `capture_started_at` | `timestamptz` | Required | capture.started_at |
| `expected_interval_seconds` | `bigint` | Required | expected_interval_seconds |
| `final` | `boolean` | Required | final |
| `observations_written` | `numeric(20,0)` | Required | capture.observations_written |
| `observations_discarded` | `numeric(20,0)` | Required | capture.observations_discarded |
| `capture_write_failures` | `numeric(20,0)` | Required | capture.write_failures |
| `conntrack_enabled` | `boolean` | Required | conntrack.enabled |
| `conntrack_events_received` | `numeric(20,0)` | Nullable | conntrack.events_received |
| `conntrack_receive_overruns` | `numeric(20,0)` | Nullable | conntrack.receive_overruns |
| `capture_started_nanosecond` | `integer` | Required | Capture start timestamp nanosecond component |
| `capture_queue_capacity` | `integer` | Required | Source capture queue capacity |
| `capture_queue_high_water` | `integer` | Required | Source capture queue high water |
| `capture_interfaces_null` | `boolean` | Required | True if original capture interface collection is null |
| `conntrack_started_at` | `timestamptz` | Required | Source conntrack started at |
| `conntrack_started_nanosecond` | `integer` | Required | Conntrack start timestamp nanosecond component |
| `conntrack_datagrams_truncated` | `numeric(20,0)` | Required | Source conntrack datagrams truncated |
| `conntrack_destroy_events` | `numeric(20,0)` | Required | Source conntrack destroy events |
| `conntrack_events_written` | `numeric(20,0)` | Required | Source conntrack events written |
| `conntrack_messages_ignored` | `numeric(20,0)` | Required | Source conntrack messages ignored |
| `conntrack_new_events` | `numeric(20,0)` | Required | Source conntrack new events |
| `conntrack_parse_rejected` | `numeric(20,0)` | Required | Source conntrack parse rejected |
| `conntrack_receive_errors` | `numeric(20,0)` | Required | Source conntrack receive errors |
| `conntrack_update_events` | `numeric(20,0)` | Required | Source conntrack update events |
| `conntrack_write_failures` | `numeric(20,0)` | Required | Source conntrack write failures |
| `conntrack_socket_buffer_bytes` | `integer` | Required | Source conntrack socket buffer bytes |
| `conntrack_socket_buffer_mode` | `text` | Required | Source conntrack socket buffer mode |
| `conntrack_socket_buffer_requested` | `integer` | Required | Source conntrack socket buffer requested |
| `identity_enabled` | `boolean` | Required | Source identity enabled |
| `identity_interval_seconds` | `bigint` | Required | Source identity interval seconds |
| `identity_last_snapshot_at` | `text` | Required | Source identity last snapshot at |
| `identity_read_failures` | `numeric(20,0)` | Required | Source identity read failures |
| `identity_snapshots_written` | `numeric(20,0)` | Required | Source identity snapshots written |
| `identity_write_failures` | `numeric(20,0)` | Required | Source identity write failures |
| `storage_enabled` | `boolean` | Required | Source storage enabled |
| `lifecycle_present` | `boolean` | Required | Original producer lifecycle collection presence |

### `pathfinder.sensor_connection` — migration 0008

Versioned, rebuildable connection and NAT correlation, not original evidence.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `connection_id` | `uuid` | Required | connection id |
| `sensor_id` | `uuid` | Required | Registered sensor UUID; must match batch |
| `correlation_version` | `text` | Required | Versioned deterministic correlation logic |
| `connection_fingerprint` | `character(64)` | Required | SHA-256 of correlation's canonical identity/time inputs |
| `first_observed_at` | `timestamptz` | Required | Earliest associated observation time |
| `last_observed_at` | `timestamptz` | Required | Latest associated observation time |
| `protocol` | `text` | Required | protocol |
| `original_source_ip` | `inet` | Nullable | original source ip |
| `original_destination_ip` | `inet` | Nullable | original destination ip |
| `original_source_port` | `integer` | Nullable | original source port |
| `original_destination_port` | `integer` | Nullable | original destination port |
| `translated_source_ip` | `inet` | Nullable | translated source ip |
| `translated_destination_ip` | `inet` | Nullable | translated destination ip |
| `translated_source_port` | `integer` | Nullable | translated source port |
| `translated_destination_port` | `integer` | Nullable | translated destination port |
| `correlation_status` | `text` | Required | CONFIRMED/CANDIDATE/AMBIGUOUS/UNMATCHED |
| `derived_at` | `timestamptz` | Required | Versioned derived result creation time |

### `pathfinder.sensor_connection_observation_evidence` — migration 0008

FK from derived connection to the exact original packet observation.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `connection_id` | `uuid` | Required | connection id |
| `observation_at` | `timestamptz` | Required | observation at |
| `observation_id` | `uuid` | Required | observation id |
| `evidence_role` | `text` | Required | How referenced source evidence supports correlation |

### `pathfinder.sensor_connection_conntrack_evidence` — migration 0008

FK from derived connection to the exact original conntrack event.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `connection_id` | `uuid` | Required | connection id |
| `conntrack_at` | `timestamptz` | Required | conntrack at |
| `event_id` | `uuid` | Required | event id |
| `evidence_role` | `text` | Required | How referenced source evidence supports correlation |

### `pathfinder.sensor_enrichment_name` — migration 0011

Ordered source/destination enrichment names provided by the sensor; composite FK to observation.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Source observation at |
| `observation_id` | `uuid` | Required | Source observation id |
| `name_side` | `integer` | Required | Source-name (1) or destination-name (2) collection |
| `name_ordinal` | `integer` | Required | Original zero-based name ordinal |
| `name_observed_at` | `timestamptz` | Required | Source name observed at |
| `name_observed_nanosecond` | `integer` | Required | Source name timestamp nanosecond component |
| `name_source` | `text` | Required | Source name source |
| `name_value` | `text` | Required | Source name value |

### `pathfinder.sensor_health_interface` — migration 0011

Original per-interface capture counters and source socket/timestamp status; FK to health.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `health_id` | `uuid` | Required | Source health id |
| `interface_ordinal` | `integer` | Required | Source interface ordinal (zero-based original order) |
| `interface_name` | `text` | Required | Source interface name |
| `decode_rejected` | `numeric(20,0)` | Required | Source decode rejected |
| `kernel_drops` | `numeric(20,0)` | Required | Source kernel drops |
| `kernel_packets` | `numeric(20,0)` | Required | Source kernel packets |
| `kernel_statistics_status` | `text` | Required | Source kernel statistics status |
| `kernel_timestamped_frames` | `numeric(20,0)` | Required | Source kernel timestamped frames |
| `observations_decoded` | `numeric(20,0)` | Required | Source observations decoded |
| `observations_queued` | `numeric(20,0)` | Required | Source observations queued |
| `socket_receive_buffer_bytes` | `integer` | Required | Source socket receive buffer bytes |
| `socket_receive_buffer_mode` | `text` | Required | Source socket receive buffer mode |
| `socket_receive_buffer_requested` | `integer` | Required | Source socket receive buffer requested |
| `timestamp_control_failures` | `numeric(20,0)` | Required | Source timestamp control failures |
| `timestamp_mode` | `text` | Required | Source timestamp mode |
| `userspace_frames` | `numeric(20,0)` | Required | Source userspace frames |
| `userspace_timestamp_fallback_frames` | `numeric(20,0)` | Required | Source userspace timestamp fallback frames |

### `pathfinder.sensor_health_storage` — migration 0011

Original source storage measurements by storage kind; FK to health.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `health_id` | `uuid` | Required | Source health id |
| `storage_kind` | `integer` | Required | Source storage category discriminator (1–3) |
| `active_bytes` | `numeric(20,0)` | Required | Source active bytes |
| `completed_bytes` | `numeric(20,0)` | Required | Source completed bytes |
| `completed_segments` | `integer` | Required | Source completed segments |
| `compressed_segments` | `integer` | Required | Source compressed segments |
| `compression_active` | `integer` | Required | Source compression active |
| `compression_backlog` | `integer` | Required | Source compression backlog |
| `compression_completed` | `numeric(20,0)` | Required | Source compression completed |
| `compression_failures` | `numeric(20,0)` | Required | Source compression failures |
| `compression_mode` | `text` | Required | Source compression mode |
| `raw_completed_segments` | `integer` | Required | Source raw completed segments |
| `retention_deletes` | `numeric(20,0)` | Required | Source retention deletes |

### `pathfinder.sensor_health_lifecycle` — migration 0011

Original producer lifecycle entries; FK to health.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `health_id` | `uuid` | Required | Source health id |
| `lifecycle_ordinal` | `integer` | Required | Source lifecycle ordinal (zero-based original order) |
| `stream` | `text` | Required | Source stream |
| `state` | `text` | Required | Source state |
| `since_at` | `timestamptz` | Required | Source since at |
| `since_nanosecond` | `integer` | Required | Original lifecycle timestamp nanosecond component |
| `pressure_retries` | `numeric(20,0)` | Required | Source pressure retries |
| `pressure_expired` | `numeric(20,0)` | Required | Source pressure expired |

## Evidence and replay invariants

- The `sensor_batch(sensor_id,stream,wire_batch_id)` unique constraint scopes sender retries. The indexing code must compare stored hashes and counts; SQL uniqueness alone cannot detect a conflicting payload silently ignored by an unsafe `ON CONFLICT DO NOTHING`.
- An ingestion transaction must insert **all** evidence rows and DNS/identity children, check complete counts and source checksums, then insert `sensor_batch_index_completion` before committing. A custody receipt alone must not be interpreted as indexed SoR acceptance.
- Source ordinal and (for time partitions) observation timestamp help preserve identity; do **not** merge repeated five-tuples or two interfaces into one source observation.
- Connection rows are *derived* and versioned. Evidence tables hold the authoritative sensor records, including unmatched DNAT, disconnected conntrack lifecycle events and health loss data.
- Conntrack id is not globally unique; even a complete tuple does not prove a connection lifetime without event timing, NAT and vantage evidence.
- Identity histories use the snapshot observed_at and expected_interval_seconds, and honor lease expiry. A current IP assignment is not retroactively authoritative.
- Health counters are cumulative within a capture session. Capture restart resets their comparison baseline. Kernel drops and decode-reject counters are preserved in sensor_health_interface.
- Live C220 acceptance is documented in [SENSOR-SOR-ACCEPTANCE.md](../../docs/SENSOR-SOR-ACCEPTANCE.md). Exact SQL equality, durable B proof and matching receiver retirement protect custody; aggregate counts alone are not sufficient.

## Partitioning and index policy

Observation is flat with the primary key, unique `(batch_id, record_ordinal, observed_at)` and timestamp BRIN. The incoming DNS/enrichment and existing evidence FKs and original constraints/grants are preserved. Conntrack retains daily range partitions and default partition, primary key, batch-record-time uniqueness and timestamp BRIN. Maintain future conntrack partitions and monitor default partition, capacity, vacuum and WAL. Reporting-only indexes and derived analysis are excluded from the live evidence path. See [relational contract](RELATIONAL-SOR.md). Migrations 0011–0014 are explicit development-clone-only schema steps; do not apply empty-clone steps to populated evidence.

## Candidate protocol extension (explicitly guarded development deployment)

These tables are sparse typed children of the existing observation key. The control root exists only when a wire extension exists; its selected kind and child counts are proof obligations for A/B. Arbitrary UTF-8 protocol text is stored as bytea to preserve embedded NUL; hex fields store original decoded octets. Scalar arrays are native typed arrays; repeated structured records have ordinal-keyed tables. A required list count is NULL for a nil list and zero for an initialized empty list. Optional list omission is normalized to zero. Nullable embedded fields require their explicit presence flags to reconstruct the source. DHCPv6 recursive typed message and option tables are defined in 0016. No runtime grants or reporting indexes are enabled by this migration. All 34 candidate tables are range-partitioned by observation_at after the base retention cutover; UTC day bounds follow the base cohort.

### `pathfinder.sensor_observation_control` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `frame_state` | `text` | Nullable | Non-complete framing state; NULL means complete |
| `vlan_count` | `integer` | Required | Ordered VLAN tag count |
| `fragment_present` | `boolean` | Required | IP fragment block presence |
| `protocol_kind` | `text` | Nullable | Selected typed protocol block |

### `pathfinder.sensor_observation_vlan_tag` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `tpid` | `integer` | Required | VLANTag.TPID |
| `tci` | `integer` | Required | VLANTag.TCI |

### `pathfinder.sensor_observation_fragment` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `offset_units` | `integer` | Required | IPFragment.OffsetUnits |
| `more` | `boolean` | Required | IPFragment.More |
| `identification` | `bigint` | Required | IPFragment.Identification |

### `pathfinder.sensor_observation_stp` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `encapsulation` | `text` | Required | SpanningTree.Encapsulation |
| `state` | `text` | Required | SpanningTree.State |
| `header_present` | `boolean` | Required | Presence of SpanningTree.Header |
| `header_protocol_id` | `integer` | Nullable | BPDUHeader.ProtocolID |
| `header_version` | `integer` | Nullable | BPDUHeader.Version |
| `header_type` | `integer` | Nullable | BPDUHeader.Type |
| `configuration_present` | `boolean` | Required | Presence of SpanningTree.Configuration |
| `configuration_flags` | `integer` | Nullable | BPDUConfiguration.Flags |
| `configuration_root_priority_system_id` | `integer` | Nullable | BridgeID.PrioritySystemID |
| `configuration_root_mac` | `macaddr` | Nullable | BridgeID.MAC |
| `configuration_root_path_cost` | `bigint` | Nullable | BPDUConfiguration.RootPathCost |
| `configuration_bridge_priority_system_id` | `integer` | Nullable | BridgeID.PrioritySystemID |
| `configuration_bridge_mac` | `macaddr` | Nullable | BridgeID.MAC |
| `configuration_port_id` | `integer` | Nullable | BPDUConfiguration.PortID |
| `configuration_message_age_256s` | `integer` | Nullable | BPDUConfiguration.MessageAge |
| `configuration_max_age_256s` | `integer` | Nullable | BPDUConfiguration.MaxAge |
| `configuration_hello_time_256s` | `integer` | Nullable | BPDUConfiguration.HelloTime |
| `configuration_forward_delay_256s` | `integer` | Nullable | BPDUConfiguration.ForwardDelay |
| `version1_length` | `integer` | Nullable | SpanningTree.Version1Length |
| `mstp_present` | `boolean` | Required | Presence of SpanningTree.MSTP |
| `mstp_version3_length` | `integer` | Nullable | MSTP.Version3Length |
| `mstp_format_selector` | `integer` | Nullable | MSTP.FormatSelector |
| `mstp_configuration_name_hex` | `bytea` | Nullable | MSTP.ConfigurationNameHex (decoded hexadecimal octets) |
| `mstp_revision` | `integer` | Nullable | MSTP.Revision |
| `mstp_digest_hex` | `bytea` | Nullable | MSTP.DigestHex (decoded hexadecimal octets) |
| `mstp_internal_root_path_cost` | `bigint` | Nullable | MSTP.InternalRootPathCost |
| `mstp_cist_bridge_priority_system_id` | `integer` | Nullable | BridgeID.PrioritySystemID |
| `mstp_cist_bridge_mac` | `macaddr` | Nullable | BridgeID.MAC |
| `mstp_remaining_hops` | `integer` | Nullable | MSTP.RemainingHops |
| `mstp_instances_count` | `integer` | Nullable | Ordered MSTP.Instances count; NULL preserves required nil list |
| `originating_vlan` | `integer` | Nullable | SpanningTree.OriginatingVLAN |

### `pathfinder.sensor_observation_stp_mstp_instances` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `flags` | `integer` | Required | MSTPInstance.Flags |
| `regional_root_priority_system_id` | `integer` | Required | BridgeID.PrioritySystemID |
| `regional_root_mac` | `macaddr` | Required | BridgeID.MAC |
| `internal_root_path_cost` | `bigint` | Required | MSTPInstance.InternalRootPathCost |
| `bridge_priority` | `integer` | Required | MSTPInstance.BridgePriority |
| `port_priority` | `integer` | Required | MSTPInstance.PortPriority |
| `remaining_hops` | `integer` | Required | MSTPInstance.RemainingHops |

### `pathfinder.sensor_observation_cdp` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | CDP.State |
| `header_present` | `boolean` | Required | Presence of CDP.Header |
| `header_version` | `integer` | Nullable | CDPHeader.Version |
| `header_ttl_seconds` | `integer` | Nullable | CDPHeader.TTLSeconds |
| `header_checksum` | `integer` | Nullable | CDPHeader.Checksum |
| `tlvs_count` | `integer` | Nullable | Ordered CDP.TLVs count; NULL preserves required nil list |

### `pathfinder.sensor_observation_cdp_tlvs` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `type` | `integer` | Required | CDPTLV.Type |
| `length` | `integer` | Required | CDPTLV.Length |
| `state` | `text` | Required | CDPTLV.State |
| `text` | `bytea` | Nullable | CDPTLV.Text (exact UTF-8 octets) |
| `text_hex` | `bytea` | Nullable | CDPTLV.TextHex (decoded hexadecimal octets) |
| `capabilities` | `bigint` | Nullable | CDPTLV.Capabilities |
| `native_vlan` | `integer` | Nullable | CDPTLV.NativeVLAN |
| `duplex` | `integer` | Nullable | CDPTLV.Duplex |
| `mtu` | `bigint` | Nullable | CDPTLV.MTU |
| `address_count` | `bigint` | Nullable | CDPTLV.AddressCount |
| `addresses_count` | `integer` | Required | Ordered CDPTLV.Addresses count; NULL preserves required nil list |

### `pathfinder.sensor_observation_cdp_tlvs_addresses` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `ordinal_2` | `integer` | Required | Zero-based ordered child position |
| `protocol_type` | `integer` | Required | CDPAddress.ProtocolType |
| `protocol_hex` | `bytea` | Required | CDPAddress.ProtocolHex (decoded hexadecimal octets) |
| `address_length` | `integer` | Required | CDPAddress.AddressLength |
| `ip` | `inet` | Nullable | CDPAddress.IP |
| `state` | `text` | Required | CDPAddress.State |

### `pathfinder.sensor_observation_lldp` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | LLDP.State |
| `tlvs_count` | `integer` | Nullable | Ordered LLDP.TLVs count; NULL preserves required nil list |

### `pathfinder.sensor_observation_lldp_tlvs` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `type` | `integer` | Required | LLDPTLV.Type |
| `length` | `integer` | Required | LLDPTLV.Length |
| `state` | `text` | Required | LLDPTLV.State |
| `identifier_present` | `boolean` | Required | Presence of LLDPTLV.Identifier |
| `identifier_subtype` | `integer` | Nullable | LLDPIdentifier.Subtype |
| `identifier_value_hex` | `bytea` | Nullable | LLDPIdentifier.ValueHex (decoded hexadecimal octets) |
| `identifier_mac` | `macaddr` | Nullable | LLDPIdentifier.MAC |
| `identifier_ip` | `inet` | Nullable | LLDPIdentifier.IP |
| `identifier_text` | `bytea` | Nullable | LLDPIdentifier.Text (exact UTF-8 octets) |
| `text` | `bytea` | Nullable | LLDPTLV.Text (exact UTF-8 octets) |
| `text_hex` | `bytea` | Nullable | LLDPTLV.TextHex (decoded hexadecimal octets) |
| `ttl_seconds` | `integer` | Nullable | LLDPTLV.TTLSeconds |
| `capabilities_present` | `boolean` | Required | Presence of LLDPTLV.Capabilities |
| `capabilities_supported` | `integer` | Nullable | LLDPCapabilities.Supported |
| `capabilities_enabled` | `integer` | Nullable | LLDPCapabilities.Enabled |
| `management_present` | `boolean` | Required | Presence of LLDPTLV.Management |
| `management_address_family` | `integer` | Nullable | LLDPManagement.AddressFamily |
| `management_address_hex` | `bytea` | Nullable | LLDPManagement.AddressHex (decoded hexadecimal octets) |
| `management_ip` | `inet` | Nullable | LLDPManagement.IP |
| `management_interface_subtype` | `integer` | Nullable | LLDPManagement.InterfaceSubtype |
| `management_interface_number` | `bigint` | Nullable | LLDPManagement.InterfaceNumber |
| `management_oid_hex` | `bytea` | Nullable | LLDPManagement.OIDHex (decoded hexadecimal octets) |
| `organization_present` | `boolean` | Required | Presence of LLDPTLV.Organization |
| `organization_oui` | `bigint` | Nullable | LLDPOrganization.OUI |
| `organization_subtype` | `integer` | Nullable | LLDPOrganization.Subtype |
| `organization_port_vlan` | `integer` | Nullable | LLDPOrganization.PortVLAN |
| `organization_med_capabilities` | `integer` | Nullable | LLDPOrganization.MEDCapabilities |
| `organization_med_device_class` | `integer` | Nullable | LLDPOrganization.MEDDeviceClass |
| `organization_med_policy_present` | `boolean` | Nullable | Presence of LLDPOrganization.MEDPolicy |
| `organization_med_policy_application` | `integer` | Nullable | LLDPMEDPolicy.Application |
| `organization_med_policy_unknown` | `boolean` | Nullable | LLDPMEDPolicy.Unknown |
| `organization_med_policy_tagged` | `boolean` | Nullable | LLDPMEDPolicy.Tagged |
| `organization_med_policy_reserved` | `boolean` | Nullable | LLDPMEDPolicy.Reserved |
| `organization_med_policy_vlan` | `integer` | Nullable | LLDPMEDPolicy.VLAN |
| `organization_med_policy_priority` | `integer` | Nullable | LLDPMEDPolicy.Priority |
| `organization_med_policy_dscp` | `integer` | Nullable | LLDPMEDPolicy.DSCP |

### `pathfinder.sensor_observation_dhcp_v4` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | DHCPv4.State |
| `header_present` | `boolean` | Required | Presence of DHCPv4.Header |
| `header_operation` | `integer` | Nullable | DHCPv4Header.Operation |
| `header_hardware_type` | `integer` | Nullable | DHCPv4Header.HardwareType |
| `header_hardware_length` | `integer` | Nullable | DHCPv4Header.HardwareLength |
| `header_hops` | `integer` | Nullable | DHCPv4Header.Hops |
| `header_transaction_id` | `bigint` | Nullable | DHCPv4Header.TransactionID |
| `header_seconds` | `integer` | Nullable | DHCPv4Header.Seconds |
| `header_flags` | `integer` | Nullable | DHCPv4Header.Flags |
| `header_client_ip` | `inet` | Nullable | DHCPv4Header.ClientIP |
| `header_your_ip` | `inet` | Nullable | DHCPv4Header.YourIP |
| `header_server_ip` | `inet` | Nullable | DHCPv4Header.ServerIP |
| `header_relay_ip` | `inet` | Nullable | DHCPv4Header.RelayIP |
| `header_hardware_address_hex` | `bytea` | Nullable | DHCPv4Header.HardwareAddressHex (decoded hexadecimal octets) |
| `options_count` | `integer` | Nullable | Ordered DHCPv4.Options count; NULL preserves required nil list |

### `pathfinder.sensor_observation_dhcp_v4_options` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `area` | `text` | Required | DHCPv4Option.Area |
| `code` | `integer` | Required | DHCPv4Option.Code |
| `length` | `integer` | Required | DHCPv4Option.Length |
| `state` | `text` | Required | DHCPv4Option.State |
| `number` | `bigint` | Nullable | DHCPv4Option.Number |
| `addresses` | `inet[]` | Nullable | DHCPv4Option.Addresses |
| `text` | `bytea` | Nullable | DHCPv4Option.Text (exact UTF-8 octets) |
| `text_hex` | `bytea` | Nullable | DHCPv4Option.TextHex (decoded hexadecimal octets) |
| `identifier_hex` | `bytea` | Nullable | DHCPv4Option.IdentifierHex (decoded hexadecimal octets) |
| `requested_options` | `bytea` | Nullable | DHCPv4Option.RequestedOptions |

### `pathfinder.sensor_observation_nd` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | NeighborDiscovery.State |
| `type` | `integer` | Required | NeighborDiscovery.Type |
| `code` | `integer` | Nullable | NeighborDiscovery.Code |
| `checksum` | `integer` | Nullable | NeighborDiscovery.Checksum |
| `reserved` | `bigint` | Nullable | NeighborDiscovery.Reserved |
| `target` | `inet` | Nullable | NeighborDiscovery.Target |
| `destination` | `inet` | Nullable | NeighborDiscovery.Destination |
| `router_present` | `boolean` | Required | Presence of NeighborDiscovery.Router |
| `router_current_hop_limit` | `integer` | Nullable | NDRouterAdvertisement.CurrentHopLimit |
| `router_flags` | `integer` | Nullable | NDRouterAdvertisement.Flags |
| `router_router_lifetime_seconds` | `integer` | Nullable | NDRouterAdvertisement.RouterLifetimeSeconds |
| `router_reachable_time_ms` | `bigint` | Nullable | NDRouterAdvertisement.ReachableTimeMS |
| `router_retrans_timer_ms` | `bigint` | Nullable | NDRouterAdvertisement.RetransTimerMS |
| `advertisement_flags` | `bigint` | Nullable | NeighborDiscovery.AdvertisementFlags |
| `options_count` | `integer` | Nullable | Ordered NeighborDiscovery.Options count; NULL preserves required nil list |

### `pathfinder.sensor_observation_nd_options` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `type` | `integer` | Required | NDOption.Type |
| `length_units` | `integer` | Required | NDOption.LengthUnits |
| `state` | `text` | Required | NDOption.State |
| `link_address_hex` | `bytea` | Nullable | NDOption.LinkAddressHex (decoded hexadecimal octets) |
| `prefix` | `inet` | Nullable | NDOption.Prefix |
| `prefix_length` | `integer` | Nullable | NDOption.PrefixLength |
| `flags` | `integer` | Nullable | NDOption.Flags |
| `valid_lifetime` | `bigint` | Nullable | NDOption.ValidLifetime |
| `preferred_lifetime` | `bigint` | Nullable | NDOption.PreferredLifetime |
| `lifetime` | `bigint` | Nullable | NDOption.Lifetime |
| `mtu` | `bigint` | Nullable | NDOption.MTU |
| `addresses` | `inet[]` | Nullable | NDOption.Addresses |
| `names` | `bytea[]` | Nullable | NDOption.Names |

### `pathfinder.sensor_observation_eapol` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | EAPOL.State |
| `version` | `integer` | Nullable | EAPOL.Version |
| `packet_type` | `integer` | Nullable | EAPOL.PacketType |
| `body_length` | `integer` | Nullable | EAPOL.BodyLength |
| `eap_present` | `boolean` | Required | Presence of EAPOL.EAP |
| `eap_code` | `integer` | Nullable | EAPHeader.Code |
| `eap_identifier` | `integer` | Nullable | EAPHeader.Identifier |
| `eap_length` | `integer` | Nullable | EAPHeader.Length |
| `eap_method` | `integer` | Nullable | EAPHeader.Method |
| `eap_expanded_vendor_id` | `bigint` | Nullable | EAPHeader.ExpandedVendorID |
| `eap_expanded_vendor_type` | `bigint` | Nullable | EAPHeader.ExpandedVendorType |
| `eap_identity_length` | `integer` | Nullable | EAPHeader.IdentityLength |
| `key_descriptor_type` | `integer` | Nullable | EAPOL.KeyDescriptorType |

### `pathfinder.sensor_observation_radius` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | RADIUS.State |
| `header_present` | `boolean` | Required | Presence of RADIUS.Header |
| `header_code` | `integer` | Nullable | RADIUSHeader.Code |
| `header_identifier` | `integer` | Nullable | RADIUSHeader.Identifier |
| `header_length` | `integer` | Nullable | RADIUSHeader.Length |
| `attributes_count` | `integer` | Nullable | Ordered RADIUS.Attributes count; NULL preserves required nil list |

### `pathfinder.sensor_observation_radius_attributes` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `type` | `integer` | Required | RADIUSAttribute.Type |
| `length` | `integer` | Required | RADIUSAttribute.Length |
| `state` | `text` | Required | RADIUSAttribute.State |
| `text` | `bytea` | Nullable | RADIUSAttribute.Text (exact UTF-8 octets) |
| `text_hex` | `bytea` | Nullable | RADIUSAttribute.TextHex (decoded hexadecimal octets) |
| `number` | `bigint` | Nullable | RADIUSAttribute.Number |
| `address` | `inet` | Nullable | RADIUSAttribute.Address |
| `vendor_id` | `bigint` | Nullable | RADIUSAttribute.VendorID |

### `pathfinder.sensor_observation_llmnr` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `protocol` | `text` | Required | LocalName.Protocol |
| `state` | `text` | Required | LocalName.State |
| `header_present` | `boolean` | Required | Presence of LocalName.Header |
| `header_id` | `integer` | Nullable | LocalNameHeader.ID |
| `header_flags` | `integer` | Nullable | LocalNameHeader.Flags |
| `header_question_count` | `integer` | Nullable | LocalNameHeader.QuestionCount |
| `header_answer_count` | `integer` | Nullable | LocalNameHeader.AnswerCount |
| `header_authority_count` | `integer` | Nullable | LocalNameHeader.AuthorityCount |
| `header_additional_count` | `integer` | Nullable | LocalNameHeader.AdditionalCount |
| `questions_count` | `integer` | Required | Ordered LocalName.Questions count; NULL preserves required nil list |
| `records_count` | `integer` | Required | Ordered LocalName.Records count; NULL preserves required nil list |

### `pathfinder.sensor_observation_llmnr_questions` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `name` | `bytea` | Required | LocalNameQuestion.Name (exact UTF-8 octets) |
| `type` | `integer` | Required | LocalNameQuestion.Type |
| `class` | `integer` | Required | LocalNameQuestion.Class |

### `pathfinder.sensor_observation_llmnr_records` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `section` | `text` | Required | LocalNameRecord.Section |
| `name` | `bytea` | Required | LocalNameRecord.Name (exact UTF-8 octets) |
| `type` | `integer` | Required | LocalNameRecord.Type |
| `class` | `integer` | Required | LocalNameRecord.Class |
| `ttl` | `bigint` | Required | LocalNameRecord.TTL |
| `length` | `integer` | Required | LocalNameRecord.Length |
| `state` | `text` | Required | LocalNameRecord.State |
| `addresses` | `inet[]` | Nullable | LocalNameRecord.Addresses |
| `target` | `bytea` | Nullable | LocalNameRecord.Target (exact UTF-8 octets) |
| `nb_addresses_count` | `integer` | Required | Ordered LocalNameRecord.NBAddresses count; NULL preserves required nil list |

### `pathfinder.sensor_observation_llmnr_records_nb_addresses` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `ordinal_2` | `integer` | Required | Zero-based ordered child position |
| `flags` | `integer` | Required | NBAddress.Flags |
| `ip` | `inet` | Required | NBAddress.IP |

### `pathfinder.sensor_observation_nbns` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `protocol` | `text` | Required | LocalName.Protocol |
| `state` | `text` | Required | LocalName.State |
| `header_present` | `boolean` | Required | Presence of LocalName.Header |
| `header_id` | `integer` | Nullable | LocalNameHeader.ID |
| `header_flags` | `integer` | Nullable | LocalNameHeader.Flags |
| `header_question_count` | `integer` | Nullable | LocalNameHeader.QuestionCount |
| `header_answer_count` | `integer` | Nullable | LocalNameHeader.AnswerCount |
| `header_authority_count` | `integer` | Nullable | LocalNameHeader.AuthorityCount |
| `header_additional_count` | `integer` | Nullable | LocalNameHeader.AdditionalCount |
| `questions_count` | `integer` | Required | Ordered LocalName.Questions count; NULL preserves required nil list |
| `records_count` | `integer` | Required | Ordered LocalName.Records count; NULL preserves required nil list |

### `pathfinder.sensor_observation_nbns_questions` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `name` | `bytea` | Required | LocalNameQuestion.Name (exact UTF-8 octets) |
| `type` | `integer` | Required | LocalNameQuestion.Type |
| `class` | `integer` | Required | LocalNameQuestion.Class |

### `pathfinder.sensor_observation_nbns_records` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `section` | `text` | Required | LocalNameRecord.Section |
| `name` | `bytea` | Required | LocalNameRecord.Name (exact UTF-8 octets) |
| `type` | `integer` | Required | LocalNameRecord.Type |
| `class` | `integer` | Required | LocalNameRecord.Class |
| `ttl` | `bigint` | Required | LocalNameRecord.TTL |
| `length` | `integer` | Required | LocalNameRecord.Length |
| `state` | `text` | Required | LocalNameRecord.State |
| `addresses` | `inet[]` | Nullable | LocalNameRecord.Addresses |
| `target` | `bytea` | Nullable | LocalNameRecord.Target (exact UTF-8 octets) |
| `nb_addresses_count` | `integer` | Required | Ordered LocalNameRecord.NBAddresses count; NULL preserves required nil list |

### `pathfinder.sensor_observation_nbns_records_nb_addresses` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `ordinal_2` | `integer` | Required | Zero-based ordered child position |
| `flags` | `integer` | Required | NBAddress.Flags |
| `ip` | `inet` | Required | NBAddress.IP |

### `pathfinder.sensor_observation_eigrp` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | EIGRP.State |
| `header_present` | `boolean` | Required | Presence of EIGRP.Header |
| `header_version` | `integer` | Nullable | EIGRPHeader.Version |
| `header_opcode` | `integer` | Nullable | EIGRPHeader.Opcode |
| `header_checksum` | `integer` | Nullable | EIGRPHeader.Checksum |
| `header_flags` | `bigint` | Nullable | EIGRPHeader.Flags |
| `header_sequence` | `bigint` | Nullable | EIGRPHeader.Sequence |
| `header_acknowledgment` | `bigint` | Nullable | EIGRPHeader.Acknowledgment |
| `header_virtual_router_id` | `integer` | Nullable | EIGRPHeader.VirtualRouterID |
| `header_autonomous_system` | `integer` | Nullable | EIGRPHeader.AutonomousSystem |
| `tlvs_count` | `integer` | Nullable | Ordered EIGRP.TLVs count; NULL preserves required nil list |

### `pathfinder.sensor_observation_eigrp_tlvs` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `type` | `integer` | Required | EIGRPTLV.Type |
| `length` | `integer` | Required | EIGRPTLV.Length |
| `state` | `text` | Required | EIGRPTLV.State |
| `metric_coefficients` | `bytea` | Nullable | EIGRPTLV.MetricCoefficients |
| `hold_seconds` | `integer` | Nullable | EIGRPTLV.HoldSeconds |
| `software_version` | `bytea` | Nullable | EIGRPTLV.SoftwareVersion |
| `multicast_sequence` | `bigint` | Nullable | EIGRPTLV.MulticastSequence |

### `pathfinder.sensor_observation_ospf` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | OSPF.State |
| `header_present` | `boolean` | Required | Presence of OSPF.Header |
| `header_version` | `integer` | Nullable | OSPFHeader.Version |
| `header_type` | `integer` | Nullable | OSPFHeader.Type |
| `header_length` | `integer` | Nullable | OSPFHeader.Length |
| `header_router_id` | `inet` | Nullable | OSPFHeader.RouterID |
| `header_area_id` | `inet` | Nullable | OSPFHeader.AreaID |
| `header_checksum` | `integer` | Nullable | OSPFHeader.Checksum |
| `header_authentication_type` | `integer` | Nullable | OSPFHeader.AuthenticationType |
| `header_instance_id` | `integer` | Nullable | OSPFHeader.InstanceID |
| `hello_present` | `boolean` | Required | Presence of OSPF.Hello |
| `hello_network_mask` | `inet` | Nullable | OSPFHello.NetworkMask |
| `hello_interface_id` | `bigint` | Nullable | OSPFHello.InterfaceID |
| `hello_hello_interval` | `integer` | Nullable | OSPFHello.HelloInterval |
| `hello_dead_interval` | `bigint` | Nullable | OSPFHello.DeadInterval |
| `hello_options` | `bigint` | Nullable | OSPFHello.Options |
| `hello_priority` | `integer` | Nullable | OSPFHello.Priority |
| `hello_designated_router` | `inet` | Nullable | OSPFHello.DesignatedRouter |
| `hello_backup_designated_router` | `inet` | Nullable | OSPFHello.BackupDesignatedRouter |
| `hello_neighbors` | `inet[]` | Nullable | OSPFHello.Neighbors |

### `pathfinder.sensor_observation_igmp` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | IGMP.State |
| `type` | `integer` | Nullable | IGMP.Type |
| `code` | `integer` | Nullable | IGMP.Code |
| `checksum` | `integer` | Nullable | IGMP.Checksum |
| `group_address` | `inet` | Nullable | IGMP.Group |
| `query_flags` | `integer` | Nullable | IGMP.QueryFlags |
| `query_interval_code` | `integer` | Nullable | IGMP.QueryIntervalCode |
| `sources` | `inet[]` | Nullable | IGMP.Sources |
| `groups_count` | `integer` | Required | Ordered IGMP.Groups count; NULL preserves required nil list |

### `pathfinder.sensor_observation_igmp_groups` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `type` | `integer` | Required | IGMPGroup.Type |
| `address` | `inet` | Required | IGMPGroup.Address |
| `auxiliary_words` | `integer` | Required | IGMPGroup.AuxiliaryWords |
| `sources` | `inet[]` | Nullable | IGMPGroup.Sources |

### `pathfinder.sensor_observation_lacp` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `state` | `text` | Required | SlowProtocol.State |
| `subtype` | `integer` | Nullable | SlowProtocol.Subtype |
| `version` | `integer` | Nullable | SlowProtocol.Version |
| `tlvs_count` | `integer` | Required | Ordered SlowProtocol.TLVs count; NULL preserves required nil list |

### `pathfinder.sensor_observation_lacp_tlvs` — migration 0015

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `ordinal_1` | `integer` | Required | Zero-based ordered child position |
| `type` | `integer` | Required | LACPTLV.Type |
| `length` | `integer` | Required | LACPTLV.Length |
| `state` | `text` | Required | LACPTLV.State |
| `participant_present` | `boolean` | Required | Presence of LACPTLV.Participant |
| `participant_system_priority` | `integer` | Nullable | LACPParticipant.SystemPriority |
| `participant_system_mac` | `macaddr` | Nullable | LACPParticipant.SystemMAC |
| `participant_key` | `integer` | Nullable | LACPParticipant.Key |
| `participant_port_priority` | `integer` | Nullable | LACPParticipant.PortPriority |
| `participant_port` | `integer` | Nullable | LACPParticipant.Port |
| `participant_state` | `integer` | Nullable | LACPParticipant.State |
| `collector_max_delay` | `integer` | Nullable | LACPTLV.CollectorMaxDelay |


### `pathfinder.sensor_observation_dhcp_v6` — migration 0016

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `message_ordinal` | `integer` | Required | Zero-based message preorder; root is zero |
| `parent_message_ordinal` | `integer` | Nullable | Message containing the relay option |
| `parent_option_ordinal` | `integer` | Nullable | Option carrying this relay message |
| `state` | `text` | Required | Message decode state |
| `message_type` | `integer` | Nullable | Observed DHCPv6 message type |
| `transaction_id` | `integer` | Nullable | Observed unsigned 24-bit transaction ID |
| `relay_present` | `boolean` | Required | Relay header presence |
| `relay_hop_count` | `integer` | Nullable | Observed relay hop count |
| `relay_link_address` | `inet` | Nullable | Relay link address |
| `relay_peer_address` | `inet` | Nullable | Relay peer address |
| `option_count` | `integer` | Nullable | Top-level option count; NULL represents required nil list |

### `pathfinder.sensor_observation_dhcp_v6_option` — migration 0016

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `observation_at` | `timestamptz` | Required | Existing observation timestamp |
| `observation_id` | `uuid` | Required | Existing observation UUID |
| `message_ordinal` | `integer` | Required | Owning DHCPv6 message preorder |
| `option_ordinal` | `integer` | Required | Zero-based option preorder within its message |
| `parent_option_ordinal` | `integer` | Nullable | Containing option within the same message; NULL for top-level option |
| `sibling_ordinal` | `integer` | Required | Zero-based position in the original containing option list |
| `code` | `integer` | Required | Observed option code |
| `length` | `integer` | Required | Observed option body length |
| `state` | `text` | Required | Option decode state |
| `identifier_hex` | `bytea` | Nullable | Original client/server identifier octets |
| `iaid` | `bigint` | Nullable | Observed unsigned identity association ID |
| `t1` | `bigint` | Nullable | Renewal timer in seconds |
| `t2` | `bigint` | Nullable | Rebinding timer in seconds |
| `preferred_lifetime` | `bigint` | Nullable | Observed preferred lifetime in seconds |
| `valid_lifetime` | `bigint` | Nullable | Observed valid lifetime in seconds |
| `prefix_length` | `integer` | Nullable | Observed delegated prefix length |
| `addresses` | `inet[]` | Nullable | Ordered address or prefix claims; NULL represents omitted list |
| `status_code` | `integer` | Nullable | Observed status code |
| `requested_options` | `integer[]` | Nullable | Ordered requested option codes; NULL represents omitted list |
| `child_count` | `integer` | Required | Number of immediate nested options; zero represents omitted list |
| `relay_message_present` | `boolean` | Required | Nested relay message presence |

### `pathfinder.sensor_control_cohort` — migration 0017

Maintenance metadata, one row per provisioned UTC day; not an observation or writer target. Membership is changed atomically with partition provisioning.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `cohort_day` | `date` | Required | UTC observation cohort date |
| `members` | `text[]` | Required | Ordered explicitly provisioned control parent names |

### `pathfinder.sensor_control_demand` — migration 0018

Bounded maintenance demand for V7 sparse control partition provisioning. One row per UTC cohort day; requested parent names are bounded to the 34-table roster. This is scheduling metadata, not source evidence or a per-record queue. Demand and provisioned membership are distinct. See the guarded V7 maintenance and admission SQL for runtime privileges and provisioning.

| Column | PostgreSQL type | Null | Meaning / source mapping |
|---|---|---|---|
| `cohort_day` | `date` | Required | Finite UTC observation cohort date; primary key |
| `members` | `text[]` | Required | Requested control parent names, 1–34 non-null entries |
