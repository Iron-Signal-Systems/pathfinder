# Pathfinder evidence backend acceptance

## Locked development baseline, December 13–14 2026

Deployed A/B/C/reclaim source [2660a6a34a894a7a453d3d3b3a3f6ae2e7037f7e](https://github.com/Iron-Signal-Systems/pathfinder/commit/2660a6a34a894a7a453d3d3b3a3f6ae2e7037f7e), CI [49165125570](https://github.com/Iron-Signal-Systems/pathfinder/actions/runs/49165125570) passed. Verified deployed SHA256SUMS digest de1019f2dd539ae006fdb4f0227bd6db1fb9b90dd8afdf9d4d0fa2c972d3e255. Receiver and maintenance remained on prior installed versions. C220 M3 dual E5-2680 v1, 32 logical CPUs, 128 GB, FreeBSD 15.1, PostgreSQL 18; pathfinder_c1_clone OID 203838; 16 enabled slots; A/B/C 1–16, reclaim 1–4. Pre-release development integration only.

| Final catch-up measurement (EST) | Result |
| --- | ---: |
| Dec 13 18:05:57–18:30:00 | 1,443 s |
| Receiver registrations by preserved_at | 16,189,173 |
| A committed | 50,843,072 |
| C committed | 60,446,299 |
| Reclaimed | 60,637,712 |
| Workflow average | 42,022/s |
| Best aligned 5m 18:20–18:25 | 54,142/s |
| Best aligned 10m 18:15–18:25 | 49,929/s |
| Best aligned 15m 18:15–18:30 | 44,797/s |
| Peak 15s reclamation burst | 368,273/s |
| 15s intervals >=50k | 31/120 (465s cumulative, not consecutive) |
| Host CPU peak sampled 18:00–18:30 | 79.2% |
| Host CPU average sampled | 42.81% |
| Samples above 85% | 0/120 |

Counts are stage completions in a window with pre-existing in-flight work and live intake; not same cohort or exact backlog size. Sharp drop in completions after 18:25 supports backlog clearance before 18:30. Reclamation measures completed A/B/C workflow, not final receiver filesystem deletion. B independent historical time unavailable. CPU derived from saved host counter deltas, slightly offset from ledger windows; not instantaneous peak. Full-run sustained 50k remains open; bulk releases are not sustained speed.

## Correctness

Dec 14 04:23: 186,272,555 source records, 2,229 batches; nine ledger checks zero failures, all 16 slots free and PASS, no expired days, 20 sampled fact hashes and time bounds PASS. 04:29 physical audit: observations 20,881,817 summarized occurrences + 162,946,393 individual = 183,828,210 represented by 164,276,325 primary rows; Wi-Fi 6,443 represented by 1,711 rows; conntrack 2,443,782, identity 2,173, health 3,162 individual. Both Bluetooth streams zero (not exercised). All seven stream counts match completion ledger; 19,556,617 primary rows saved; query 78.73s. Counts exclude child/fact tables. 04:49 receiver/A/C 186,902,105 each; reclaimed 186,897,655; one batch 4,450 pending. Aggregate counts and sampled hashes do not independently validate every original field or intermediate timestamp. Historical lab copies remain outside active epoch.

## Remaining gates

Independent B timing and lag <=60s (preferred 30), final receiver payload retirement audit, original field comparison, Bluetooth real-data coverage, full-run sustained 50k (100k stretch), native populated tier movement/expiry, controlled reboot, extended stability, CRL lifecycle, clean-host installation and release. Dedicated Pathfinder telemetry is separate planned work, not delivered: current host and FI collectors lack Pathfinder stage and PostgreSQL stats.

## Read-only operations

    jexec pathfinder-receiver service pathfinder_retained_receiver status
    for s in a b c reclaim maintenance; do jexec pathfinder-sor service pathfinder_retained_$s status; done
    jexec -U postgres pathfinder-sor psql -X -h /tmp -d pathfinder_c1_clone -c 'SELECT count(*),sum(source_records) FROM pathfinder_c_retained.batch_completion;'

Audit in REPEATABLE READ READ ONLY; compare C ledger with physical sum(occurrence_count), wireless sum(source_records), individual primary counts; verify source=summarized+individual+expired and A/C proof/count, slot generation and authorization. Do not count child rows as originals. Use exact elapsed completion windows; distinguish custody wait from execution latency. See [active dictionary](../sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md).
