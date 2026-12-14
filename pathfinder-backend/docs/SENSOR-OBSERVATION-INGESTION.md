# Pathfinder sensor observation ingestion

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

| Stream | Wire schema | Retained representation |
| --- | --- | --- |
| observations | V7 only | Individual typed events/children or exact eligible UDP summaries |
| conntrack | 1 | Individual events |
| identity | 1 | Individual snapshots and endpoints |
| health | 2 | Individual health and children |
| wifi | Wireless V1 | Typed facts/windows |
| bluetooth_classic | Wireless V1 | Typed facts/windows |
| bluetooth_le | Wireless V1 | Typed facts/windows |

Registered mTLS URI SAN and signed CRL; exact original count, digest, descriptor and size, <=1M records, 1 GiB raw ceiling, 4 GiB container ceiling. Receiver custody is not A/B/C completion. A preserves typed fields, ordinal, precision and child order. B independently verifies original against SQL. C commits exact disposition before proof; receiver retirement requires matching B/C proof. Replay identity persists; reclamation checks generation and exact authorization. Summary retains first/last/count, not intermediate times. No inferred maliciousness; missing capture is not proof of absence. Device readiness remains separate.

See [field map](../../docs/SENSOR-DATA-MAP.md), [wireless map](../../docs/WIRELESS-DATA-MAP.md), [active dictionary](../sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md) and [acceptance](SENSOR-SOR-ACCEPTANCE.md).
