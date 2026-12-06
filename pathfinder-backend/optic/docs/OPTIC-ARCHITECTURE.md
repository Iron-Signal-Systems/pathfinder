# Pathfinder OPTIC — Operational Threat Intelligence Engine

Status: independent pre-release implementation; not deployed or accepted.
Branch: `dev/optic-engine-20261205`; synchronized with main `03015e131dad169bbf73c5615cac99964cd6aefc`.

## Current implementation

Source lives under `pathfinder-backend/optic/go`, an independent Go 1.27.4 module. Implemented foundation: configuration, source registry, HTTPS transport, Zstandard artifact custody, scheduler, storage admission, adaptive pressure policy, acquisition runner, terminal receipts and replay, PostgreSQL journal adapter and thirteen schema migrations. A bounded startup recovery pass restores approved database schedules, verifies and replays terminal receipts and removes only acknowledged local receipts. Unresolved active slots block their own collections; orphaned artifacts and partial receipt files remain preserved. A read-only FreeBSD host sampler measures host CPU/VM pressure and ZFS used/available/quota, and optionally RACCT; measured availability is an additional storage admission bound. Local exclusive ownership, signed resource handoff and acquisition coordination are implemented as library packages. Separate host publisher and jail acquisition executables now wire the coordinator and dedicated PostgreSQL driver. Normalization and compiled provider adapters are implemented. Signed observation projection wire contract is implemented; durable projection intake, producer integration, correlation and assessment remain pending. FreeBSD package and service definitions are provided; target acceptance remains pending. The receiver, SoR, sensor, platform CISA KEV foundation and common framework retain their main implementations unchanged.

```mermaid
flowchart TD
  S[Approved source registry] --> A[Bounded acquisition runner]
  H0[FreeBSD host resource sampler] --> W[Signed resource handoff]
  W --> B[Storage admission and pressure policy]
  D[Independent scheduler] --> E[Acquisition coordinator]
  B --> E
  E --> A
  A --> J[PostgreSQL attempt journal]
  A --> H[HTTPS transport]
  H --> C[Verified Zstandard custody]
  C --> R[Immutable terminal receipt]
  R --> T[Atomic retrieval and processing job registration]
  T --> J
  R -. "Verify and replay" .-> T
  J -. "Pending normalization and correlation" .-> I[Derived intelligence]
  P[Planned verified observation projection] -.-> I
```

See [component README](../README.md) for independent validation; no acceptance is implied.

## 1. Authority and scope

OPTIC is an independent Pathfinder subsystem, not a separate ISS product. This narrow contract refines deployment and implementation boundaries without replacing the Phase 0 semantic contracts, AGENTS.md, or historical acceptance records. The earlier CISA KEV acquisition implementation is a reuse candidate, not proof OPTIC is operational. Existing sensor and SoR branches are outside this change set. For this branch, section 9 governs the OPTIC slice; the repository roadmap governs other workstreams.

Generation 1 consumes free/open/public intelligence with approved usage rights. No mandatory paid service, cloud dependency, outbound customer telemetry or automatic enforcement. Future local intelligence generation and ISS-owned signed feed distribution are extension points, not current deliverables. Do not redistribute third-party intelligence without authorization.

## 2. Isolation and deployment

- Independent FreeBSD jail pathfinder-optic; dedicated PostgreSQL instance/database pathfinder_optic; unprivileged Go service pathfinder_optic.
- All OPTIC-owned persistent data and runtime reside on the configured warm pool (C220 candidate: work/pathfinder/optic). Child datasets: jail, database, artifacts, staging, runtime. Projection allocation and placement remain unresolved.
- OPTIC cannot query or write the authoritative observation SoR, possess its credentials, or mount its storage. Consume only an authenticated, authorized asynchronous observation projection derived from accepted evidence. SoR and C1 cannot wait for OPTIC or retain unbounded consumer backlog on its behalf.
- Stopping, resetting, upgrading or exhausting OPTIC must not interrupt observation acceptance. Shared hardware contention must be measured and bounded, not assumed absent.
- Runtime engines share a resource coordinator and bounded SQL capacity, with independent execution, durable work and recoverable failures. One runtime service plus PostgreSQL; adapters are compiled, not arbitrary executable plugins.

