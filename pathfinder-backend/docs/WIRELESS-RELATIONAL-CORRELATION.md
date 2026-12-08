# Wireless relational and correlation extension

Additive schema staged; runtime design only, based on the existing single-SoR V7 runtime. See [wire contract](../../docs/WIRELESS-OBSERVATION-CONTRACT.md) and [field map](../../docs/WIRELESS-DATA-MAP.md).

## Evidence storage

One PostgreSQL database, receiver and independent A/B workers. Add three daily partitioned source window parents and normalized immutable typed fact dictionaries with ordered children. These are source evidence, not entity identity or configuration history. Time-keyed records reference exact fact values; dictionaries do not duplicate the same full fact tuple across every window. No static network row updated in place to erase history. Dictionary identity does not establish identity of a physical device.

Use existing sensor, sensor_batch, sensor_batch_index_completion and original custody/replay identities. Source row count and represented report count are different; expose both. A uses bounded source windows (existing 4096 records / 8 MiB ceilings, plus bounded child amplification), bulk stage distinct tuples and resolve with set-based SQL. All source rows, exact dictionary references and original completion commit atomically. B independently reads original source, reconstructs exact tuples and compares all fields and children in one read-only snapshot with deterministic ordinal ordering. Avoid independent dictionary writes by B. Every row must be covered including unexpected children and count mismatch. No unbounded distinct map, repeated entire dictionary scan or per-record SQL.

## Correlation

Extend existing pathfinder_correlation maintenance in the same database. Existing hourly_relationship remains unchanged. The current CorrelateBatch and ProcessCorrelation explicitly filter stream=observations; add explicit wireless dispatch and fair bounded selection instead of a new daemon. Reuse exact retired batch pins, retention floor locking, transactional coverage and idempotency. Coverage rows must represent zero-relationship batches as complete only after successful processing; never equate unsupported with no observations.

```mermaid
flowchart TD
  R[Verified and retired batch] --> W[Bounded typed source read]
  W --> E[Exact relationship extraction]
  E --> S[Batch-local grouped deltas]
  S --> T[Atomic coverage and rollup commit]
  T --> H[Indexed historical observations]
```

Proposed typed relation families:

| Family | Subject | Observed object |
| --- | --- | --- |
| wifi_bssid_ssid | BSSID | exact SSID bytes |
| wifi_bssid_advertised_channel | BSSID | explicit advertised channel |
| wifi_bssid_security | BSSID | exact advertised security tuple |
| wifi_association_frame | explicit station address | explicit BSSID plus frame kind/status |
| classic_address_name | scoped address | exact name bytes |
| classic_address_class | scoped address | reported class bits |
| classic_address_service | scoped address | exact UUID width/value |
| ble_address_name | scoped address | exact name bytes |
| ble_address_service | scoped address | exact UUID width/value |
| ble_address_manufacturer | scoped address | reported company ID |
| ble_address_appearance | scoped address | reported appearance code |

Only extract relationships whose required facts exist. No address-role guessing or cross-protocol equality. No joining by name, signal, time proximity or similar services to manufacture identity. Deduplicate repeated identical claims WITHIN each published fact tuple for relationship incidence, preserving list multiplicity separately in evidence. For each distinct claim in a summary, contribute report_count, not 1. Individual event contributes 1. This counts source reports containing the relationship, not unique devices or actual RF frames. Each relation has its own typed object columns or exact typed reference with enforced kind; no untyped polymorphic JSON, no string-concatenated key.

Hourly default UTC correlation key: hour_start_ns + stream/schema + relationship kind + typed subject and object + sensor + capture_instance + interface/index + radio + capture_method + timestamp_source + projection version. Nullable scope must use null-safe equality (UNIQUE NULLS NOT DISTINCT). Preserve first_ns=min, last_ns=max, count=sum(report_count) and exact measurement count/sum/min/max where applicable. Measurement stats describe reports contributing to that relation, not a distance estimate. Different capture methods or timestamp authorities never collapse into the same scope. SQL grouped staging and ordered set-based merge with checked bigint arithmetic; overflow rolls back and surfaces error. Coverage tracks batch/source window count and represented reports separately from relationship incidence (which can exceed report count). No repeated full-history scans, no permanent contribution copy or per-report UPSERT.

