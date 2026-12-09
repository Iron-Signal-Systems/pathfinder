# Pathfinder OPTIC

Independent pre-release Operational Threat Intelligence Engine on `dev/optic-engine-20261205`. C220 operational testing; not production accepted. Current scope is provider intelligence only. The historical implementation notes below are not instructions to deploy retired observation or correlation components.

The threat-only package excludes the observation publisher binary, service, grants, example and mount helpers. Existing publisher artifacts on deployed hosts are not automatically removed. Maintenance has its own optional `maintenance.interval_seconds` and `maintenance.batch_records` settings; existing foundation files without the block retain their old effective cadence and bounded batch size. Revision 28 disables new correlation work and revokes runtime access to the experimental projection subsystem. It preserves legacy tables and pins existing matched intelligence; the old foundation fields remain accepted only in version 1 for upgrade compatibility. New deployments use version 2 and reject retired configuration fields. Revision 29 prevents an empty provider snapshot from withdrawing prior listings. See [C220 acceptance](docs/THREAT-ONLY-ACCEPTANCE.md). No Pathfinder intelligence interface is included.

- [Architecture and current implementation](docs/OPTIC-ARCHITECTURE.md)
- [Foundation configuration](docs/examples/optic-foundation.json)
- Go packages: `go/internal/`.
- Migrations and rollback-only fixtures: `go/internal/migrations/`.

## Independent validation

From `pathfinder-backend/optic/go`, with Go 1.27.4 and native `zstd`:

```sh
GOWORK=off go test -race -count=1 ./...
GOWORK=off go vet ./...
GOWORK=off CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 go build ./...
```

The independent branch workflow tests migrations 0001–0012 in disposable PostgreSQL 18. Run the revision 2 constraint fixture before migration 0003 and the revision 5 journal fixture after migration 0005; run the recovery fixture after migration 0006. No C220 or SoR access. Host sampler, acquisition runtime and operator CLI are packaged by the FreeBSD build script. Service identity/lock-directory provisioning, orphan reconciliation, provider provisioning and full acceptance remain pending. The recovery pass restores approved schedules and replays exact receipts; completed local receipts retire only after registration acknowledgement.

## Acquisition engine

`go/internal/engine` coordinates recovery, scheduler, resource admission and acquisition. `go/internal/resourcewire` provides the signed host sample publisher and jail reader. A host publisher and acquisition entrypoint now use the signed handoff and dedicated PostgreSQL driver. Pinned-key provisioning and actual service installation remain required. No direct SoR connection or host command privileges are granted to the jail.

## Runtime entrypoints (development only)

- `go/cmd/pathfinder-optic`: unprivileged jail acquisition service; use `-foundation FILE -runtime FILE -check-config` for offline validation. [Runtime example](docs/examples/optic-runtime.json) intentionally contains a placeholder public key and must be provisioned before validation. No compiled live providers yet; the collection list is empty.
- `go/cmd/pathfinder-optic-hostsample`: host-only resource publisher. Provide foundation, parent dataset, jail, scope, host-owned sample directory and protected `0600` Ed25519 seed file; see command flags. Never copy the private key into the jail.
- [Role grants](deploy/sql/runtime-grants.sql) require a separately provisioned `pathfinder_optic` login and PostgreSQL 18 dedicated local Unix socket with peer authentication. The service refuses TCP, arbitrary DSNs, ambient PG settings, privileged/member roles and unexpected schema revision. Connection count comes from foundation database worker maximum. The CI socket uses disposable trust authentication only for integration testing, never as the deployment profile.

Do not deploy yet: compiled provider/parser code, service provisioning, hard resource enforcement, peer-authentication acceptance and live C220 gates remain open.

## Observable normalization

`go/internal/observable` implements `optic-native-v1` canonical identities for ten typed families. It rejects ambiguous network prefixes, zone-scoped and mapped IPv6, unsupported URL forms, unvalidated IDNA, wildcard domains and unsupported mailbox syntax. It preserves URL path/query/fragment spelling and local mailbox case; digests remain algorithm-qualified. No DNS, HTTP, database operation or threat classification is performed. Source evidence is retained separately. Record parsing and transactional assertion persistence are implemented.

`go/internal/processing` supplies collection-scoped assertion identity, semantic revision comparison, bounded line framing and deterministic private staging batches. A final stream proof requires the original acquired artifact length and digest. Revision 8 adds a private PostgreSQL staging writer and seal, with exact replay and contiguous framing validation. Typed assertion publication is implemented in revision 9; source ordering, active snapshot selection and withdrawal authority remain pending.

The private staging wire payload is capped at 64 MiB per batch (default processing configuration remains 16 MiB). A seal verifies the original artifact digest/length and contiguous staged counts; it does not publish accepted intelligence. CI exercises the restricted database role through the real Go driver.

## Typed intelligence publication

