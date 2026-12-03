# Pathfinder C1 — C220 staging handoff, TCP-free native development

> **Architecture correction — 2026-12-03:** the two-jail replay below is retained as historical acceptance evidence only. Do not stage or start it as the next implementation. The operator requires Pathfinder to mirror the current FI `backend-usn` one-jail C1 runtime: receiver custody read-only into `pathfinder-sor`, local record preparation, independent continuous family buffers, bounded adaptive native PostgreSQL COPY workers, and independent read-only B in the same jail. No cross-jail tmpfs handoff, JSON bundle IPC, or psql subprocess in the target C1 writer. See FI `go/internal/recordingest/c1_sor_local_runtime.go` and `c1_sor_direct_canonical.go`. FI and sensor deployments remain unchanged.

> **Throughput objective:** 50,000 original source records/sec initial objective, progressing toward 100,000 source records/sec on C220, with concurrent independent B. Count source rows separately from child rows, preflight and total acceptance time. The frozen sample (685,218 source rows) corresponds to 13.70436 seconds at 50k and 6.85218 seconds at 100k writer throughput. This is a performance objective, not a claim of demonstrated capacity. Measure writer-only and concurrent B rates, queue backlog, allocation/GC, COPY/commit timings and final verification lag (30 s preferred, 60 s maximum target). Preserve source batch IDs/ordinals and atomic parent/child/completion commits. The already accepted frozen archive should use a small independently pinned roster from the preserved clone, not repeated full-archive audits or source caches. B remains independent; no acceptance until source and SQL evidence reconcile. Existing accepted data and current partial test evidence are not to be reset for development.


**Status: isolated development; native recovery replay and verifier-only optimization accepted on a test clone. Concurrent performance, restart/persistence and canonical acceptance remain open.**
**Branch: dev/c1-ingest-sor-20261122.**
Receiver, UDM-Pro, FI, populated Pathfinder SoR and boot services remain untouched.

## Current native local C1 gate (supersedes Gates 1–6 below)

The one-jail native executable is `pathfinder-c1-local-dev`. The legacy
two-jail executables and RAM documentation remain in the staging package
for historical evidence only. Do not use them for the next benchmark.
The complete local writer and B use separate process/SQL identities
`pf-c1-sor` and `pf-c1-verifier`, both inside `pathfinder-sor`.
The frozen archive is read once per independent process; there is no
inter-jail handoff or startup full archive cache.

Obtain the exact successful CI stage through the existing dev-pathfinder
fetch helper. Verify all 15 SHA-256 entries, including the new binary,
accepted roster export SQL, preparation and run scripts. Record the
full commit hash independently. On C220 as root:

    sh "$STAGE/tools/pathfinder_c1_c220_local_prepare.sh" "$STAGE" "$SHA"

The preparation gate must display the existing databases and request
`PREPARE_LOCAL_C1` before any database mutations. It copies the locked
`pathfinder_c1_accepted_20261124` using PostgreSQL's template facility,
exports the exact accepted roster from the new isolated copy, then
truncates ONLY the new copy's evidence tables (no CASCADE). It preserves
the interrupted test as locked `pathfinder_c1_partial_20261203` and
keeps the previously accepted database locked. No old database is
dropped or truncated. Failure retains the candidate and logs; do not
blindly rerun or manually unlock the accepted original. The script
installs only a new versioned executable and root-owned read-only roster,
then verifies peer connections to the new empty clone. Record the roster
SHA-256 printed at `PATHFINDER_C1_LOCAL_PREP_PASS`.

After this gate passes, launch the finite concurrent run:

    sh "$STAGE/tools/pathfinder_c1_c220_local_run.sh" "$STAGE" "$SHA" "$ROSTER_SHA"

Initial measurement configuration: writer 8 segment readers, adaptive
8–32 SQL workers, four queue slots per evidence family; B 4 segment
readers and 8 read-only SQL workers. This is a chosen baseline for the
32-logical-CPU C220, not a demonstrated optimum. No rc services, listener,
RAM mounts or sensor changes are required. The new executable verifies
the source roster and exact source pins, and checks each original batch's
hash before admission. B independently reads originals and verifies every
projected SQL column and child row in read-only transactions.

