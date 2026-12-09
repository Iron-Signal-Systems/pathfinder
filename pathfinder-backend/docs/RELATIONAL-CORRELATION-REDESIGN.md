# Receiver / A / B / C: relational storage redesign

Development design direction confirmed by operator, December 8, 2026. A is temporary staging; C owns the retained evidence representation. Baseline is the deployed wireless-enabled backend commit a49214d8126b550e70c6858ea48e30b3f56e135d. No live migration or deletion authorized. Sensor adapter work remains on its independent branch.

## Observed problem

Operator read-only survey: 48 GiB database, approximately 44 GiB observation family (32 GiB data, 13 GiB indexes, independently rounded), 25 MiB correlation schema. 1,269 observation batches / 89,846,855 source records covered; zero pending. 39,583 retained hourly SNI/DNS rows represent 630,264 sightings. Coverage means extraction completed, not that every source fact has a corresponding relationship. Existing C is additive and covers only three claim kinds; it cannot authorize removal of the full source.

## Ownership and ordering

| Authority | Sole responsibility | Completion |
| --- | --- | --- |
| Receiver | Authenticate, validate wire and preserve original custody; return durable receipt | Exact source identity, digest, byte/count and READY commitment |
| A | Temporary lossless typed relational staging; bounded binary COPY and minimal processing indexes | One atomic original-batch relational commit |
| B | Independently verify original against A's exact typed fields, ordered children, occurrence times and ordinals | Durable matching proof, no evidence writes |
| C | Own final retained evidence: consume B-proven batches, consolidate repeatable exact facts, preserve individual evidence and publish complete disposition coverage | Atomic versioned complete disposition coverage, retained facts/events and grouped deltas |
| Retention | Own A staging reclamation after C commit, C physical placement and expiration | Durable state transition, coordinated floor and cohort locks |

```mermaid
flowchart TD
 R["Receiver: durable original"] --> A["A: normalized typed facts"]
 A --> B["B: independent verification"]
 R --> B
 B --> C["C: verified correlation"]
 C --> T["C evidence: FAST / WARM / COLD"]
 C --> G["Reclaim completed A staging"]
 B --> P["Exact B proof"]
 P --> Q["Receiver reclamation gate"]
 C --> Q
```

Stages have independent bounded workers/checkpoints. Order is per batch, not a global barrier. Receiver does not run SQL, A does not issue B proof, B does not merge C summaries, C does not parse or validate an original again when exact B proof and immutable A evidence suffice. Reuse existing database, scheduler, adaptive pools, authenticated sender and wire versions. B must not depend on A's normalization implementation for verification. Proposed conservative handoff: receiver original stays durable until both B proof and C complete commit exist; C consumes B proof without waiting for receiver retirement, avoiding a circular dependency. Receiver retirement remains separate from A reclamation. C does not reparse source bytes. Preserve durable replay identity after either cleanup; no successful retry may recreate retired A staging or increment C again.

## A: temporary lossless relational staging

Default candidate is the existing native typed parent and child projection, not a new normalization engine. Preserve exact timestamps, source ordinals, null/empty and unknown/no-record masks, ordered arrays and children. Reuse bounded binary COPY and current relational readback. A is temporary, so do not resolve persistent fact dictionaries here and again in C. Only consider a compact A representation if measured end-to-end improvement outweighs additional CPU, WAL, lookups and verification complexity. No permanent duplicate wide source rows.

Keep only indexes supporting integrity, batch identity, ordered B/C reads, child joins and reclamation. Historical IP/MAC/DNS/SNI/tuple reporting indexes belong in C, not A. Do not remove a constraint-backed index or assume low scan statistics imply redundancy. Audit actual plans and native sizes before selecting a minimal staging roster. No index changes to live tables. Evaluate bounded reusable staging against sealed cohorts; do not create one table or partition per batch. A holds only in-flight evidence, on FAST, with configured backlog limits and backpressure. No age-based discard of unfinished work.

## B: independent exact verification

Compare the typed occurrence and all child values in staging SQL using independent readers. Compare against original source at every retained ordinal in one bounded read-only snapshot. Verify missing/extra occurrences, scope, null/empty, timestamps, child order and multiplicity, conflicting fact hashes, batch identity and source count. Replay must not multiply either A facts or occurrences. No proof on mismatch, partial admission or unexpected rows; existing mixed/expired disposition retains its distinct semantics.

## C: authoritative retained representation and complete disposition

