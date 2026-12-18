# Active retained relational data dictionary

Physical DDL in [SQL directory](../sql/) and [package builder](../../dev/deploy/c220/build-retained-package.sh) governs exact types, constraints and generated children. [Foundation dictionary](DB-DATA-DICTIONARY.md) is wire column reference, not active writer roster.

| Relation | Meaning |
| --- | --- |
| pathfinder.sensor_batch | Authenticated original identity, stream, record_count, preserved_at, custody_reference, digest/size |
| pathfinder_a_stage.* | Typed parent/child templates; native physical slots generated from roster |
| pathfinder_a_stage.batch_completion | batch_id UUID, receipt_proof text SHA256, source_records bigint, committed_at, reclaimed_at timestamptz |
| pathfinder_slot_lab.slot | id, generation, enabled, state, source_records, source_bytes, opened_at |
| pathfinder_slot_lab.member | batch_id, slot_id, generation, source_records, source_bytes, receipt_proof, native, authorized_at, reclaimed_at |
| pathfinder_slot_lab.roster | Native typed table roster |
| pathfinder_c_retained.batch_completion | batch_id, receipt_proof, contract_sha256, source_records, summarized_records, individual_records, expired_records, committed_at |
| pathfinder_c_retained.observation_fact | fact_key bytea (32-byte SHA256), exact observation_fact_tuple |
| pathfinder_c_retained.observation_summary | bucket_start_ns, fact_key, first_ns, last_ns, occurrence_count; 300s bucket, PK bucket/fact |
| pathfinder_c_retained.observation_event | Individual typed V7 with exact original time, ordinal, identity and dependent DNS/enrichment/control children |
| pathfinder_c_retained.sensor_conntrack_event | Individual conntrack |
| pathfinder_c_retained.sensor_identity_snapshot / sensor_identity_endpoint | Individual identity and children |
| pathfinder_c_retained.sensor_health / sensor_health_interface / sensor_health_storage / sensor_health_lifecycle | Individual health and children |
| pathfinder_c_retained.sensor_wifi_fact / sensor_wifi_window | Exact Wi-Fi tuple and day/window/fact/event key; first/last ns, source_records, report_count |
| pathfinder_c_retained.sensor_bt_classic_fact / sensor_bt_classic_window | Classic Bluetooth equivalent |
| pathfinder_c_retained.sensor_ble_fact / sensor_ble_window | BLE equivalent |
| pathfinder_c_retained.wireless_reports | batch_id, source_reports, represented_reports, expired_reports |
| pathfinder_c_retained.expired_day / creation_floor | Durable expiry/no-resurrection boundary |

Wire field maps: [network](../../../docs/SENSOR-DATA-MAP.md), [wireless](../../../docs/WIRELESS-DATA-MAP.md). Exact summary tuple and eligibility: [relational-c-v7.sql](../sql/relational-c-v7.sql), [observation storage](../sql/relational-c-observation-storage.sql); generated V7 children from v7_children(). [Individual DDL](../sql/relational-c-individual.sql), [wireless DDL](../sql/relational-c-wireless.sql), [slot DDL](../sql/relational-a-slot-prototype.sql), [A completion](../sql/relational-a-completion.sql), [reclaim](../sql/relational-a-reclaim.sql), [expiry](../sql/relational-c-expiration.sql). Wireless all-zero event_id identifies summary; nonzero preserves individual batch/ordinal. Counts do not preserve intermediate times. B/C proof files and completion ledgers are not duplicate evidence. Fresh base SQL order must be followed by explicitly authorized, identity-bound native slot provisioning and its read-only gate; never replay either on an active native database. Live catalog reconciliation remains required for release.
