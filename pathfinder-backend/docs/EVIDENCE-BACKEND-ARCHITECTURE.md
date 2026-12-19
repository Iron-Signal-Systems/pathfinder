# Evidence backend architecture

The current development backend uses one PostgreSQL evidence database: receiver durable original custody, A temporary native relational staging, B independent exact verification, C authoritative retained evidence, and proof-gated reclamation. No permanent duplicate A evidence. Receiver payloads are temporary. C retains individual events and eligible exact summaries; summaries preserve first/last timestamps and counts, not every intermediate timestamp. OPTIC and threat applicability remain separate.

```mermaid
flowchart TD
 S["Sensors"] --> R["Receiver: durable READY"]
 R --> A["A: temporary native slots"]
 R --> B["B: independent verification"]
 A --> B
 B --> C["C: retained evidence"]
 C --> T["FAST / WARM / COLD"]
 B --> X["Proof-gated reclamation"]
 C --> X
 X --> A
 X --> R
```

## Authorities

| Stage | Responsibility and durable boundary |
| --- | --- |
| Receiver | Registered mTLS identity, bounded original validation, immutable READY, durable receipt; replay identity persists |
| A | Atomic typed binary COPY per original, 16 native physical slots with generation and membership ledger; replay requires matching native membership and never allocates or copies again |
| B | Independently decode and compare original fields, ordered children, ordinals and timestamps against consistent read-only SQL snapshot under generation lease; publish exact proof |
| C | Require B proof; atomically retain exact scoped facts/individual events and complete disposition; publish C proof |
| Reclamation | Verify matching B/C proofs, counts and generation; authorize members and transactionally TRUNCATE fully authorized sealed slots; advance generation |
| Maintenance | Provision native daily cohorts, controlled tier movement, expiration and dictionary cleanup |

C is the only authoritative long-term sensor evidence store in the active epoch. A completion and member ledgers persist as metadata. Receiver payload retirement requires matching B/C proof; proof cleanup follows receiver retirement. In-flight evidence may coexist temporarily. Old lab databases and backups are outside the active epoch; no deletion authorized.

## Retained representation

Eligible V7 UDP with exact scoped facts and no disqualifying evidence uses 300s buckets, typed tuple SHA256, exact dictionary equality, first_ns, last_ns and occurrence_count. Individual events retain original time, identity, ordinal and children. Summary does not preserve intermediate times or individual original identities; never infer these. Wireless uses family-specific exact tuples/windows and separate source-record/report counts; nonmergeable events preserve identity. Conntrack, identity and health remain individual. No inferred maliciousness or attribution.

## Scheduling

A/B/C min 1 max 16, native reclaim min 1 max 4. B/C use eligible native membership, sealed-slot-first rotating rounds, smaller outstanding originals first. C requires exact B proof. Separate discovery connections, bounded queues and ownership; workers repeat all verification and SQL checks. Native release has separate scanner and per-slot transaction lease. No wave barrier. A/B/C/reclaim each take one adjustment turn per four seconds; grow on real demand below 82% host CPU, drain one worker after current work at sustained >=85%, retire excess idle workers after 30s. Soft target, not quota; receiver independently controlled.

## Deployment

Existing C220 receiver and SoR jails, PostgreSQL 18 via /tmp; non-root separate OS/peer roles, B read-only, cross-jail READY/proof mounts read-only, immutable versioned packages and root-controlled config. Receiver/maintenance pins can differ from stage pin. No automatic reset or activation. See [retained deployment](../dev/deploy/c220/RETAINED-DEPLOYMENT.md), [retention](OBSERVATION-RETENTION.md), [active dictionary](../sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md), [acceptance](SENSOR-SOR-ACCEPTANCE.md).
