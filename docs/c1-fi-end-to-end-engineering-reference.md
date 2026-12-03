# Pathfinder C1: FI end-to-end engineering reference

Development design, not release or live transport acceptance. FI remains unchanged. Use the tested design contracts, not FI-specific Windows structures, record schema or wire compatibility.

## Reviewed reference implementations

The following FI branch files were inspected. Blob IDs identify the exact reviewed content; branch tips may advance independently.

| FI branch | Source path | Reviewed blob |
|---|---|---|
| windows-usn | go/cmd/fi-sender/bounded_runtime_windows.go | 629f18458ede42780d723cadb352a829c2149417 |
| windows-usn | go/internal/transportsender/independent_pool_scheduler.go | aae6a9ab67efb57c5be78d80653e868be4bf522f |
| windows-usn | go/internal/config/bounded_storage.go | cedb4b2a76a9df7f17f513eee2668f6154fd319b |
| backend-usn | go/internal/transportreceiver/listener_freebsd.go | 10b4d6312e89555205fc8b4820bf7e6ddac18367 |
| backend-usn | go/cmd/fi-receiver/main_freebsd.go | 91649ba7688014e05aaca3c5cf237a0d57f1ddc1 |
| backend-usn | go/internal/recordingest/c1_sor_local_runtime.go | db2a864ff5bde0bd94c6098cee00e1a725b475b7 |
| backend-usn | go/internal/recordingest/c1_sor_direct_canonical.go | d722af580857e0697dafc4b973f5b79f41f97096 |
| backend-usn | go/internal/recordingest/private_c1_five_sql.go | c112e42cfd77fec3dd23c5d11c2b2f1ec2fff533 |

## Sensor and sender

Separate capture/production, bounded publication, rollover/sealing and transport. Do not put compression, SQL, network retry or an unrelated producer in the capture hot path. Preserve each evidence family's independently committed source identity, coverage, checkpoints and recovery. Do not duplicate packet capture just to create independent evidence lanes.

Adapt FI's independently owned released batches and shared delivery semaphore/pool: one bounded compressed delivery pool per sensor, configurable delivery concurrency, conservative space reservation and minimum free space, distinct rollover and retry clocks, exact durable receiver ACK before reclamation, no global lane barrier. A three-rollover working capacity is a starting sizing hypothesis from FI, not a fixed Pathfinder size; derive actual working and compressed outage capacity from measured rates, compression and available sensor storage. A time-based outage window is a sizing policy, never permission to erase unacknowledged data. In continuous network capture, local capacity exhaustion or kernel loss can be unavoidable; report actual loss/coverage gaps explicitly and retain recoverable evidence rather than claim lossless delivery.

FI's current bounded Windows sender code is a development reference, not evidence that every new feature is already deployed or accepted.

## Receiver

Pathfinder already has mTLS verified-certificate-to-sensor mapping, bounded request size, an eight-slot handler, immutable hash-keyed custody with fsync and duplicate/conflict handling (go/internal/sensorreceiver/handler.go and go/internal/sensoringest/custody.go). Preserve these properties.

Use FI's separation of transport admission, authenticated receipt, durable custody, verified batch publication and scheduling hints. Add configurable aggregate and per-source byte/connection reservations, bounded body streaming, restart reconciliation, receiver-authenticated READY roster, independent read-only SoR access and duplicate-safe ACK identity. Receiver acknowledgement means durable custody only; independent verified/SoR acceptance is a distinct state. Do not require the sender to wait for relational indexing to acknowledge durable custody. Preserve sender retry safety and receiver custody when SQL is unavailable. Neither trust a caller-supplied path nor allow a sensor to impersonate another source.

Keep transport admission, receiver storage, and SoR processing resource budgets distinct. A slow sensor or full source lane must not hold global storage/accounting locks during network I/O or block a healthy source. Implement fair bounded ready admission, not one SQL pool per sensor.

## SoR

Mirror FI's local P5/P6 pattern: one continuous original-batch path; shared typed preparation and bounded family queues; persistent native connections; independent B; exact completion fence. Use process-wide writer preparation 1–32, SQL writer 1–32, B verifier 2–8 (B readers and preparation 1–8). Separate batch identity and source coverage from work scheduling. FI uses a shared SQL executor with bounded ready generations; Pathfinder must generalize this to multi-sensor work and source-specific dependencies rather than assume FI's current source loop is fair across all sensors. Do not reproduce the legacy cross-jail handoff.

FI grows SQL capacity only when ready queued jobs exceed idle/opening workers, and retires idle workers after 30 seconds. Pathfinder adapts this behavior plus host CPU headroom and cooperative retirement. Keep per-batch transactional evidence and all readback checks intact. Further optimize typed preparation, COPY byte/row bounds, SQL latency and host-level resource feedback before increasing worker counts. No source-wide re-read solely to build a second cache. B has its own independently authenticated source view and read-only connections.

## Build and acceptance order

1. Validate adaptive local C1 and existing frozen acceptance regression; collect active/idle workers, host CPU, backpressure, SQL/COPY latency and independent B lag.
2. Finish typed native projection and remove redundant conversions; measure efficiency at unchanged ceilings.
3. Implement and test a shared bounded multi-source scheduler against synthetic independently pinned sources; isolate stalled sources, enforce aggregate byte and worker limits, and demonstrate fair progress.
4. Adapt bounded sensor sender and receiver publication/ACK recovery against the real Pathfinder evidence contract. Add disconnect, disk-full, duplicate, conflict, crash and restart coverage.
5. Integrate live receiver READY with local C1; no canonical promotion until independent B and publication/coverage gates pass.
6. Run sustained mixed sensor workload while FI and other services continue; verify bounded backlog and resource use. Establish operator-approved co-service impact limits before accepting production capacity.

This document does not implement or deploy the new sender, receiver or live scheduler. The current C1 frozen replay remains a development benchmark.
