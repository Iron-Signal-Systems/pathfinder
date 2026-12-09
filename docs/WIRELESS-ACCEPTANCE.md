# Wireless acceptance gates

Initial native Pi acceptance evidence is in [the integration record](WIRELESS-INTEGRATION-20261209.md). The matched lab deployment passed installation, five-stream delivery, relational ingestion, an aggregate independent B recovery cycle, boot configuration and normal reboot recovery through receiver settlement. Post-reboot SoR verification, stress, outage, per-batch retirement audit and full retention/correlation acceptance remain separate. No production release. The following design gates and historical candidate checkpoints are not current deployment status.

| Gate | Required proof |
| --- | --- |
| Exact-value grouping | Same complete tuple merges; case-sensitive/byte-distinct names, NULL vs empty, address namespace, ordered children and capture scope never collapse |
| Time | UTC half-open bucket and midnight boundaries, late/reordered reports, ns precision; no inferred continuity |
| Count | Report counts and integer measurement extrema/sums conserved across flushes, restart and bounded cache pressure; no hidden drops |
| Identity | Address rotations, anonymous reports and platform identifiers never manufacture a device identity |
| Protocol | Valid, unsupported, malformed and truncated fixtures per supported record kind; no unapproved payload fields |
| Wire | Unknown/duplicate field rejection, strict limits, canonical encoding, per-stream version gating |
| A | Atomic original transaction; bulk exact dictionary resolution, concurrent identical tuple handling and rollback on conflict |
| B | Independent source traversal and exact readback; reject wrong tuple, missing/extra child, order/count/measurement tamper |
| Correlation | Independent oracle; exact counts across repeats, multiple sensors, multiple windows, duplicate claim within report, zero relationships, retry and concurrent replay |
| Retention | Mixed/expired proof, aligned daily cohorts, movement including dependent storage, correlation coverage, dictionary FK-safe reclaim, no resurrection |
| Fairness | Ethernet, identity, conntrack, health unaffected by wireless backlog; adaptive worker and storage bounds |
| Native | Per-OS API/driver capability, active/passive distinction, channel coverage and drop telemetry; restart and outage acceptance |
| Documentation | Generated wire-to-COPY map, SQL dictionary, laptop-readable diagrams, source-pinned package, all CI gates |

## Initial deterministic fixture expectations

1. One exact Wi-Fi beacon tuple, 3000 reports in a 300-second bucket: one source summary; B verifies count 3000; hourly BSSID/SSID incidence 3000. Min/max timestamps are not continuity.
2. Same tuple flushed as 1000 and 2000 reports: two distinct original records, one hourly relationship key, count 3000. Replaying either original changes nothing.
3. Same BSSID and differently cased SSID bytes: two relationship keys. Empty SSID is not missing SSID.
4. Same Bluetooth address bytes in public and random namespaces: distinct keys. A platform UUID cannot equal hardware address. Anonymous report has no address relationship.
5. One BLE report with repeated identical UUID claim: source child multiplicity two; relationship incidence one. If summary count 200 then incidence 200.
6. Same fact observed by two sensors: two scoped keys; no claim of two devices or one device.
7. Two source reports at 05:00 and 05:04: exact extrema and count two. A query for 05:02 alone cannot establish presence or absence from that summary.
8. Summary touching midnight splits at boundary; no proportional retention selection.
9. Different RSSI samples with same facts: exact summary count, min/max/sum; missing measurements excluded from measurement count. No invented value for missing RSSI.
10. B finds altered source count, unknown dictionary child or swapped child ordinal: no verification proof and no reclamation.
11. A or correlation aborts after staging: no partial rows, coverage or increment; successful retry applies once.
12. Old source original outside committed floor: independently proven expired disposition; no resurrection or normal acceptance.

Implementation must turn these into executable Go and PostgreSQL tests with independently authored expected values. No gate is marked passed merely because the design exists.

## Historical consolidated candidate lifecycle gate

The disposable PostgreSQL whole-original test extends the A/B fixture through the isolated receiver's real immutable proof and tombstone publication, retired replay, bounded maintenance correlation, four-member day expiration, exact floor advancement and dictionary cleanup. The existing sensor-retention command accepts an explicit -wireless-candidate profile on a permanently marked isolated root; this is not the deployed mixed-stream scheduler. The branch is not approved for native installation. Required remaining gates: least-privilege A/B and receiver deployment roles; mixed-stream live admission and dispatch; historical/late source disposition; native M2, Windows, FreeBSD and Linux radio adapters with actual hardware capture and loss telemetry; sustained mixed-stream target and physical populated-cohort movement/reboot acceptance. No fabricated RF reports, inferred identities or simulated benchmark may substitute for these gates.

## Historical shared runtime integration checkpoints

Explicit development-wireless flags now connect the existing receiver bulk admission slots and A/B adaptive worker dispatch to the typed wireless path. Defaults remain unchanged. The staged runtime-admission SQL requires the existing validated V7 constraint, explicit authorization and distinct non-owner roles. A pins immutable dictionary keys via a narrow security-definer helper instead of UPDATE grants. B uses the existing read-only preflight. Shared proof publication retains the exact receipt format. Late wireless originals remain held; mixed/expired disposition, shared maintenance budget coordination, role-native acceptance and rollback packaging remain blockers. No flag or SQL activation has been applied to the running backend.

The existing maintenance command also accepts development-wireless for shared-mode dispatch. Wired/wireless budgets divide the configured correlation/movement/expiration maximum, alternating odd slots across passes. The isolated wireless-only flag remains separate. CI now applies the actual role/admission migration before the whole-original fixture and exercises A and B under dedicated roles. Shared-mode integration does not yet provide a native deployment or rollback package, mixed/expired dispositions or sustained native throughput. Existing live defaults unchanged.

Late disposition now uses the existing mixed/expired retirement proof formats. Independent canonical wireless traversal selects whole source summaries using the exact UTC-day floor; A retains original ordinals and B verifies sparse contiguous runs plus final total. Correlation uses retained row membership without renumbering, and retirement still requires the independently published proof. Timestamp metadata rounding is handled conservatively at day boundaries. Requires dedicated role and end-to-end late fixtures before activation.
