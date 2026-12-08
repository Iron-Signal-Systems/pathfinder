# Receiver / A / B / C: relational storage redesign

Development proposal, December 8, 2026. Baseline is the deployed wireless-enabled backend commit a49214d8126b550e70c6858ea48e30b3f56e135d. No live migration or deletion authorized. Sensor adapter work remains on its independent branch.

## Observed problem

Operator read-only survey: 48 GiB database, approximately 44 GiB observation family (32 GiB data, 13 GiB indexes, independently rounded), 25 MiB correlation schema. 1,269 observation batches / 89,846,855 source records covered; zero pending. 39,583 retained hourly SNI/DNS rows represent 630,264 sightings. Coverage means extraction completed, not that every source fact has a corresponding relationship. Existing C is additive and covers only three claim kinds; it cannot authorize removal of the full source.

## Ownership and ordering

| Authority | Sole responsibility | Completion |
| --- | --- | --- |
| Receiver | Authenticate, validate wire and preserve original custody; return durable receipt | Exact source identity, digest, byte/count and READY commitment |
| A | Lossless typed relational normalization; bounded dictionary resolution and compact occurrence/provenance references | One atomic original-batch relational commit |
| B | Independently verify original against A's exact typed fields, ordered children, occurrence times and ordinals | Durable matching proof, no evidence writes |
| C | Consume B-proven batches, extract explicit relationships, consolidate repeatable facts into bounded time summaries and publish coverage | Atomic versioned coverage and exact grouped deltas |
| Retention | Own physical placement, proof-gated reclamation and expiration | Durable state transition, coordinated floor and cohort locks |

```mermaid
flowchart TD
 R["Receiver: durable original"] --> A["A: normalized typed facts"]
 A --> B["B: independent verification"]
 R --> B
 B --> C["C: verified correlation"]
 C --> T["Retention: FAST / WARM / COLD"]
 B --> P["Exact proof to receiver"]
```

Stages have independent bounded workers/checkpoints. Order is per batch, not a global barrier. Receiver does not run SQL, A does not issue B proof, B does not merge C summaries, C does not parse or validate an original again when exact B proof and immutable A evidence suffice. Reuse existing database, scheduler, adaptive pools, authenticated sender and wire versions. B must not depend on A's normalization implementation for verification. Receiver may retire after B only if A retains complete reconstructible relational evidence; C cannot invalidate that custody guarantee.

## A: lossless normalization first

Inventory every wire field and existing SQL field across V6/V7 parent and all ordered child families. Distinguish invariant typed facts, scope, exact occurrence timestamp/ordinal and provenance. Candidate dictionary keys preserve every typed distinguishing value, including source unknown/no-record masks, null/empty and ordered array/child multiplicity. SHA-256 may narrow lookup but never substitute for exact equality. Store compact references to normalized facts with exact nanoseconds, batch ordinal, segment ordinal and all provenance necessary for independent reconstruction. Do not add permanent duplicate wide source rows. Bound staging, copy windows, child amplification, distinct-key memory and SQL work. Compare fully typed dictionaries to alternatives using actual C220 cardinality. No automatic aggregation of authentication, lifecycle, or other individual events.

## B: independent exact verification

Reconstruct the typed occurrence and all child values from normalized SQL using independent readers. Compare against original source at every retained ordinal in one bounded read-only snapshot. Verify missing/extra occurrences, scope, null/empty, timestamps, child order and multiplicity, conflicting fact hashes, batch identity and source count. Replay must not multiply either A facts or occurrences. No proof on mismatch, partial admission or unexpected rows; existing mixed/expired disposition retains its distinct semantics.

## C: correlation is not proof of equivalence

Extract only explicitly supported facts. Start with existing SNI/DNS and extend through a per-protocol reviewed mapping (Ethernet, IP, TCP/UDP, ARP, STP, CDP, LLDP and others). Preserve individual events. Summary identity includes exact approved fact tuple, registered sensor, capture/interface scope, VLAN and timestamp authority, projection version and UTC bucket. Count, exact first/last timestamps and only defined measurements are retained; never infer presence between sightings or match device identity from similar observations. Report partial bucket query limitations. Correlation coverage, represented occurrences and relationship sightings are different quantities. No per-packet permanent contribution ledger. Publish deltas and idempotency coverage atomically using bounded set-based SQL; missing B proof is deferral.

## Controlled reclamation

Dictionary normalization is lossless; time summaries generally are not lossless for exact occurrence timing. C must not authorize deleting occurrence history merely because a batch was processed. Any proposal to retain summaries instead of all occurrences must specify, for each field/event family, what detail is lost, what remains reconstructible, the authorized granularity and retention horizon, query behavior, and recovery path. Require explicit operator approval and separate native acceptance of that retention contract before any early occurrence reclamation. Until then retain exact occurrence references with existing 2/7/90-day policy. Existing source rows and current correlation remain untouched during development.

## Survey and implementation gates

Run the read-only bounded parent-fact survey in sor/sql/relational-storage-survey.sql. It deliberately omits child identity only for exploratory cardinality, not for a production equivalence key. It samples up to eight recent completed covered originals, at most 4,096 rows per batch. Report parent candidate distinct keys, scoped five-minute keys, and repeated parent occurrences by sensor/version. Results are workload-specific optimistic bounds, not promised savings. Follow with full typed child cardinality, physical heap/index/TOAST/WAL measurements on an isolated fixture.

Sequence: (1) receiver contract and regression, (2) A field map and normalized schema/COPY, (3) independent B reconstruction and tamper/replay tests, (4) C typed correlation and idempotency/fair scheduling, (5) retention/recovery and proof gates, (6) isolated representative replay and >=50k source records/s native C220 acceptance with headroom. Report bytes per accepted source, actual physical reduction, p95 latency, B lag, C lag, WAL, memory, storage growth and query equivalence. No deployment, main merge, reset or early deletion until approved and tested.
