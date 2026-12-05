# V6 bounded original processing

A/B schedule independent original batches with their own adaptive pools. Projection windows are bounded at 4,096 records or 8 MiB source, but original identity and atomic commit are never split. B advances table-specific ordered cursors and checks trailing/empty tables. No global generation barrier or grouping that merges original identities.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
