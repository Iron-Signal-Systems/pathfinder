# Pathfinder Documentation

Current documentation defines the implemented product boundaries, current semantic contracts, planned capabilities and outstanding acceptance gates. Do not retain superseded development versions or alternative experimental diagrams as current documentation. Git retains development revisions; released versions receive their own release documentation.

## Current Implementation Direction

Start here:

1. [`../README.md`](../README.md) — product overview and current operating model
2. [`../ROADMAP.md`](../ROADMAP.md) — current implementation sequence
3. [`OPERATIONAL-INTELLIGENCE-ARCHITECTURE.md`](OPERATIONAL-INTELLIGENCE-ARCHITECTURE.md) — threat intelligence + observation + interpretation architecture
4. [`SENSOR-OBSERVATION-INGESTION.md`](../pathfinder-backend/docs/SENSOR-OBSERVATION-INGESTION.md) — intended sensor-to-server boundary
5. [`CORRELATION-HISTORICAL-REPROCESSING.md`](CORRELATION-HISTORICAL-REPROCESSING.md) — correlation, applicability, Assessment, and historical reprocessing

The current implementation goal is:

```text
threat source
  -> preserved Assertion
  -> normalized Observable
  -> sensor observation
  -> Sighting
  -> correlation
  -> applicability
  -> Assessment
  -> historical reprocessing
  -> explainable query result
```

## Current Evidence Backend

- [Active retained data dictionary](../pathfinder-backend/sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md)

- [Backend architecture and diagrams](../pathfinder-backend/docs/EVIDENCE-BACKEND-ARCHITECTURE.md)
- [Foundation dictionary (not active retained roster)](../pathfinder-backend/sor/docs/DB-DATA-DICTIONARY.md)
- [Live acceptance and remaining gates](../pathfinder-backend/docs/SENSOR-SOR-ACCEPTANCE.md)
- [C220 retained deployment](../pathfinder-backend/dev/deploy/c220/RETAINED-DEPLOYMENT.md)
- [Receiver trust and custody](../pathfinder-backend/receiver/docs/SENSOR-RECEIVER.md)
- [Native efficiency and worker policy](../pathfinder-backend/docs/EVIDENCE-BACKEND-EFFICIENCY.md)
- [Relational SoR contract](../pathfinder-backend/sor/docs/RELATIONAL-SOR.md)

Current backend documentation replaces superseded experimental designs. Git retains earlier revisions; legacy architectures are not alternate supported runtimes. Sensor and sender development and acceptance are separate.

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

## Foundation Contracts

The existing foundation documents describe the runtime, source model, preservation and collector requirements. Use current architecture and deployment instructions for installation; phase records are not alternative operational instructions.

## Sensor Documentation

[Sensor profiles and deployment guides](../pathfinder-sensors/README.md) define the two managed devices. The [shared data map](SENSOR-DATA-MAP.md), [V7 network control contract](NETWORK-CONTROL-OBSERVATION-CONTRACT.md) and [native acceptance](SENSOR-OPERATIONAL-ACCEPTANCE.md) document current sensor evidence. Backend integration is governed by the [sensor observation ingestion contract](../pathfinder-backend/docs/SENSOR-OBSERVATION-INGESTION.md).

## Documentation Precedence

Current architecture governs component boundaries; the roadmap governs implementation order; the data dictionary governs actual schema; the deployment contract governs installation; semantic contracts govern product meaning. Reconcile conflicts in the current documents rather than preserving obsolete pre-release guidance.

## Product Boundary

Pathfinder remains a threat-intelligence and operational-correlation system.

Its sensor observation plane exists to make threat intelligence operational.

It is not intended to become a general-purpose SIEM, packet-capture authority, EDR, SOAR platform, asset authority, or enforcement system.
