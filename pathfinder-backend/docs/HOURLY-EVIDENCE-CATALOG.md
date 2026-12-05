# Hourly evidence catalog contract

Development-only companion to TIERED-EVIDENCE-STORAGE.md. No migrations or runtime changes yet.

Use UTC half-open hourly cohorts. Example display name batch-20261230-0000 refers to [2026-12-30T00:00Z, 2026-12-30T01:00Z). It is a storage cohort, not a wire batch ID. A permanent UUID and unique start timestamp identify the cohort; the name is derived and never reused for a different hour. The 48-hour fast / 7-day total online retention targets imply about 48 fast and 120 warm hourly cohorts plus open/held/late cohorts. Move only sealed cohorts based on end time, not the name or insertion time. Retain catalog entries after detail retirement.

Proposed normalized tables in the independent warm archive catalog database:
- evidence_storage_catalog: permanent cohort ID, UTC start/end, current lifecycle state, revision; no overloaded scalar proof status that hides partial coverage.
- archive_original: stable sensor/stream/wire batch key, raw SHA256/bytes/count, observed bounds, receipt digest, immutable archive locator, encoded digest/bytes/codec, policy epoch, verification identity and state.
- cohort_original: many-to-many cohort/original membership; exact count of source records in that hour, not total batch count duplicated across hours. Include stream and source-ordinal ranges where supported; ranges may be noncontiguous. An original remains intact even when it crosses hour boundaries.
- cohort_relation: physical online relation/partition mapping by evidence family and generation; include indexes/children as governed physical objects, no unsafe interpolated SQL identifiers.
- cohort_transition: append-only authority, prior/new state, effective time, proof references, failure reason; current state is transactionally derived/maintained. Separate state for archive availability and online tier.
- relationship lineage: correlation projection references permanent original IDs and hourly cohort IDs, not transient physical table names. Cross-database references must be validated through the durable feed; no implied cross-database foreign keys.

Catalog must distinguish open, sealed, moving, warm, held, retiring, archived-only, and unavailable/error. A cohort is not complete merely because its hour elapsed. Late arrivals cannot silently resurrect a retired partition or alter an immutable archive; use governed late-evidence cohorts/revisions, preserve original association and expose coverage. Incomplete verification, archival, correlation, holds or restoration policy prevent retirement. State transition recovery reconciles actual physical storage with intended operation; never infer success from a timer.

Queries resolve time/sensor/stream to cohort and original references, then online evidence or relevant cold objects. Catalog metadata never substitutes for evidence. Cross-hour originals are restored once and filtered by requested event time. Counts are exact, deduplicated by original and source ordinal. Any unavailable archive or incomplete coverage is returned explicitly. Physical PostgreSQL hourly partition layout remains a benchmark candidate, not a committed live schema change. Initial storage path/name is a logical cohort label, not a caller-supplied filesystem path.
