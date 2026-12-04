# C1 bulk processing groups — development contract

Status: approved direction, not runtime acceptance. The 250,000-record target is a scheduling/aggregation target, not a replacement source identity and not a mandatory minimum before progress.

## Current verified reference

Benchmark 6: 685,218 original source records, 281 original batches, 752,617 relational evidence rows, 626 COPY calls, writer 36,072.26 records/s, independent B 29.200424 s. Frozen source bounds are 2,500 records and 4 MiB; the SQL source-batch CHECK is 25,000 records. Do not re-cut the accepted roster to make an artificial speed comparison. Original IDs, hashes, ordinals, segment metadata, replay semantics and B readback must remain exact.

## New grouping boundary

- Target up to 250,000 original source records per processing group, configurable downward. Retain original batch provenance and exact completion markers.
- Independent limits on projected bytes, original bytes, age and original-batch count prevent a group of large records or child-heavy evidence from exhausting memory. Release promptly on age, upstream close, or a bound; never wait for the target during sparse traffic.
- Large processing groups may be split into concurrent bounded SQL units. Do not allocate 250,000 records separately for every worker or require 250,000 records in each transaction. Grouping is not serialization.
- Build larger COPY units across original batch boundaries, preserving parent-before-child insertion, transactional metadata and completion. A failed unit must not publish completion for any new member. Reconcile exact identities on uncertain commit.
- Keep A readers/preparation/SQL adaptive 1–32; B readers/preparation 1–8 and SQL verification 2–8. No per-source worker multiplication. Do not change B's read-only independent source reconstruction.
- Grouped admission must be governed by bounded memory/record/age budgets and upstream/downstream demand, not merely the number of waiting groups. A group must not own unbounded outstanding prepared plans.
- Existing per-original batch writer remains a regression comparator and safe fallback until the bulk path passes all gates.

## Acceptance

Unit tests: bound enforcement, oversized input rejection, record/byte/age flush, partial final group, cancellation, exact group membership and accounting. PostgreSQL 18 integration: multiple original batches in one COPY, parent/child rows, replay/new mixtures, rollback, conflicting custody, overlapping concurrent units, independent B exact readback. CI FreeBSD package must pass before staging; compare C220 using same roster and unchanged PostgreSQL durability. Measure actual COPY count, records per COPY, group/unit counts, byte/age releases, CPU and RSS, blocked admissions, SQL latency, WAL/I/O, and B lag. No production or canonical acceptance from a throughput result alone.

Implementation sequence: first bounded group accounting and COPY planning, then grouped transaction primitive, then adaptive dispatch integration with explicit memory credits/age flush and regression tests. No production schema or original roster change is authorized by this contract.
