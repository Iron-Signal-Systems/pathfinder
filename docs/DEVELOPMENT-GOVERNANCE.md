# Pathfinder development governance

Status: proposed for operator review on protected main; once accepted, this is the common governing direction for every subsystem. This document establishes ownership and scope, not new wire contracts, schema versions or production acceptance.

## Permanent development branches

| Branch | Exclusive primary ownership |
| --- | --- |
| `main` | Unified reviewed implementation, shared architecture, security, contracts and governing documentation |
| `dev-sensor` | Shared sensor framework, contracts, transport, templates and common implementation |
| `dev-sensor-udm` | UDM-specific sensor and sender integration, packaging and acceptance |
| `dev-sensor-linux` | Linux-specific sensors including Pi, native adapters, packaging and acceptance |
| `dev-backend` | Receiver, temporary relational A, independent B verification, C retained evidence, maintenance, reclamation, tiered storage and governed evidence interfaces |
| `dev-optic` | Independent provider intelligence acquisition, preservation, normalization, versioning and retention |
| `dev-ui` | Frontend, evidence navigation, service and infrastructure views, administrative interface and PIC workspace |
| `dev-correlation` (future) | Independent deterministic domain and cross-domain correlation; create when authorized engineering begins |
| `dev-exchange` (future) | Independent inbound/outbound information exchange; create when authorized engineering begins |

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

## Transition register — December 15, 2026

The reviewed common baseline is `3370bc5d705405e73044adfcf57ead6cb8fd1465` (PRs 14–16). Native binary provenance for all running components is recorded. The current common sensor build has passed combined CI; a replacement build has not been installed or native-accepted. No release or activation is implied.

| Component | Exact deployed source |
| --- | --- |
| Receiver, maintenance | d86a5a2ce9c576fc7c2914075ef35a9b3b91cfea; executable bytes also match the 2660a6a package |
| A, B, C and reclamation | 2660a6a34a894a7a453d3d3b3a3f6ae2e7037f7e |
| OPTIC | b0ea38892f96cd0d4e3b57a831f712f813834ded, schema revision 27 |
| Gateway collector and sender | 84794d42aab1198db96a43fe9c722ceb8846678f |
| Pi collector | 1a9fa0c9a2791826188ceee7ef8c99c8594462f0 |
| Pi sender | 49c532c8b9f543cc15ffd08d65d3837037f8bfad |

See [sensor provenance](DEPLOYED-SENSOR-BASELINE.md), [retained acceptance](../pathfinder-backend/docs/SENSOR-SOR-ACCEPTANCE.md) and [OPTIC deployed baseline](../pathfinder-backend/optic/README.md).

The permanent backend, shared sensor, UDM, Linux and UI branches were created at the common baseline. `dev-optic` integrates that baseline with the entire existing OPTIC development subtree from `9164e31d0ed7114ce9ad28da97c246efefc999d6` (new branch initial commit `d908b76bb44adfffd9e3e7cce2cbdbabaa6d9e24`); revisions 28/29 are uninstalled development, not main. Future sensor types receive a permanent type-specific branch only when engineering begins. Shared changes belong on dev-sensor and are integrated back through main; never maintain parallel shared implementations.

All older branch refs remain pending a cleanup audit. PR 11 is closed as incorporated; PR 1 is a historical C1 draft with unique history requiring disposition; PR 13 governs this transition. Audit ancestry, patch equivalence, outstanding reviews and operational/CI references before retirement. Preserve any unique unfinished work in the appropriate branch or a permanent historical tag before removing its branch ref. Exact deployed pins and test fixture pins must remain reachable. Do not blindly merge old experimental trees or delete unresolved work. No running services, databases or configuration are changed by this transition.
