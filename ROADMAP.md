# Pathfinder Roadmap

Pathfinder is pre-release and under active development. See [development governance](docs/DEVELOPMENT-GOVERNANCE.md) for the approved branch responsibilities, no-inference boundary and transition register. No planned capability is considered accepted until applicable native and automated gates pass.

## Current priority: reconcile existing work

- Carry forward all current UDM-Pro, Pi Zero 2W, receiver and retained backend corrections, including live Pi/backlog and reclamation testing. Keep existing active refs until handoff; compare exact candidate commits.
- Maintain Optic as an independent provider-intelligence subsystem; reconcile its threat-only documentation and retire experimental publisher/correlation from active packaging without deleting historical evidence.
- Audit historical branch changes for missing improvements, shared contract compatibility, CI filters, package pinning and open reviews. Reconcile to permanent subsystem branches; do not blindly merge superseded implementations.
- Preserve existing completed source/provenance and runtime foundations (historical phases 0 and 1.1–1.4), outstanding native sensor/backend acceptance and security requirements. Prior phase documents remain records of their scoped work, not alternate operational instructions.

## Independent engineering tracks

| Track | Current scope and next work |
| --- | --- |
| Sensors | V7 network and wireless V1; verify native capture, sender recovery and current corrections. Then real system event, audit, telemetry and service-health discovery; data maps and native templates precede final representations. |
| Regular backend | Receiver, A staging, B independent verification, C retained evidence, reclamation, maintenance and FAST/WARM/COLD. Preserve exact original disposition and proof; V7-only network admission. Validate 7/14/90 target policy, actual storage moves/expiry and independent recovery. |
| Optic | Approved external provider intelligence only, preserving source history and provenance. No observation publisher or assessment engine. |
| UI | Establish frontend branch; define requirements against actual queryable evidence and governed APIs. |
| Correlation (future) | Separate subsystem; derive requirements from actual validated network, event, audit and service observations. Deterministic domain correlation first, cross-domain relationships later. No inference. |
| Exchange (future) | Separate optional subsystem, reusable transports and admin templates, Security Onion first named acceptance target. No extra Pathfinder interoperability license. |

## Acceptance gates

Retain existing sensor/backend acceptance documents and exact source-pinned test evidence. Required backend goals include sustained concurrent end-to-end processing of at least 50,000 source records/s (100,000 stretch where measured), bounded B lag (60 seconds maximum, 30 preferred for the existing gate), native reboot and extended stability, exact custody proof, recovery after outage, and retention/reclamation tests. These are objectives, not benchmark results. Keep scope-specific tests; reevaluate applicability to the retained candidate without weakening proof or inventing new pass results. System event encoding requires individual occurrence reconstruction within retention; do not extend network summary semantics without evidence.

Independent CI, combined sensor-to-backend tests, native hardware testing and operator review are distinct. Do not merge into protected main or release solely on CI. No automated judgments, inferred relationships, unauthorized enforcement, broad speculative graph or premature correlation schema. The PIC owns inference and decisions.

## Existing technical references

- [Operational architecture](docs/OPERATIONAL-INTELLIGENCE-ARCHITECTURE.md)
- [Sensor ingestion](pathfinder-backend/docs/SENSOR-OBSERVATION-INGESTION.md)
- [Backend acceptance](pathfinder-backend/docs/SENSOR-SOR-ACCEPTANCE.md)
- [Historical reprocessing](docs/CORRELATION-HISTORICAL-REPROCESSING.md) — legacy assessment wording requires reconciliation under the no-inference rule.
- [Documentation index](docs/README.md)
