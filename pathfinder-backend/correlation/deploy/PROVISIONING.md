# Correlation runtime provisioning (development; not a live install)

Use a separate correlation jail and PostgreSQL database on WORK. No SoR credentials or mounts. Do not modify the receiver, A/B, archive or OPTIC jails. This contract is not an executable live deployment procedure.

## Database

On the dedicated target PostgreSQL instance, administrator creates the following roles; passwords must be generated locally, not committed:

```sql
CREATE ROLE pathfinder_correlation_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_correlation_runtime LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_correlation_reader LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE DATABASE pathfinder_correlation OWNER pathfinder_correlation_owner;
REVOKE ALL ON DATABASE pathfinder_correlation FROM PUBLIC;
GRANT CONNECT,TEMP ON DATABASE pathfinder_correlation TO pathfinder_correlation_runtime;
GRANT CONNECT ON DATABASE pathfinder_correlation TO pathfinder_correlation_reader;
```

Apply correlation SQL 0001 through 0005 as the NOLOGIN owner, each in a transaction. Revoke PUBLIC CONNECT on unrelated databases and enforce pg_hba and network isolation. Apply archive SQL 0003/0004 separately on the archive catalog after approval; do not reapply migrations blindly. The existing archive reader login is the only catalog identity permitted. No role memberships, owner rights, DDL or superuser grants for either runtime identity. The reporting role can read only relationship activity and coverage views.

## Filesystem and service

Provision pfcorrelation as a dedicated non-root account, with access to the existing read-only evidence group. Mount only the archive original root and receiver READY root (including retired metadata) read-only. Never grant write access to either root. The executable checks read-only filesystem flags for all three paths. Keep PostgreSQL data and all runtime-owned state on WORK. Root-controlled runtime directory and config parent must not be writable by the service user. Install the binary root:wheel 0555 and the config root:service-group 0440. Use a private service-owned 0600 password file for database credentials; no passwords in flags or repository. Restrict networking to the exact catalog and target endpoints. The following are example settings, not discovered C220 paths:

```json
{
  "catalog_dsn": "host=archive-db.example.invalid dbname=pathfinder_archive user=pathfinder_archive_correlation_reader sslmode=verify-full passfile=/var/db/pfcorrelation/pgpass",
  "target_dsn": "host=target-db.example.invalid dbname=pathfinder_correlation user=pathfinder_correlation_runtime sslmode=verify-full passfile=/var/db/pfcorrelation/pgpass",
  "archive_root": "/mnt/correlation-cold",
  "ready_root": "/mnt/correlation-ready",
  "zstd": "/usr/local/bin/zstd",
  "workers": 6,
  "disable_stage_analysis": true,
  "max_relationship_keys": 250000,
  "discovery_idle_ms": 5000,
  "projection_idle_ms": 5000,
  "job_timeout_seconds": 600
}
```

Provision trusted CA files and matching certificate names or an explicitly approved local socket policy. Do not disable remote TLS validation. Install the opt-in rc.d script, set the exact source-pinned runtime directory, and run the executable with --preflight as pfcorrelation. Preflight checks mount flags, canonical custody roots, role identity and key grants without advancing the discovery cursor. Startup and restart validation, actual jail mount mapping, database access across jails, and end-to-end native acceptance must pass before enabling service at boot. No live deployment or reboot performed by this change.

## Acceptance still required

- Prove source mounts cannot be modified, including nested mounts and ACLs.
- Confirm restricted accounts cannot access SoR or unrelated databases.
- Test actual service start/stop/restart, process identity, and log permissions.
- Run a native end-to-end fixture and independently compare relationships, hourly counts and evidence lineage.
- Measure WORK capacity, COLD read rate, CPU, memory, backlog and ingestion impact on real traffic. Use the accepted six-worker configuration as the starting performance reference; reduce concurrency if operational contention requires it.

## Isolated C220 native acceptance package

The CI workflow publishes `pathfinder-correlation-test-<source SHA>` with exact file hashes and an independent manifest digest. The package contains the archive executable, synthetic-only fixture, correlation executable, migrations, reference oracle and isolated host driver. Use the exact source pin and manifest digest from successful CI; the driver itself must come from that trusted source. On the FreeBSD host, the invocation is:

