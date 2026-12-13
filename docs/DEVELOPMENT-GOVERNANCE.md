# Pathfinder development governance

Status: proposed for operator review on protected main; once accepted, this is the common governing direction for every subsystem. This document establishes ownership and scope, not new wire contracts, schema versions or production acceptance.

## Permanent development branches

| Branch | Exclusive primary ownership |
| --- | --- |
| `main` | Unified reviewed implementation, shared architecture, security, contracts and governing documentation |
| `dev/sensors` | Native network and system sensors, their senders, sensor templates, packages and acceptance |
| `dev/backend` | Receiver, temporary relational A, independent B verification, C retained evidence, maintenance, reclamation, tiered storage and governed evidence interfaces |
| `dev/optic` | Independent provider intelligence acquisition, preservation, normalization, versioning and retention |
| `dev/ui` | Frontend, evidence navigation, service and infrastructure views, administrative interface and PIC workspace |
| `dev/correlation` (future) | Independent deterministic domain and cross-domain correlation; create when authorized engineering begins |
| `dev/exchange` (future) | Independent inbound/outbound information exchange; create when authorized engineering begins |

Directory ownership follows function, not the incidental presence of files in a branch checkout. Existing paths remain unchanged. Shared framework and data contracts require compatible sensor, receiver and downstream tests. No component may silently change another component's behavior or claim ownership of another component's evidence. UI uses governed APIs, not direct database access. Backend, Optic, correlation and Exchange have independent bounded processing, checkpoints, failure recovery and deployment acceptance; a downstream outage must not stop native evidence acquisition. Backend C is retained evidence and exact consolidation, not the future correlation engine.

## Required engineering workflow

1. Develop and correct code in its designated permanent branch. Use a short-lived feature or integration branch only when necessary, with a named parent, scope and reconciliation condition. Do not create a dated replacement primary branch for each fix.
2. Record current source commits and preserve active operator work before reconciling. Never force-push, discard unverified changes, or change live runtime during repository cleanup. Use non-force, expected-head updates. Reconcile and test shared changes on both sides of an interface.
3. Run repository-owned CI at the exact candidate commit and give the operator one designated branch, exact source commit, package/manifest identities and relevant installation and test instructions. Keep documentation and data maps aligned with code. Report outstanding gates.
4. The operator evaluates and tests on real equipment. Resolve defects on the same permanent branch. CI success is not native acceptance, and acceptance is not automatic production authorization.
5. Only the operator-approved, reviewed candidate may enter protected main. Sync accepted shared changes back into the primary branches. Close temporary integration paths once their unique work is accounted for and their CI, package references and open reviews are reconciled. Never delete unresolved history or references needed by active tests.
6. Do not introduce another permanent branch or competing runtime implementation without operator approval.

## Product and analytical authority

Pathfinder is an on-premises Infrastructure Operational Intelligence Platform. It collects, preserves, verifies, organizes and presents attributable network, system, event, service, hardware and external intelligence records. The program makes **no inference**. It may establish deterministic, reproducible matches, count-conserving exact summaries and explicit criteria results; it may not infer identity, intent, causation, compromise, maliciousness, risk or significance. The PIC (Person in Charge) interprets and judges the evidence and authorizes decisions. External assessments remain attributable external claims; human assessments retain author, time and supporting evidence. Do not generate a Pathfinder assessment or confidence judgment. Preserve conflicting statements and unknowns. Current rules supersede any older contract wording that authorizes a Pathfinder-generated judgment, inference or threat-only collection boundary. Reconcile affected contracts, code and tests before activating affected functionality; do not rewrite historical records.

The regular backend's network observation admission target is V7 only, with wireless V1 a separate canonical family. Legacy paths or service names are not authorization for V6 admission. C owns the retained representation; temporary A reclamation requires independently proven B and complete C disposition with durable replay protection. The target tier policy is FAST 0–7, WARM 7–14, COLD 14–90 days (configurable); expiration is separately authorized and tested. No unproven custody is discarded. Network summary semantics do not authorize dropping individual system event timestamps or native fields.

Future system collection starts with real data discovery and data maps, not a premature correlation schema. Templates under sensor and backend template directories should support configuration-selected native event sources and mappings, unknown structures, exact software/OS auditing, basic telemetry, hardware health and service health. Structural event encoding must preserve each distinct occurrence within governed retention. Verify actual native capabilities and cost before committing storage and correlation representations.

Optic is provider intelligence only. Its retired observation publisher and experimental correlation must not be reactivated. The future Exchange Engine is optional, vendor-independent, template-driven, authenticated and isolated; Security Onion is the only named initial integration target, not verified support. Additional integrations require actual access and acceptance testing. No extra Pathfinder license for customer data access, API access or interoperability; external product charges remain outside ISS control. No mandatory third-party product.

## Transition register

The following are source checkpoints for branch reconciliation, not deploy instructions or native acceptance. Use the latest verified permanent branch head for new engineering, and pin the exact tested commit for deployment. Recheck dated active branch heads before final handoff; the operator is currently evaluating Pi/backend reclamation and may have new commits in flight.

| Permanent branch | Source lineage |
| --- | --- |
| dev/sensors | wireless integration `0f38d55f95b86d407201acd9199f7701a0fa3a9e` plus sender correction `49c532c8b9f543cc15ffd08d65d3837037f8bfad`; reconciliation `bc18f62b93c058cbc7a277dec0b243f5136e60e0` |
| dev/backend | retained backend `83e12e2169eb0413f68ffc54ba0037cf9d8df6d5` plus reclamation updates through `115f09d65c28148e1d059bfa0955b5fc2117fd83`; reconciliation `1e32872d887c6bb328773439dd96099799279ce6` |
| dev/optic | threat-only source `d610164a9ac4b9788a2637749f5ae45ed763024d`; permanent-branch CI `9164e31d0ed7114ce9ad28da97c246efefc999d6` |
| dev/ui | main `86a920476a38c9788d32be8358512c1070c103d2`; frontend implementation not started |

Nine dated branches are ancestors of main: current-backend-docs, current-doc-naming, current-docs-diagrams, readable-intelligence-loop, repository-structure-cleanup, repository-structure-reconciled, sensor-efficiency-main, sensor-main-integration, v6-backend-main. They are cleanup candidates after reference/review checks. Wireless-observation and the original sensor-wireless checkpoint are incorporated into wireless integration; the later sender correction is now included in dev/sensors. The dated wireless-integration, sensor-wireless, retained-backend and Optic branches remain protected from cleanup during handoff by this workflow (not a claim of GitHub branch protection).

Historical branches with outstanding patch-equivalence review: backend-v7-integration, c1-ingest-sor, relational-sor, repository-structure, sensor-efficiency, sensor-ingest, sensor-pi-zero2w, sensor-v6-sender, tiered-storage, v6-backend-current, v6-backend-docs and v6-native-efficiency. Some prior compare listings were truncated; ancestry alone is insufficient to certify equivalent code. Do not merge these wholesale or delete them before the audit. Existing open reviews must be reconciled before retiring their refs. Reconcile any required shared wire and native package improvements across current branches, run the combined sensor-to-retained-backend acceptance, and explicitly record the approved cutover. No live data, branch deletions or protected main merges are authorized by this documentation proposal.
