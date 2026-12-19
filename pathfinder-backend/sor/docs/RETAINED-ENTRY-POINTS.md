# Retained evidence service entry points

Scope: source-derived review of the retained stage and maintenance command boundaries. Baseline: `3916d5b3e6f802136d27523f417101e96a60a57f`. These commands are built by [the current retained package builder](../../dev/deploy/c220/build-retained-package.sh). This document is a first part of the ISS 2026.12 compliance work, not a full function or schema audit.

## Call and authority map

| Function / file | Caller | Calls / dependencies | Ownership and failure |
| --- | --- | --- | --- |
| [stage main](../go/cmd/sensor-retained-stage/main.go) | A/B/C/reclaim rc scripts or explicit operator invocation | rootconfig.Read, ParseRetainedStageConfig, RunRetainedStage | Parses flags; log callbacks; service cancellation; rejected startup exits 2; runtime error exits 1 |
| [rootconfig.Read](../go/internal/rootconfig/read.go) | Stage main and maintenance run | filepath, os.Open, descriptor Stat, io.LimitReader | Reads root-owned regular file, 1–16384 bytes; rejects changed symlink path, noncanonical path, group/world write; no writes |
| [ParseRetainedStageConfig](../go/sensorc1/relational_runtime_config.go) | stage main | JSON duplicate-key scan, typed decoder, worker/roster/bounds validation | Pure parse, explicit role/authorization, no DB access; rejects duplicate keys at all depths, unknown keys, trailing values, overlapping custody/proof roots |
| [RunRetainedStage](../go/sensorc1/relational_runtime.go) | stage main | retainedRuntimeConnection, requireNativeSlotSchema, liveRegister, runNativeSlotReclaim or runRelationalLive | Selects role; every stage requires native slots; opens role-specific connections and verifies identity; no proof inferred from progress |
| [relationalDispatch.process](../go/sensorc1/relational_dispatch.go) | relationalLiveWorker.process | dispatchReceipt, native A commit, lookupSlotLab, native B verification/publication, native C commit/publication | Exactly one stage owner; no shared-table route or mode selector; B/C require durable assignment |
| [A commit and reserveSlotLab](../go/sensorc1/relational_a_candidate.go) | native dispatcher (wired or wireless) | commitWithReservation or commitRelationalAWirelessWithReservation, fixed native allocation, typed COPY, completion | Same transaction owns registration, slot allocation, COPY and completion pin; replay additionally asserts exact native membership without allocating or copying |
| [B verifyInSlot](../go/sensorc1/relational_b_candidate.go) | native dispatcher | slotLabSchema, verifyFrom, independent binary comparison, publishStageB | Checked slot/generation before readback; shared lease before snapshot, exact membership and typed source comparison |
| [C commitAndPublishInSlot](../go/sensorc1/relational_c_publish.go) | native dispatcher | slotLabSchema, commitAndPublishFrom, commitFrom, publishCommitted | Checked slot/generation; maintenance and generation locks, C commit before publication, retain original custody if publication fails |
| retainedRuntimeConnection | RunRetainedStage connection factories | pgx.ParseConfig, ConnectConfig, checkRetainedRuntimeRole | Local Unix socket port 5432; exact clone and dedicated role, synchronous_commit on; B read-only; close on failed authority check |
| checkRetainedRuntimeRole | retainedRuntimeConnection | PostgreSQL session and catalog query | Reject superuser/role creation/DB creation/replication/bypass-RLS, disallowed database CONNECT, schema CREATE and cross-role membership; B-specific checks also occur in prepareRelationalBStage |
| [maintenance main/run](../go/cmd/sensor-retained-maintenance/main.go) | retained maintenance rc script | rootconfig.Read, ParseRetainedRuntime, OpenRetainedMaintenance, RunRetainedSchedule | Separate connection, cancellation and progress; failure exits 1 |
| [ParseRetainedRuntime](../go/retention/retained_runtime.go) | maintenance run | JSON top-level duplicate check, typed decoder, policy validation | No DB changes; requires explicit limits and role; nested retention policy handled by Parse |
| OpenRetainedMaintenance | maintenance run | pgx, checkRetainedMaintenanceRole, tablespace CREATE checks | Dedicated local connection; C retained schema ownership; refuses disallowed privilege on source/A/correlation; closes on refusal |
| [RunRetainedSchedule](../go/retention/retained_schedule.go) | maintenance run | advanceRetainedCreationFloor, retainedSchedulePass, retainedDemandPass | Rotates seven families; one bounded pass context at a time; deadlines/lock cancellation defer, other errors terminate |
| retainedSchedulePass | RunRetainedSchedule | retainedInventory, ProvisionRetainedDay, moveRetainedDayAt, expireRetainedDayAt, ReclaimRetainedDictionary | Governs cohort lifecycle; no move and expire in same pass; pending admission can block expiry; separate from A slot release |

