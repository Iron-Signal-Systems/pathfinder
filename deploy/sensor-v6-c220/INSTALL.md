# Pathfinder V6 C220 isolated deployment

See [current architecture and acceptance](../../docs/PATHFINDER-V6-LIVE-BASELINE.md). Fresh staging is distinct from existing development replacement; do not use the fresh installer on existing service paths.

This is the current live development backend, not a production release. It uses the existing pathfinder-receiver and pathfinder-sor jails and pathfinder_c1_clone only. Do not run the finite benchmark against this clone at the same time. Do not reset or rename existing databases, mount the archive into SoR, or delete custody. No automatic PKI generation.

## Build and stage

CI publishes a same-source FreeBSD amd64 package and UDM-Pro Linux arm64 package. Obtain the exact full source SHA and each SHA256SUMS digest from the trusted CI run independently of the archive. Extract to new canonical absolute directories as root; verify that the package is root-owned and not writable by untrusted users. On C220 execute the trusted install script:

    sh /absolute/package/install-files.sh /absolute/package EXACT_SHA TRUSTED_MANIFEST_SHA256

For fresh staging the installer creates binaries in /usr/local/libexec/pathfinder-v6-EXACT_SHA and three new rc.d scripts. Existing development upgrades use the replacement procedure below. Existing runtime and service paths block installation. Partial failure requires inspection; no automatic deletion or overwrite. This does not enable or start any service.

## Operator preflight (no automatic database changes)

1. Confirm existing jail roots, literal receiver address and TLS port, registered Gateway identity and URI SAN, free space, PostgreSQL socket /tmp, available connections for up to 32 workers, and that no old C1 writer is active.
2. Confirm pf-c1-receiver exists in the ingest jail, with primary group pf-c1-ready; matching numeric GID and read membership for pf-c1-sor and pf-c1-verifier in SoR. Reuse only verified existing identities. Receiver must be non-root.
3. Provision a **new** receiver-owned /var/db/pathfinder-v6-ready (0750) in ingest and a fresh /mnt/pathfinder-v6-ready target in SoR. Mount host ingest custody read-only into SoR via nullfs. Prove both roles can read the receiver's 0440 files and neither can write the mount. Establish a persistent mount arrangement before boot enablement. No root-path or archive mounts.
4. Provision separate fresh 0700 private state directories /var/db/pathfinder-v6-a and /var/db/pathfinder-v6-b owned by their respective roles. Never reuse them for a reset or different clone.
5. As postgres, inspect clone identity, existing records, registered sensor UUID, writer and verifier privileges, canonical database denial and exact schema constraints. If and only if migration 0010 is absent and the original constraint matches, apply the packaged 0010 SQL in a transaction to pathfinder_c1_clone with psql -X -1 -v ON_ERROR_STOP=1. Verify validated sensor_batch_wire_schema_v6_check. Do not run on canonical pathfinder or the accepted baseline. Existing evidence remains unchanged. No database reset is included. For the relational streaming profile, verify migrations 0011 and 0012 already match the authorized development clone. Stop A and B before explicitly applying packaged 0013-sensor-large-managed-batches.sql with `psql -X -1 -v ON_ERROR_STOP=1 -d pathfinder_c1_clone`. Migration 0013 requires the exact validated original count constraint and relational schema; it preserves existing rows and widens the count limit to 1,000,000. Verify validated `sensor_batch_managed_record_count_check` before admitting large batches. Never run 0013 against RP1 or the canonical database.
6. Provision dedicated receiver server certificate/private key, sensor-client CA trust, and root-controlled allowed URI SAN to sensor ID JSON. Allow only the registered sensor. Verify server hostname/SAN, key permissions and sensor credentials. Receiver requires a current complete direct client-issuer CRL bundle, with optional intermediate issuer certificates supplied separately from trust anchors. Provision and refresh the bundle atomically via an external trusted service; receiver checks handshake and each batch request, including existing connections, and rejects missing, stale, malformed or rolled-back CRLs. Configure a receiver-owned mode 0700 persistent CRL state directory outside READY custody. The receiver durably checkpoints the last signed bundle before authorization and rejects rollback across restart. Optional HTTPS acquisition uses an explicit URL and independent distribution CA trust, without redirects, in a maintenance goroutine. Preserve state across upgrades. Deletion or restoration of the entire state directory by an administrator is outside this protection. Restrict this test endpoint to the authorized lab sensor. Confirm firewall policy separately; package does not change it.

