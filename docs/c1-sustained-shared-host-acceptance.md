# C1 sustained shared-host engineering acceptance (development)

Status: engineering requirements, not production acceptance. The frozen single-sensor replay is a regression baseline, not proof of live multi-sensor capacity.

## Operating intent

Maximize verified source records per unit of CPU, memory, disk I/O and database work. Do not meet a records/second target by monopolizing the host, sacrificing custody or weakening PostgreSQL durability. FI and other services must remain able to operate. 50k and 100k source records/s are efficiency objectives, not admission or acceptance guarantees.

## Concurrency contract

- Segment readers and preparation: independently configurable adaptive ceilings within 1–32. Never exceed available segment work. Receiver readers default to 8; A and exact B readers/preparation default to 16. Receiver-ready A has no archive reader pool; relational B has no archive reader or preparation pool.
- Source preparation: adaptive 1–32 workers per writer process, with lower configurable ceilings.
- SQL writer: adaptive 1–32 workers across ALL sources and evidence families in the local writer, not 1–32 per sensor or family.
- Independent B: adaptive 1–32 SQL verifier workers across ALL sources in the verifier process, not a pool per sensor. Default ceiling 16, starting at one, with a separate relational B coordinator connection.
- Segment decompression is bounded and separately adaptive. Preparation and verification must not create an unbounded queue or multiply worker limits by source count.
- Ceilings are per shared processing pool, not a reservation of CPU cores or per-sensor workers. Writer and B remain separate processes; their combined host resource use must be governed and measured.
- Scaling decisions must consider shared-host CPU headroom, queue pressure and downstream health. Workers retire only after the pool is idle; active work drains without pressure-driven retirement. Neither a full queue nor a target rate alone justifies expansion.
- Initial CPU thresholds (75% growth ceiling and 85% high-pressure growth suppression) are provisional; validate actual FreeBSD jail-visible host telemetry, include SQL latency and I/O pressure, and prevent competing controllers from collectively overshooting headroom. These thresholds are not a CPU cap or a service-level guarantee.

## Finite receiver replay admission after benchmark 17

The interrupted benchmark 17 reached 27,441,469 relationally verified source records at T+487s (56,348/s). PostgreSQL tuning to 4 GiB shared buffers, 64 MiB WAL buffers, 32 GiB max WAL size and 256 MiB maintenance memory reduced sampled WAL contention but did not materially improve end-to-end throughput. Keep durability enabled and retain the same worker ceilings and index contract for the next comparison.

Per-original receiver and A preparation admission uses five distinct host CPU samples, two low windows before growth, three high windows before reduction and three samples between adjustments. Normal growth is below a 75% mean and reduction at 88% or more; unknown CPU telemetry resets admission to one without interrupting owned originals. Growth requires actual permit demand. A preparation must not increase admission while downstream SQL admission is blocked; bounded source/SQL credits remain authoritative.

For isolated receiver replay only, the host launcher publishes the already-collected ready and committed record counters as a bounded advisory file in the root-owned receiver runtime, not in evidence custody. Receiver backlog is max(0, ready minus committed). At 500,000 records or less, permit growth may use mean CPU below 82%; at 2,000,000 or more, latch downstream pressure (no growth, sustained reduction at 75% or more) until the backlog drains to 500,000 or less. Missing, stale (over five seconds), malformed or out-of-range feedback falls back to CPU-only admission. This is not an acknowledgement, checkpoint, integrity proof, live receiver rate limiter or storage cap. It adds no receiver SQL privileges or A/B custody writes. All thresholds are provisional lab decisions and require FreeBSD runtime verification.

Measure permit changes, active work, rolling CPU mean, backlog hints, queue starvation, source-to-B throughput, SQL waits, resource use and impact on co-resident services. Do not promote on the basis of contract tests alone. Retain indexes until their canonical integrity and analytical workload roles are reviewed; do not prune B's cross-partition ordinal proof merely to improve timing.

## Unified READY A worker ownership

READY A now uses one adaptive pool (1–32 configured SQL workers, default 16), with each worker owning the original group through raw custody read, validation, typed projection, normalization, binary COPY, transaction-local metadata/completion and commit. The old archive replay path retains its separate preparers and SQL pool for historical regression comparisons. The READY path does not create a preparation pool; its preparation ceiling is inactive. Independent B remains unchanged.

