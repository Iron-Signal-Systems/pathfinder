# Pathfinder Operational Intelligence Architecture

This is the target product architecture and authority model. Refer to [development governance](DEVELOPMENT-GOVERNANCE.md) for permanent branch ownership and source checkpoints. Existing native acceptance remains scoped to exact tested commits; no current deployment or production acceptance is implied by this document.

## Independent subsystems

```mermaid
flowchart TD
 S["Native network / system sensors"] --> R["Receiver: durable authenticated original"]
 R --> A["A: temporary typed staging"]
 R --> B["B: independent exact comparison"]
 A --> B
 B --> C["C: complete retained evidence disposition"]
 C --> T["FAST / WARM / COLD"]
 B --> G["Proof-governed custody reclamation"]
 C --> G
 T --> Q["Governed evidence access"]
 O["Independent Optic: provider intelligence"] -.-> X["Future independent correlation"]
 Q -.-> X
 E["Future Exchange"] <-.-> Q
 Q -.-> U["Frontend"]
 X -.-> U
 U --> P["PIC"]
```

C owns the retained representation, exact approved grouping and individual evidence, not the independent future correlation engine. Receiver custody requires the applicable proof and C disposition in the retained candidate; no age-only deletion of unproven work. Preserve exact original identities and replay protection. A/B/C, maintenance and reclamation must preserve their distinct authority and resource bounds. Use configured 7/14/90-day target placement and separately approved expiry; active legacy configurations may differ and must not be changed by documentation.

Optic preserves and normalizes attributable provider intelligence independently. It does not read or publish native observation projections in its current scope. Future correlation consumes approved evidence interfaces; it does not block receiver, retention or Optic. Exchange has independent bounded inbound/outbound custody and authorization; external availability does not govern core operation. Frontend uses authenticated APIs, not direct database access.

## Evidence authority

- Direct observations: exact documented vantage, scope, time, source and coverage.
- Source assertions: attributed claims, original source material and acquisition history.
- Deterministic results: exact reproducible grouping, matching or explicit criteria evaluation, with source identifiers and processing lineage.
- PIC judgments: human-authored interpretation, inference and decisions with attribution and evidence. External judgments remain source assertions.

No automated inference, root-cause conclusion, maliciousness, compromise, identity attribution or risk determination. A reported CVE and an installed version may meet explicit criteria; a matching timestamp and network communication can be presented alongside a service error. The PIC determines significance and causation. Unknowns, conflicts and gaps remain visible. Historical reprocessing creates new lineage, never changes what was observed.

## Collection and future engineering

Native V7 network and canonical wireless V1 are separate defined families. Future system sensors first discover actual events, software/OS versions, telemetry, hardware and service information. Sensor and backend templates enable supported collection and mapping; preserve unknown event structures and each occurrence. Validate reconstruction, resource costs and failure behavior before deciding final storage and correlation algorithms. A shared contract change must pass affected sensor and backend gates. Do not assume every data family can use network summaries.

## Current implementation reference

The current C220 retained evidence backend is running the validated receiver, A/B/C, reclamation and maintenance. A is temporary staging; C is retained evidence. OPTIC revision 27 is independently running. The exact source pins are integrated into main with reconciled sensor source and documented provenance; the common sensor build is not yet native-accepted as a replacement. See [backend architecture](../pathfinder-backend/docs/EVIDENCE-BACKEND-ARCHITECTURE.md), [sensor data map](SENSOR-DATA-MAP.md), [retention](../pathfinder-backend/docs/OBSERVATION-RETENTION.md), and [acceptance](../pathfinder-backend/docs/SENSOR-SOR-ACCEPTANCE.md). See [deployed sensor provenance](DEPLOYED-SENSOR-BASELINE.md) and the current subsystem branches for candidate-specific design and deployment documents. No production release or completed general correlation engine is claimed.