The direct-table regression entry points are compiled exclusively from [relational_direct_fixture_test.go](../go/sensorc1/relational_direct_fixture_test.go). The shared transaction/readback bodies receive their source from a native wrapper or a test-only wrapper; the production dispatcher has no storage-mode field. A's fixed one-million-record native reservation bound is not a runtime configuration setting. Native A replay checks the committed receipt pin/count against the restricted reservation operation's read-only membership branch (native flag, receipt pin, count, bytes, and generation/release checkpoint). Released originals never return a COPY target. The A role still has no direct slot-ledger read or write privilege. Every stage requires the new four-argument reservation SQL contract at startup.

## Startup flow

```mermaid
flowchart TD
 S["retained stage rc / CLI"] --> F["main: parse explicit options"]
 F --> Q{"JSON config supplied?"}
 Q -->|yes| V["Reject conflicting flags; rootconfig.Read"]
 V --> P["ParseRetainedStageConfig"]
 Q -->|no| R["Require explicit sensor roster"]
 P --> R
 R --> X["RunRetainedStage"]
 X --> C["retainedRuntimeConnection: validate role and session"]
 C --> N["requireNativeSlotSchema"]
 N --> A{"Role"}
 A -->|A/B/C| D["runRelationalLive"]
 A -->|reclaim| E["Require native slots; register DB; runNativeSlotReclaim"]
 F -. invalid .-> H["Exit 2"]
 V -. invalid .-> H
 P -. invalid .-> H
 C -. refused .-> I
 N -. refused .-> I["Exit 1"]
 D -. runtime failure .-> I
 E -. runtime failure .-> I
```

Role checks occur for each opened worker connection; this diagram is a logical boundary view, not a literal ordering of all factory and dispatcher calls.

```mermaid
flowchart TD
 M["maintenance rc / CLI"] --> A["run: explicit authorization + rootconfig.Read"]
 A --> P["ParseRetainedRuntime"]
 P --> O["OpenRetainedMaintenance: local role + tablespace checks"]
 O --> S["RunRetainedSchedule: bounded family pass"]
 S --> F["Advance creation floor"]
 F --> I["Inventory; provision; move; expire; dictionary GC"]
 I --> D["Demand provisioning if enabled"]
 D --> R{"Canceled or error?"}
 R -->|normal or retryable| W["Poll interval; rotate family"]
 W --> S
 R -->|canceled| T["Return and close connection"]
 R -->|other error| X["Report error; exit 1"]
 A -. refused .-> X
 P -. refused .-> X
 O -. refused .-> X
```

## Configuration and in-memory structures

