# OPTIC FreeBSD installation package

Development-only, no deployment by build or file installation. Build from a clean pinned commit:
```sh
sh pathfinder-backend/optic/deploy/freebsd/build-package.sh "$(git rev-parse HEAD)" /absolute/new/optic-stage
```
Verify the SHA from a trusted checkout before executing the package. Copy the package into the intended host or dedicated jail; use `sh install-files.sh host EXPECTED_SHA` on the host and `sh install-files.sh jail EXPECTED_SHA` inside the OPTIC jail. File installation refuses existing destinations; upgrades require explicit quiescent replacement. Neither script starts anything or creates accounts.

## Target provisioning checklist

- Dedicated `pathfinder-optic` jail on the configured warm ZFS pool. No SoR mount, credentials, socket, or database connection. Existing Pathfinder jails and services are outside scope.
- Parent dataset with configured quota; child datasets `database`, `artifacts`, `staging` with corresponding quotas; separate jail and runtime datasets. Reserve pool recovery headroom. Mount database inside jail only, artifacts and staging at runtime configured directories. Do not create or change datasets until target inventory and free capacity are verified.
- PostgreSQL 18 dedicated instance with `listen_addresses = ''`, Unix socket directory matching runtime config, peer authentication for `pathfinder_optic`, dedicated owner/migration role and distinct unprivileged OS/runtime identity. Restrict access to other databases. Apply migrations 0001 through 0012 in numeric order to fresh `pathfinder_optic` database, then runtime-grants.sql. Never apply to SoR. No disposable test fixtures.
- Install zstd in jail. Create root-owned config directory and protected runtime-owned lock, receipt, staging and artifact directories (0700). Config files must be readable by service identity and not writable by it.
- Provision host Ed25519 seed (32 random bytes encoded as lowercase hex, 0600) and pin corresponding public key hex in runtime configuration. Host-only signing key; read-only nullfs sample directory mounted inside jail. Foundation resource configuration identical on both sides. Host RACCT enabled and jail memory/CPU limits applied and verified; verify parent and child dataset quotas before starting.
- Set host rc variables for foundation, parent dataset, jail, scope, sample directory, seed path. Inside jail set runtime and foundation paths. Paths must be trusted absolute paths without spaces or shell metacharacters. Both rc services default to disabled.
- Validate configuration using `pathfinder-optic -foundation FILE -runtime FILE -check-config`. Start host sampler and confirm valid fresh signed sample before starting acquisition. Do not start until target preflight gates pass.

## Provider activation

`pathfinder-opticctl candidates` lists compiled candidates. Select an exact collection, endpoint, schedule, policy reference and rights in runtime JSON. Default example has zero collections. Record reviewed readiness and versioned policy as database owner, then generate exact binding SQL:
```sh
pathfinder-opticctl approval-sql -foundation FILE -runtime FILE -collection cisa/kev -policy-id REVIEWED_ID -review-ref REVIEW_REFERENCE > approval.sql
```
Inspect and execute as migration/configuration authority only against OPTIC. The runtime verifies approval at startup and each acquisition. No default provider activation. Use `optic_runtime.provider_status` as owner to verify retrieval and acceptance. Full live schema/format verification and target acceptance remain mandatory. No automated provider withdrawals or blocking.

## C220 acceptance

Before enabling boot startup, demonstrate host resource sampling, database socket/peer authentication, idle service startup/shutdown, one explicitly approved acquisition, artifact integrity, complete stage/metadata seal, relational intelligence acceptance, correlation work count, restart recovery, and resource pressure denial. Preserve original artifacts. This package does not automate jail/database/ZFS/PF provisioning, key generation or hard-limit setup; those require target discovery.
