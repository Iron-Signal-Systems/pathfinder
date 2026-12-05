# Pathfinder V6 backend — current design and acceptance

**Status:** live development on C220, not a production release. Scope: receiver, SoR writer A, independent verifier B and their infrastructure. Sensor engineering is independent and its acceptance is not implied here.

## End-to-end backend architecture

```mermaid
flowchart LR
 S["Authenticated sensor sender"] -->|"mTLS · bulk NDJSON"| R
 subgraph X["C220 · pathfinder-receiver"]
  R["Receiver · adaptive 1–8"] --> Q["Durable READY originals"]
  V["Proof-driven retirement"]
 end
 subgraph D["C220 · pathfinder-sor"]
  A["A · adaptive 1–16 · binary COPY"] --> DB["PostgreSQL 18 · evidence-only SoR"]
  B["B · adaptive 1–16 · independent verifier"]
  DB -->|"read-only snapshot · ordered binary readback"| B
  B --> F["Durable verified proofs"]
 end
 Q -->|"read-only nullfs"| A
 Q -->|"read-only nullfs"| B
 F -->|"read-only nullfs"| V
 V -->|"retire only after proof"| Q
 DB -.->|"future controlled projection"| RP["Separate reporting and analysis database"]
```

The receiver authenticates the sensor and checks its CRL, validates framing, record contract, count, length and digest, and publishes a durable READY original. The authenticated receipt confirms receiver custody, not A commit or B verification. A and B independently discover READY originals and maintain separate bounded SQL pools, private checkpoints and scheduling. A streams typed evidence into bounded binary COPY windows under one atomic original transaction, including batch identity and completion. B checks A completion in its own read-only repeatable-read snapshot, independently reconstructs source evidence and compares every SQL value and child using ordered forward-only cursors; extra and missing rows fail verification. Uncommitted originals defer. Table-specific cursor names keep cached result descriptions independent across streams. B publishes a proof only after exact source and SQL acceptance. The receiver retires verified payloads, preserving retired replay identity.

## Backend contract

| Boundary | Current configuration |
|---|---|
| Admitted streams | Observations V6 (historical V5 allowed by schema), conntrack V1, identity V1, health V2 |
| Maximum records per managed original | 1,000,000 |
| Managed original raw safety ceiling | 1 GiB |
| Maximum bulk wire container | 4 GiB |
| Receiver | Adaptive 1–8 requests; mTLS; bounded streaming admission; retryable backpressure |
| A | Adaptive 1–16 connections; CPU growth threshold 85%; direct typed binary COPY |
| B | Adaptive 1–16 connections; CPU growth threshold 75%; independent typed source and SQL comparison |
| Projection windows | At most 4,096 records or 8 MiB source per window; bounded COPY preparation |
| Database | PostgreSQL 18.6, isolated `pathfinder_c1_clone`; relational-only |
| Poll interval | 5 seconds for A and B |
| Observation parent | Flat, primary key, unique batch/record/time key, timestamp BRIN |
| Conntrack parent | Range partitioned, original keys retained |
| Schema | 0008–0014 sensor migrations; no raw JSONB sensor payload columns |

The SoR contains only source-provided typed evidence, exact identity, integrity and custody metadata. Preserve source null/unknown distinctions, timestamps and nanosecond remainders, original ordinals and child values. No new inferred enrichment, derived correlation, reporting views, analytics or search workload belongs on the ingest path. Legacy correlation tables remain in the physical schema but are not populated by the native pipeline. Reporting is a separate downstream database/contract with provenance and completeness watermarks. See the [effective data dictionary](DB-DATA-DICTIONARY.md).

## Atomic custody and verification

```mermaid
sequenceDiagram
 participant S as Sensor sender
 participant R as Receiver
 participant A as Writer A
 participant P as PostgreSQL SoR
 participant B as Verifier B
 S->>R: Authenticated original / digest / count
 R->>R: Validate and durably publish READY
 R-->>S: Exact custody receipt
 par Independent A
  A->>R: Stream immutable READY
  A->>P: Transaction, typed COPY windows, completion
  P-->>A: Atomic commit
 and Independent B
  B->>P: Read-only snapshot / completion check
  Note over B,P: If not committed, defer and retry
  B->>R: Independently stream original
  B->>P: Ordered exact SQL readback
  B->>B: Publish durable proof after success
 end
 B-->>R: Verified proof (read-only mount)
 R->>R: Retire verified payload, preserve replay identity
```

No cross-stream transaction barrier. No second durable copy solely for B. Replay must match original identity, digest, count and typed content. Fail closed on verification mismatch. READY remains available to recover verification failures; ordinary upgrades do not reset evidence or state.

## C220 persistent deployment

```mermaid
flowchart TB
 H["C220 boot · persistent ZFS"] --> N["net-core jail"]
 N --> X["pathfinder-receiver jail"]
 N --> Y["pathfinder-sor jail"]
 X --> RX["Enabled receiver"]
 X --> Q["READY · receiver owned"]
 Y --> P["PostgreSQL enabled"]
 P --> A["A enabled"]
 P --> B["B enabled"]
 Y --> F["Verified proofs · verifier owned"]
 Q -. "persistent RO nullfs" .-> A
 Q -. "persistent RO nullfs" .-> B
 F -. "persistent RO nullfs" .-> RX
```

The jail fstab mounts are host paths and need no circular jail dependency. PostgreSQL precedes A/B via rcorder; both jails depend on net-core. A/B state and receiver CRL state are persistent and private. See [deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md).

## Verified live baseline

| Item | Evidence |
|---|---|
| Receiver source | `346c5fefb559340847ec1e655309bd6e73f2eecc`, CI 162 |
| A/B source | `0ef32d228abe339995208a99e6a71bd145bd9044`, CI 163 |
| CI | All jobs passed for both pins; full million-record PostgreSQL test |
| Million-record CI 162 | A 20.985395s (47,652 rec/s), B 19.300813s (51,811 rec/s); 773,250,000 original bytes |
| C220 A live observations | 4,112,341 additional observations in 60s (68,539/s); 2,291,890 in 25s (91,676/s) |
| C220 reconciliation | 60 batches / 6,701,557 records committed and independently verified; zero deferred at completed recovery |
| B adaptive growth | 9 of 16 workers, peak sampled host CPU 44.6%, queue drained |
| Retirement | Verified retirements observed; receiver custody reduced to 340 KiB before subsequent arrivals |
| Boot configuration | All services enabled, persistent mounts configured, PostgreSQL ordering verified |

Observed intervals are atomic commit counter deltas, not a guaranteed continuous or simultaneous receiver-to-B rate. A sustained mixed-workload benchmark must establish 50k rec/s end-to-end (100k stretch) and final B lag ≤60s (preferred ≤30s). Overnight stability and actual controlled reboot recovery are outstanding. No production readiness claim. Sensor capture completeness and firmware/reboot acceptance are outside this backend record.

## Operations

Keep receiver and A/B independent. Check service status, recent per-service logs, receiver custody size, sender delivery externally, A batch completion counts, B proof and retirement, and PostgreSQL/host resource counters. Do not clear custody, disable constraints or weaken WAL durability to obtain throughput. Use only explicitly approved disposable-clone resets. Keep production/canonical databases and unrelated products untouched.
