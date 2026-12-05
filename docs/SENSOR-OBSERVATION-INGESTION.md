# Sensor observation ingestion — V6 backend

The sensor reports what it observed. The backend preserves those source facts without classification, inference, new enrichment, correlation or reporting. Receiver checks authenticated sensor identity and current CRL, envelope, count, bytes, digest and record contract, durably publishes READY and returns an authenticated receipt. That receipt is not verified SoR acceptance.

A and B consume the same immutable READY independently through read-only mounts. A writes typed source evidence and completion atomically via bounded binary COPY. B independently checks source and all committed SQL rows in a read-only repeatable-read snapshot. Missing completion is deferred; mismatch fails. Proof-driven retirement retains replay identity.

Live streams: observations V6, conntrack V1, identity V1, health V2. The schema also permits historical V5. Maximum managed original 1,000,000 records and 1 GiB raw; bulk wire container 4 GiB. Each original remains one identity.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
