# Backend replay and import boundary

Live development consumes original authenticated READY batches, not an archive mounted into SoR. Replay uses original sensor/stream/batch identity, digest and count; conflict fails closed. A does not rewrite completed originals. B independently validates committed evidence. Archive imports and benchmark replays require a separate isolated database, authorization and independent validation. Never mix finite benchmark writers with the live clone or reset canonical data.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
