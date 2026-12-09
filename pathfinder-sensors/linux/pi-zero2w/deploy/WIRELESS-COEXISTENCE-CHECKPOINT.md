# Concurrent native wireless acceptance — 2026-12-08

Diagnostic source: c57d96b9089e543026644e56a3a8d20a7aeecec1.
Target: Pi Zero 2 W, Linux arm64. Existing V7 services were not replaced.

## Acquisition results

- Bluetooth 600-second diagnostic exited 0: 4,496 management datagrams,
  120 unrelated, 4,376 delivered (4,360 LE, 16 BR/EDR), zero malformed,
  truncated or unknown transport. Counts are events, not unique devices.
- Wi-Fi exited 0: 8 successful passive scan/cache cycles, 51 aggregate
  BSS entries, all with signal, kernel timestamp, IE and age, zero
  malformed IEs. Each dump completed; interface-only attribution.
- Sensor and sender PIDs and start ticks unchanged; both active.
- Available memory 259460 -> 249776 KiB; swap free 394852 -> 395760 KiB.
- eth0 rx packets +9559, rx dropped +1788, no new rx/tx errors.
- wlan0 rx packets +1406, rx dropped unchanged, tx dropped +6.
- Interim diagnostic RSS: Bluetooth 4808 KiB, Wi-Fi 3692 KiB.
  CPU lifetime averages 0.3% and 0.0%, not peak measurements.

Native acquisition PASS. Functional coexistence PASS with supplemental
operator telemetry at 12:03 UTC: Wi-Fi associated, Bluetooth powered but
not discovering, discoverable or pairable; both V7 services active.
From 11:44 to 12:03 UTC settled observations increased 24,850 to
2,377,633 (500 batches); health increased 17 to 2,493 (448 batches).
No pending batches, delivery/handoff/container transfer failures.
Queue depth 0, capacity 4096, high-water 72, no blocked sends.
The association endpoint check does not prove uninterrupted association.
Investigate Ethernet drop delta against a comparable baseline; no claim
of lossless capture. The original script stopped before its final
association check; the supplemental output establishes subsequent state.

The new wireless wire schemas are candidate-only. No transport, durable
publication, receiver or relational admission was authorized by this test.