```sh
sh /absolute/trusted/source/pathfinder-backend/correlation/deploy/c220/run-isolated.sh /absolute/verified/package SOURCE_SHA MANIFEST_SHA RUN_ID
```

The driver requires new isolated test namespaces, online fast/work/cold pools with at least 12 GiB free each, and the existing FreeBSD template and PostgreSQL runtime directories. It creates quota-limited test datasets and a network-disabled jail, uses only read-only mounts of the existing PostgreSQL runtime binaries/libraries, and never mounts live PGDATA, credentials, or evidence. The disposable PostgreSQL instance contains the fixture archive catalog and two separate projection databases. This deliberately tests database separation in a single fixture jail, not the eventual multi-jail network/TLS topology. The driver does not install or enable any live service and retains the test jail/datasets for inspection.

Sixteen V6 observation originals of 5,000 records each plus one unsupported identity original produce 80,001 records. The fixture uses the actual receiver single-batch byte/count limits and deterministic SNI/DNS evidence. Each observation supplies one SNI and two distinct DNS answer relationships, with a duplicate DNS A answer that must not inflate counts. The independent SQL oracle requires 3 unique relationships, 6 hourly rows, 96 contribution rows, 17 projected originals, 1 unsupported-stream completion, 0 pending originals, exact first/last nanoseconds, and 240,000 total relationship observations. B is simulated for the synthetic fixture only.

Each worker trial starts with a fresh projection database and processes the same originals. The driver records one-second sampled completion time, approximate records/s, process CPU and RSS samples, time(1) resource usage, database size delta, cluster WAL delta, buffer/temp/deadlock counters and ZFS usage. It stops the executable and restarts against each completed database to verify unchanged results. The second trial may benefit from ARC cache; this low-cardinality fixture is an initial correctness and throughput baseline, not a sustained capacity or production contention benchmark. Native high-cardinality and real-workload acceptance, cross-jail least privilege, service boot recovery, and production deployment remain open. Do not scale workers based on this fixture alone.

## RP1 native result (2026-12-06, C220)

Source `f47ebe6000f51f856faa9030bf506ab07ab499e5`; CI package manifest `91e5a25d8efd18145124588ff76ebf796d02dbeb936e021a991c310cfe22e3a0`. Operator output reported CORRELATION_C220_FUNCTIONAL_PASS with all 17 originals / 80,001 records, all exact reference checks and post-restart checks passing. One worker: 3.07s real, 2.62s combined process CPU, 26,667 records/s coarse sampled, 20,960 KiB maximum RSS, 319,488 bytes DB growth, 552,532 bytes cluster WAL delta. Two workers: 2.06s real, 2.71s process CPU, 40,000.50 records/s coarse sampled, 20,652 KiB maximum RSS, 385,024 bytes DB growth, 681,081 bytes cluster WAL delta. Both zero deadlocks/temp files/swaps. COLD used 1.16M, FAST fixture 648K, test jail 21.9M, WORK 15.3M. These are a functional reference, not production capacity; B simulated, low cardinality, sequential cache order, and process CPU excludes separate PostgreSQL backends.

## RP2 mixed-cardinality profile (development)

Keep RP1 intact. Explicitly select `CORRELATION_PROFILE=rp2` when invoking the source-pinned isolated host driver with a fresh run ID (e.g. rp2). It creates 200 originals of 5,000 V6 observations plus one unsupported identity original (1,000,001 records total). Each observation has SNI and two distinct DNS answers; the duplicate A answer must not increase counts. 90% of observations reuse 90 distinct names; 10% use a name unique across all originals. Destination/answer addresses vary over documentation-only IPv4/IPv6 ranges. The independent SQL oracle generates exact expected contributions from the mathematical fixture contract (not from the Go decoder), compares exact original and hourly rows, including coverage and timestamps, and checks these totals:

- 201 completed originals; zero pending
- 300,270 scoped relationships, 300,540 hourly rows
- 408,000 original contribution rows
- 3,000,000 relationship observations

