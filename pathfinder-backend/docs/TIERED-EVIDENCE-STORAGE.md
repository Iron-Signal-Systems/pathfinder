# Tiered evidence storage and continuous relationship projection

Status: proposed development contract, not active runtime authority. Development on this branch only; main and installed systems unchanged. This contract supplements the current evidence backend and historical reprocessing contracts. It must not silently change their active guarantees.

## Agreed objectives

- Fast relational evidence: first 48 hours. Warm relational evidence: after 48 hours through seven days total. Cold: original detailed evidence older than seven days, losslessly compressed. Age boundaries are configurable eligibility thresholds, not deletion permission. No approved cold expiry: retain indefinitely pending explicit policy.
- Continuous incremental relationship projection in an independent correlation jail on warm storage, with hourly activity aggregation, per-original durable completion and configurable discovery (initial candidate 5 seconds).
- OPTIC remains separate. No threat judgments, report aggregates or correlation tables in the evidence SoR. No change to sensor wire contract, 1,000,000-record / 300-second rollover, sender or A/B independence.
- Preserve exact evidence bytes, original identity, timestamps, null/unknown distinctions, multiplicity, custody, historical queryability and independently verified lineage. No loss of evidence to reduce storage.
- Benchmark normal live-equivalent traffic and isolated sustained load; no synthetic backlog on the running Gateway/C220 merely to establish peak throughput.

## Current code and blocker

Receiver READY preserves exact decoded original bytes and receipt before acknowledgement. A commits typed evidence and batch completion atomically. B independently verifies all typed evidence against READY. Receiver `ReadyCustody.RetireVerified` currently publishes a durable replay tombstone and unlinks .ready.json, .ndjson and .receipt.json after matching B proof; `RecoverRetired` can finish that unlink following restart. This is not an original-byte archive. B proof files and local checkpoints may subsequently be pruned. The current observation table is flat (0014), conntrack is partitioned; 0014 is explicitly empty-clone-only. Existing evidence is not a destructive migration target.

Thus archive must start at READY, not seven days later. Before enabling the new policy, ensure retirement and recovery paths require the archive proof for new-policy custody. Keep old tombstone behavior isolated to explicitly identified pre-policy originals; never retroactively claim their raw bytes were archived. For legacy relational evidence, retain rows until a separately approved migration/reconstruction establishes exact original digest equivalence or an explicit legacy limitation; never label an unproven reconstruction original. Existing complete originals are not assumed recoverable from PostgreSQL.

## Proposed component boundaries

```mermaid
flowchart LR
 R[Receiver durable READY] --> A[A typed ingestion]
 R --> B[B independent original verification]
 A --> S[(Fast/warm evidence SoR)]
 S --> B
 R --> H[Archive writer independent jail]
 H --> C[(Cold lossless original archive)]
 C --> V[Independent archive readback proof]
 B --> G[Receiver retirement gate]
 V --> G
 G --> T[Durable replay tombstone]
 G --> F[Durable verified evidence feed]
 F --> P[Correlation engine independent jail]
 P --> W[(Warm relationship database)]
 W --> O[OPTIC / reporting]
 S --> M[Governed tier lifecycle owner]
 F --> M
 V --> M
 W --> M
 M --> Z[Archive catalog / restoration]
```

Logical cold archive begins at admission, not at day seven: write an original once, then use it as the authoritative archive after detailed relational retirement. Seven days is the detailed-online retention threshold. Archive staging immediately after READY may be parallel to A/B, but only independently B-verified originals are eligible for verified catalog state. Archive outage must not delay sender ACK for already durable READY; it must prevent original retirement and ultimately surface bounded storage pressure/admission backpressure rather than evict evidence. No archive compression, SQL joins or correlation inside receiver retirement lock. No cross-service synchronous execution barrier in normal ingest.

### Archive custody and proof

1. Archive worker discovers immutable READY receipt and payload; validate key, schema, original byte length and SHA-256, record count and source observation bounds. Stream bounded chunks into same-filesystem temporary archive file; use a versioned lossless codec. Retain immutable receipt and metadata (sensor, stream, wire batch ID, source digest/size/count, timestamps, codec/version, compressed digest/size, policy epoch, catalog locator). No credentials or uncontrolled absolute paths in catalog.
2. Publish without replacement using durable file and directory barriers; existing identity must match exact manifest. Conflicting identity or uncertain publication fails closed. Reserve capacity before writing; bound concurrent work and temp files. Archive reader has no write authority; independent verifier decompresses, checks exact original SHA-256 and byte length, record count/wire semantics and compressed digest. Proof is bound to exact canonical receipt, archive manifest and verification algorithm. Separate writer/reader identity; receiver sees proof read-only.
3. Durable verified event requires matching B and archive proofs. Publish durable retirement authorization with receipt identity and both proof references before removing READY payload. RecoverRetired must recheck policy-bound authorization; a legacy tombstone alone cannot authorize deletion of a new-policy original. Preserve replay semantics and evidence feed after transient B proof cleanup. Archive catalog records availability/verification and restoration status; it is not an assessment.
4. Independently restore originals to isolated staging with verified digest, and re-ingest into disposable investigation database; never modify active SoR on restore. Restore tests across all four streams, missing/corrupt object, disk full, interruption, restart, duplicates and conflicting identity. Backups/replicas and restore durability policy require explicit approval before production archival retirement. Do not treat one ZFS pool as backup.

### Relationship projection

