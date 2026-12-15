# Evidence SoR

The current development backend uses one PostgreSQL evidence database: receiver durable original custody, A temporary native relational staging, B independent exact verification, C authoritative retained evidence, and proof-gated reclamation. No permanent duplicate A evidence. Receiver payloads are temporary. C retains individual events and eligible exact summaries; summaries preserve first/last timestamps and counts, not every intermediate timestamp. OPTIC and threat applicability remain separate.

See [active dictionary](docs/RETENTION-CORRELATION-DATA-DICTIONARY.md) and [architecture](../docs/EVIDENCE-BACKEND-ARCHITECTURE.md).

See [retained service entry points and startup authority map](docs/RETAINED-ENTRY-POINTS.md) for the command-level function, configuration and failure-flow reference.
