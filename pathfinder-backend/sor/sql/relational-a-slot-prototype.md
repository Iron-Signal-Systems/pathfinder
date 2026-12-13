# Reusable A staging slots — isolated engineering candidate

Not a deployment migration. The CI transaction provisions eight logged, independent copies of the complete 55-table typed A schema, including recursive and nested foreign keys. No runtime role is granted access. The fixture rolls all objects and synthetic evidence back.

## Direction

A slot is a storage-generation lease, not a worker or a second correlation stage. Candidate pool: 8 initial, 32 maximum; target 1 million source records, subject to real byte and age limits. Admit whole originals. B and C may process committed originals while other originals arrive in the same open slot. Seal on size, byte budget, age or pressure. Release only after all members have exact independent B/C proofs and SQL conservation. Use one checked transactional TRUNCATE RESTRICT for the complete FK island and atomically advance the slot generation. Keep membership and completion pins outside the slot. Never reuse a stale generation.

## Implemented in prototype

Full typed table/FK cloning; bounded admin provisioning; exclusive reservation and membership; record target; explicit sealing; exact C SQL pin/count check; generation fence; exact per-family parent count check; checked TRUNCATE RESTRICT; rollback and cross-slot isolation fixture.

## Required before deployment

- Runtime A/B/C routing, generation leases held through each operation, strict role/SQL authority, crash-safe replay, atomic A COPY and ledger integration.
- Actual B/C proof validation and wireless report conservation via trusted reclaimer; the synthetic C fixture is not authority.
- Adaptive physical provisioning and retirement with storage bytes/age thresholds, per-family pool sizing, oversized original policy, fair scheduling and backpressure.
- No permission to truncate arbitrary tables; bounded lock waits and failure recovery. Read-only B must use a compatible shared lease rather than row-write locks.
- Benchmark concurrent ingestion/verification/correlation with real typed evidence, 8/16/32 slots, actual WAL bytes, total disk footprint, catalog overhead, slot head-of-line blocking and reclaimed records/sec. Compare adaptive row-delete baseline. Retain old schema until its live backlog is safely drained; do not reset or migrate without explicit approval.

## Real-proof bridge regression

The disposable CI database also provisions an empty lab for the existing V7 summary lifecycle test. A test-only bridge uses actual READY/retired receipts, B proof, C publication, exact SQL disposition (including wireless report fields), and the existing original lock. It must refuse a committed but unpublished C result, then release only after actual proof publication and receiver retirement. A mirrored typed slot tests the release path; A/B/C still operate on legacy staging during this fixture. Slot-native routing, leases, role grants and performance acceptance remain outstanding.

## Slot-native V7 path

A candidate-only target directs wired V7 COPY into a reserved slot in the same transaction as shared original metadata and A completion. B uses its actual read-only role and acquires a shared session lease before its repeatable-read snapshot. C checks membership under a shared transaction lease and invokes a lab-specialized copy of the existing V7 SQL function (only the physical source schema changes). Reclaim takes an exclusive generation lease before truncating. The native test verifies stale generation refusal, no shared A evidence rows, exact summary/individual conservation and receiver retirement. The lab remains non-deployable; production routing, other families, least-privilege authorization, shared completion checkpoint integration and adaptive allocation are still required.

## All-family routing candidate

The COPY allowlist accepts only exact numeric lab schema identifiers 1–32. Wired and wireless A/B paths now accept a checked slot target, with independent readback and generation fencing. C specializes the existing V7, individual and wireless commit functions and the three wireless merge helpers; retained storage and aggregation semantics do not change. The real mixed-age lifecycle fixture now additionally tests native slot processing for all seven streams, exact wireless report conservation, stale generations, A/C replay and physical reuse. This is test-only routing, not service activation. The shared A reclamation pin and live proof cleanup still need slot-aware integration before deployment.

## Shared completion integration

All seven native lifecycle subtests passed, but the following populated-retention test refused expiration because the legacy A completion pin was still pending. Native reservation now explicitly marks membership; release verifies exact shared A receipt/count and absence of shared evidence, then updates both completion ledgers and advances the slot generation in one transaction. Synthetic/mirrored fixture membership cannot mark shared A complete. Native tests also exercise existing B/C owner proof cleanup. Live row-reclamation discovery must exclude pending native members before this can be enabled outside the lab.

## Bounded manager prototype

Reserve accounts for immutable source payload bytes as well as records. A separate serialized manager pass seals open generations by record limit, source-byte limit, age, or inability to fit a waiting original. It skips currently locked A writers, grows by at most one physical slot per pass when no eligible capacity remains, and reports blocked at the configured ceiling (8–32). No table-drop shrink path. Fixture verifies eight-to-nine growth and capped backpressure. Source bytes are not a physical PostgreSQL storage ceiling; actual heap/index/WAL measurement, independent controller integration, and family fairness remain required.

## Shared dispatch and legacy coexistence

The existing dispatch can now resolve a native slot from immutable batch identity and receipt pin, instead of accepting a caller-provided slot. B and C use the normal dispatcher in the all-family fixture; no native assignment routes to the existing shared A path. Legacy row-reclamation discovery excludes native assignments; both its Go transaction and lab SQL reject pending native deletion. Old databases without a lab schema retain the old query. The slot routing switch is internal only. Native release scheduling, least-privilege provisioning, explicit config, deployment migration and benchmark gates remain outstanding.