The 1, 2 and 4 worker trials use independent fresh projection databases, same original set, and unchanged production processing architecture. The executable logs monotonic elapsed nanoseconds on completion; the driver waits for all committed completions and reports the final completion rate in addition to wall-clock sampling. Process and PostgreSQL CPU/RSS samples, DB growth, WAL and PG stats are retained. Oracle execution occurs after the measurement interval. No global cache flush; sequential order still creates potential cache effects. This remains synthetic fixture B and not live ingestion contention or real production workload acceptance. No live deployment. Native RP2 acceptance and resource comparison must pass before worker scaling.

### RP2 native result (2026-12-06, C220)

Source `86c14a6bff15bfcf42df7e9288cd46c40953a815`, manifest `72cbb58e546de1c31a555c7105ee8d8e5a7a635bf6a68b73791d7a78ec7e6f9f`. Operator ran 1/2/4 workers then added isolated empty databases for 6/8. All five exact reference and restart checks passed. The reference session required JIT off (isolated runtime lacked LLVM); measured projection settings remained unchanged. Shared buffers 128 MiB, work_mem 4 MiB, synchronous commit on. All zero deadlocks.

| Workers | Monotonic rec/s | Completion sec | Process CPU sec | Peak RSS KiB | Buffer hits | Temp files | Temp bytes | Cluster WAL bytes | DB growth bytes |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|1|10935.04|91.449|39.64|22312|17015896|288|675396089|469154566|242434048|
|2|19424.08|51.483|40.02|24680|16798689|806|1909388351|468505963|245547008|
|4|35760.92|27.964|41.34|31624|17106347|798|1887003808|472461356|246218752|
|6|49527.13|20.191|43.51|40352|17866450|568|1429880662|498793637|242450432|
|8|40728.84|24.553|43.07|44340|29058428|806|1829130935|477689349|249962496|

W6 is the provisional measured peak, not a permanent default. W8 buffer hits rose 62.6% versus W6 while throughput declined 17.8%. Counters are per target database (WAL cluster-wide); separate PostgreSQL CPU is not included in executable CPU. Sequential cache effects and uncontrolled concurrent host activity prevent causal attribution to a specific plan. Dataset and test databases retained.

### RP3 first optimization tranche

No schema or projection digest changes; no source/receiver/archive authority changes. Reuse session-private temporary staging with ON COMMIT DELETE ROWS, analyze actual stage after COPY, combine original source/replay/pending checks under the original lock, avoid target write when bound archive head and verified anchor are unchanged, and strictly decode each candidate once. Regression checks must prove stable stage identity, empty contents after commit and rollback, conflict rejection and retry. Retain all original completeness and atomic publication gates. Do not increase workers or PostgreSQL memory for this comparison. Use `diagnose-rp2.sql` against retained isolated RP2 databases to compare the join plan without stage statistics, with statistics, and parameterized unique-key lookups. This read-only permanent-table diagnostic uses a temporary stage, rolls back, and disables JIT only in that session. It is a SELECT proxy, not a complete insert/update execution plan; actual RP3 benchmark is still required. No forced join method until measured. RP3 native acceptance pending.

### RP2 completed-database plan diagnostic (C220, 2026-12-06)

On W6 and W8 retained databases (300,270 relationships, one 2,040-row stage reconstructed from original 201), original SELECT used nested loop + relationship_name_lookup (2,040 index searches); analyzed stage used memoize (270 hits, 1,770 index searches); parameterized LATERAL candidate used same name index and memoize. W6 execution times respectively 10.986/12.466/12.287 ms; W8 10.664/12.579/12.355 ms. W6 shared buffers 8,163/7,080/7,080; W8 approximately 8,164/7,082/7,082. Sorts used 160 KiB in memory; no permanent full scan or temporary spill in these samples. Contribution read used primary key, 32/33 shared hits and 0.566/0.563 ms. The completed-database read-side proxy does not reproduce actual concurrent write transactions, earlier cardinalities, or cached-plan evolution. Do not force LATERAL or add indexes on this evidence. Stage statistics reduce repeated lookups here, but increase sampled latency; their net effect requires a full RP3 benchmark. Compare all five workers with the first optimization tranche, same fixture profile, same PG settings. If temporary I/O persists, isolate actual statement-level spill attribution in a separate disposable diagnostic trial, not in the measured baseline.