Correlation must never use min/max as proof of continuity. A query about a time range returns matching retained time buckets and observation extrema/counts. When range cuts a bucket, exact membership/count within the clipped range is unavailable unless source evidence proves it; mark partial bucket instead of claiming precision. No invented absence or presence. A raw individual event retains exact timestamp.

The staged SQL defines 13 source fact/child/observation tables and four derived tables: wireless_security_fact, wireless_relationship, wireless_hourly_relationship and wireless_batch_coverage. Source and hourly parents use UTC date partitions; no DEFAULT partitions. Digest-indexed dictionaries require exact collision comparison by the future resolver. Null-safe scoped hourly uniqueness and FK-restricted dictionary reclamation are enforced in SQL. No admission constraints or role grants are changed. Child cardinality, full wire semantic equivalence, batch-wide ordinal uniqueness and exact digest reconstruction are A/B gates, not claimed by DDL alone.

## Lifecycle

Inherit configured FAST 2 days / WARM through 7 / COLD through 90 by default. Add three independent stream floors, aligned UTC daily source cohorts, and wireless correlation partitions. Windows never straddle UTC day; mixed-age originals select complete retained window records, preserve exact source ordinals, and use independent mixed proof. If a future nonaligned floor intersects one summary, hold it rather than invent a subset count. Fully expired dispositions require exact proof. Replay never resurrects expired evidence. Source and rollup cohorts move and expire only under existing verification, coverage and admission locks; dictionary garbage collection only after last retained reference is removed and no concurrent admission can race. Maintain actual heap/index/TOAST and capacity checks. No live migration or deletion authorized.

## Existing integration seams

- Receiver: stream/version roster, strict validation, min/max range, bulk admission and exact receipt.
- A/B: live_projection.go, live_pg_stream_writer.go, live_pg_stream_verifier.go, mixed/expired selection, roster and privileges.
- Maintenance: retention-admission-fence.sql, correlation.go, correlation_schedule.go, correlation partition move/expire, inventory and provisioning. Expand explicit allowlists, never bypass guards or generalize DDL from sensor strings.
- Sender: independent lanes, shared transport and backpressure.
- Health: radio capabilities, actual mode, channel/dwell/scan coverage, report filtering, drops, cache evictions and per-stream backlog.

Preserve adaptive maxima and bounded work per pass. Test fairness across all seven streams. Performance target remains >=50k combined source records/s on C220 with headroom, additionally report represented reports/s, bytes/s, child rows/s, WAL and storage amplification. Do not confuse high aggregation ratio with backend capacity.

## Exact extraction candidate

The staged wireless-v1-extract.sql implements all eleven typed claim families using the existing fact and observation tables. The source window is pinned to one batch, registered stream, daily date range and at most 4096 original ordinals. It emits exact per-summary relationship contributions (not per represented report). Duplicate service and manufacturer claims within one fact tuple contribute once, while ordered security selectors preserve multiplicity. Empty names are distinct from absent names. Anonymous and unspecified Bluetooth address claims do not produce address relationships; no identity resolution is attempted. Scope and measurement fields pass through unmodified. The result is an extraction candidate, not a durable hourly rollup; no new service or permanent intermediate table. Next: bounded set-based dictionary resolution and hourly delta merging, exact coverage transaction, then shared retirement/floor/maintenance integration. Reclamation remains blocked until those runtime gates are implemented. The fixture covers all eleven families, 9066 represented relationship sightings, ordered selectors, anonymous exclusion and bounds.

## Hourly merge candidate

