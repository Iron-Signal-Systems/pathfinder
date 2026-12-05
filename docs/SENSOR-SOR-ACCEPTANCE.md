# V6 backend acceptance

Acceptance requires authenticated admission, durable READY, exact replay, atomic relational A completion, independent exhaustive B proof and proof-driven retirement. Fail closed on missing, changed, extra or conflicting evidence. Preserve keys, FK constraints and source semantics.

CI 162 and 163 passed all jobs including million-record integration and mixed-family B cursor reuse. Actual C220: 60 batches/6,701,557 records reconciled; B reached nine workers with 44.6% peak sampled CPU, zero deferred at recovery completion; retirement reduced custody to 340 KiB before new arrivals. A measured 68,539 observations/s over 60s and 91,676 over 25s. These are commit deltas, not sustained simultaneous end-to-end rates.

Outstanding: sustained receiver-to-B 50k/s target (100k stretch), B lag <=60s preferred <=30s, overnight stability and controlled reboot. Sensor acceptance is separately scoped. Not a production release.

[Current V6 backend architecture and acceptance](PATHFINDER-V6-LIVE-BASELINE.md) · [C220 deployment and reboot runbook](../deploy/sensor-v6-c220/INSTALL.md) · [Effective SoR data dictionary](DB-DATA-DICTIONARY.md).