## 3. Source acquisition and custody

Registry records source/collection identity, adapter, schedule, credential reference, acquisition bounds, retry/backoff, snapshot/delta semantics, trust and license/handling/redistribution rights. External providers disabled until approved and configured. Candidate sources include Spamhaus DROP, public DNS intelligence, SSLBL, CISA KEV and FIRST EPSS; exact licenses, endpoints, feed quality and commercial use must be reviewed before activation. Prove one network indicator source and reuse CISA KEV where appropriate before widening the catalog.

Common engine handles HTTPS, approved endpoint/redirect validation, scheduling, streaming acquisition, size/expansion limits, custody, normalization, persistence and recovery. Adapters supply request format, parsing, source identity and source-specific semantics. Never automatically dereference reported URLs or submit customer observations externally.

Preserve exact acquired payload bytes before semantic parsing. The current implementation streams into bounded raw staging with SHA-256, then compresses with native Zstandard, verifies exact expanded bytes and publishes atomically. Terminal receipts enable exact replay and are retired after acknowledged database registration. Startup recovery requires exclusive supervisor ownership; unclassified files fail closed and unattributed artifacts remain for reconciliation. Deduplicate content without collapsing source-specific retrieval events or rights. SourceArtifact, SourceRecord, Assertion, Observable and ProcessingRecord remain distinct. Changed artifact does not imply every record changed. Full snapshot withdrawals require validated completeness and documented source semantics. Valid empty responses, errors, unavailable/stale sources and unsupported input are different states.

## 4. Relational intelligence storage

Separate logical schemas for source, intelligence, lifecycle, correlation, assessment and runtime. Typed observable families: IP (inet), network (cidr), endpoint (address, port, protocol), domain, URL, algorithm-qualified binary digests, certificate fingerprints, CVE, ASN and email. Versioned pure normalization; no generic JSONB primary store. Supplementary provider metadata may use JSONB where justified. Structured assertion predicates (including STIX compound predicates) must not be flattened or treated as supported until explicitly implemented.

Deduplicate canonical values but preserve independent assertions, source records, versions and lineage. Enforce typed referential integrity; no unconstrained polymorphic foreign keys. Current views are rebuildable. Changes move forward. Bulk bounded transactions, no rewrites of unchanged assertions; accepted changes, durable processing checkpoints and correlation work commit atomically. A partially staged snapshot cannot publish withdrawals or be labeled fully accepted.

## 5. Configurable lifecycle

Preserve source observation/publication times, retrieval, validity, withdrawal, effective and recorded times separately in UTC. Unknown remains unknown. Lifecycle, source health, conflict, review and applicability are distinct. Provider validity takes precedence; fallback is explicitly local and versioned, not provider fact. No invented historical validity for undated sources. Expiration is not benignness or deletion. Outage is not withdrawal. Corrections preserve originals.

All durations configurable. Candidate fallback days: IP 7, endpoint 14, CIDR 30, domain 30, URL 90, hash assertion 365, certificate assertion 365. Prior interactive selections cannot be independently verified; final defaults require confirmation. Distinguish hash identity from assertion validity. Indexed due work and bounded retention; matching enforces validity even when maintenance is delayed. Retention is not destruction authority; protect referenced evidence, holds, original-history requirements and destruction audit.

## 6. Observation projection and correlation

Projection exposes stable observation identity, authority/sensor, typed observed values and context, event time, evidence reference, coverage and committed ordering/watermarks. No raw packet payload or full SoR duplication by default. Interface and physical placement require reconciliation with relational SoR development before integration.

