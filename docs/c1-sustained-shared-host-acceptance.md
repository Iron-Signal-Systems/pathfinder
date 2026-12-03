# C1 sustained shared-host engineering acceptance (development)

Status: engineering requirements, not production acceptance. The frozen single-sensor replay is a regression baseline, not proof of live multi-sensor capacity.

## Operating intent

Maximize verified source records per unit of CPU, memory, disk I/O and database work. Do not meet a records/second target by monopolizing the host, sacrificing custody or weakening PostgreSQL durability. FI and other services must remain able to operate. 50k and 100k source records/s are efficiency objectives, not admission or acceptance guarantees.

## Concurrency contract

- Segment readers: adaptive 1–32, independently configurable from preparation. Never exceed available segments. B readers and preparation have independent 1–8 ceilings.
- Source preparation: adaptive 1–32 workers per writer process, with lower configurable ceilings.
- SQL writer: adaptive 1–32 workers across ALL sources and evidence families in the local writer, not 1–32 per sensor or family.
- Independent B: adaptive 2–8 SQL verifier workers across ALL sources in the verifier process, not a pool per sensor.
- Segment decompression is bounded and separately adaptive. Preparation and verification must not create an unbounded queue or multiply worker limits by source count.
- Ceilings are per shared processing pool, not a reservation of CPU cores or per-sensor workers. Writer and B remain separate processes; their combined host resource use must be governed and measured.
- Scaling decisions must consider shared-host CPU headroom, queue pressure and downstream health. Excess workers retire only at safe batch boundaries. Neither a full queue nor a target rate alone justifies expansion.
- Initial CPU thresholds (75% growth ceiling and 85% retirement threshold) are provisional; validate actual FreeBSD jail-visible host telemetry, include SQL latency and I/O pressure, and prevent competing controllers from collectively overshooting headroom. These thresholds are not a CPU cap or a service-level guarantee.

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