Revision 9 adds explicit all-or-nothing acceptance for a sealed job. Native family-wise inserts deduplicate observables; source records preserve raw offset, length and SHA-256. Exact semantic versions are deduplicated across deliveries, including reappearances of historical versions. New versions and correlation work commit atomically; repeated deliveries create lineage only. Acceptance uses caller-specified whole-job bounds (maximum 1,000,000 records and 1 GiB encoded stage bytes) and the existing database statement deadline. No active version selection or withdrawals are inferred. These ceilings and the all-job transaction are development choices pending performance testing; oversized jobs remain staged. No automatic stage reclamation or processing dispatcher yet. Migration refuses legacy published records because their exact byte/semantic proof cannot be inferred. CI tests all ten families, cross-delivery deduplication, rejection of unsealed or over-budget jobs, exact acceptance replay and rollback on a late corrupt semantic digest.

## Processing dispatch

Revision 10 adds bounded durable dispatch leases, retry ceilings and token-bound publication. The shared runtime can alternate one processing job with acquisition rounds; no concurrent processing/acquisition worker pools are introduced in this slice. Signed resource wire v2 adds the database dataset (`<parent>/database`) and verifies its quota. Admission requires configured headroom across database, parent and pool. The example uses 100,000 job records, 256 MiB encoded stage bytes, 2 GiB conservative database/WAL headroom, 300-second retry and three attempts. These are provisional controls, not measured allocation guarantees. Only explicitly configured, approved provider profiles enter the runtime registry. Replaying partial staging is deterministic; complete sealed jobs skip parsing and retry acceptance only. Compressed artifact reading verifies length, digest and decoder exit before sealing, without a raw disk copy. Expired leases delay retry; exhausted jobs need operator reconciliation. Stage cleanup and live performance acceptance remain pending.

## Public providers

See [provider readiness and licensing](docs/PUBLIC-PROVIDERS.md). IPv4/IPv6 DROP candidate parsers and per-artifact validation sessions are implemented; the executable includes candidate adapters but does not enable unapproved collections. Stale/deprecated feeds are not enabled.

CISA KEV CSV candidate parsing now supports bounded logical multiline records, exact original record provenance, strict 12-column schema and categorical ransomware/forensic-triage mapping. Candidate binding checks provider, collection, endpoint, adapter, parser profile and minimum cadence. Freshness classification separates retrieval age from release age. Runtime policy binding and persistent freshness reporting are implemented; live provider acceptance remains pending.

## Provider authority and freshness

Revisions 11–12 register disabled DROP IPv4, DROP IPv6 and KEV contracts. The owner-only registration function binds an exact configuration byte sequence and digest, reviewed policy ID, parser profile, readiness reference and freshness limits. Existing approvals are disabled during the quiescent migration; no approvals are fabricated. Runtime permissions cannot register or modify provider authority. The database checks exact schedule/retry intervals, current readiness, policy rights and binding for acquisition and processing admission. Provider parser sessions emit release-time or date-coverage metadata which can be committed atomically with a complete stage seal under a valid dispatch token. Provider acceptance requires the metadata proof. Owner-only `optic_runtime.provider_status` distinguishes latest attempt, successful retrieval, latest accepted retrieval, provider release and coverage date, with independent retrieval/release freshness labels. A KEV dateAdded is not a release timestamp. No actual candidate is marked ready or approved by default. The runtime checks explicit configuration and database approval. Live verification and operational status presentation remain pending.

## FreeBSD deployment package

See [installation package](deploy/freebsd/INSTALL.md). Build the three FreeBSD amd64 binaries, migration files and separate disabled-by-default host/jail service definitions from an exact clean commit. The package verifies its source identity and SHA-256 manifest. File installation never creates a jail or dataset, provisions a database, changes firewall rules, overwrites an existing service, or starts a service. Fresh host/ZFS/jail/database/key provisioning is provided; actual target inventory, network policy, package prerequisites and acceptance remain required. `pathfinder-opticctl candidates` lists compiled candidates; `approval-sql` emits reviewed owner-only binding SQL using the same collection serialization as the runtime. The runtime rejects missing approval before entering acquisition. No actual provider is enabled by the package.

The FreeBSD package includes `opticctl prepare`, read-only `provision-host.sh plan`, explicit fresh-only `apply`, `start-jail.sh`, and `provision-database.sh`. A dedicated database rc.d service manages the isolated socket-only PostgreSQL 18 cluster. No global boot or firewall activation, no existing dataset changes, no SoR credentials.

### Resource accounting mode

`resources.require_racct` defaults to false. Adaptive mode measures host CPU, VM pressure and ZFS availability and skips all RCTL operations. CPU and memory budgets are not guaranteed hard jail-wide ceilings in this mode; worker, batch, database and storage controls remain active. Explicit true requires already enabled RACCT; host provisioning and jail startup install only the dedicated jail rules. The signed resource wire is version 3 and identifies whether jail counters are actually available; both binaries must be updated together. No loader changes or reboot are performed.

### VNET networking

Fresh host provisioning takes an explicit existing bridge, reserved epair ID, IPv4 CIDR and gateway. The dedicated VNET jail uses its own IP stack; prestart attaches only its newly created epair, poststop verifies ownership before removal. The package never changes net-core, PF/NAT, existing bridge settings or other jail definitions. Address reservation, actual route/DNS policy and live reachability remain target checks.
