# C220 V6 deployment handoff

Use the exact accepted CI package, verify source and manifest/archive SHA256, stop affected services, replace development binaries in configured paths and verify installed hashes. A/B share an executable and both stop during replacement. Preserve custody/state on ordinary upgrades. Confirm PostgreSQL precedes A/B, services boot-enabled, persistent read-only mounts, logs, reconciliation and retirement.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
