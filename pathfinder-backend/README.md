# Pathfinder backend

The current development backend uses one PostgreSQL evidence database: receiver durable original custody, A temporary native relational staging, B independent exact verification, C authoritative retained evidence, and proof-gated reclamation. No permanent duplicate A evidence. Receiver payloads are temporary. C retains individual events and eligible exact summaries; summaries preserve first/last timestamps and counts, not every intermediate timestamp. OPTIC and threat applicability remain separate.

- [Architecture](docs/EVIDENCE-BACKEND-ARCHITECTURE.md)
- [Retention](docs/OBSERVATION-RETENTION.md)
- [Active dictionary](sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md)
- [Sensor field map](../docs/SENSOR-DATA-MAP.md)
- [Deployment](dev/deploy/c220/RETAINED-DEPLOYMENT.md)
- [Acceptance](docs/SENSOR-SOR-ACCEPTANCE.md)

Legacy foundation tools are not the active deployment path. Merging source does not authorize runtime changes.
