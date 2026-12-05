# C1 local backend data path

A and B use local Unix-domain PostgreSQL sockets and read-only access to persistent READY originals. No application network transfer between A and B, no shared evidence projection, no tmpfs custody requirement. Receiver-to-SoR and proof return use persistent read-only nullfs. External transfer is mTLS.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