Engine A evaluates new observations against applicable intelligence; Engine B evaluates new/changed intelligence against history and reevaluates affected matches. Share deterministic native matching and explicit applicability functions. Deduplicate candidate lookups, retain individual evidence/context. Exact, label-aware suffix, network containment and endpoint semantics separate; no URL inference from SNI, no C2 inference from IP alone, no arbitrary weighted scoring. Unknown timing/scope is not a satisfied predicate.

Consistent published high-water marks, durable checkpoints, bounded work and stable idempotent match identity (observation, exact assertion version, matching rule/profile, matched field/context). Advance only after durable commit including contiguous completion across parallel workers. Deduplicate overlapping A/B coverage. Late arrivals, replay, changes and revocations cannot create silent gaps. Search all available applicable history by default; explicit coverage gaps and as-known-at-time versus current-knowledge modes. No direct SoR queries even during recovery.

## 7. Assessments and notifications

Observations/Sightings, assertions, matches, applicability, assessments and findings remain distinct. Versioned deterministic rules explain facts, uncertainty and conflicts; source reliability, confidence, severity and independent corroboration separate. Redistributed copies of one upstream report are not independent sources. Group findings by scoped identity, context, rule and configurable activity window; an IP is not a durable device identity without corroboration. Preserve evidence references and coverage; incremental counts idempotent and reconcilable.

Investigation status separate from intelligence validity. Preserve prior revisions and analyst decisions. Notifications asynchronous, deduplicated and configurable; no automatic enforcement or cross-product DB writes. Authorized APIs expose findings with evidence and coverage.

## 8. Resources, configuration and recovery

Proposed lab defaults, not measured limits: 25% host CPU, 8 GiB memory budget, 250 GiB OPTIC parent quota including descendants/snapshots, 100 GiB DB/WAL, 100 GiB artifacts, 10 GiB staging, 10 GiB jail, 5 GiB runtime, 25 GiB recovery headroom. Confirm actual capacity; quotas are not reservations. Monitor pool-wide free space, snapshots, WAL and recovery reserves. Candidate pressure thresholds 75/85/90%. PostgreSQL shared_buffers 512 MiB, max_connections 32, work_mem 8 MiB; validate aggregate usage and actual controls. Keep fsync, full_page_writes and synchronous_commit enabled. Enforce host jail limits, bounded Go memory/queues/SQL and ZFS quotas; measure impact on FI and SoR. Historical correlation yields first; essential custody, recovery and maintenance cannot starve. No idle busy polling.

Per-engine workers, scheduling, timeouts, batch bytes/records, validity, retention and storage thresholds configurable. Candidate active worker defaults 1–4 acquisition/processing/incremental/historical/assessment, 1–2 DB/lifecycle, one maintenance; allow 1–16 where justified. Candidate correlation batch 25,000 records with byte/time bounds; lookback all available. Reject impossible limits, unknown settings and forbidden security overrides. Direct SoR access, automatic enforcement and unauthorized export are hard invariants, not toggles.

Startup validates schema/config, recovers custody and durable work, restores checkpoints, resumes engines. Provider/projection failures degrade only dependent work. Never silently discard pending evidence for capacity. Missing projection history is partial coverage.

## 9. Installation and acceptance roadmap

Independent installer: read-only discovery, validated sealed plan, one explicit operator approval, jail/dataset/network/resource provisioning, dedicated identities and database, versioned migrations and verified startup. No receiver/SoR restarts or mutations. Preserve data by default on uninstall; destructive reset requires explicit scoped approval. Pin builds, report effective configuration; upgrades require compatible recovery. Human/structured status, sources, storage, workers, checkpoints, reconcile, selftest and version.

Engineering order: OPTIC-01 governing contracts/reuse audit; 02 config; 03 relational migrations; 04 runtime/resource coordinator; 05 acquisition/custody; 06 normalization/processing; 07 initial approved public adapters; 08 lifecycle; 09 projection; 10 A/B correlation; 11 assessment/notifications; 12 installer; 13 C220 acceptance.