## Native reclamation pass

The proof authorization bridge now lives in the candidate runtime code. A bounded controller pass discovers C-completed native originals, defers missing C publications, validates exact custody and B/C pins, commits each authorization, then releases only sealed fully authorized native generations. Authorization and release are separate transactions; no source payload decode or row-by-row evidence deletion. All-family fixtures now exercise this pass. It is not yet activated by the service; bounded fair discovery across deferred pages, least-privilege SQL grants and service controller integration remain required.

## Restricted role acceptance

The seven-family slot fixture now runs A, B, C and reclamation through their actual retained roles. A can use only the bounded native reservation wrapper and insert typed slot rows. B has SELECT only. C has SELECT and execution of the source-specialized merge functions, but no slot writes. The existing NOLOGIN reclaim executor owns the checked authorize/release functions and has fixed-table TRUNCATE privileges; the login role has neither raw TRUNCATE nor ledger writes. Provision/manage remain administrator-only. The fixture checks denied privileges across all four roles. This remains lab DDL, not a production migration.

## Fair native authorization discovery

The controller can retain a bounded keyset cursor across passes, ordered by committed C timestamp and original UUID. A missing publication advances discovery without authorizing the original; a short page resets the sweep. Durable member authorization remains the restart checkpoint. The real seven-family fixture commits C without publishing, checks deferral and cursor advancement/reset, then recovers publication and releases the slot. This removes repeated-head-page starvation; continuous controller integration is still pending.

## Continuous runtime candidate

Optional slot_mode (default false) must match the installed slot schema on every retained stage at startup. Existing READY dispatch runs A/B/C against durable membership; a failed reservation rolls back and defers the original in receiver custody. The same adaptive legacy reclaim scanner runs a bounded native page and age sealing before each legacy page, with independent keyset cursors. No additional daemon or jail. The restricted manager may activate a pre-provisioned disabled empty slot but cannot execute DDL. Administrator provisioning and physical storage benchmarking remain necessary; no additive migration/package activation exists yet. The fixed candidate admission settings are 1 million records, 1 GiB source payload, 30 second age; maximum physical slot IDs 32. Runtime growth is logical activation, not physical creation.

The acceptance fixture now invokes the live A worker with unavailable slots, verifies rollback of the new original metadata and deferred READY custody, then activates one physical slot under the A role and retries the same original. The reclaim role seals an aged generation through manage_native. The SQL fixture verifies restricted activation of an offline-provisioned slot and no unnecessary activation. These are focused runtime-path tests; a full continuous service/restart and throughput test is still required.

## Additive upgrade candidate

The same schema source now supports an explicitly approved populated upgrade, pinned to the existing database OID and retained contract, PostgreSQL 18, quiescent client sessions, current role/admission checks and bounded DDL lock waits. It creates 8 active plus 8 disabled standby slots, preserving shared A rows and all existing C data/metadata. The disposable migration test fingerprints existing metadata, completion pins and typed evidence before/after; then rolls back. Existing peer CI explicitly enables slot mode rather than disabling the runtime mismatch guard. The production package and guarded deployment procedure are not yet updated; no execution on C220.

## Concurrent backend acceptance

The concurrent fixture preloads real V7 READY originals, starts actual A/B/C READY scanners with separate restricted connections and adaptive pools, and runs the native reclaim controller concurrently. It samples durable A/C/reclaim record totals, B completion reports, active/open/sealed/free slots, physical slot relation sizes including indexes, and global WAL insert-LSN deltas. Default 24 × 2048 = 49152 records is a correctness smoke test; bounded environment overrides allow larger disposable runs. It excludes fixture generation, network admission, mixed legacy backlog and periodic receiver reaping from the measured workload. Receiver retirement is checked at the end. The end-to-end average includes slot age sealing and drain. Neither shared CI timing nor this fixture alone establishes 50k/s on C220. Target acceptance must use sustained real mixed traffic and maintenance, measure each stage over steady-state windows and ensure backlog/storage remain bounded. Lookup now resolves A completion and native slot membership in one SQL snapshot, preventing a missing assignment from racing a native commit into a legacy read.

## Restart recovery coverage

Each seven-family fixture now discards and recreates the A worker connection after commit but before a local checkpoint, and discards and recreates the C worker after SQL commit but before proof publication. It also commits the reclaimer authorization, begins a real slot release (including TRUNCATE and ledger changes), then closes the connection before commit. The reopened controller must see the original sealed generation and complete restored rows, retain the durable authorization, complete release once without reauthorizing, and reject a stale second release. These are SQL-session interruption and restart-boundary tests, not PostgreSQL power-loss or filesystem crash simulations. A lookup before A completion must return the deferral sentinel for every family.

## Native-only retained runtime correction

C220 exposed legacy page starvation: 16 sealed slots, 11.2 million native records fully C-correlated, zero releases while the legacy row-delete page held the scanner. Retained runtime now requires slot_mode and rejects any shared A completion without exact native ownership. Reclamation invokes only the continuous native controller (minimum 128 authorizations per bounded pass); there is no call to the legacy row scheduler. B/C cannot fall back to legacy staging in production. Legacy helpers and shared typed schema remain only for existing regression tests and schema templates; shared completion metadata remains part of the proof contract. The concurrent test calls the same native controller as the real runtime. A fresh database/custody epoch is required for the next target test; do not overwrite the previous database or replay old completion proofs.
