# Continuous relationship projection

Development branch; independent correlation jail and PostgreSQL database on WORK. Source archive is read-only. No direct SoR connection, no threat judgment, no synchronous barrier in ingestion. The existing live archive is not changed by this development commit.

## Discovery and authority

Archive registration and exact hourly membership are transactional but can precede relational B. A registration is therefore a candidate, not permission to project. The archive catalog discovery feed assigns a transactionally serialized monotonically increasing ID when membership is inserted. Migration backfills existing membership under a write-excluding lock. The singleton counter and entry are in the same transaction: rollback does not create a gap, and concurrent commits cannot publish a higher ID ahead of a lower one. Replay of membership is a no-op. Sequence IDs are not observation timestamps. A catalog UUID identifies the feed; restore or replacement requires explicit reconciliation, never silently reset a checkpoint. Migration is to the dedicated archive catalog only, not SoR.

The reader uses only the two granted views, bounded keyset pages ordered by discovery_id, never repeated historical scans or timestamp watermarks. A separate local transaction stages all candidates and advances its durable cursor together; pending candidates remain independently retryable, so a delayed B proof cannot block unrelated later originals. Persist catalog identity, projection version and exact source pins. A page must be contiguous with the local cursor; reject identity/digest conflicts. Check for source rewind and catalog replacement at every poll. Database rollback/restoration policy must reconcile prior source pins before resumption.

Before any projection, check receiver-owned tiered completion and authorization through a read-only mount. Compare exact receipt, B proof, writer completion, independent archive proof and membership pins to the catalog candidate and immutable manifest. Absence is pending, not success; conflicting pins are a visible error. Archive availability must be checked and exact decoded bytes/hash/count verified on every first projection. Do not project partially decoded evidence. No B simulation outside fixture tests. Keep pending retry state bounded by storage policy, never drop unprocessed evidence.

## Projection

Canonical IPs, normalized DNS names, sensor/vantage scope; evidence kinds remain separate. First implementation: SNI to observed destination IP, DNS A/AAAA owner to answer IP. Do not infer that a DNS answer was contacted or that two IPs represent the same endpoint. Expand CNAME, enrichment, endpoint and service evidence only after explicit field and scope validation. Aggregate locally by source original, evidence kind, scope, relation and UTC hour. Preserve counts and nanosecond first/last event times; no per-packet database upserts. Commit contribution lineage, rollups and exact original/version completion atomically using bounded staging and set-based merge. Retry exact identity no-op; conflicting identity fails closed. Availability/coverage must distinguish unsupported streams, no matches, pending and failure. Do not claim correlation across pre-archive legacy history.

## Implementation sequence

1. Durable candidate feed and restricted reader (implemented in archive SQL 0003/0004).
2. Correlation DB discovery checkpoint and pending state (implemented); exact receiver completion and archive readback adapter (implemented; CI pending).
3. Extract and batch-aggregate typed evidence; transactional lineage/rollups and independent rebuild/reference tests.
4. Native runtime, separate WORK jail and DB, read-only mounts and source access. Benchmark against direct SNI/DNS reference results and measured archive processing. No new live migration until acceptance.

## Scheduler

FI backend efficiency review (dev/backend-usn-efficiency-20261206 at d8eddc56b67996c29f883674d811704d1b9ae222) removes the poll delay after a productive bounded READY pass. Pathfinder A/B already has persistent adaptive workers, publication hints, bounded queues and independent B dependency deferral; it still drains a scan and sleeps. Do not transplant the FI scheduler or change live A/B without separate measurement. Correlation discovery processes at most 256 candidates per transactional page and immediately continues while progress is made, sleeping only on empty work (5s default, configurable). Pending projection work will have an independent due-time index and retry scheduling, so blocked candidates cannot spin or block unrelated discovery. No periodic full-history enumeration. Errors return to the supervisor, not a tight retry loop. The initial target integration tests use a disposable owner connection; runtime least-privilege grants and projection state binding remain subsequent gates.

## Read-only original adapter

The correlation source package uses the archive custody reader without opening a writer or verifier service. The staged JSON pin is decoded strictly and bound to its discovery ID. Receiver retirement completion and permanent authorization must validate against the retained receipt and B proof identity. Compare writer, archive verifier, membership and reconstructed canonical catalog acknowledgment digest to the receiver-owned pins, then check the immutable manifest and original/encoded lengths, hashes and record count. The reader opens COLD only after completed retirement, decompresses once, and writes to a provisional batch-local destination. Pending retirement is not an error; a completed original with missing or corrupt COLD data is an error. No temporary proof feed is needed after receiver cleanup. No SoR access, write access to COLD or READY, or correlation publication occurs in the adapter. Deployment read-only mount checks and relationship extraction/atomic merge remain separate gates.