Extract only explicitly supported facts. Start with existing SNI/DNS and extend through a per-protocol reviewed mapping (Ethernet, IP, TCP/UDP, ARP, STP, CDP, LLDP and others). Preserve individual events. Summary identity includes exact approved fact tuple, registered sensor, capture/interface scope, VLAN and timestamp authority, projection version and UTC bucket. Count, exact first/last timestamps and only defined measurements are retained; never infer presence between sightings or match device identity from similar observations. Report partial bucket query limitations. Correlation coverage, represented occurrences and relationship sightings are different quantities. No per-packet permanent contribution ledger. Publish deltas, individual events and complete disposition coverage atomically using bounded set-based SQL; missing B proof is deferral. Every retained source occurrence must be accounted for exactly once in one primary representation: a repeatable exact fact occurrence summary (including count-one singleton with exact timestamp), or an individual typed event with original timestamp and distinguishing fields. A singleton may merge later only if the exact approved tuple and scope match the same bucket and the family is repeatable. One-off or nonmergeable evidence is never discarded. Additional derived relationship claims may be zero or many per occurrence; their counts do not substitute for primary disposition. Check primary count conservation against B-proven retained ordinals, not relationship sightings. Unknown/unmapped fields must remain individually represented or block completion; no silent default drop.

## Controlled reclamation: C commit transfers retained authority

The operator explicitly requires A staging to be removed after C completes, with only correlated and individual/one-off evidence in FAST/WARM/COLD. A is not a second 90-day database. The time-window summary policy is intentional; exact per-occurrence timestamps for repeated facts are not reconstructible from extrema and counts. The approved goal does not yet specify the bucket width or all per-field aggregation rules; these must be explicit, versioned and accepted before enabling cleanup. Use 300 seconds only as a candidate benchmark, not an approved deployed setting. No inference of continuous presence or event order.

Per-original lifecycle:

| State | Durable condition | Authority for next transition |
| --- | --- | --- |
| READY | Receiver durable original identity | A |
| A_COMMITTED | Exact staging rows and original completion committed | B |
| B_VERIFIED | Independent matching proof of exact staged original | C |
| C_COMMITTED | Complete primary disposition and derived deltas atomically committed, bound to exact original/B proof/projection contract | A reclaimer and receiver retirement |
| A_RECLAIMED | All eligible staging parent/child occurrence rows removed; unreferenced staging facts eligible for bounded GC | Retention/replay metadata |
| RECEIVER_RETIRED | Original retired with matching proof and C completion | Receiver replay metadata |

A and receiver cleanup can occur in either order after C_COMMITTED. A cleanup and its own completion marker commit together; receiver filesystem retirement is independently crash-recoverable. Never require receiver retirement for initial C eligibility. Preserve B proof and C coverage/replay keys after A deletion; B must recognize previously verified immutable identities without rereading reclaimed staging. Bind the exact sensor, stream, original ID, source schema, digest, original count, retained ordinal disposition, and version to completion. Only C_COMMITTED permits A cleanup; a partial C write, mere SNI/DNS coverage row, B proof alone, or elapsed time does not. Existing legacy C coverage is not this authorization.

C publication uses atomic coverage reservation and data changes, replay idempotency and consistent floor/identity locks. A reclaimer rechecks C completion under the same identity authority and validates complete coverage; delete children before parents (or drop only sealed staging cohorts with all members C-committed). Bound cleanup transactions and dictionary GC; never remove shared facts with outstanding references. A replay and cleanup must not race to restore staging. Preserve enough stable metadata to detect conflicting replay, missing originals and incorrect counts; no permanent per-occurrence contribution ledger for summarized evidence. A is governed by backlog limits, not evidence age. Monitor logical and physical reclaim separately: PostgreSQL DELETE may make pages reusable rather than shrink files; choose bounded reusable staging or sealed cohort drop and measure real allocation.

C alone owns the configured 2/7/90-day evidence lifecycle: correlated fact/relationship summaries and exact individual records move as coordinated closed UTC cohorts, with safe expiry and replay fences. C singleton and event timestamps must survive. No duplicate retained A corpus. Individual source snapshots and other stream families require explicit retention mappings before migration; never discard unsupported evidence. Keep the running legacy data intact while engineering. Historical originals already retired under the old contract cannot be independently reverified against source bytes if originals no longer exist; historical conversion must establish a separate provenance-aware acceptance path without fabricating proof. No live migration/deletion until native acceptance.

## Survey and implementation gates

Run the read-only bounded parent-fact survey in sor/sql/relational-storage-survey.sql. It deliberately omits child identity only for exploratory cardinality, not for a production equivalence key. It samples up to eight recent completed covered originals, at most 4,096 rows per batch. Report parent candidate distinct keys, scoped five-minute keys, and repeated parent occurrences by sensor/version. Results are workload-specific optimistic bounds, not promised savings. Follow with full typed child cardinality, physical heap/index/TOAST/WAL measurements on an isolated fixture.

