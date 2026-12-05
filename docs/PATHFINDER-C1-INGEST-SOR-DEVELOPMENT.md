# C1 V6 live SoR pipeline

Receiver, A and B are independent. A/B use separate private checkpoints and adaptive persistent SQL pools (1–16 each), consume immutable READY via read-only nullfs and never share projected evidence. A commits one original transaction with bounded binary COPY. B reads source and ordered exact SQL values in one read-only snapshot, publishes verified proof and permits retirement. No reporting or correlation in SoR.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