### RP3 native result (2026-12-06, C220)

Source `4fbd149081d9d0d86736cc37050086d5242df45b`; manifest `c228fe933b62aac6701383c615938abdf4f9d515dfda765964ea0908d401c02e`. All five exact reference and restart checks passed; no deadlocks. Performance regression relative to RP2 peak, so RP3 is not a replacement performance reference.

| Workers | Monotonic rec/s | Completion sec | Process CPU sec | Peak RSS KiB | Buffer hits | Temp files | Temp bytes | Cluster WAL bytes | DB growth bytes |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|1|10559.24|94.704|38.99|23704|28104069|114|305005675|463420991|241631232|
|2|14320.85|69.828|39.46|25312|57554834|0|0|472857664|242974720|
|4|40628.25|24.613|40.81|29880|25743469|0|0|532316993|246177792|
|6|36266.99|27.573|42.11|39900|64162752|0|0|495935971|245252096|
|8|30569.53|32.712|42.77|46296|109466692|0|0|483164133|244916224|

### RP4 controlled planner comparison and attribution

Select `CORRELATION_PROFILE=rp4` with a fresh run ID. Same million-record mixed fixture as RP2, unchanged worker limits and PostgreSQL memory settings. Six fresh databases compare analysis on/off at W4, W6 and W8; W6 runs off first to partly counterbalance trial ordering. The root-controlled `disable_stage_analysis` boolean defaults to false, preserving RP3 behavior when omitted. Both paths preserve exact source verification, atomicity, idempotence, and persistent stage lifecycle; regression test exercises both. No production settings changed. If pg_stat_statements shared library and extension control are already present in the mounted PostgreSQL runtime, enable it only in the isolated new cluster and report statement call counts, execution time, shared/local/temp blocks and WAL, distinguishing nested vs top-level statements (do not sum nested with parent). Otherwise use isolated runtime-role/database statement duration and temp-file logging, preserving raw output; fallback has no per-statement buffer counters. Both modes add diagnostic overhead, so compare paired trials within the same instrumentation mode rather than treating RP4 rates as an uninstrumented baseline. Sequential cache and concurrent host load remain uncontrolled. No additional packages are installed. Full exact reference and restart validation remains required. Native comparison pending.

### CORR-RP4 native result and attribution (C220, 2026-12-06)

Correlation reference points are now denoted CORR-RP1, CORR-RP2, etc. to distinguish this engine from the original C1 backend Benchmark 20/RP1 reference (source 566e3cc7ac2b47ad580c895111bd45915e5fc337, 59,332.61 independently verified records/sec). Existing fixture profile strings and retained database names remain unchanged.

Source `542b0ef729f9049825d9bafe34053fb7e318705b`; manifest `9c17b6a1ba747e1757307124421e25f1d709f2dd2f5d331d27c6a709bf73c6e2`. PostgreSQL runtime lacked pg_stat_statements under checked paths; fallback initially inherited syslog. Operator verified first W4-on projection and preserved its database, corrected isolated log destination to stderr, proved logging, and repeated W4-on in a fresh database. All six instrumented trials passed exact reference and restart checks; zero deadlocks.

| Trial | rec/s | Shared hits | Temp files | Temp bytes | Contribution execution ms | Hourly execution ms | Relationship execution ms |
|---|---:|---:|---:|---:|---:|---:|---:|
|4_on repeat|38663.77|27196080|0|0|31266.973|13542.764|16190.420|
|4_off|31754.26|17018333|1166|3585525165|48321.080|13793.510|17435.846|
|6_off|43209.34|18968000|1032|3042415403|45236.529|23922.078|19232.176|
|6_on|33820.37|68350092|0|0|92775.400|21684.746|17064.357|
|8_on|28402.57|113904899|0|0|173497.959|43359.429|17153.521|
|8_off|39163.95|27959855|1118|3203796899|45347.960|87605.423|18672.382|

