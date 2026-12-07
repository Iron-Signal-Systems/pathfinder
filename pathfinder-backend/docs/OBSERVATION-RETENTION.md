# Sensor observation storage and retention

**Current isolated C220 development deployment (2026-12-07).** One PostgreSQL SoR; no separate archive or correlation database is required. This policy governs sensor evidence, not external intelligence-source preservation.

## Active policy

| Tier | Cumulative UTC observation age | Storage |
| --- | --- | --- |
| FAST | 0–2 days | pg_default / SSD |
| WARM | 2–7 days | pf_warm / SAS |
| COLD | 7–90 days | pf_cold / HDD |
| Expire | 90+ days | Bounded verified oldest-first reclamation |

Configuration is validated: positive increasing cutoff ages; explicit expiration enablement; observation time rather than delivery time. Complete closed UTC cohorts move/expire when their exclusive upper bound reaches the cutoff, so physical transition can lag exact age. No automatic deletion of unverified transport originals.

```mermaid
flowchart TD
  D[Verified typed SoR] --> F[FAST daily cohort]
  F --> W[WARM]
  W --> C[COLD]
  C --> X[Eligible verified expiry]
  D --> K[Relationship projection]
  K --> V[Coverage gate]
  V --> X
```

## Current maintenance configuration

The operator reported the running policy: interval 1m, pass_timeout 50s, ahead_days 2, batch_limit 10000, correlation_batches_per_pass 128, max_moves_per_pass 1 and max_expirations_per_pass 1. Example configuration deliberately keeps expiration actions disabled (0) for fresh deployment acceptance. This is not a change to running settings.

Maintenance provisions aligned daily parents and sparse V7 children using dependency-aware membership, coordinates locks and checks catalog identity. Heap/index/TOAST placement and related child partitions must stay consistent. Conntrack has separate time cohorts; identity/health use bounded expiration-only maintenance on existing storage. Relationship rollups have their own coordinated partitions. Expiration must account for retained evidence, correlation coverage and the committed admission floor. Unresolved locks, unexpected rows or missing catalog members are visible blockers, not permission to discard evidence. The empty conntrack DEFAULT partition is healthy only when proven empty; unexpected data must be reconciled.

## Custody and late arrivals

Receiver ACK proves durable receipt, not SQL acceptance. A commits typed evidence; B independently verifies the exact original and stored rows. Receiver reclaims only matching durable proof. A stable per-stream admission floor prevents reintroducing expired evidence. Mixed-age originals preserve exact retained ordinals and count, with B independently verifying the retained selection. Fully expired originals require distinct independently proven disposition; neither is silently treated as full A/B acceptance. Replay metadata is retained; no unapproved metadata horizon.

## Acceptance and recovery

Reported on December 7: automatic provisioning, movement and expiration enabled; maintenance recovered seven observation batches (175,390 records), then reported no additional correlation work or blockers. Actual age-eligible transitions and expiration, sustained throughput, lock contention, backup/snapshot retention and reboot recovery remain gates. Do not force expiration on live data to demonstrate a test. Keep the previous install procedure and recovery controls in [C220 upgrade](../dev/deploy/c220/RETENTION-UPGRADE.md). Schema and operational details are in [retention/correlation dictionary](../sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md).
