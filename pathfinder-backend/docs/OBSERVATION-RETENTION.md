# Sensor observation storage and retention

**Approved development target (2026-12-06). Not deployed.** This contract supersedes the archive-dependent sensor correlation and indefinite sensor-original retention designs on this branch. It does not change external intelligence-source preservation rules or authorize destruction of existing operational data.

## Policy

```json
{
  "retention": {
    "fast_days": 2,
    "warm_cutoff_days": 7,
    "cold_expiration_enabled": true,
    "cold_expiration_days": 90
  }
}
```

All ages are cumulative UTC observation age, not residence time per tier. FAST is age [0,2 days), WARM [2,7), COLD [7,90), expired [90,infinity). Configuration is root-controlled and validated before any maintenance. Require 0 < fast_days < warm_cutoff_days < cold_expiration_days; expiration can be disabled explicitly. Invalid, absent or ambiguous policy fails closed. No implicit expiration for the existing deployment. Negative/future timestamp handling follows the wire contract; never classify by delivery time instead of observation time. A batch spanning age boundaries must not determine the age of all of its rows.

## Logical architecture

```mermaid
flowchart TB
 S[Sensor] --> R[Receiver: temporary durable READY]
 R --> A[A: normalized recording]
 R --> B[B: independent verification]
 A --> DB[(One Pathfinder SoR)]
 DB --> B
 B --> R
 R --> T[Reclaim verified transport batch]
 subgraph D[SoR storage tiers]
 F[FAST: 0 to 2 days] --> W[WARM: 2 to 7 days]
 W --> C[COLD: 7 to 90 days]
 C --> X[Policy expiration]
 end
 DB --- F
 DB --> Q[Restricted reporting and correlation queries]
 Q --> O[OPTIC integration]
```

No new correlation jail, independent correlation database, permanent duplicate original archive or archive-read prerequisite. Correlation runs with the existing SoR services using typed observations and normalized identities; verified completeness is represented explicitly. Keep A/B independent. Transport custody remains durable until B proves all required source fields and record multiplicity were recorded correctly; correlation coverage is a separate tracked concern. Reclaim transport only after the verified handoff is complete. Retain only bounded replay identity and necessary operational metadata, not original wire bytes indefinitely. Replays must not resurrect expired records.

## Physical design candidate

Prefer a single PostgreSQL instance with time-range partitions on FAST, WARM and compressed ZFS COLD tablespaces. This avoids a custom historical query engine, separate relational-to-file archive, and duplicate persistent observation representations. Measure actual cold compression and query cost before acceptance; ZFS compression does not guarantee a particular ratio. Partition heap, indexes, TOAST and dependent child tables must follow the same cohort. Keep global dictionaries/reference data separately; remove only unreferenced keys after proving no retained cohort uses them. Do not assume moving a heap moves all its indexes. Tablespace moves are transactional but can copy data and take locks; use bounded closed cohorts, lock timeouts, restart-safe work and measured ingestion impact. No duplicate long-term representation.

Current observation parent is flat (0014); conntrack is partitioned. DNS questions/records, enrichment names, identity endpoints and health children depend on their parent rows. Migration requires actual key/FK/index and A/B query review; never detach or drop a parent alone. Choose partition granularity from measured cohort size and lock budget. Exact query cutoff is observation age; physical transitions operate only on complete closed cohorts whose exclusive upper bound is at or before the cutoff, with a bounded maintenance lag disclosed to operators. Do not expire unverified or unresolved custody; expose blocked expiration and storage pressure. Exact cutoff and physical backlog are separate metrics.

## Verification and retention

- Preserve necessary source fields, nanosecond timestamps, endpoint context, null/empty distinctions and multiplicity during the approved retention period. Dictionary normalization must be reversible for independent B verification; no aggregate-only replacement of required event details.
- Carry forward the measured full-key identity indexes, persistent worker connections, bounded COPY, and fillfactor 70 for frequently updated rollups only where the actual schema/workload supports them. Do not blindly transplant the isolated correlation schema.
- Reporting is read-only and scope-controlled; use the same logical data across all tiers with an explicit coverage/retention boundary. No reporting access to unverified observations without a visible status. OPTIC remains on its own branch.
- Retain bounded batch replay tombstones and lifecycle metrics according to an explicit replay horizon; until that horizon is designed, do not delete replay metadata. Reject late or replayed records outside the accepted retention window without silent loss or resurrection.
- Prove exact row equivalence across transitions, no missing/extra records, crash/restart and rollback, FK safety, late and mixed-age batches, expiration boundary, query equivalence and denial of unauthorized mutation. Verify backup/snapshot retention separately; dropping a partition does not destroy retained snapshots.
- A/B acceptance and 50k sustained rec/s with headroom on C220 remain gates. Existing archived originals, archive service and live SoR remain untouched until inventory, migration, recovery and explicit activation are accepted. No destructive command is provided by this contract.

## Implementation status

Policy cutoff calculation is the first implementation tranche. Storage movement, expiry execution, normalization, replay horizon, existing-data conversion, live query enforcement and service cutover are not implemented by this contract. The current installed archive pipeline continues unchanged until an accepted replacement exists.