Acceptance is not design approval. Require schema constraints, malformed/oversized handling, real feed preservation/idempotence, completeness/withdrawal checks, crash/reboot recovery, temporal/context matching, late arrivals and A/B race coverage, assessment/notification deduplication, authorization/no SoR credentials, capacity/resource limits, measured C220 baseline versus idle/acquisition/historical load, shutdown/upgrade independence. Record exact build, config, test output and coverage. Agree numerical throughput degradation tolerance before testing. No unsupported PASS claims.

## 10. Remaining decisions

Review earlier CISA KEV and source-preservation code; reconcile configuration defaults; approve provider licenses; define projection protocol/ownership/retention/placement; measure storage and host controls; establish benchmark thresholds. No deployment or acceptance is implied by this contract.

## Acquisition runtime coordination

The acquisition engine holds an exclusive persistent local lock across startup recovery, scheduling, execution and shutdown. Recovery restores approved database deadlines. The coordinator consumes authenticated host measurements, evaluates CPU, memory and storage pressure, applies adaptive worker limits and dispatches bounded collection leases. Successful or recorded-failure outcomes restore the exact durable next-due time from PostgreSQL; uncertain outcomes block only the affected collection until reconciliation. Storage admission denials defer local dispatch without manufacturing a failed retrieval or advancing a durable schedule. Storage refresh requires a newer sample after the last workers drain. Pressure stops new admission, not in-flight custody. Shutdown cancels bounded work and drains worker completion and journal settlement before releasing ownership.

Host publication uses a versioned Ed25519-signed sample scoped to one deployment. The host owns the private key and publication directory. The jail receives only a pinned public key and read-only mount. Samples are atomically replaced and checked for signature, scope, consistency and freshness; replaying a timestamp does not ramp workers. Failed sampling does not freshen old measurements. Local ownership assumes a protected persistent lock directory and one authorized service identity. Host hard-limit provisioning, service installation and target acceptance remain pending. The two commands implement a bounded sampling loop and signal-aware acquisition service; actual service identity and peer authentication are installer requirements. Library tests use controlled journal/worker fixtures, not live HTTPS or C220.

## Observable normalization profile

The pure `optic-native-v1` profile supports IP addresses, CIDR, transport endpoints, ASCII DNS names, HTTP(S) URLs, algorithm-qualified file hashes, SHA-256 certificate fingerprints, CVE identifiers, 32-bit ASNs and ASCII dot-atom mailbox identities. Native network host bits are rejected rather than masked. Endpoint protocol -1 remains unknown. IPv4-mapped and scoped IPv6, wildcard DNS names, IDNA A-labels and Unicode domain names are unsupported in v1. URLs preserve explicit ports, root dots, escaped path and query spelling, order, fragments and empty delimiters; no fetching or decoding of reported URLs. Email local parts are case-sensitive and no provider aliases are inferred. Hash and certificate identities remain distinct even for equal bytes. CVE/ASN normalization verifies syntax and range, not actual assignment. Identity changes require a new versioned profile. Original source records and their assertions remain distinct from canonical values. No database writer or provider parser is implemented by this package.

## Bounded processing foundation

The `processing` package separates collection-scoped assertion identity from canonical observable identity and exact semantic revision content. Timestamps retain unknowns and explicit provider/local validity basis; semantic equality compares the canonical payload as well as its digest. A line-framed adapter receives a bounded disposable record. Original byte offset, length, line number and raw SHA-256 establish source record identity within an acquired artifact. Both claims and explicitly classified metadata are accounted for. Deterministic batches obey record and encoded byte limits; the final proof requires exact artifact byte count, SHA-256 and EOF. Partial staging is never accepted merely because a batch committed. Empty stream proof does not establish snapshot completeness. The PostgreSQL stage sink implements private staging in schema revision 8. Each batch stores its exact deterministic encoded bytes and cumulative record/offset/count proof; repeat writes compare the entire payload. Sealing checks the complete artifact identity and contiguous proof under a job lock, without creating accepted assertions or correlation work. Staging is temporary processing custody, not the primary intelligence store. The wire payload ceiling is 64 MiB; the foundation default remains 16 MiB. Multiline CSV and transactional publication are implemented. Other document formats, provider-compressed entities, source-order authority and snapshot withdrawal rules remain pending.

