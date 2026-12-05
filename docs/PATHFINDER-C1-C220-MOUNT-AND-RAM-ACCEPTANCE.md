# C220 V6 storage and mount contract

Persistent ZFS hosts PostgreSQL data/WAL and receiver READY. SoR mounts READY read-only; receiver mounts B proofs read-only. Both mounts are configured in jail fstab files. A/B have private persistent state. Do not rely on tmpfs for durable originals, receipts or verification. Memory is bounded by streaming admission, projection windows and worker limits. Actual reboot recovery is untested.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
