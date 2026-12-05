# Sustained backend acceptance

Run a controlled sustained mixed-stream backlog in a separately authorized environment. Measure receiver admitted, A committed and B verified records/s, queue depths, B lag, CPU, memory, PostgreSQL WAL and disk throughput. Account for atomic commits and compare exact counts/digests. Target 50k/s receiver-to-B, stretch 100k/s; final B lag <=60s preferred <=30s. Live 91,676/s A over 25s is not proof of sustained end-to-end capacity. Isolate other services from destructive benchmark operations.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
