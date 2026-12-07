# Pathfinder backend

Current isolated V7 server suite: receiver, relational A/B SoR, scheduled correlation and tiered retention, development/build tooling and platform runtime. One SoR, not a separate archive or correlation database. OPTIC remains independently developed until integration is accepted.

- [Backend architecture](docs/EVIDENCE-BACKEND-ARCHITECTURE.md)
- [Observation retention](docs/OBSERVATION-RETENTION.md)
- [Database dictionary](sor/docs/DB-DATA-DICTIONARY.md) and [active overlay](sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md)
- [Native acceptance](docs/SENSOR-SOR-ACCEPTANCE.md)

Correlation and retention are implemented under sor/go/retention and sor/sql. No standalone archive/correlation deployment component is shipped. Receiver policy-transition recovery remains fail-closed for existing custody; this does not authorize removal of any live data or old runtime files.
