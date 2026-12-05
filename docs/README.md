# Pathfinder documentation

## Current backend implementation

- [Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md): architecture, sequence and boot diagrams; independent custody, A and B; current live acceptance and outstanding gates.
- [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md): deployment, verified in-place code replacement, PostgreSQL ordering, jail mounts, service enablement and reboot checks.
- [Effective SoR data dictionary](DB-DATA-DICTIONARY.md): effective typed tables, columns and constraints through migration 0014. No reporting definitions.
- [Sensor ingestion boundary](SENSOR-OBSERVATION-INGESTION.md)
- [Backend acceptance](SENSOR-SOR-ACCEPTANCE.md)

The V6 sensor SoR is evidence-only. Reporting, analysis and derived correlation are separate downstream projections. The sensor has its own engineering and acceptance scope: [UDM-Pro documentation](../sensors/unifi/udm-pro/README.md).

## Product and intelligence contracts

[Product overview](../README.md), [roadmap](../ROADMAP.md), [operational intelligence architecture](OPERATIONAL-INTELLIGENCE-ARCHITECTURE.md), [correlation and reprocessing](CORRELATION-HISTORICAL-REPROCESSING.md).

## Semantic Foundation

The Phase 0 contracts remain the semantic foundation unless a later committed reconciliation explicitly refines them.

```text
INTELLIGENCE-MISSION.md
CORE-INTELLIGENCE-MODEL.md
OBSERVABLE-MODEL.md
ASSERTION-ASSESSMENT-MODEL.md
SOURCE-PROVENANCE-MODEL.md
CONFIDENCE-RELIABILITY-CORROBORATION.md
RELATIONSHIP-MODEL.md
SIGHTING-MODEL.md
INTELLIGENCE-LIFECYCLE-MODEL.md
CONFLICTING-INTELLIGENCE.md
RAW-SOURCE-PRESERVATION.md
STIX-2.1-INTEROPERABILITY.md
TAXII-2.1-INTEROPERABILITY.md
MITRE-ATTACK-RELATIONSHIP-MODEL.md
API-TRUST-SECURITY-BOUNDARIES.md
ISS-PRODUCT-INTEGRATION-BOUNDARIES.md
ANALYST-OVERRIDE-REVIEW-CHANGE-HISTORY.md
AUDIT-ENGINEERING-COMPLETENESS.md
PHASE-0-RECONCILIATION-EXIT.md
```

The governing semantic principles include:

```text
preserve what was received before deciding what it means
record the claim before judging the claim
Observable is neutral
Sighting is observation, not conclusion
Assertion is attributable claim
Assessment is Pathfinder judgment
correlation is not identity
association is not attribution
current knowledge does not rewrite historical knowledge
confidence is not authorization
```

These contracts govern the intelligence domain, not the sensor ingestion hot path. Pathfinder is not a SIEM, EDR, SOAR or autonomous enforcement system.