Durations sum across concurrent sessions, including waits, and exclude parse/bind time. Each main insert executed 200 times. Analyze itself took roughly 1.0–1.1 cumulative seconds. Temp-file samples explicitly attribute spills to original_contribution INSERT. The completed-database proxy in CORR-RP2 did not show these production-of-projection costs. CORR-RP4 results justify targeting actual contribution INSERT join shape; they do not identify a specific PostgreSQL wait event or full execution plan for the slow concurrent statements. Hourly upserts are the next measured target, especially W8 off. Do not change durability.

### CORR-RP5 bounded relationship resolution

Replace unrestricted contribution join with a correlated LATERAL subquery (OFFSET 0) over the exact full relationship key, after existing relationship insertion has completed in a prior SQL command in the same READ COMMITTED transaction. This avoids flattening into a whole-table join; actual access path remains PostgreSQL's choice. Preserve deterministic output order, affected-row completeness gate, exact digest, original locks, rollback and restart semantics. Added scope regression with same name/kind and different VLAN/IP. No schema or index changes. Select `CORRELATION_PROFILE=rp5` and a fresh run ID (rp5); use identical RP2 mixed fixture and all five worker counts, stage analysis disabled, instrumentation off. This is a candidate comparison against CORR-RP2/3 and instrumented CORR-RP4, not a permanent default selection. No claim of speedup until native measurement. Preserve prior test databases. If bounded lookup improves contribution performance, investigate remaining hourly update contention separately.

### CORR-RP5 native result (2026-12-06, C220)

Source `747cfbdb3079deeadc5ab70953c1769ab931d32f`; manifest `c9aa1997e2928f148cd5c9bb7430e4abc94666d4768569e771302e408e91ff76`. All five uninstrumented trials, exact oracle and restart checks passed. No temporary files or deadlocks at any worker count. Not accepted as performance replacement: severe higher-concurrency buffer hit regression.

| Workers | Monotonic rec/s | Completion sec | Process CPU sec | Buffer hits | Cluster WAL bytes | DB growth bytes |
|---:|---:|---:|---:|---:|---:|---:|
|1|11921.88|83.879|39.00|17579966|462529255|240295936|
|2|23557.35|42.450|39.57|17628323|464536089|244162560|
|4|18153.18|55.087|40.15|109622310|492282335|241369088|
|6|29408.11|34.004|42.27|89215237|504797638|243523584|
|8|27508.66|36.352|45.51|120535659|499734819|244301824|

Bounded lateral lookup alone did not resolve concurrency amplification. The cumulative SQL timing in CORR-RP4 includes FK checks and waits, not just lookup execution. Before further query rewrites, inspect per-relation heap/index access, scan counts, row churn, and cluster SLRU counters (including MultiXact) in retained RP5 vs RP2. Post-oracle stats are cumulative and include oracle/restart activity; they are diagnostic rather than exact measured-interval attribution. Shared relationship keys, foreign-key parent locks, index access and rollup updates are hypotheses, not established causes. Next actual workload diagnostic should sample wait events and relation-counter deltas under the original and candidate paths. Do not remove constraints or change durability for performance. CORR-RP2 remains the accepted performance reference; keep RP5 candidate out of production.

### CORR-RP5 retained relation diagnostic and CORR-RP6 index isolation

C220 post-oracle cumulative counters: relationship heap hits W2/W4/W6/W8 in CORR-RP2 = 2544473/2547859/2557357/2555579; CORR-RP5 = 2516712/93292609/71056625/100661728. CORR-RP5 relationship index tuple fetches W4/W6/W8 = 238804778/173314780/246259784 versus CORR-RP2 = 823535/865779/831225. Index scan counts remain about 1.47M in RP5. Relationship heap amplification dominates; individual index choice is not identified by these table aggregates. Projected-original sequential scans also increased to 181787 and 214345 at W4/W6, and RP2 W8 hourly heap hits increased to 13989104, so secondary issues remain. Cluster multixact_member hits were 1236 RP2 versus 1075 RP5; no evidence of large MultiXact I/O amplification. Retained counters include oracle and restart work.

