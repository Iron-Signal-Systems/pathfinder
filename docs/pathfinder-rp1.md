# RP1 — Pathfinder Reference Point 1

Designated 2026-12-04 by the project owner. Formerly benchmark 20. This is a fixed development reference point, not production or canonical acceptance. Future tests compare against RP1; they do not overwrite it.

## Exact reference configuration

- Tested commit: 566e3cc7ac2b47ad580c895111bd45915e5fc337 (not the subsequent sensor sender implementation).
- C220 FreeBSD 15.1 development host; dual Xeon E5-2680 v1, 32 logical CPUs, 128 GiB RAM. Preserve the co-resident FI workloads.
- Full source archive: /work/pathfinder/udm-pro-20261203-full/sealed
- Source roster commit: 456151910749a661533f7a6fb60476266ab95f18
- Roster SHA-256: 7b1185ba1df1c1f01dd6f7863b0696b3646e7559c63990de8b7089ae90ae941d
- Frozen roster: 77 files, 16,706 original batches, 41,651,490 source records.
- Receiver adaptive 1–8; unified A adaptive 1–16 (85% growth threshold); independent relational B adaptive 1–16 (75% growth threshold). No separate A preparation or projection handoff pool. Bulk group limit 250,000 records. Receiver READY read-only view, no archive mounted in SoR; writer decompression=0.
- PostgreSQL durability: fsync, synchronous_commit, full_page_writes on; shared_buffers 4 GiB, wal_buffers 64 MiB, max_wal_size 32 GiB, maintenance_work_mem 256 MiB. Preserve existing isolation, custody and transaction boundaries.
- Completed development clone: pathfinder_c1_clone, OID 39001 at preparation; not yet renamed or fenced as RP1. Do not drop or overwrite without explicit authorization. Preserve database identity, source archive, custody and logs when preparing a subsequent test.
- Run log directory: /var/tmp/pathfinder-c1-local-concurrent.KSSrRKCM
- Receiver custody retained: /fast/jails/roots/pathfinder-ingest/var/db/pathfinder-c1-ready-566e3cc7ac2b

## Recorded results (operator transcript)

| Metric | RP1 |
|---|---:|
| Receiver-to-B wall seconds | 702 |
| Receiver-to-B source records/sec | 59,332.61 |
| Receiver elapsed seconds | 538.560103 |
| Writer elapsed seconds | 700.400694 |
| Writer new records/sec | 59,468.09 |
| Independent B elapsed seconds | 700.678499 |
| Final observed B lag seconds (poll resolution) | 0 |
| Writer peak workers / retired | 16 / 0 |
| B peak workers / retired | 11 / 0 |
| Writer user CPU seconds | 3212.792183 |
| Writer system CPU seconds | 130.050088 |
| Records per writer process CPU-second | 12,459.90 |
| Writer peak RSS KiB | 502,284 |
| B peak RSS KiB | 38,788 |
| Preparation summed worker seconds | 2782.397944 |
| Observation COPY summed worker seconds | 7412.973064 |
| Observation rows per COPY worker-second | 5427.48 |
| Total COPY calls | 17,169 |
| Peak source credits bytes | 121,904,762 |
| Peak projected estimate credits bytes | 228,358,076 |
| Peak record credits | 80,000 |
| New / replayed records | 41,651,490 / 0 |
| Total relational evidence rows | 42,041,469 |

Family reconciliation: observations 40,233,792; conntrack 1,417,698; identity 0; identity endpoints 0; DNS questions 134,538; DNS records 255,441; health 0. No assertion of identity/health acceptance from this archive.

Operator observed approximately 72–75% host CPU during much of concurrent processing, approximately 63% after receiver completion; these are representative observations, not whole-run averages. Process CPU and RSS are self-only, not PostgreSQL or aggregate host. COPY and preparation durations are summed worker time, not elapsed wall time. Final database footprint and live sensor production rate not measured here.

Receiver READY, writer initial target, verifier lag target and concurrent relational acceptance PASS. canonical_accepted=false, exact_field_audit=false. Independent B wrote zero rows. A zero observed lag is bounded by polling and SQL query overhead, not proof of zero instantaneous lag.

## Future development rules

50,000 source records/sec sustained is the required development capacity; 100,000 is a backlog recovery stretch goal. Efficiency over raw power. Compare equivalent evidence coverage, CPU-seconds per record, RSS, storage, WAL, capture loss, latency and outage recovery alongside throughput. Preserve RP1 worker limits for the initial controlled V6 comparison. Measure actual sensor demand separately. Do not change the source evidence semantics to improve benchmark numbers.

Sensor V6 protocol-specific record redesign and independent sender are subsequent development; backend V6 validation, projection, storage and independent verification follow the completed sensor contract. RP1 is the V5 comparison point, not a claim of V6 or sender acceptance.
