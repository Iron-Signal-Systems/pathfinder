# Pathfinder backend architecture

**Current development deployment:** C220, FreeBSD 15.1, PostgreSQL 18.6, isolated `pathfinder_c1_clone`. No production release. The matched five-stream Pi lab deployment passed initial delivery and ingestion on 2026-12-09; see [native integration evidence](../../docs/WIRELESS-INTEGRATION-20261209.md).

## Deployed development architecture

The C220 development deployment uses the shared V7 receiver and one PostgreSQL SoR with A/B verification and automated tiered retention. The previous correlation engine is not an accepted current runtime; its redesign is separate. OPTIC is independent. No general release or complete hardware acceptance is implied.

```mermaid
flowchart TD
  S["Gateway + Pi sensors"] --> R["mTLS receiver / durable READY"]
  R --> A["A: atomic typed ingestion"]
  A --> D[("Shared PostgreSQL SoR")]
  R --> B["B: independent source verification"]
  D --> B
  B --> C["Exact proof / custody reclamation"]
  D --> M["Retention maintenance"]
  M --> T["FAST → WARM → COLD → expiry"]
```

Receiver authenticates certificate URI identity and current CRL, validates each original's wire contract, encoded and raw lengths/digests, line counts and source record constraints. It preserves original bytes in durable READY; response is a custody receipt, not SQL or B acceptance. Streaming decode uses bounded buffers; bounded small-batch admission may use buffered validation. Never acknowledge non-durable data. No shared A/B projection or SQL writer in receiver.

A owns a persistent SQL connection per worker. It accepts original identity and exact source ordinal, builds native typed projection in windows of at most 4,096 records / 8 MiB source and bounded COPY preparation, writes parent then applicable children, checks source digest/count/time range and records completion in the same original-batch transaction. Normal streaming receipts supply validated timestamp bounds; receipts without timestamp bounds require a bounded summary pass. A replay confirms exact existing original identity rather than inserting twice. No generation barrier or record splitting into separately committed batches.

B owns independent persistent read-only connections. Each original is independently reconstructed in bounded windows and compared to every typed field and child row using ordered forward SQL cursors within one repeatable-read read-only snapshot. Table-specific cursor names prevent statement-cache collisions across evidence families. Missing A completion is scheduling deferral. Extra/missing/changed rows, schema drift or identity mismatch fail verification. B publishes exact verification proof only after successful comparison and durable checkpoint. Receiver retires custody after matching proof, or a separately validated mixed/expired retention disposition; the latter is not full relational acceptance. Durable retired identities prevent conflicting replay. No bypass or elapsed-time deletion of unproven transport custody.

## Evidence and storage

| Family | Wire version | Authoritative relational tables |
|---|---|---|
| observations | 7 (6 retained/admitted as compatible) | sensor_observation, DNS/enrichment children, 34 sparse V7 control relations |
| conntrack | 1 | sensor_conntrack_event |
| identity | 1 | sensor_identity_snapshot, sensor_identity_endpoint |
| health | 2 | sensor_health, sensor_health_interface, sensor_health_storage, sensor_health_lifecycle |
| wifi | 1 | sensor_wifi_observation, sensor_wifi_fact, sensor_wifi_suite, sensor_wifi_ie |
| bluetooth_classic | 1 | sensor_bt_classic_observation, sensor_bt_classic_fact, sensor_bt_classic_service, sensor_bt_classic_eir |
| bluetooth_le | 1 | sensor_ble_observation, sensor_ble_fact, sensor_ble_service, sensor_ble_manufacturer, sensor_ble_ad |

Wireless A resolves immutable exact facts in bounded transaction-local staging (A requires database TEMPORARY). B uses independent typed readback under the existing read-only role. Canonical Wi-Fi cache_read evidence is not RF observation time and is excluded from staged RF extraction. See [wireless data map](../../docs/WIRELESS-DATA-MAP.md).

All families use sensor, sensor_batch and sensor_batch_index_completion identities; segment reference is optional. Preserve source-provided names, timestamps, multiplicity, null/empty distinctions and unsigned counters. No raw JSONB payload columns in active sensor evidence. Observations and conntrack use daily range partitions; V7 control descendants use sparse dependency-aware cohorts. Derived correlation resides in pathfinder_correlation within the same database. See [data map](../../docs/SENSOR-DATA-MAP.md) and [retention](OBSERVATION-RETENTION.md). Original batch count 1–1,000,000; raw safety limit 1 GiB and container wire limit 4 GiB. See [dictionary](../sor/docs/DB-DATA-DICTIONARY.md).

## Physical topology and reboot

```mermaid
flowchart TB
 H["C220 / fast ZFS"] --> N["net-core jail"]
 N --> R
 N --> P
 subgraph RJ["pathfinder-receiver · 172.20.10.11"]
 R["Receiver · TCP 9443 mTLS"]
 Q["Receiver-owned READY custody"]
 R --> Q
 M["Read-only verification proof mount"]
 M --> R
 end
 subgraph SJ["pathfinder-sor · 172.20.10.12"]
 P["PostgreSQL 18.6 · Unix /tmp"]
 A["A · evidence writer"]
 B["B · read-only verifier"]
 QR["Read-only READY mount"]
 V["Verifier-owned proof custody"]
 QR --> A
 QR --> B
 A --> P
 P --> B
 B --> V
 end
 Q -->|nullfs RO| QR
 V -->|nullfs RO| M
 H -->|persistent pgdata / pgwal| P
```

Both jails depend on net-core; both mount persistent host directories before rc startup. No circular dependency on peer service initialization. A/B require NETWORKING and postgresql. READY is receiver-owned, proof directory B-owned, private 0700 state directories independent. The current SoR uses FAST pg_default, WARM pf_warm and COLD pf_cold; maintenance runs in the SoR jail. No archive read prerequisite. Service logs are root-owned. Exact current service names, filesystem paths, database and role identifiers are defined in [deployment](../dev/deploy/c220/INSTALL.md).

## Operating limits and acceptance

Receiver 1–8; A and B independently 1–16; A growth CPU threshold 85%, B 75%, receiver 75%. Adaptive scaling follows eligible work and measured throughput with CPU headroom; idle capacity shrinks. A/B scan bounded work and reconcile hints, no guaranteed instantaneous cross-side scheduling. Target sustained 50k records/s, stretch 100k, final B lag ≤60s (preferred ≤30s). Sustained concurrent end-to-end throughput and final lag remain acceptance gates. See [acceptance](SENSOR-SOR-ACCEPTANCE.md) for exact scope and remaining gates.