## Disabled service configuration examples

Set values in each jail's root-controlled rc.conf or rc.conf.d. Replace EXACT_SHA, RECEIVER_IP, certificate paths and REGISTERED_UUID with verified values. Do not copy placeholders verbatim. Flags must be simple whitespace-separated arguments without shell metacharacters or spaces in paths.

In pathfinder-receiver:

    pathfinder_v6_receiver_enable="NO"
    pathfinder_v6_receiver_runtime="/usr/local/libexec/pathfinder-v6-EXACT_SHA"
    pathfinder_v6_receiver_flags="-listen RECEIVER_IP:9443 -server-cert /path/to/server.pem -server-key /path/to/server.key -client-ca /path/to/client-ca.pem -client-crl /path/to/client-crls.pem -client-crl-state-dir /var/db/pathfinder-v6-crl -min-workers 1 -max-workers 8 -identities /path/to/identities.json -ready-dir /var/db/pathfinder-v6-ready -verified-dir /mnt/pathfinder-v6-verified -development-bulk-bytes 4294967296"

In pathfinder-sor:

    pathfinder_v6_a_enable="NO"
    pathfinder_v6_b_enable="NO"
    pathfinder_v6_a_runtime="/usr/local/libexec/pathfinder-v6-EXACT_SHA"
    pathfinder_v6_b_runtime="/usr/local/libexec/pathfinder-v6-EXACT_SHA"
    pathfinder_v6_a_flags="-ready-dir /mnt/pathfinder-v6-ready -state-dir /var/db/pathfinder-v6-a -socket /tmp -role pf-c1-sor -authorization I_VERIFIED_AN_ISOLATED_PATHFINDER_C1_CLONE -sensor-id Gateway -sensor-uuid REGISTERED_UUID -min-workers 1 -max-workers 16 -poll 5s -relational-only"
    pathfinder_v6_b_flags="-ready-dir /mnt/pathfinder-v6-ready -state-dir /var/db/pathfinder-v6-b -socket /tmp -role pf-c1-verifier -authorization I_VERIFIED_AN_ISOLATED_PATHFINDER_C1_CLONE -sensor-id Gateway -sensor-uuid REGISTERED_UUID -min-workers 1 -max-workers 16 -poll 5s -relational-only -verified-dir /var/db/pathfinder-v6-verified"

Only after operator acceptance of these checks, use service pathfinder_v6_receiver onestart in ingest and service pathfinder_v6_a onestart / service pathfinder_v6_b onestart in SoR. Check onestatus, jail logs, socket listener, read-only mount and database sessions. Native FreeBSD start/stop, daemon lifecycle and logs have been exercised on C220. Boot enable is configured on C220; actual reboot remains untested. Sensor deployment and capture acceptance are independently controlled; this backend runbook does not authorize changes to the sensor. Confirm exact V6 receipt, A commit, independent B proof, replay and restart, storage headroom and final B lag. Stop receiver first to prevent new ingress during rollback, then A/B after drain (or preserve pending custody for restart); retain all data and disable services. Never remove evidence.

## Acceptance

50k records/s target, 100k stretch, final B lag <=60s (preferred <=30s) measured on the C220, with RP1 unchanged. CI proves component/integration behavior, not actual FreeBSD service operation, PKI revocation, UDM firmware compatibility or hardware throughput.

For automatic retrieval add `-client-crl-url https://APPROVED_HOST/APPROVED_PATH -client-crl-source-ca /path/to/distribution-ca.pem -client-crl-refresh 1m`. A remote outage retains the previously validated bundle only until its signed NextUpdate. Local mode requires the provisioned seed path to remain current. Native target and HTTPS source acceptance remain required.