No automatic stage deletion, semantic publication or snapshot withdrawal is authorized by a stage seal. The next writer must establish explicit source-order authority and publish typed intelligence and correlation work transactionally.

## Typed publication and acceptance

Revision 9 implements a separate, bounded job acceptance transaction. A sealed job is locked, publication serialized per collection, and each staged batch decoded into typed rows. Set-oriented family-wise INSERTs deduplicate native observables without no-op updates. Source record provenance includes raw offset, length and SHA-256. The writer verifies the exact lexical semantic JSON digest and compares exact semantic payloads on digest reuse. Distinct historical semantics create revisions; repeated historical semantics add delivery lineage, not a new current-state event. New assertion versions enqueue correlation work by the existing atomic trigger. All typed rows, batch receipts, processing terminal and acceptance proof commit together or roll back. No lifecycle event is created, and acceptance of an empty artifact is not withdrawal authority. The caller must supply job limits (maximum 1,000,000 records and 1 GiB encoded payload); performance and resource bounds require C220 benchmarking before activation. The parser and runtime are trusted to produce the versioned canonical JSON and normalization profile; the database validates the digest, relational constraints and typed mappings. Legacy published rows require explicit reconciliation, not invented semantic evidence. Provider parsers, dispatcher and custody-to-parser streaming are implemented. Stage cleanup, source-order policy and lifecycle remain pending.

## Shared processing dispatcher

A single initial processing slot shares the acquisition coordinator's exclusive ownership and pressure samples. It drains acquisition before processing, alternates with due acquisition, and requires a fresh post-work sample before new admission. Signed resource wire version 3 includes database dataset availability and explicit jail accounting availability; older samples are rejected. Configured database/WAL headroom is a conservative admission estimate, not an actual per-job ZFS reservation. Durable database leases bind job/profile and token; retry delay and attempt ceilings prevent tight error loops. Only currently enabled, approved profiles may dispatch. Publication is token-bound and verifies current approval; the runtime role cannot directly invoke the earlier unleased acceptance function. Streaming decompression stages privately and delays sealing until full original entity proof and successful decompressor exit. Sealed jobs replay acceptance without repeated decompression. Processing is inactive until explicitly configured and database-approved candidate profiles are selected. Concurrent processing workers, live FreeBSD validation, stage retirement and operator recovery tools remain pending.

## Provider parser contracts

DROP IPv4 and IPv6 candidates use independent stateful JSON-lines sessions. A mandatory terminal metadata record proves provider row count before a private stage seal; each retry creates a new session. No provider generation timestamp becomes a claim validity interval. The dispatcher supports session factories and final validation before seal. Provider activation requires exact collection/profile binding, enforced source cadence and readiness review; see [public provider review](PUBLIC-PROVIDERS.md).

## Multiline document framing and provider identity

The shared processing path now accepts a bounded record framer. Strict CSV framing preserves original delimiters, embedded line breaks, offsets and SHA-256; the existing Line field and line: locator mean logical record ordinal for CSV. CISA KEV v1 requires the current twelve-column header, unique canonical CVEs, required descriptive fields, calendar dates and the documented ransomware/forensic-triage flags. It maps catalog membership and the two flags to a versioned classification. Other fields remain attributable raw evidence; no date-only value becomes an exact UTC observation or validity timestamp. A nonempty, structurally valid CSV is not independent source count or withdrawal proof. The candidate binding helper validates exact provider/collection/adapter/endpoint/profile and a conservative daily cadence. Authoritative PostgreSQL policy binding and runtime activation checks are implemented. Freshness classification distinguishes retrieval health from provider release age; absent or future release timestamps remain unverified. Persistent freshness records are implemented; operator presentation remains pending. Default configuration selects no providers.

## Authoritative provider registration and freshness