Capture the writer/B logs and common host-clock completion measurements
in the printed run directory. Require 281 complete batches, 685,218 new
source records (no replay counted), exact seven evidence-table totals,
nine segments and zero derived connections, plus the independent B
success marker. The run harness reports integrity separately from the
50k/100k records/sec goals and the 60-second lag target. A missed
throughput target is not a failed evidence proof, nor is it a release
acceptance. The writer reports its own high-resolution elapsed time;
host polling at one second plus SQL-query overhead bounds the observed
completion lag. C220 recovery, reboot/persistence, live receiver and
canonical acceptance remain separate, later gates.

## Historical two-jail runbook (DO NOT use for the next test)

## Transport correction

Read [TCP-free tmpfs design](PATHFINDER-C1-TCP-FREE-TMPFS-DESIGN-20261122.md). Native C1 uses **two separate host tmpfs instances and four jail nullfs views**, not a TCP or mTLS control listener. Ingest: work RW, receipts RO. SoR: work RO, receipts RW. The original FI reference design has tmpfs payloads but mTLS/TCP control, which is deliberately *not* reused by Pathfinder. The existing 93db76cd0e55 stage is for source discovery only; **do not deploy its TCP native binaries.**

## Gate 1 — exact GitHub CI artifact, staged via dev-pathfinder

Use the existing authenticated checkout /home/jwood/pathfinder in dev-pathfinder. Verify that the active branch is dev/c1-ingest-sor-20261122 and the tracked checkout is clean. Fetch and fast-forward, then retrieve a **new exact-commit CI artifact**:

    cd /home/jwood/pathfinder
    git fetch origin dev/c1-ingest-sor-20261122
    git pull --ff-only origin dev/c1-ingest-sor-20261122
    gh auth status
    sh tools/pathfinder_c1_fetch_stage_from_gh.sh "$HOME/pathfinder-c1-stage-$(git rev-parse --short=12 HEAD)"

The helper refuses missing CI, wrong commit, overwriting an existing stage, and bad file hashes. Require both stage-verifier PASS lines and final DEV_FETCH_PASS. Reconcile the actual dev jail root on the host using jls and reverify via staged pathfinder_c1_verify_stage.sh before any further test.

## Gate 2 — host discovery (already performed, repeat if topology changes)

    sh /ACTUAL/HOST-VISIBLE/STAGE/tools/pathfinder_c1_c220_discover.sh

Observed 2026-11-22: FreeBSD 15.1-p6, running Pathfinder ingest and SoR jail roots under /fast/jails/roots/, original 9-file frozen UDM-Pro archive at /work/pathfinder/udm-pro-20261120-0500EST, RO SoR source mount, PostgreSQL 18.6. No Pathfinder C1 RAM mounts or service users existed. These are discovery facts, not configuration approval.

## Gate 3 — deliberate, separately authorized two-way RAM mount preparation

Follow [mount and RAM acceptance](PATHFINDER-C1-C220-MOUNT-AND-RAM-ACCEPTANCE.md) and choose two isolated, bounded tmpfs mountpoints, four nullfs paths, distinct unprivileged service identities and a Pathfinder-only shared non-root GID. Invent no UID/GID or jail.conf linkages. Do not change existing FI mountpoints or Pathfinder populated PostgreSQL storage. The approved mount setup must include BOTH directions and all original-source read-only views.

Run the **read-only** host preflight with the 11 explicitly verified PF_C1_ inputs and require:

    PATHFINDER_C1_DUPLEX_RAM_PREFLIGHT_PASS

It verifies mount sources, read/write modes, ownership and group membership, but does not perform actual probes or establish recovery.

## Gate 4 — native two-direction permission and data proofs