CORR-RP6 uses the unchanged CORR-RP5 executable and mixed fixture with stage analysis disabled, no instrumentation, and paired fresh databases at W4/W6/W8. In *_full trials only, after schema provisioning and before any runtime work, drop the two nonunique reporting indexes relationship_name_lookup and relationship_ip_lookup. Keep exact seven-column unique constraint and identity PK, all foreign keys, evidence constraints, role grants, atomicity and durability. *_off controls retain both secondary indexes. This is an isolated diagnostic experiment, not an approved production schema change; reporting query costs must be evaluated before adopting any index layout. Capture per-relation and per-index counters immediately after clean process stop and before independent oracle/restart. The six trials share a cluster and run sequentially; cache/order/host activity still influence throughput. Compare per-index tuples fetched, heap hits and throughput with controls, and require exact oracle/restart success. Use CORRELATION_PROFILE=rp6 with a new run ID rp6. Do not remove indexes in retained or live databases.

### CORR-RP6 native result (2026-12-06, C220)

Source `ed8a2a5010c380efa9099cf3448d9ec78e113dcc`; manifest `b834f279dfc73c7454412ff37193e6a2c1e935b12cb227701c1f933b7eac6ad3`. All six fresh database trials passed exact independent reference and restart checks; zero deadlocks, temporary files and temporary bytes.

| Trial | rec/s | Shared hits | Relationship heap hits | Relationship index tuple fetches | IP index tuple fetches | Cluster WAL bytes | DB growth bytes |
|---|---:|---:|---:|---:|---:|---:|---:|
|4_full|42866.63|16578311|2489363|1170273|0 (absent)|395081478|219095040|
|6_full|51084.97|19292504|2490022|1170275|0 (absent)|402484399|221626368|
|8_full|42745.93|30001143|2554859|1170277|0 (absent)|496702910|221315072|
|4_off|24315.74|69491897|53153799|131785774|130764420|514790619|241631232|
|6_off|29209.66|90064106|71699509|177475777|176485020|469218744|242892800|
|8_off|28055.66|124010803|103691153|250495783|249545820|574949728|243671040|

The original narrow IP reporting index is the demonstrated dominant source of relationship tuple-fetch amplification: 249545820 fetches in 220320 scans at W8; the alternative name index accounted for 187680 fetches. Removing both reporting indexes resolved this amplification and improved W6 peak by 3.15% over CORR-RP2 (and 74.89% over the matched W6 retained-index control). CORR-RP6 W6-full is the fastest native correlation measurement so far, not yet a production-ready reporting layout. At W8-full hourly heap hits reach 14284662 (W6-full 4932133); 107460 hourly updates and zero HOT updates in both. W8-full projected_original sequential scans = 218427, reading 28581360 tuples. These are remaining targets, not reasons to remove evidence integrity constraints. Counters are pre-oracle. Host load and order/cache bias remain uncontrolled; synthetic fixture, simulated B, no sustained or production acceptance.

### CORR-RP7 reporting-capable full-key indexes

Run `CORRELATION_PROFILE=rp7` with a new ID rp7. Same executable and fixture as CORR-RP6; staging analysis disabled, no diagnostic logging. One W6 no-report-index control and W4/W6/W8 candidate trials. In fresh candidate databases ONLY, remove the original two narrow reporting indexes, reorder the exact same seven-column UNIQUE constraint to (ip,kind,name,sensor_id,interface_name,interface_index,vlan), and create a name-leading full-key nonunique index (name,kind,ip,sensor_id,interface_name,interface_index,vlan). This supplies IP and name leading prefixes for reporting without offering a narrow competing index that cannot evaluate the remaining identity fields. The unique constraint still covers exactly the same fields; ON CONFLICT inference is order-independent. All relationship ID primary keys, foreign keys, grants and evidence semantics remain intact. Both indexes still cost write work, and PostgreSQL access paths are not guaranteed; compare candidate per-index tuple counts, throughput, WAL and size with the no-report-index control. Capture pre-oracle relation/index statistics; after oracle, ANALYZE the completed fixture and capture actual EXPLAIN ANALYZE BUFFERS for representative IP and name queries with JIT disabled only in the diagnostic session. This tests lookup access paths, not full reporting workload latency. Require independent exact oracle and restart success. No production migration or retained-database changes; candidate must prove itself first. Do not optimize hourly updates concurrently with this index test.

