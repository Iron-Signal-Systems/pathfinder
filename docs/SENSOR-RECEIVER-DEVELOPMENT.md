# V6 receiver

FreeBSD receiver runs in pathfinder-receiver at 172.20.10.11:9443 with mTLS and a current direct issuer CRL. Adaptive 1–8 admission workers; bounded streaming validation, immutable READY, exact replay receipts and proof-driven retirement. Saturation returns retryable backpressure; sender retains unacknowledged custody. Receiver owns /var/db/pathfinder-v6-ready and reads B proof through /mnt/pathfinder-v6-verified, a persistent read-only nullfs mount. Keep root-controlled identity/trust configuration and private persistent CRL state. No database or analytics responsibilities.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
