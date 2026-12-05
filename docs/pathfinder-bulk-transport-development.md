# V6 backend bulk transport

Authenticated bulk framing preserves original identity, encoded and raw digests, raw length and count. Receiver uses bounded streaming decompression/validation and publishes original bytes only after proof. Maximum wire 4 GiB; original raw 1 GiB and 1,000,000 records. Retryable backpressure preserves sender custody. Exact receipt confirms durable READY, not B verification. Reject conflicting replay and corrupt/truncated payload.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