### CORR-RP7 native result (C220, 2026-12-06)

Source `b184fec47c312ae135132e6d4c1a0fe2d5c61dd5`; manifest `f8a8edad95387587b32a471e2e22765c4550f25df17c6b63468c12035db8f0d9`. All four trials passed the independent oracle before and after restart; zero temp files, deadlocks and swaps.

| Trial | rec/s | Shared hits | Relationship heap hits | Relationship tuple fetches | Hourly heap hits | Cluster WAL bytes | DB growth bytes |
|---|---:|---:|---:|---:|---:|---:|---:|
|6_full|52064.45|19424890|2489802|1170275|5112810|396528899|221143040|
|4_report|45833.02|16859826|2490892|1170273|2226131|468290895|248250368|
|6_report|48588.05|19732570|2592795|1170277|4849122|567541667|251330560|
|8_report|42977.19|30046484|2529817|1170277|15172532|497478581|248954880|

All reporting candidates used the full-key name index for 408000 scans and 408000 heap tuple fetches. W6 reporting versus W6 full control: IP query 0.095 vs 32.577 ms (4 vs 5006 shared buffers accessed), name query 0.049 vs 0.224 ms. Representative one-result queries after oracle/ANALYZE, not end-to-end reporting SLA. Reporting layout removes pathological relationship amplification while keeping both access paths; it remains the working candidate, not deployed schema. W6 report costs 6.68% throughput vs same-run control; peak no-report is 52064.45. Hourly table updates 107460 each, zero HOT, and W8 report heap hits 15172532 versus W6 4849122. Projected-original sequential scans only 22 and 25 in W6/W8 reporting runs; do not optimize those prematurely.

### CORR-RP8 hourly heap free-space experiment

Run `CORRELATION_PROFILE=rp8` with fresh ID rp8. All four fresh projection databases use the CORR-RP7 full-key reporting layout and the same executable/fixture, staging analysis disabled and diagnostic logging off. Compare W6 and W8 with default hourly_activity fillfactor versus 70; order 6_report, 6_ff70, 8_ff70, 8_report. Only candidate tables receive ALTER TABLE ... SET (fillfactor=70) before any inserts, in isolated test databases. Existing schema files, constraints, indexes, merge code, worker limits, memory, commit durability and live services unchanged. Verify actual relation options, capture pre-oracle table/index counters, record HOT updates, new-page updates, dead tuples and physical hourly heap/index sizes. Lower fillfactor may allow updates on the same page without new index entries, but is not guaranteed to resolve lock contention; it trades reserved free space for potential write efficiency. Compare throughput, HOT fraction, heap accesses, WAL and size against matched controls; require exact oracle and restart checks. No claim of performance improvement until native results. No sustained workload acceptance; run order and host load remain uncontrolled. Do not change production storage parameters.

### CORR-RP8 native result (C220, 2026-12-06)

Source `c1987f9d25b5181d47772e23b6585c7b95595dd5`; manifest `6f9a07aa219642f20ce9e6e4afaadbe49e6c804614869dad99c4f7cff882613f`. All four native trials passed exact independent oracle and restart checks. No temp files, deadlocks or swaps reported by the benchmark process.

| Trial | rec/s | Cluster WAL bytes | DB growth bytes | Hourly updates | HOT updates | New-page updates | Hourly heap bytes |
|---|---:|---:|---:|---:|---:|---:|---:|
|6_report|51915.69|458358950|252796928|107460|0|107460|27852800|
|6_ff70|55073.16|444915713|261521408|107460|43031|64429|36044800|
|8_ff70|47507.53|480915762|261570560|107460|38576|68884|35299328|
|8_report|42259.19|493239084|252461056|107460|0|107460|25919488|

