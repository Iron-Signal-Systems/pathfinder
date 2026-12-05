# V6 backend native efficiency

Current design: independent receiver 1–8, A 1–16, B 1–16. Persistent native PostgreSQL connections per worker. A threshold 85%, B and receiver 75%; adapt to eligible work, throughput and CPU. Measure before tuning. No redundant intermediate preparation service, global generation barrier, tmpfs payload handoff, or reporting workload.

Receiver streams original validation and preservation with bounded scratch. Normal READY timestamp summary avoids A metadata prescan, with exact digest/count/range rechecked; older receipts use bounded fallback. A native typed decoder and parent-first COPY windows (4,096 records / 8 MiB source) retain one original transaction. B independent strict decode and binary typed readback, forward cursors scoped by table, final extra-row probes, one repeatable-read snapshot. No A-owned evidence cache or second normal full source scan per side.

Flat observation parent avoids partitioned FK lookup cost for DNS/enrichment children; conntrack remains partitioned. Evidence-only indexes support identity, integrity, exact readback and time maintenance. No weakening SQL constraints or durability. See [relational contract](pathfinder-relational-sor.md).

Performance acceptance uses actual records, not CPU occupancy: 50k sustained receiver-to-B, 100k stretch, final B lag ≤60s preferred ≤30s. Live A 91.7k short-window rate and full 6.70M reconciliation are documented in [acceptance](SENSOR-SOR-ACCEPTANCE.md); sustained simultaneous A/B remains unproven.
