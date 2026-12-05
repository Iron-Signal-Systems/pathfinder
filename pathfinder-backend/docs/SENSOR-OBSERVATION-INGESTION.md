# Pathfinder sensor observation ingestion

## Current backend contract

The registered sensor reports what it observed. The backend preserves those facts without interpretation. Sensor and sender implementation and device acceptance remain separate.

```mermaid
flowchart LR
  S["Sensor sender"] -->|"mTLS original batch"| R["Receiver 1–8"]
  R --> Q["Durable immutable READY"]
  R -->|"Authenticated custody receipt"| S
  Q --> A["A 1–16: native decode and COPY"]
  Q --> B["B 1–16: independent decode"]
  A --> DB[("Typed evidence SoR")]
  DB -->|"Read-only SQL snapshot"| B
  B --> P["Durable exact proof"]
  P --> R
  R --> T["Retired replay identity"]
```

## Evidence families

| Stream | Current managed schema | Evidence |
|---|---:|---|
| observations | 6 | Packet metadata, protocol fields, DNS, TLS and source-provided names |
| conntrack | 1 | Connection tracking events and lifecycle |
| identity | 1 | Endpoint identity snapshots |
| health | 2 | Sensor, interface, storage and producer lifecycle health |

Source facts retain original identity, ordinal, time precision, null/empty distinctions and child order. No source-derived interpretation is invented by the backend. The current live profile uses typed relational evidence, not raw JSONB columns or derived connection tables. The full physical schema is in the [data dictionary](../sor/docs/DB-DATA-DICTIONARY.md).

## Identity, custody and replay

- Authenticate sensor certificate and registered URI SAN; enforce current signed CRL and exact sensor identity.
- Validate original descriptor, encoded/raw size and SHA-256, record count, supported schema and record content. Bound original batches to 1,000,000 records, 1 GiB raw safety ceiling and 4 GiB container wire ceiling.
- Return custody receipt only after durable preservation. It is not an A commit or B verification receipt.
- A commits one original batch atomically, including completion metadata. B independently compares every typed field, child record and original identity against a consistent read-only snapshot.
- Retire original READY payload only on matching durable B proof; retain replay identity. No age-based deletion, bypass or fabricated verification.
- Exact replay is idempotent; conflicting identities fail. A missing completion is a deferral, not evidence loss.

## Coverage and query boundary

Sensor health and capture coverage are evidence. Missing observations under incomplete coverage do not prove absence. Operator queries, correlation, threat intelligence and reporting must use separately governed projections carrying provenance and freshness, never the ingest SoR. Projection and analysis services are not part of the implemented evidence backend.

## Acceptance and deployment

See [backend architecture](EVIDENCE-BACKEND-ARCHITECTURE.md), [receiver security](../receiver/docs/SENSOR-RECEIVER.md), [acceptance gates](SENSOR-SOR-ACCEPTANCE.md) and [C220 deployment](../dev/deploy/c220/INSTALL.md). No production release or sensor readiness is implied.
