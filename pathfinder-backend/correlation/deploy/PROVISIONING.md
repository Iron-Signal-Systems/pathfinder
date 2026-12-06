# Correlation runtime provisioning (development; not a live install)

Use a separate correlation jail and PostgreSQL database on WORK. No SoR credentials or mounts. Do not modify the receiver, A/B, archive or OPTIC jails. This contract is not an executable live deployment procedure.

## Database

On the dedicated target PostgreSQL instance, administrator creates the following roles; passwords must be generated locally, not committed:

```sql
CREATE ROLE pathfinder_correlation_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_correlation_runtime LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_correlation_reader LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE DATABASE pathfinder_correlation OWNER pathfinder_correlation_owner;
REVOKE ALL ON DATABASE pathfinder_correlation FROM PUBLIC;
GRANT CONNECT,TEMP ON DATABASE pathfinder_correlation TO pathfinder_correlation_runtime;
GRANT CONNECT ON DATABASE pathfinder_correlation TO pathfinder_correlation_reader;
```

Apply correlation SQL 0001 through 0004 as the NOLOGIN owner, each in a transaction. Revoke PUBLIC CONNECT on unrelated databases and enforce pg_hba and network isolation. Apply archive SQL 0003/0004 separately on the archive catalog after approval; do not reapply migrations blindly. The existing archive reader login is the only catalog identity permitted. No role memberships, owner rights, DDL or superuser grants for either runtime identity. The reporting role can read only relationship activity and coverage views.

## Filesystem and service

Provision pfcorrelation as a dedicated non-root account, with access to the existing read-only evidence group. Mount only the archive original root and receiver READY root (including retired metadata) read-only. Never grant write access to either root. The executable checks read-only filesystem flags for all three paths. Keep PostgreSQL data and all runtime-owned state on WORK. Root-controlled runtime directory and config parent must not be writable by the service user. Install the binary root:wheel 0555 and the config root:service-group 0440. Use a private service-owned 0600 password file for database credentials; no passwords in flags or repository. Restrict networking to the exact catalog and target endpoints. The following are example settings, not discovered C220 paths:

```json
{
  "catalog_dsn": "host=archive-db.example.invalid dbname=pathfinder_archive user=pathfinder_archive_correlation_reader sslmode=verify-full passfile=/var/db/pfcorrelation/pgpass",
  "target_dsn": "host=target-db.example.invalid dbname=pathfinder_correlation user=pathfinder_correlation_runtime sslmode=verify-full passfile=/var/db/pfcorrelation/pgpass",
  "archive_root": "/mnt/correlation-cold",
  "ready_root": "/mnt/correlation-ready",
  "zstd": "/usr/local/bin/zstd",
  "workers": 2,
  "max_relationship_keys": 250000,
  "discovery_idle_ms": 5000,
  "projection_idle_ms": 5000,
  "job_timeout_seconds": 600
}
```

Provision trusted CA files and matching certificate names or an explicitly approved local socket policy. Do not disable remote TLS validation. Install the opt-in rc.d script, set the exact source-pinned runtime directory, and run the executable with --preflight as pfcorrelation. Preflight checks mount flags, canonical custody roots, role identity and key grants without advancing the discovery cursor. Startup and restart validation, actual jail mount mapping, database access across jails, and end-to-end native acceptance must pass before enabling service at boot. No live deployment or reboot performed by this change.

## Acceptance still required

- Prove source mounts cannot be modified, including nested mounts and ACLs.
- Confirm restricted accounts cannot access SoR or unrelated databases.
- Test actual service start/stop/restart, process identity, and log permissions.
- Run a native end-to-end fixture and independently compare relationships, hourly counts and evidence lineage.
- Measure WORK capacity, COLD read rate, CPU, memory, backlog and ingestion impact with one and two workers before increasing concurrency.