Schema revisions 11 and 12 seed three disabled source contracts, with exact endpoint, parser profile, minimum acquisition cadence and terms reference. The configuration authority retains reviewed policy and immutable exact configuration bytes plus SHA-256 in a versioned binding. The runtime cannot create a binding or change provider readiness. Quiesce before policy changes; the migration disables old approvals without changing existing due times. Binding checks gate approval, acquisition attempts, dispatch and publication; a lower interval cannot be substituted for an approved interval. Contract readiness may be revoked without granting fresh acquisition authority. Metadata sessions supply either a provider release timestamp (DROP) or calendar coverage date (KEV). A token-bound transaction records metadata alongside a complete stage seal. Acceptance requires that proof for metadata-bearing providers. Persistent owner-only status reports independent retrieval and release age, latest accepted job and policy lineage, and date coverage without inventing release time. Status uses indexed retrieval history, not a cached freshness flag. Readiness reviews, full live format verification, actual service activation, operational status UX and cleanup remain pending. No provider is activated by migrations.

## FreeBSD packaging and runtime activation

The independent build produces three pinned binaries, migrations and disabled host/jail rc.d definitions. `pathfinder-opticctl` emits canonical owner binding SQL without network or database access. Runtime selection is explicit and bound to the compiled candidate identity, profile, endpoint, cadence and database approval. Provider metadata sessions and format-specific framing are wired into processing. An earlier sealed job lacking required metadata is reparsed rather than repeatedly attempting acceptance. Host and jail file installation are separated; fresh jail, storage, identity, database, signing key and resource-limit provisioning scripts are provided; target inventory, network policy and live acceptance remain target-specific. See [installation](../deploy/freebsd/INSTALL.md).

Fresh provisioning creates five quota-bound child datasets (jail, database, artifacts, staging, runtime), a host-owned signing seed, a persistent read-only nullfs resource mount, and explicit dedicated jail start with optional RACCT rules. The isolated database service uses local peer authentication and no TCP listener. Boot activation and provider activation remain explicit acceptance decisions. Existing installations and shared network configuration are never rewritten by these scripts.

## Adaptive resource mode

Foundation `resources.require_racct=false` (default) uses host CPU/VM pressure and ZFS quota/availability, without reading jail RACCT counters or installing RCTL rules. The host and jail agree on the accounting mode through authenticated wire version 3; unavailable jail counters are identified rather than represented as measured zero usage. CPU and memory budget fields are not hard jail-wide ceilings in adaptive mode. The configured worker limits, batch sizes, PostgreSQL configuration and ZFS admission remain active. Explicit enforced mode requires RACCT already enabled and applies dedicated jail rules during provisioning/start. No host boot tunable is changed and no reboot is required for adaptive mode. Actual hard-rule behavior and FreeBSD sampling require target verification.

## VNET deployment boundary

The FreeBSD provisioner uses VNET, not host shared-IP aliases. The target owner supplies an existing bridge, reserved epair ID, IPv4/prefix and same-subnet gateway. Host prestart creates only that dedicated pair, sets matching MTU and attaches its host peer; the jail peer and default route are configured in the jail. Poststop refuses unrelated interface removal by checking the dedicated description. No shared PF/NAT rules, bridge settings, net-core configuration or other jails are changed. The installer cannot prove network-wide IP uniqueness or egress policy; these require target inventory and explicit acceptance.

## Accepted snapshot membership (revision 13)

Owner-controlled reconciliation of accepted, metadata-proven snapshots records current listed/not-listed membership, immutable transition identities and an idempotent per-job receipt. The latest accepted source chronology cannot regress. An unchanged delivery advances last-listed without creating a new assertion version or transition; absence records NOT_LISTED, never a provider revocation, expiry or automatic block. The existing adaptive processing slot reconciles one accepted, currently authorized snapshot before starting another publication. It uses the configured processing record ceiling, database timeout, and storage reservation. An invalid source chronology, ambiguous membership or exceeded record budget blocks that collection for owner review, leaving its previous projection untouched; other collections remain eligible. Existing accepted jobs are eligible without reacquisition. Correlation consumption is not implemented.