W6 FF70 is the working candidate: 6.08% faster than matched W6 default, 40.04% HOT fraction and 2.93% less cluster WAL with 3.45% greater logical database growth. W6 FF70 pre-oracle stats had not fully flushed (104220 of 107460 updates); post-oracle update counters above show completed totals. Do not claim exact W6 buffer reductions. W8 complete pre-oracle hourly heap hits 7647854 vs 16129220. Correlation executable CPU did not decrease; previous CPU counters do not include all PostgreSQL or host activity. Short fresh-database test only. No production changes.

### CORR-RP9 extended workload and host headroom

User objective: sustain at least 50000 source records/sec on the older C220 while leaving substantial system headroom for other services. No 100k acceptance requirement. Keep RP8 W6 FF70 and full-key reporting indexes, unchanged projection executable behavior, per-original durability and the same mixed fixture distribution. Run CORRELATION_PROFILE=rp9, fresh ID rp9, one trial only: 3200 observation originals of 5000 records plus one unsupported identity, 16000001 source records. This is sixteen times the previous workload, roughly five minutes at the observed rate, not a guaranteed five-minute or continuous-live acceptance test. Fixture generator allows this one expanded size only; independent oracle preserves unique names beyond seven digits. Test FAST and WORK quotas 24G each, COLD 8G, jail 2G; require 32 GiB free per pool, no changes to live datasets or hardware allocations. Larger quotas are safety ceilings for the larger synthetic fixture and oracle, not preallocation. Timeout 1200 seconds for the projection stage. Archive preparation and oracle/restart checks are outside projection timing. Record committed-record windows approximately every ten seconds, host CPU/memory/swap (vmstat and swapinfo), extended physical-device I/O (iostat), host CPU mean/peak and intervals above the provisional 60% threshold, baseline before the workload, and existing database counters. Host CPU includes concurrent services. Raw host samples retained on WORK and printed after the trial. Report projection rate, device utilization and headroom together; do not infer production or sustained mixed-service capacity from a short isolated test. If actual rate is below target or host resource pressure is excessive, use evidence for targeted remediation. 60% host CPU is a proposed review threshold, not an operator-approved hard gate. No benchmark-only schema variants have yet been made canonical.

### CORR-RP9 native extended acceptance (2026-12-06, C220)

Source `1e2514a645d73615bd57f61191f4e9f6245e1fa0`; manifest `80b26b5b611f5db022f294a3e102c41f01624478ecf7ba9d0400748f46e3f0ba`. Accepted synthetic throughput reference: 16,000,001 records, 3,201 originals, six workers, fillfactor 70, full reporting indexes, stage analysis disabled, 128 MiB shared buffers, synchronous commits. Monotonic 275.579837583 seconds, 58,059.40 records/sec, 26 of 27 full ten-second windows above 50k; minimum full window 49,500, peak 64,500. Final seven-second drain 44,285.71. Host CPU 252 samples, mean 18.33%, peak 26%, zero intervals above 60%; no configured swap in swapinfo output. Process CPU 707.47 seconds, RSS 40,436 KiB, zero process swaps. Cluster WAL delta 10,059,710,777 bytes, DB growth 4,089,413,632 bytes; database hits 281,890,667, reads 844,744, zero temp files/deadlocks. 6,528,000 contribution rows, 4,800,540 hourly rows, 4,800,270 relationships; exact independent oracle passed twice and clean restart. Hourly updates 1,727,460, HOT 1,512,437, new-page 215,023, estimated dead tuples zero at final sample. Name full-key index fetched precisely 6,528,000 tuples in 6,528,000 scans. All archive functional checks passed (B simulated). Preserve existing fixture datasets and catalog under rp9; do not regenerate or destroy. No claim of live multi-service acceptance or cold-cache capacity. Source migration 0005 promotes identical validated indexes and fillfactor; package includes migration, FF70 trial uses it directly, runtime config explicitly opts into accepted settings. Operational provisioning still requires cross-jail identity, read-only mounts, network and TLS checks; no changes to immutable SoR. Future SoR review must be separate and read-only initially. No further synthetic performance optimization unless real evidence warrants it; small regression tests remain required.