| Field / structure | Type / units | Purpose and boundary |
| --- | --- | --- |
| stage side / role | strings | a/b/c/reclaim mapped to dedicated pf_retained roles; role and expected side must agree |
| ready_dir, state_dir, b_proof_dir, c_completion_dir | absolute canonical paths | Separate nonoverlapping roots; actual filesystem authority checked by runtime/deployment |
| socket | local absolute socket directory | No TCP fallback; role and DB session checked after connection |
| contract_sha256 | digest string | Pinned retained SQL contract identity; not a password |
| sensors | list of key/UUID pairs | Explicit registered sensor roster; parser checks roster and runtime registers identity |
| min_workers / max_workers | integer workers | Validated by liveWorkerBounds; bounded adaptive pool |
| poll / reclaim_timeout | Go duration string | Poll 1s–1m; reclaim timeout >0–5m |
| projection_records / projection_bytes / wireless_records | integer count / bytes / count | Positive bounded projection windows; caps in liveProjectionRecords, liveProjectionSourceBytes and wirelesssor.MaxRecords |
| reclaim_limit | integer originals | 1–10000 examined per pass |
| slot_mode | boolean | Required true for all four stage JSON files; installation assertion only, never a storage-mode selector |
| maintenance retention | typed Policy JSON | Configurable cutoff and separately enabled expiration |
| fast/warm/cold_tablespace | PostgreSQL identifiers | Distinct configured storage placement; CREATE privilege required |
| ahead_days | integer days | 0–14 future provisioning horizon |
| max_provisions_per_pass | integer cohorts | 1–14 |
| max_moves_per_pass / max_expirations_per_pass | integer cohorts | 0–16 each |
| dictionary_keys_per_pass | integer keys | 0–10000 |
| demand_candidates_per_pass / demand_provisions_per_pass | integer candidates / cohorts | 0–10000 / 0–14; both zero or both positive |
| pass_timeout / poll | Go duration string | >0–5m / 1s–1m |
| retainedRuntimeRoles | map[relationalStageRole]string | Static role allowlist, process lifetime; read only after initialization; not an authorization proof by itself |
| duplicate-key seen maps | map[string]bool | Temporary per parsed object; key identity is exact string; reject duplicates; config size limits memory; discarded on return |
| RuntimeParams | map[string]string | Owned by connection configuration; exact PostgreSQL session settings, no fallback |
| Spaces | map[string]Tier | Tablespace name to tier; validated before schedule; maintained as configuration, not a hash of evidence |
| retainedInventory byDay / present | map[time.Time]retainedInventoryDay / map[time.Time]bool | One bounded inventory/pass; day identity UTC; reject partial/mixed cohort; catalog leaf scan capped at 16384 |

No evidence hash is computed by either command entry point. See the retained contract and custody proof documentation for actual digest computation; do not confuse map lookup with cryptographic verification.

## Security review notes

- The startup authorization string is an explicit safety interlock, not authentication. PostgreSQL peer-role restrictions and live privilege checks are separate controls.
- File ownership and mode checks do not prove that every parent directory is trusted or eliminate a pathname race. Deployment must ensure protected ancestors. Evaluate atomic no-follow/openat handling in a separate security change; this readability pass does not change behavior.
- Signal cancellation is not a commit receipt. In-flight transaction outcomes and replay must be handled by the underlying runtime.
- Current command sources retain a direct flag path as well as a JSON path. Its actual test and operational callers must be audited before removal.
- Both commands use the same bounded configuration reader. Its tests check unsafe paths, ownership, permissions and size boundaries. Root execution is needed for successful-read cases.
- The maintenance example enables expiration; the accepted lab configuration does not. This document does not authorize activation or a change in retention policy.

## Verification

Applicable gates: retained PostgreSQL role refusal, native continuous worker, cohort, demand and creation-floor tests, FreeBSD amd64 build and exact retained package checks in [relational CI](../../../.github/workflows/pathfinder-relational-correlation.yml). [Backend CI](../../../.github/workflows/pathfinder-backend.yml) validates source builds and links. Native acceptance remains distinct. The shared reader consolidates identical checks without changing startup authority; further function, lineage and schema audits remain required.
