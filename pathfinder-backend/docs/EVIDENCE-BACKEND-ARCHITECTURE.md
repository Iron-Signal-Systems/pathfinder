# Pathfinder backend architecture

**Current development deployment:** C220, FreeBSD 15.1, PostgreSQL 18.6, isolated `pathfinder_c1_clone`. No production release or sensor acceptance implied.

## Approved next architecture

The [observation retention contract](OBSERVATION-RETENTION.md) supersedes the archive-dependent correlation design on this development branch. The diagrams and pipeline below describe the existing ingest foundation, not a claim that tiered observation retention is installed. Target: one SoR, correlation near ingestion, FAST 2 days, WARM through day 7, compressed COLD through day 90, policy expiration. No separate correlation database or jail. No destructive live migration until acceptance.

## Evidence pipeline

```mermaid
flowchart LR
 S["Authenticated sensor delivery"] --> R["Receiver · 1–8 adaptive"]
 R --> Q["Durable original READY custody"]
 R --> ACK["Authenticated durable receipt"]
 Q -->|read-only original| A["A · 1–16 adaptive"]
 Q -->|independent read-only original| B["B · 1–16 adaptive"]
 A -->|atomic typed COPY + completion| DB[("PostgreSQL evidence SoR")]
 DB -->|read-only snapshot| B
 B -->|exact equality + durable proof| V["Verified proof custody"]
 V -->|read-only proof| R
 R -->|exact proof match| RET["Retire original; retain replay tombstone"]
 DB -. "Planned verified projection" .-> P["Separate reporting / analysis / intelligence"]
```

Receiver authenticates certificate URI identity and current CRL, validates each original's wire contract, encoded and raw lengths/digests, line counts and source record constraints. It preserves original bytes in durable READY; response is a custody receipt, not SQL or B acceptance. Streaming decode uses bounded buffers; bounded small-batch admission may use buffered validation. Never acknowledge non-durable data. No shared A/B projection or SQL writer in receiver.

A owns a persistent SQL connection per worker. It accepts original identity and exact source ordinal, builds native typed projection in windows of at most 4,096 records / 8 MiB source and bounded COPY preparation, writes parent then applicable children, checks source digest/count/time range and records completion in the same original-batch transaction. Normal streaming receipts supply validated timestamp bounds; receipts without timestamp bounds require a bounded summary pass. A replay confirms exact existing original identity rather than inserting twice. No generation barrier or record splitting into separately committed batches.

B owns independent persistent read-only connections. Each original is independently reconstructed in bounded windows and compared to every typed field and child row using ordered forward SQL cursors within one repeatable-read read-only snapshot. Table-specific cursor names prevent statement-cache collisions across evidence families. Missing A completion is scheduling deferral. Extra/missing/changed rows, schema drift or identity mismatch fail verification. B publishes its exact proof only after successful verification and durable checkpoint. Receiver retires the original only after exact proof match and preserves a durable retired receipt for idempotent replay. No bypass, fabricated proof or elapsed-time expiration.

## Evidence and storage

| Family | Wire version | Authoritative relational tables |
|---|---|---|
| observations | 6 | sensor_observation, sensor_dns_question, sensor_dns_record, sensor_enrichment_name |
| conntrack | 1 | sensor_conntrack_event |
| identity | 1 | sensor_identity_snapshot, sensor_identity_endpoint |
| health | 2 | sensor_health, sensor_health_interface, sensor_health_storage, sensor_health_lifecycle |

All families use sensor, sensor_batch and sensor_batch_index_completion identities; segment reference is optional. Preserve source-provided names, timestamps, multiplicity, null/empty distinctions and unsigned counters. No raw JSONB payload columns in the current sensor evidence tables, no derived correlation, no report-only indexes. Observation is flat, conntrack time-partitioned. Original batch count 1–1,000,000; raw safety limit 1 GiB and container wire limit 4 GiB. See [dictionary](../sor/docs/DB-DATA-DICTIONARY.md).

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

Both jails depend on net-core; both mount persistent host directories before rc startup. No circular dependency on peer service initialization. A/B require NETWORKING and postgresql. READY is receiver-owned, proof directory B-owned, private 0700 state directories independent. No archive mounted in SoR. Service logs are root-owned. Exact current service names, filesystem paths, database and role identifiers are defined in [deployment](../dev/deploy/c220/INSTALL.md).

## Operating limits and acceptance

Receiver 1–8; A and B independently 1–16; A growth CPU threshold 85%, B 75%, receiver 75%. Adaptive scaling follows eligible work and measured throughput with CPU headroom; idle capacity shrinks. A/B scan bounded work and reconcile hints, no guaranteed instantaneous cross-side scheduling. Target sustained 50k records/s, stretch 100k, final B lag ≤60s (preferred ≤30s). Sustained concurrent end-to-end throughput and final lag remain acceptance gates. See [acceptance](SENSOR-SOR-ACCEPTANCE.md) for exact scope and remaining gates.
