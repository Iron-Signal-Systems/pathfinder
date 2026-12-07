# Pathfinder backend

Current isolated V7 server suite: receiver, relational A/B SoR, scheduled correlation and tiered retention, development/build tooling and platform runtime. One SoR, not a separate archive or correlation database. OPTIC remains independently developed until integration is accepted.

- [Backend architecture](docs/EVIDENCE-BACKEND-ARCHITECTURE.md)
- [Observation retention](docs/OBSERVATION-RETENTION.md)
- [Database dictionary](sor/docs/DB-DATA-DICTIONARY.md) and [active overlay](sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md)
- [Native acceptance](docs/SENSOR-SOR-ACCEPTANCE.md)

The old standalone archive/correlation development implementations are not the active deployment path; do not provision them for the current V7 backend.
