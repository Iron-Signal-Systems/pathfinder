# Pathfinder V6 backend acceptance

## Current live development build — 2026-12-05

Receiver 346c5fefb559340847ec1e655309bd6e73f2eecc (CI 162); C1 0ef32d228abe339995208a99e6a71bd145bd9044 (CI 163, all jobs passed). C220 PostgreSQL 18.6 isolated clone. No canonical database or production release acceptance. Sensor readiness is evaluated separately.

| Gate | Evidence / result |
|---|---|
| Relational schema | Explicit 0011–0014 applied; flat observation, partitioned conntrack, 1M batch count |
| CI large original | 1M mixed records with 250k DNS children, one original commit, independent B, exact replay; CI 162 A 20.985s, B 19.301s |
| CI mixed-stream connection reuse | PASS CI 163 |
| Receiver + A live | All four streams committed |
| A short backlog throughput | 408,544 at 19:23:52Z → 4,520,885 at 19:24:52Z = 68,539.0 obs/s over 60s |
| A faster window | 2,228,995 at 19:24:27Z → 4,520,885 at 19:24:52Z = 91,675.6 obs/s over 25s |
| B recovery | 59 batches / 6,701,552 records, zero deferred; initial health 1 / 5 also verified |
| Reconciliation | A 60 / 6,701,557 = B 60 / 6,701,557 at snapshot |
| B adaptive growth | 1→9 workers; logged host CPU peak 44.6%; backlog drained |
| Retirement | Receiver logs verified retirement; READY fell to 340 KiB before new arrivals |
| Persistent startup configuration | Three services boot-enabled; PostgreSQL dependency ordered; both nullfs mounts persistent |
| Actual full reboot | Pending |
| Sustained concurrent end-to-end 50k / 100k stretch | Pending |
| B final lag ≤60s preferred ≤30s | Pending timed measurement under sustained load |
| Extended stability and CRL lifecycle | Pending |

These are observed development results, not a certified capacity rating. A's short commit-rate window is not receiver-to-B throughput. No claim of measured B rate from untimestamped scan logs. The sensor has separate readiness work.

## Operational verification

On C220:

    jexec pathfinder-receiver service pathfinder_v6_receiver status
    jexec pathfinder-sor service pathfinder_v6_a status
    jexec pathfinder-sor service pathfinder_v6_b status
    jexec pathfinder-receiver du -sh /var/db/pathfinder-v6-ready
    jexec pathfinder-receiver tail -n 30 /var/log/pathfinder_v6_receiver.log
    jexec pathfinder-sor tail -n 30 /var/log/pathfinder_v6_a.log
    jexec pathfinder-sor tail -n 30 /var/log/pathfinder_v6_b.log

Read-only integrity counts (operator diagnostic, not reporting):

    jexec -U postgres pathfinder-sor psql -X -h /tmp -d pathfinder_c1_clone -c "
    SELECT stream,count(*) AS batches,sum(indexed_record_count) AS records
    FROM pathfinder.sensor_batch_index_completion
    JOIN pathfinder.sensor_batch USING(batch_id)
    GROUP BY stream ORDER BY stream;"

Measure A commit deltas over exact elapsed intervals; measure B by distinct proof/retired original IDs and their record counts, not worker allocation or A completion. Correlate custody receipt, atomic commit, verified proof and retirement timestamps per original. Reconciliation requires exact original identity/digest and typed equality, not merely equal aggregate counts. Retain all pending custody across restart. Validate service readiness, mounts, source identity and record progression after a controlled reboot. Do not reset the live development clone for a benchmark; use a separately authorized isolated test database/runtime and resource budget. Never run reporting against this SoR.