Snapshot transitions enqueue `SNAPSHOT_CHANGE` in the existing correlation work table in the reconciliation transaction. Each work item references its exact transition and current assertion version; repeated absence/relisting of one semantic version remains distinguishable. Existing `NEW_VERSION` and `LIFECYCLE_CHANGE` receipts are preserved. Unchanged snapshots do not enqueue membership work. Correlation consumers must distinguish historical semantic publication from current provider membership and coalesce overlapping evaluation without erasing work provenance.

## Authenticated observation projection profile v1

The independent OPTIC Go module exposes a bounded projection contract in `go/projection`. It mirrors the existing SoR `sensor_observation` identity (original batch UUID and one-based record ordinal, SHA-256 deterministic observation UUID) and nanosecond event time. Each signed window is confined to one accepted original batch and carries its source payload SHA-256, sensor UUID, total original records, exact consecutive ordinals, interface/VLAN and nullable source/destination address/port, protocol, DNS query and TLS SNI. Rows without an IP are still counted for coverage. Names retain exact observed spelling; unsupported matching normalization must not invent a value. No packet payload, URL inference, conntrack or DNS child projection is introduced in this initial profile.

Ed25519 signatures cover canonical window bytes. Consumer binding pins authority, deployment scope, epoch and a dedicated public key. A monotonically increasing exporter sequence and previous-message digest identify contiguous receipt coverage independently of event time, including late observations. Limits: 4,096 original records and 8 MiB signed envelope per window. Exact current receipt replay is idempotent; older replay requires durable receipt lookup. Gaps and conflicting digests fail closed. A signature is producer authentication, not independent proof that SoR committed evidence. The authorized producer must read only accepted batches. No producer, persistent cursor, storage admission, transport or automatic activation is installed by this change; all require integration and acceptance before use. No SoR files, credentials or direct connection from OPTIC are introduced.

## Durable observation intake (revision 14)

The owner-enrolled projection binding is disabled by default. PostgreSQL pins one authority/scope/epoch and public key, retains the exact signed message digest/signature and per-window receipt, and stores only native typed observation columns and original batch lineage. A single locked binding transaction validates sequence, previous digest, immutable batch identity, contiguous batch ordinals and row counts, then commits observations, receipt and both checkpoints. Exact historical replays return the original receipt without inserting rows. Conflicts, partial windows and disabled bindings cannot advance coverage. The Go ProjectionJournal verifies Ed25519 and canonical bytes against the owner key before invoking its restricted SQL capability; SQL independently checks enrollment and relational bounds, not the signature itself. The runtime role is trusted to run that verifier and has no direct projection table access. Epoch rollover, producer integration, transport, scheduler storage admission and correlation consumption are not yet enabled; a partial batch remains explicit in accepted_ordinal versus record_count.

## SoR-side bounded publisher adapter

The independent `go/publisher` package reads a receiver-owned, read-only `retired` receipt (retirement is authorized by C1-B verification, not the A-only SQL completion marker). It checks the original READY key, stream/profile, receipt mode and bounds; a separately provisioned SELECT-only SoR-side connection must match the registered sensor, wire batch, payload digest/bytes, record count, preservation time and SQL completion. Each read-only repeatable-read transaction selects at most one configured contiguous ordinal window plus a duplicate-detection row, signs the exact native observation projection, and fails on missing retained rows. It never locks or writes C1 custody or SQL records. One immutable pending file per binding provides a bounded atomic handoff (fsync + no-replacement hard link); OPTIC reads it through a read-only mount and verifies the enrolled signature. No publisher or exporter connection is installed in OPTIC. No service, automatic scanner, durable producer cursor or authenticated acknowledgment/retirement path is enabled yet; an independently supervised publisher must reconcile the accepted receipt before advancing or deleting its pending window. Never substitute READY or A completion for retired authority. Retention loss remains a coverage gap, not an invented watermark.