The coordinator holds only pinned original identities, grouped by segment and fairly selected across evidence families and segment lanes. It uses a 250 ms partial-group release and a one-second service-time-derived target, bounded by the original 250K record, source/projected-byte, age and original-count ceilings. First segment registration is fenced until a successful group completes; other segments remain eligible. Raw record/source-byte credits are reserved before preparation. Measured projected credits are globally limited to 4 GiB, with at most one original per worker in measurement/pending state outside that ledger, as in the prior path. These are encoded-size estimates, not heap caps. A worker flushes its own group before waiting for projected credits. No projected plan is sent through a channel or to a different worker. Runtime reports zero separate preparation workers and a unified A marker; the launcher requires the marker at successful reconciliation.

The receiver and B remain separate processes and security identities. The earlier receiver CPU/backlog admission still applies; separate preparation admission is not used for READY A. Benchmark the change on the unchanged full roster and tuned PostgreSQL; verify original coverage, no replay on a fresh clone, queue bounds, per-stage resource use and B lag. The unified path is not canonical acceptance.

## Unified A CPU growth experiment after benchmark 18

Operator approved raising only READY unified A's host CPU growth threshold from 75% to 85%. Growth still requires eligible demand and existing throughput feedback. At or above 85% no new workers are admitted by the adaptive controller; the existing two-high-sample pressure and two-fresh-low-sample recovery rules remain. Active workers finish their work; this is not a hard CPU cap. Receiver admission, independent B (75% growth), legacy pools, database durability and resource credits are unchanged. The SQL worker ceiling remains separately configurable; a pool already at its ceiling cannot benefit from a higher growth threshold alone. Report the actual configured worker ceiling and the new growth_cpu_threshold log field. Compare full-run wall throughput and co-service headroom rather than peak rate.

## Future live multi-sensor admission contract

Use bounded aggregate and per-source admission credits in bytes and batches. Schedule fairly among eligible source/family lanes, accounting for batch size and cost so a noisy source cannot starve quiet ones. A source unable to advance must not block unrelated sources. The number of registered or connected sensors must not multiply SQL connection, memory or worker ceilings. Overload is handled through explicit backpressure and durable receiver custody, not drops or false acknowledgements. Bound retry behavior and preserve exact identities, deduplication, source coverage, recovery and independent B reconciliation. Do not report canonical acceptance until the approved evidence and verification gates pass.

Live receiver/scheduler integration is not implemented by this document; the current native frozen replay is still a single-source development path.

## Acceptance matrix

1. Repeat exact frozen replay with unchanged PostgreSQL durability and worker ceilings. Reconcile original batch identities, counts, all typed evidence and B readback. Report CPU-seconds, records per CPU-second, peak RSS, active/peak/retired workers, queue bytes and occupancy, SQL latency, WAL bytes, I/O timing and B lag; distinguish new rows from replay.
2. Exercise sustained mixed-source load with independently pinned synthetic sources, including quiet, bursty, high-volume and temporarily stalled sources. Include 1, 10 and 50 logical sensors as proposed initial test sizes; these are test scenarios, not a supported capacity claim. Increase test sizes only within a defined lab budget.
3. Exercise concurrent FI or representative competing workloads, monitor their baseline latency and throughput, and show that C1 scales down safely when headroom disappears. Define acceptable co-service impact before running acceptance. No blanket assertion of capacity from a short benchmark.
4. Run a long enough steady-state test to observe repeated checkpoints, backlog growth/drain, memory stability and reconnects. Demonstrate bounded storage and explicit backpressure when arrival rate exceeds service rate.
5. Verify adaptive behavior under missing telemetry, contention, idle periods, cancellation and restart. Never discard admitted batches on worker retirement or advance a source checkpoint across a missing interval. Keep writer and B authorization independent.

Priority order: reduce redundant parsing, intermediate allocations/conversions and binary COPY overhead; measure cost and contention; refine resource-aware scheduling; then validate multi-source sustained behavior. Do not raise worker ceilings merely to reach a benchmark number.

## Full-archive development benchmark

The pinned full source contains 41,651,490 original records. Use receiver replay, bulk A and independent relational B. This is not the exhaustive field audit or canonical acceptance. The launcher retains defaults of 8 receiver readers and 16 for other active pools, and accepts explicit ceilings 1–32 through PATHFINDER_C1_RECEIVER_WORKERS, PATHFINDER_C1_WRITER_READERS, PATHFINDER_C1_WRITER_PREPARE, PATHFINDER_C1_WRITER_SQL, PATHFINDER_C1_B_READERS, PATHFINDER_C1_B_PREPARE and PATHFINDER_C1_B_SQL. Inactive archive pools do not create workers in receiver-ready modes. Report the actual configured ceilings, receiver-to-B wall throughput separately from writer throughput, B lag, sampled host CPU counters, PostgreSQL statistics and index inventory. A target miss is diagnostic, not a failed integrity proof. Preserve the original source, receiver custody and isolated clone.