Sequence: (1) receiver contract and regression, (2) A field map and normalized schema/COPY, (3) independent B reconstruction and tamper/replay tests, (4) C typed correlation and idempotency/fair scheduling, (5) retention/recovery and proof gates, (6) isolated representative replay and >=50k source records/s native C220 acceptance with headroom. Report bytes per accepted source, actual physical reduction, p95 latency, B lag, C lag, WAL, memory, storage growth and query equivalence. No deployment, main merge, reset or live reclamation until tested and authorized. Test crash/restart before and after C commit, replay after A reclamation, failed C coverage, count-one retention, unmatched individual evidence, concurrent A/B/C and cleanup, receiver cleanup ordering, storage reuse and retention movement. A staging volume must stabilize under sustained normal load rather than growing with C history.

## Receiver candidate gate

Fresh isolated READY root only: a distinct epoch in the existing SoR policy marker prevents old B-only startup. The configured C contract digest is pinned in that marker. Full-original B proof plus canonical C completion from a separate trusted read-only mount must match the immutable receipt, exact original count and primary summarized/individual count conservation. A receiver-owned durable authorization precedes the existing replay tombstone and unlink barrier. Restart can finish a pinned retirement even after external proof cleanup. No payload reread, SQL connection, or extra network acknowledgement. Mixed/expired originals are deliberately blocked in this candidate; C publication, native role/mount provisioning, CLI activation and migration are not implemented. Tests cover missing/mismatched completion, count conservation, contract mismatch, downgrade, interrupted unlink recovery and replay. No live policy change.

## Mandatory efficiency review gate

Every new operation must have one accountable stage and a measured or correctness-based reason. Receiver streams authentication, validation and durable original publication; no SQL or C processing. A performs one typed projection and COPY, with metadata from validated receipt where sufficient; no second source traversal solely to recalculate a known range, no persistent dictionary or historical reporting indexes. B must independently read original and SQL once; this is intentional verification, not removable duplicate work. C reads verified typed evidence once in bounded windows and produces the final fact dictionaries, summaries and distinct events. No original JSON decode, second A copy, repeated full-history scan, per-record SQL, or separate derived copy with equivalent purpose. Use the existing database, worker pools, locks, transaction boundaries and scheduler where sufficient. Do not add a daemon or queue merely to name a stage.

Review finding: current V7 prepareCandidateV7Verifier performs catalog/privilege checks on each original, and B declares cursors and final probes for all child families. Assess moving stable checks to worker initialization with explicit contract/role invalidation and using demand-aware child discovery that still detects unexpected rows; do not remove negative verification or security checks without a proven replacement. Existing receiver reap scans B proof files and the new gate reads B again to authenticate direct retirement calls. This is bounded metadata, not a second source read; measure before introducing separate trust paths just to remove one small read. C publisher and proof cleanup must be bounded and must not repeatedly scan retired history.

Measure original payload traversals, SQL statements per source batch, COPY windows, catalog queries, heap/index/WAL bytes per record, end-to-end throughput and lag, plus crash/replay correctness. Start with the simplest exact working path; add complexity only after benchmark evidence. A reclamation and receiver retirement reuse existing authority; do not make C wait for receiver retirement. The original receiver B+C gate is CI-tested but fresh-root only and not deployed. The specific staging index inventory diagnostic is in sor/sql/relational-staging-index-survey.sql. It reports actual physical leaf indexes and definitions without reading evidence rows or changing the live database.

## A base staging schema candidate

Existing migration 0012 already removed most historical observation/conntrack search indexes; do not count these as new savings. The deployed observation family still holds key/index and historical retention overhead. The new isolated pathfinder_a_stage candidate uses logged flat tables for the base observation parent, DNS questions/records and enrichment names, preserving existing column types, defaults, checks and FK integrity. It retains two parent keys (observation identity and stronger batch-wide ordinal uniqueness), one key per child, and no standalone historical indexes. No new dictionary pass, per-batch partitions, source copy in the runtime, or permission grants. A disposable test copies an existing V6 fixture solely to compare typed equivalence, enforce duplicate and orphan rejection and check index counts. This is not yet wired to A/B, does not cover V7 sparse children or other streams, and does not authorize cleanup. A flat reusable staging strategy is a benchmark candidate; physical reuse, WAL, bounded reclamation and native throughput are still acceptance gates.

## Single PostgreSQL decision and wired staging extension

Operator confirmed one PostgreSQL instance/database; no SQLite or cross-engine transfer. A and C use separate schemas/roles. Logged staging is the initial candidate; UNLOGGED is not authorized without crash-epoch/rebuild and performance proof. Wired staging expands to 45 typed tables: base observations, all 34 V7 control descendants, conntrack, identity and health including children. Minimal PK/unique indexes, explicit FK redirection, recursive DHCPv6 edges from migration 0018. No live grants or activation. Fix prior CI PL/pgSQL CASE comparison syntax. Fixture now uses partitioned canonical schema as source for V7 migration and tests exact base fixture, nested FK and full roster. Wireless dictionary/source handling is a separate pending step. No claim of complete A/B runtime acceptance.