Stage the matching RAM probe from the new exact CI artifact inside both jails without altering existing services. Run ingest publish of a disposable 64-byte work object, read as SoR, and clean up from ingest. Then independently demonstrate that SoR can publish a disposable receipt on its dedicated writable tmpfs and ingest can read it through its RO mount, while neither reader can write to its read-only mount. The full real receipt proof also requires a confirmed isolated SQL commit. No DB writes at the probe gate.

STOP if any mount allows the wrong writer, has world access, or points to persistent storage.

## Gate 5 — read-only frozen original and SQL clone preflight

Use actual registered original sensor ID/UUID and read-only original archive with the exact staged frozen checker:

    /ACTUAL/STAGE/bin/pathfinder-c1-frozen-check -root /ORIGINAL/READONLY/ARCHIVE -sensor-id /ACTUAL/SENSOR/ID -sensor-uuid /ACTUAL/UUID -expect-files 9 -expect-records 685218

Record per-file and whole-archive SHA-256, exact four stream counts, memory and timings. The original source must be independently readable within ingest, SoR and verifier B, and its manifest pinned in all three native process invocations.

Only after a separate isolation review may a **disposable** PostgreSQL 18 database named pathfinder_c1_clone be provisioned and a clone-only write role and separate SELECT-only verifier role verified. The SoR SQL connection must use the local Unix socket; no PostgreSQL access in ingest.

## Gate 6 — native two-jail C1 acceptance, not automatic

After work/receipts mounts, source checks and clone roles are verified, explicitly start SoR filesystem consumer against the clone, independent verifier B alongside it, then frozen replay ingest using the matching tmpfs paths. Observe that no native C1 service listens on TCP. Require exact original counts (685,218), child/typed readback, matching commit receipts, duplicate replay safety, lost receipt and tmpfs-loss recovery, independent B, and resource telemetry. No canonical promotion or live sensor acknowledgment.

**STOP** on source mismatch, unsafe mount, role crossing database boundary, incomplete SQL, forged/replayed receipt, failed recovery, or unknown path. Nothing in this branch automatically deploys to C220 or enables rc startup.


## Native C220 685,218-record recovery acceptance (2026-11-23)

Accepted C220 run: /var/tmp/pathfinder-c1-replay.PQSiEyU2, source
manifest f3e796d8230215a28072d28d5a4afd329ea2dbc0b997e3cea11efd899c758c8d,
registered Gateway sensor UUID 01a20308-5a77-7af7-8d07-79c7b1b34f6b.
Initial isolated clone state was 4 committed batches / 10,000 records after
an interrupted SoR work-file race. The corrected source commit
87d37d0ee3fba6b5df11f25fb69a00969afc7de7 retained that state and
successfully recovered all 281 original batches / 685,218 records via
duplex tmpfs-only cross-jail handoff and PostgreSQL 18 clone transactions.
Independent verifier B independently checked all four stream families
and every original batch. FINAL=281|685218, with
PATHFINDER_C1_NATIVE_RECOVERY_REPLAY_PASS. No canonical acceptance.

Observed ingest SQL-ACK duration: 7m53.248681014s.
Observed independent B verification duration: 22m8.338071321s.
Approximate verification-over-ingestion lag: 14m15s, above the operator's
30–60-second completion lag target. This is the *baseline*, not acceptable
operational verification latency.

The subsequent isolated DEV optimization introduces bounded 1–16 worker
batch verification (native default: 4) with separate read-only PostgreSQL
sessions and periodic successful-batch progress. It retains every batch's
independent source reconstruction, original file SHA-256 reconciliation,
durable completion inspection, full relational/typed/child readback,
and fail-closed acceptance accounting. Test the optimized verifier
against the **already complete, isolated C220 clone**, without rerunning
ingest or clearing the accepted evidence. The 30–60-second lag objective
is not achieved or claimed until a later concurrently measured native run.

The populated pathfinder database, FI, receiver, original frozen capture,
and currently accepted clone remain untouched by this source-only change.
Native mount persistence, deliberate crash/reboot testing and service
readiness are still separate acceptance gates.


