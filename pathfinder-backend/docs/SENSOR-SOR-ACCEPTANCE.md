# Pathfinder evidence backend acceptance

The V7 integration branch has been exercised on C220 in the isolated PostgreSQL 18 development clone; it is not yet merged into main. Acceptance does not authorize a production release or certify the sensor implementation.

| Gate | Current status |
|---|---|
| Current relational schema | Operational: daily observation/conntrack cohorts, 34 sparse V7 control relations, typed evidence and 1M original record limit |
| Million-record original | Pass: exact atomic commit, independent verification and replay |
| Mixed-stream connection reuse | Pass |
| Live ingestion and independent verification | Pass for observed development workload |
| Exact custody retirement and replay | Pass for observed development workload |
| Persistent startup configuration | Configured; actual controlled reboot remains open |
| Sustained receiver-to-B throughput | Open: at least 50k records/s; 100k stretch |
| Final B lag | Open: at most 60 seconds, preferred 30 seconds |
| Extended stability and CRL lifecycle | Open |
| Clean-host installation and production release | Open |
| Both V7 sensors | Native delivery observed; source-pinned and boot acceptance tracked separately |
| Scheduled correlation | Operational; observed maintenance recovery and coverage |
| Automatic tier movement / expiry | Enabled; real age-eligible transitions remain open |
| Mixed-age / expired admission | Explicit disposition, not full relational acceptance |

Measure current acceptance against the exact deployed executable identities and approved configuration. Record run evidence with the test artifacts, not as a running narrative of superseded development iterations. Short A-only commit bursts are not proof of sustained end-to-end capacity.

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

Measure A commit deltas over exact elapsed intervals; measure B by distinct proof/retired original IDs and their record counts, not worker allocation or A completion. Correlate custody receipt, atomic commit, verified proof and retirement timestamps per original. Reconciliation requires exact original identity/digest and typed equality, not merely equal aggregate counts. Retain all pending custody across restart. Validate service readiness, mounts, source identity and record progression after a controlled reboot. Do not reset the live development clone for a benchmark; use a separately authorized isolated test database/runtime and resource budget. Use restricted operator diagnostics and governed projections; do not grant broad reporting access to ingest tables.