Receiver admission defaults to 1–8 concurrent authenticated batch requests, increasing only on sustained busy responses with known CPU headroom below 75%, with a slower probe after flat throughput. It retires idle capacity after 30 seconds. Fixed `-workers N` remains available for comparison. HTTP/TLS connection counts are not the batch worker count. No queue is added; a saturated receiver returns retryable 503, without reading/decompressing the batch. FreeBSD host CPU measurement and sender retry behavior require hardware acceptance.

## Service diagnostic output

All three rc.d templates route application stdout and stderr to their own root:wheel mode 0600 files under `/var/log`: `pathfinder_v6_receiver.log`, `pathfinder_v6_a.log`, and `pathfinder_v6_b.log`. They preserve an existing safe log and reject symlinks or unsafe ownership/permissions. Application updates must not appear at the administrative shell prompt. Use `tail -F` explicitly to observe a service. Configure log retention/rotation according to the host policy; no automatic rotation is installed by these templates. Native FreeBSD daemon behavior has been exercised on C220.

Migration 0014 (0014-sensor-evidence-only-observation.sql) is an explicit empty-clone-only migration. It replaces only the empty observation partition hierarchy with a flat table, preserves columns, check/unique/primary/FK constraints, existing non-reporting indexes and role grants, and drops DNS/SNI reporting indexes. Apply only with all services stopped, confirmed disposable database and explicit operator approval, using a single transaction. No migration of existing evidence, no CASCADE, no changes to conntrack or historical databases. CI must pass the actual packaged migration before staging.

## Existing development upgrade and persistent startup

Download the exact accepted CI package; verify archive SHA256, source pin, manifest SHA256 and installed executable hashes. Stop A and B together to replace their shared executable directly in the configured development runtime path. Stop receiver only if replacing its executable or executing an approved reset. Verify binary digests, start services, confirm logs and A/B reconciliation. No automatic reset, new parallel installation or routine backup copy. Preserve existing evidence, READY, proofs, checkpoints, PKI and CRL state. Directory names may contain a stale SHA after in-place replacement; record actual source/digest independently.

Both jails depend on net-core and appear in host jail_list. Enable jail_enable, postgresql_enable and the three V6 service enable flags. A/B rc scripts REQUIRE NETWORKING postgresql. Verify rcorder places PostgreSQL first. Persistent state paths: receiver /var/db/pathfinder-v6-ready and CRL state outside custody; A /var/db/pathfinder-v6-a and B /var/db/pathfinder-v6-b (0700); B proof directory /var/db/pathfinder-v6-verified (verifier-owned, shared read group).

Each jail configuration sets mount.fstab to its corresponding file. The exact C220 persistent mounts are:

```text
# /etc/jail.fstab.d/pathfinder-sor.fstab
/fast/data/pathfinder/sor/pgdata /fast/jails/roots/pathfinder-sor/var/db/pathfinder/pgdata nullfs rw 0 0
/fast/data/pathfinder/sor/pgwal /fast/jails/roots/pathfinder-sor/var/db/pathfinder/pgwal nullfs rw 0 0
/fast/jails/roots/pathfinder-receiver/var/db/pathfinder-v6-ready /fast/jails/roots/pathfinder-sor/mnt/pathfinder-v6-ready nullfs ro 0 0
# /etc/jail.fstab.d/pathfinder-receiver.fstab
/fast/jails/roots/pathfinder-sor/var/db/pathfinder-v6-verified /fast/jails/roots/pathfinder-receiver/mnt/pathfinder-v6-verified nullfs ro 0 0
```

Before enabling services verify mount -p, read-only cross-jail mounts, exact source/target directories and role access. Never treat an empty unmounted target as valid custody. Reboot configuration passed inspection; after an actual controlled reboot verify PostgreSQL readiness, all jails and services, both mounts, listener, delivery progress, A/B reconciliation and retirement. No reboot has been performed as part of this acceptance.

Explicit disposable clone reset is exceptional: stop all three services; confirm database, record counts, associated custody and operator approval; transactionally truncate only sensor evidence with RESTRICT, retain registration, apply required migrations and clear associated development custody/checkpoints only after transaction success. Never touch canonical Pathfinder, RP1, FI, sender backlog or PKI. The current C220 schema already includes 0013/0014; do not reapply them.