wireless-v1-merge.sql uses the existing typed security and relationship dictionaries, a bounded claim extraction window (128 source records by default, 256 maximum) and a transaction-local hourly delta set (one million distinct scoped keys maximum by default). These are development limits to benchmark. Exact typed equality, including ordered security arrays, is checked after digest lookup. PostgreSQL 18 OLD/NEW upsert return values count new delta keys without rescanning the preceding windows. Hourly counts and optional measurement summaries use exact integer sums and extrema; overflow fails the transaction. No permanent per-source contribution ledger. Original coverage and hourly publication commit together; replay returns the original coverage and does not increment totals. This owner-only isolated function checks complete source metadata and exact ordinal coverage, but is not the production retirement-authorized executor: B proof validation and shared retention floor coordination must be integrated before any live call. Fixtures explicitly exercise cross-original dictionary reuse, multi-window distinct keys, zero/missing measurements and capacity rollback. No installed live schema or runtime change.

## Shared retention fence candidate

The staged wireless-v1-retention-fence.sql extends the existing sensor_retention_floor roster, with independent -infinity floors for the three wireless streams. Existing floors are unchanged. A takes the same shared floor row lock before the original lock; correlation takes the shared floor lock before batch reservation and verifies exact source nanosecond extrema before publishing. A and correlation both refuse source ranges below the floor, with no partial count estimation. Floor values must be UTC day boundaries. Existing batch admission trigger remains installed; normal wireless batch/segment admission constraints remain closed. No floor advancement, partition drops, proof publication or live scheduling enabled. B remains read-only; expiry must require verified retirement and correlation coverage before any floor advancement. Candidate merge replay may return existing coverage under the floor lock without recreating evidence. CI includes one-nanosecond boundary and cross-stream isolation tests.

## UTC-day provisioning candidate

ProvisionWirelessCandidate in the existing retention Go package accepts the existing configured FAST tablespace and ahead_days (0..14). A single read-only catalog snapshot checks the requested horizon and all four wireless partition parents, including heap/index/TOAST placement, valid indexes, ordinary direct daily leaves and no DEFAULT or detach-pending partitions. Missing days take all three stream floor locks in stable order, then parent locks, recheck the catalog, and create only missing members in one day transaction. Complete days take no exclusive floor/DDL locks. All three source parents and the shared hourly parent use UTC date bounds; no historical backfill or creation below any wireless floor. Hourly leaves use fillfactor 70 as in existing correlation. The derived parent spans all three streams: future move/expiration must coordinate its shared day with the source cohorts and cannot drop an hourly day solely because one stream advances. This is an isolated owner candidate, not yet called by RunMaintenancePass. CI tests two-day horizon, no-op replay, missing-member repair, floor rejection and DEFAULT rejection. Physical multi-tablespace placement, movement, expiration and bounded dictionary reclamation remain native gates.

## Physical movement candidate

MoveWirelessCandidate uses the existing maintenance policy, configured tablespaces and shared moveLeaf helper. The complete four-member day moves in one transaction, with all three retention floors locked in stable order before parent and leaf locks. Actual catalog membership and placement are revalidated before/after movement. Backward or premature moves fail. Exact retired receipt checks reuse CheckRangeBatches; source rows require completed correlation coverage. Empty cohorts require explicit proof of emptiness. CI provisions real disposable WARM and COLD tablespaces and tests empty-cohort physical movement and replay. Nonempty verified movement and live retirement integration are still required acceptance gates. No data deletion or advancement of floors. No live scheduler activation.

## Consolidated isolated lifecycle

The explicit wireless-only receiver candidate root is permanently marked, initially empty, and refused by ordinary receiver constructors. It reuses the standard exact B proof, retirement tombstone and restart recovery. A separate B candidate verification method publishes proof only after independent whole-original readback and durable checkpoint. No network listener admits wireless. The bounded wireless maintenance candidate pass rotates stream priority, verifies retired receipts before hourly merge, provisions today/future days, moves and expires whole four-member daily cohorts, and reclaims unreferenced dictionaries using cursor-bounded sweeps. Expiration advances all three floors with the drops and preserves original identity and coverage metadata. Candidate APIs use the existing packages and policy; no new process. Live runtime flag/role/admission wiring, late mixed/expired handling, populated-cohort end-to-end testing, native benchmarks and platform adapters remain unaccepted. Do not deploy this branch.