## Wireless A staging candidate

Reuse the existing typed wireless wire/SQL contract, but inline scalar facts into each temporary observation window; ordered children reference observation_id. Three parent tables and seven child tables, no staging fact digest, identity sequence, dictionary lookup or fact-resolution pass. C alone resolves persistent facts. Keep source window timestamps, scope, represented report counts, null/empty list cardinality, measurements and ordered child multiplicity. Enforce batch-wide ordinal uniqueness and parent/child keys, not historical reporting indexes. The existing wireless persistent dictionaries and legacy runtime are unchanged. Disposable fixture checks all three families, exact duplicate selectors, empty SSID, count preservation and constraint rejection. Go projection/readback integration remains pending; reuse the typed scalar projection without its legacy dictionary hashing. Logged staging is still the initial candidate. No live migration or grants.

## A wired native COPY integration

Candidate worker reuses existing native projector, shared batch/segment registration, advisory original lock, bounded COPY and catalog validation. Catalog type check is once per candidate worker; no daily control partition demand. New per-batch staging completion is distinct from legacy index completion and carries exact receipt proof; atomic with rows and no legacy notification. Replay checks exact receipt pin and count without another payload read. New source reads once if receiver receipt contains exact observed range; historical range-less receipts still need bounded metadata pass. Existing legacy batch without candidate completion fails closed. CI tests native Go COPY and replay against disposable PostgreSQL 18; candidate has no runtime CLI or role provisioning, no B/C proof authority, and is logged only. Wireless runtime integration is separate. No live changes.

## Native tiering and wireless COPY candidate

Confirmed operator direction: one native PostgreSQL instance and database, all FAST/WARM/COLD retained C partitions and indexes in native PostgreSQL tablespaces (pg_default, pf_warm, pf_cold in C220). No archive conversion or additional query engine. A remains FAST staging only, shared fact dictionaries and metadata initially FAST. Reuse existing tier mover after C schema acceptance; not yet wired. Correct A catalog check for database-supplied stream columns, preserving strict physical roster. Wireless candidate splits the existing typed field projection from the legacy hash/dictionary resolution, copies inline typed parents and ordered children directly into A, derives exact bounds from decoded records, and uses atomic per-original completion and metadata-only replay. No live dispatch or privileges changed. CI adds Wi-Fi COPY/replay/rollback fixture; Classic/LE native acceptance and B remain pending.

## Independent wired B candidate

Reuse the existing binary comparator, independent source projector and ordered readback SQL against A staging. Separate read-only role and repeatable-read snapshot, once-per-worker catalog and privilege checks (stop workers before DDL/role changes). Open cursors lazily only for encountered tables; absent tables receive a final direct one-row probe, including V7 children on V6 originals. Compare exact source metadata and receipt pin after independent source digest/count/size proof. No source payload retention, extra A copy, or durable proof publication yet. Fixture extends actual A COPY acceptance with independent B, read-only role, changed DNS rejection and unexpected V7 child rejection. Wireless B, durable B handoff to C, runtime role provisioning and deployment remain pending. Prior wired and Wi-Fi COPY acceptance passed in run 48215706362. No live changes.

## Wireless independent B candidate

Wired B acceptance passed run 48215945906. Wireless B uses existing independently authored inverse typed mapping (not A projector), adapting dictionary-key reads to exact batch/source ordinal and ordered observation children. No A dictionary or hash verification; reconstruct canonical wire record and compare exact source bytes. Read-only repeatable-read snapshot, bounded source windows, final indexed trailing-ordinal probe and exact receipt/metadata verification. Initial inverse reader fetches observation metadata then inline facts from the same indexed batch range; combine these reads only if profiling warrants it. Wi-Fi native B fixture detects modified selector. Bluetooth Classic/LE native end-to-end tests still required. Durable B-to-C publication and receiver epoch integration remain pending; no retirement authorized by candidate B. No C220 changes.

## Dedicated durable B handoff

The staging B publisher writes an immutable receipt-bound proof using existing durable link/fsync mechanics, but with .correlation-b-verified rather than legacy .verified. The legacy reaper ignores it; the new correlation retirement epoch scans only the new suffix and still requires the exact C completion. C has a read-only exact proof reader. B publication follows successful independent readback and a fresh exact receipt check. Deployment must provision separate B-owned root and C/receiver read-only mounts, stop workers during schema changes, and never run legacy writers against staging. No live activation or C proof publisher. Tests cover handoff format, absence of legacy proof and B-only retirement refusal. Native Bluetooth tests and C integration remain pending.
