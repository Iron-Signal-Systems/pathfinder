# Pathfinder V6 and independent sensor sender — development contract

Baseline: [RP1 (Reference Point 1)](pathfinder-rp1.md), formerly benchmark 20, 566e3cc7ac2b47ad580c895111bd45915e5fc337. Preserve the 16-worker A ceiling, 85% A growth threshold, receiver 1–8 and B 1–16. 50k sustained receiver-to-B is the minimum development performance objective; 100k is a backlog recovery stretch objective. Do not mutate accepted SoR or deploy this work before explicit gates.

## Two independent changes

V6 is a protocol-specific lossless JSON design: common evidence facts plus applicable L2/L3/L4 and protocol extensions. Use empty strings for absent text, with explicit evidence status wherever unknown, not applicable and not decoded differ. Preserve zero values, exact timestamps, original capture context, multiplicity, DNS/TLS transport evidence, provenance and all current V5 semantic evidence. Do not remove fields only because current relational projection does not expose them. V5 remains supported. Define and test equivalence before enabling V6 at the receiver. Do not use the live sensor as the first experiment.

The sender is a separate process per physical sensor, independent of all four producers (observations, conntrack, identity, health). Reuse FI principles, not Windows code. The existing Pathfinder mTLS /v1/sensor/batches receiver accepts NDJSON identity/gzip, independently bounded at 8 MiB and 25,000 records, and returns durable custody receipts. It does not represent SQL completion. Keep that distinction. Initial sender transport supports existing approved schemas only (V5 observations, V1 conntrack/identity, V2 health). No V6 transport admission until the backend contract changes.

## Local custody and delivery

- Producer-owned immutable releases; rollover by elapsed time or size, independent per stream. Proposed initial interval five minutes, subject to actual sensor production and device capacity. Keep wire batches bounded by existing receiver limits; a rollover may contain many batches.
- Separate active working space and a single compressed delivery pool per sensor. Follow FI's three-window working-budget principle as a sizing starting point, not a hardcoded storage assumption. Configure actual byte bounds, disk reserve, rollover interval, delivery workers, retry backoff and transfer timeout. Start with conservative delivery concurrency; do not burden routing/firewall operations.
- One stable identity per original batch; preserve identity, exact membership, raw digest/count/bytes and encoded digest/bytes. Encode once, retry the exact staged artifact. Bound both encoded and decoded sizes. Persist staging and directory entries before transferring ownership. Verify staged content before reclaiming producer originals. Recover partial staging without duplicate ownership or deletion.
- Existing ring retention may evict oldest unacknowledged segments. Never enable reliable delivery on that eviction path. Replace with explicit ownership handoff and ACK-aware reclaim; prevent deletion while a producer or sender owns evidence. A full spool must report capacity pressure and any actual capture loss with explicit interval/sequence coverage, not imply infinite lossless capture.
- Explicit private CA, configured server identity, client certificate, TLS 1.3, no redirect/proxy fallback. Existing receiver maps certificate URI SAN to the registered sensor. Certificate provisioning/revocation, authorization policy and any additional signed-manifest requirements need their own acceptance gate; do not claim the initial mTLS transport is a signed FI generation.
- Only a matching durable new or duplicate receipt authorizes persisted delivery settlement; reject conflicts, mismatches, malformed/trailing/oversize responses and unexpected indexed status. No success on network failure. Persist the receipt and verify exact membership before reclaiming compressed backlog. Receiver custody is not SQL or independent B verification.
- Bound diagnostic storage, retain per-stream backlog age/bytes/counts, capture loss, rollover, retries, successful delivery, conflicts, disk pressure and recovery status. Use per-stream independent work; one blocked stream must not block peers.

## Acceptance sequence

1. Initial sensor-side sealed-byte and receipt-verifying transport tests (no live delivery).
2. Crash-consistent spool and claim state, byte accounting, time/size rollover, recovery, and retention interlock. Test disk-full, connection loss after receiver custody, receipt persistence failure and corrupt artifacts.
3. Real mTLS integration with the existing receiver, then receiver READY/C1 integration with exact roster and independent B; no weakening of trust, durability or identity.
4. V6 field contract, codec and round-trip tests; representative packet fixtures and archived A/B comparison. Preserve all four stream contracts.
5. Isolated sensor resource and coverage tests; measure live demand, CPU, drops, bytes per record, compressed staging, end-to-end capacity and outage recovery before operational deployment.

The first sender package provides bounded encoding, staged artifact proof and exact receipt matching on the existing authenticated endpoint. It is not a running sender, scheduler, durable queue, retention change, certificate installer or deployment. No V5/V6 capture or backend schema behavior changes in this slice.

## Sensor branch implementation status (2026-12-04)

Development branch: dev/sensor-v6-sender-20261204; RP1 exact backend remains pinned to 566e3cc7ac2b47ad580c895111bd45915e5fc337. No new backend source or schema changes in this branch.

- observationv6 prototype: independent protocol blocks (TCP, UDP, ICMP, ARP, other IP/L2) with additive DNS/TLS evidence, nanosecond timestamps, absent default blocks, empty text with fixed reversible sentinel masks, residual transport facts for atypical observations. Typed V5 round-trip oracle; no live activation. Existing DNS derived fields, protocol names, nested DNS/name strings and per-record identity intentionally retained for now. Benchmark representative TCP fixture 1514 -> 738 bytes uncompressed; this is not an archive or CPU measurement. Reflection and V5 intermediate allocations are prototype-only, not the target hot path.
- sender Pool prototype: private exclusive process lock, bounded staged encoded artifacts, exact descriptor/digest checks, fsync before publication, no-overwrite identity, persistent ACK before unlink, restart reconciliation and receipt retention. Logical byte accounting reserves ACK space per pending batch. This is not yet a physical disk-free-space limit, producer ownership handoff, scheduler or deployable daemon. Receipt compaction, capacity/watermark policy, config and retention interlock remain mandatory. No producer data is deleted by this package.
- CI: existing interface-discovery tests require native Linux VLAN read permissions. Run those tests under sudo in the isolated runner; do not suppress discovery errors or alter live runtime permissions. Other packages run unprivileged.