Consume durable verified-original feed or catalog with bounded pending discovery; no repeating full historical scans and no reliance on wall-clock high-water mark alone (late and out-of-order arrivals are valid). Read verified evidence via separately governed read-only source projection or archived original stream; do not give reporting/OPTIC direct SoR access. Prefer original archive stream for independent extraction; compare source CPU/decompression and SQL bounded-batch costs in a disposable benchmark before selecting implementation. Do not consume a batch while A/B verification is incomplete. Correlation outage must not hold ingest locks; the durable archive/feed enables catch-up.

Initial entities: canonical IPv4/IPv6, hostname/FQDN (case and trailing dot normalization, explicit unknown handling), MAC and scoped network/vantage. Relationship examples: SNI -> observed destination, DNS A/AAAA owner -> answer address, same-response CNAME chain -> answer, source/destination enrichment -> corresponding address, observed internal endpoint -> external destination/service. DNS answer does not establish a connection; source/destination evidence types remain distinct. Use versioned configurable internal network classification, sensor/vantage context and UTC event-time buckets. Do not merge observations across interfaces or identities merely because their names/IPs match. Preserve exact originals for detailed investigations.

Maintain unique relationship key, per-evidence-kind counts, first/last seen, hourly activity buckets and lineage back to contributing original IDs. A batch-local aggregate reduces writes (bulk stage + set-based merge, not per-packet UPSERT). Commit contributions and unique original identity + projection version checkpoint in one transaction, replay no-op after exact identity comparison; mismatches fail closed. Test crash before/after commit, duplicate replay, concurrent same relationship, out-of-order events, bucket boundaries and deterministic rebuild from archive. Count observations rather than claiming distinct flows. No silent loss of scope or timestamps. Historical aggregate rebuild/version switch is separately governed.

### Fast to warm to cold

Use configured UTC event-time boundaries with safety watermark, not arrival time alone. Proposed strategy is bounded time cohorts using PostgreSQL tablespaces on fast and warm pools. Evaluate partition layouts covering observations and all dependent DNS/enrichment/identity/health/conntrack tables, keys and FKs, ordered verification cursors, replay and child ownership. Existing flat observation table is the explicit performance baseline; do not blindly undo 0014. Alternatives include separate bounded read-only relational cohorts and catalog routing. Choose only after measuring physical bytes, ingest/verify latency, locks, WAL and query equivalence; no unbounded live table rewrite, massive row delete or full-database copy. If PostgreSQL tablespace movement is used, prove DDL lock duration and available transient space. Maintain one evidence authority; tier metadata changes are governed separately from evidence values.

At age 48h, only sealed eligible cohorts move to warm. At age seven days, detailed online rows may be retired only when each original has exact A/B acceptance, durable verified archive (including approved durability/restore policy), projection completion, durable catalog and explicit approved lifecycle authority. Hold cohorts with late, incomplete, conflicting or legal-hold evidence. No automatic drop until cohort membership/child coverage and cross-boundary original safety are proven. Retain batch identities, counts, original digest, durable receipts/proofs and lineage metadata even after detail retirement. Expose online/archived availability in queries; archived results not silently absent. Cold retention expiry remains disabled pending explicit authorization.

### Proposed configuration (not yet runtime settings)

fast_retention_hours=48; online_retention_days=7; cold_expiry_enabled=false; archive_codec=zstd (candidate levels 3, 9, 19); correlation_mode=continuous; discovery_seconds=5; aggregation_minutes=60; adaptive workers min=1/max=16 and CPU budget 50% are candidate benchmark settings, not guarantees. Capacity reservations, free-space floors, archive retry intervals, worker limits and per-tier dataset paths must be independently configurable. Cold compression level selected by measured size, throughput, CPU and restore time. ZFS compression of already compressed objects should not be expected to yield material additional savings.

## Engineering sequence and exit gates

| Stage | Deliverable | Exit gate |
|---|---|---|
| 1 | Archive contract/config, immutable manifest and streaming codec prototype | Exact round-trip all streams; size/CPU/restore benchmark zstd 3/9/19 against current wire compression; corruption and bounded memory tests |
| 2 | Independent archive custody/verifier and persistent catalog | Crash/restart, duplicate/conflict, capacity and durability tests; no replacement or unsafe path |
| 3 | Receiver retirement gate and durable verified feed | B-only proof insufficient under new policy; recovery cannot bypass archive proof; sender ACK/replay unchanged; no lock-held compression; benchmark A/B interference |
| 4 | Independent correlation DB/jail | Source-evidence labeled unique relationships, time buckets, lineage, transactional checkpoint; compare against exact SNI/DNS reference query and test replay |
| 5 | Physical tier prototype and lifecycle | Disposable clone only; prove age boundaries, FK/child coverage, late originals, hold policy, bounded locks/WAL/capacity and restore; assess performance against flat baseline |
| 6 | Coordinated migration and operational acceptance | Explicit operator approval, existing evidence inventory, legacy preservation plan, source-pinned packages, restore drill and all acceptance gates; no production/live deployment implied |

Current operational sample: 20,504,196 committed records, 10,049 MiB database, 1,732 direct SNI/DNS name/address pairs in 2.922 s. At approximately 1,367 records/s, projected detailed size ~56.5 GiB/day; ~113 GiB fast and ~282.5 GiB warm detailed (plus WAL, transient movement, correlation/OPTIC and headroom). Wire sample 7,824,824 bytes / 371,193 records (~21 bytes/record) is only a candidate archive sizing reference; actual archive size and sustained CPU must be measured. Historical raw payload deletion currently makes it unsafe to assume any existing archive. No cold expiry or relational deletion authorized by this design alone.