## Verifier B second optimization (after physical 4-worker baseline)

The four-worker, fully independent C220 verifier B completed all 281 original
batches / 685,218 records from the already-completed clone in
11m19.449498056s (log /var/tmp/pathfinder-c1-b4.hCOWFVwL). It preserved all
typed, original JSON, relational child, and committed-batch checks with
writes=0, compared to the 22m8.338071321s initial single-worker baseline.
This is an approximately 48.8% time reduction, but it does NOT meet the
30–60-second verification-completion-lag goal compared with 7m53s ingestion.

Second source-only optimization: the PostgreSQL B path uses a single read-only
SQL snapshot per batch to prove exact durable metadata, all typed parent fields
and each applicable DNS/identity child table with bidirectional EXCEPT ALL.
It eliminates the redundant second parent-subset proof, batches SQL queries
into a single PostgreSQL command, and pins verified parent catalog types with
an independent final catalog recheck. Source archive SHA256 re-audit, exact
batch identities, bounded 4-worker scheduling, SELECT-only role, fail-closed
errors and final original/verified row reconciliation remain mandatory.
The non-B SoR SQL ACK path and the original full verifier method are unchanged.

This code change needs CI and a verifier-only C220 read-only benchmark. Do not
rerun ingest or modify the 281-batch clone to benchmark B.


## C220 optimized verifier-only acceptance (2026-11-24) and next gate

Operator-reported native result for exact source commit
`915c92504498f58014601b05294f79bf899f586d`:
`/var/tmp/pathfinder-c1-b-snapshot.CUGJf9IF`. The existing isolated clone
had 281 completed batches / 685,218 source records both before and after
the run. Independent B completed in 5m45.107141187s, with zero SQL writes.
This is a verifier-only measurement against already committed evidence;
it is not proof of concurrent verification lag. The prior four-worker
baseline was 11m19.449498056s.

### Next native gate — concurrent ingestion and independent B

1. Reinspect the C220 host, three Pathfinder jails (including dev-pathfinder),
   actual duplex tmpfs/nullfs mounts, service identities and exact staged
   binary hashes. Reconcile the approved frozen manifest and registered
   sensor UUID with prior native evidence. No assumed current runtime state.
2. Preserve the completed clone until an explicitly approved isolated
   empty test target is prepared. Native binaries currently restrict the
   database name to pathfinder_c1_clone; a separate isolated PostgreSQL
   instance with its own socket and storage is one possible approach.
   Do not use the populated canonical database or FI; do not silently
   truncate the accepted clone. Verify initial completion counts of 0|0
   and empty source evidence before starting a measured replay.
3. Start SoR and independent SELECT-only B before ingest, with the same
   exact archive manifest, original sensor identity, and SHA-pinned
   native binaries. Keep B outside the SQL commit ACK path. Use four B
   workers as the baseline; do not alter proof strength or serialization.
4. Record a common host clock at launch and completion of both processes.
   Sample committed and independently verified record counts at a fixed
   interval (e.g. 5 seconds), capturing timestamps and both log streams.
   Check actual process exit statuses and exact final 281|685218
   reconciliation. A duration subtraction from different process start
   times is not a valid completion lag. Calculate B completion minus
   final durable SQL completion (or explicitly identify ingest final ACK
   as a proxy), and report sample resolution and any clock uncertainty.
   Report sustained backlog as well as final lag. The target is B
   completion within 60 seconds, with 30 seconds preferred; a missed
   performance objective does not waive evidence verification.
5. Only after the concurrent run passes proceed to controlled process
   restart, lost-receipt/tmpfs recovery and persistent mount acceptance.
   No canonical promotion or live receiver acknowledgement.

Operator priority decision (2026-12-03): defer UDM-Pro kernel capture
drop investigation until later. Continue collecting and retaining health
telemetry and account for incomplete capture coverage. Do not change the
sensor capture implementation to meet this backend acceptance gate.
