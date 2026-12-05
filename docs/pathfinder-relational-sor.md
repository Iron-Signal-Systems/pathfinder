# Relational-only sensor SoR

Live development uses PostgreSQL 18.6, pathfinder_c1_clone. Effective schema 0008–0014 removes raw sensor JSONB payload columns, adds typed fields and children, retains exact identities/keys/FKs, supports one million records per original and uses a flat observation parent. Conntrack stays partitioned. Writer SELECT/INSERT, B SELECT-only. No derived/reporting work. Existing connection/correlation structures are not written by the native pipeline. Do not reapply migrations to the current database. Ordinary code replacement preserves evidence and custody.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
