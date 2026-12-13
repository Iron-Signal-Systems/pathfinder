# Retained backend — existing C220 development cutover

Use the existing pathfinder-receiver and pathfinder-sor jails on C220, with their existing addresses, PostgreSQL instance and storage pools. No additional jails or clusters. The retained schema requires an empty target database and fresh READY epoch; it is not an in-place migration of old tables. Stop superseded services and establish a verified rollback point before switching. Do not discard unprocessed custody, alter PKI/firewall policy, or remove previous data without explicit approval. The build never installs or enables anything.

## Build and verify

From a trusted clean checkout at the full approved commit, invoke `sh build-retained-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY`. Obtain the printed SHA256SUMS digest from the trusted build separately from the transferred package. Verify using a trusted checkout copy of `verify-retained-package.sh PACKAGE EXACT_SHA TRUSTED_MANIFEST_SHA256`. Exact file roster and digests, no symlinks or extras. SHA256 integrity is not a code signature. Keep package root-owned and non-writable by other users before staging.

Three FreeBSD amd64 executables and six disabled startup definitions are included. SQL-ORDER is the exact fresh schema sequence tested in CI. Additive file staging is included, but no automatic role activation, secret generation or destructive migration is included.

## Database prerequisite

Use the existing PostgreSQL 18 instance. Require an empty target database named pathfinder_c1_clone, not a separate instance. If that name is occupied, stop old users and preserve the old database under a verified rollback name before creating the fresh target. Never drop or overwrite an occupied database. Inventory database roles and ACLs first: retained runtime must not have CONNECT to the old pathfinder database. Preserve legitimate existing consumers when narrowing PUBLIC grants; no blanket cluster-wide privilege changes. Explicitly provision pathfinder_app NOLOGIN and the empty pathfinder schema, and pathfinder_correlation schema (compatibility namespace). Run each listed SQL file transactionally with psql -X -1 -v ON_ERROR_STOP=1 against the empty candidate only. Immediately before relational-runtime-roles.sql, revoke TEMPORARY on the isolated pathfinder_c1_clone database from PUBLIC; only the explicit A/C grants should remain. Restrict this change to the fresh target database. Stop on the first error. Run retained-preflight.sql after schema application and before enabling logins. Register actual sensor roster separately. Keep the seven-family admission trigger enabled. Do not apply old wireless runtime grants or relax metadata constraints.

## Required filesystem and identity acceptance

Dedicated non-root OS identities pf_retained_receiver, pf_retained_a, pf_retained_b, pf_retained_c, pf_retained_reclaim, pf_retained_maintenance. Explicit peer mappings to matching five PostgreSQL roles, no password/network fallback. Enable LOGIN only after testing privilege isolation and denying live database access. Grant maintenance CREATE only on the three configured tablespaces. Actual group IDs and nullfs mount paths must be verified on target; never assume current live mount paths are safe for this candidate.

Receiver owns fresh READY (0750); B owns B proof root (0750); C owns C completion root (0750). Files 0440. Receiver sees B/C read-only, SoR reads READY read-only. A, reclaimer and other consumers have read-only access to proof directories; only B and C can publish their respective proof files. Verify actual access as each user, including negative write tests. Separate 0700 state directories; root-owned 0555 executable and root-controlled config. Use example JSON only after filling verified roster and contract from preflight. Preserve receiver CRL state; use dedicated approved mTLS endpoint and certificate trust. No shared existing READY epoch.

## Gates before activation

Native populated partition movement/expiration; historical partition demand and late-original handling; complete authenticated receiver-to-C runtime test; proof cleanup lifecycle; real FreeBSD startup/stop and peer/mount acceptance; storage headroom and backlog acceptance on C220. Do not enable expiration or deploy against existing evidence until these pass. Configured target retention 7/14/90, initial worker and maintenance budgets are adjustable. No measured throughput for this candidate yet. Target 50k source records/sec with realistic simultaneous capture, indexing and maintenance.

## Additive file staging and mount preflight

On C220 use only the exact existing pathfinder-receiver and pathfinder-sor jails with canonical roots /fast/jails/roots/pathfinder-receiver and /fast/jails/roots/pathfinder-sor. From a trusted checkout run:

    sh stage-retained-files.sh PACKAGE SOURCE_SHA TRUSTED_MANIFEST_SHA256 pathfinder-receiver pathfinder-sor I_APPROVE_EXISTING_PATHFINDER_FILE_STAGING

The script verifies the package and root-controlled ancestry, rejects existing runtime and service files, and installs only new immutable executables and disabled service definitions. It does not create users, configure mounts, run SQL, enable or start services. Partial staging must be inspected manually; never overwrite or automatically remove evidence.

Provision fresh receiver READY at /var/db/pathfinder-retained/ready, B proof at /var/db/pathfinder-retained/proof-b and C completion at /var/db/pathfinder-retained/proof-c inside their respective existing jails. Preserve existing pgdata, pgwal, warm and cold mounts; use fresh PostgreSQL relations and validate actual tablespace names/permissions rather than creating duplicate storage pools. In SoR mount receiver READY at /mnt/pathfinder-retained-ready. In receiver mount B and C at /mnt/pathfinder-retained-b and /mnt/pathfinder-retained-c. All cross-jail mounts are exact read-only nullfs mounts. SoR config must point to its actual B/C source directories (not the receiver's view paths). Align numeric reader group IDs and set primary group so immutable 0440 files are readable to authorized consumers. The read-only preflight checks mode/owner, exact mount topology, effective directory read/write access and private stage-state isolation:

    sh preflight-retained-files.sh RECEIVER_JAIL SOR_JAIL RECEIVER_READY SOR_B_ROOT SOR_C_ROOT

This checks directory permissions, not actual 0440 file readability or write syscall denial. Validate those with disposable fixtures and verify local PostgreSQL peer logins, root-controlled service configs, storage capacity, PKI and listener separation before activation. No automatic live transition.

## Current observation admission

The retained candidate accepts V7 network observations only, on streaming bulk. Do not pass the V6 startup flag. Fresh observation tables and maintenance use one version-neutral storage roster, with no old-schema compatibility aliases. Existing non-retained custody is not imported or removed by this package.

## Actual target peer-authentication preflight

After fresh schema preflight, dedicated account creation, explicit local peer-only admission and LOGIN provisioning (but before starting retained services), run the trusted package's read-only gate from C220:

    sh preflight-retained-peer.sh SOR_JAIL /tmp

Use the actual configured Unix socket directory (the runtime uses port 5432). This checks all five identities through real OS-user sessions, common database OID, PostgreSQL 18, local transport, read-only B, durable commit settings, restricted role attributes and denial of live database access. All twenty cross-role login attempts must fail. It does not provision or alter HBA rules, users, mounts or services. The package now includes this gate and checks its hash and shell syntax. Linux peer-runtime CI passed run 48426280291; target FreeBSD checks must still run on C220. The policy values 7/14/90 are editable in the maintenance JSON, and expiration can be disabled.

The peer preflight explicitly disables libpq password and service files as well as interactive prompts, and the authenticated retained bulk test is individually visible in CI output. The prior complete candidate passed all three gates (run 48426928145). This preflight/logging hardening does not change the processing runtime. Actual FreeBSD deployment, mounted-file access and hardware throughput remain unverified.

## Existing-jail cutover decision

The operator rejected additional jail environments. This package targets the existing development jail pair and preserves disabled additive staging, exact source hashes, fresh custody/SQL epoch, distinct OS/SQL authorities and read-only nullfs checks. Actual stopping, rollback backup, database admission and activation are explicit operator steps following inventory. No current service or host data was changed by this repository update. CI pending.

Use proof-b and proof-c as owner-published roots, separate from private state directories b and c. The stage parser rejects overlapping roots. Existing installed binaries do not need replacement for this configuration-only correction.

## Additive upgrade of the existing retained backend (slot candidate)

The earlier fresh-install instructions above are NOT the procedure for an already deployed retained database. Do not replay SQL-ORDER, create a database, recreate READY, or use fresh-only stage-retained-files.sh against existing service definitions. The verified package carries sql/relational-a-slot-upgrade.sql separately; its bytes are the tested schema source, not the fresh install sequence.

Before any upgrade: all acceptance gates must pass; record the approved database OID and retained contract from the existing database, stop all six retained services, verify zero other client sessions, capture a recoverable backup of the existing database and configuration plus a consistent receiver/proof custody rollback point. Verify PostgreSQL fast tablespace headroom and catalog capacity. Preserve existing runtime versions and all original paths. No automatic deployment or restart is performed.

After independently verifying the package and obtaining explicit operator authorization, the database-only upgrade is invoked by postgres on the existing database (substitute the verified values and actual package path):

    psql -X -1 -v ON_ERROR_STOP=1 -d pathfinder_c1_clone \
      -v PF_SLOT_UPGRADE=I_APPROVE_ADDITIVE_PATHFINDER_SLOTS \
      -v PF_SLOT_DB_OID=VERIFIED_OID -v PF_SLOT_CONTRACT=VERIFIED_CONTRACT \
      -f PACKAGE/sql/relational-a-slot-upgrade.sql

Immediately run the separate read-only gate with the same pins:

    psql -X -v ON_ERROR_STOP=1 -d pathfinder_c1_clone \
      -v PF_SLOT_DB_OID=VERIFIED_OID -v PF_SLOT_CONTRACT=VERIFIED_CONTRACT \
      -f PACKAGE/retained-slot-upgrade-preflight.sql

The gate expects 16 physical slots (8 enabled) and an empty new slot ledger, not empty existing staging or retained tables. After passing and completing target acceptance, use the exact new versioned stage executable and set slot_mode=true on all four stage configs (a,b,c,reclaim). Preserve existing state bindings, sensor roster, contract, receiver and maintenance configuration. A configuration mismatch must fail startup. Do not restart a legacy binary or disable slot mode once the schema is installed. After native admission begins, a rollback requires a coordinated custody/database recovery plan; reverting binaries alone is unsafe. A staged migration must not be activated until sustained concurrent performance, space and crash/restart acceptance pass. No production throughput assertion is made by the package.

## Native-only runtime (supersedes populated upgrade instructions)

Do not install this runtime into a mixed staging epoch. It refuses any shared A completion without a matching native member, and no longer executes legacy row reclamation. For the next C220 test preserve the entire prior database, READY/retired receipts, B/C proofs and private state as an inactive epoch. Establish an empty pathfinder_c1_clone with the existing SQL-ORDER and role/tablespace configuration; initialize empty slots using the separately verified slot schema before admitting any batch. Register the same authorized sensor roster, create fresh independent READY/proof/state directories and configure matching receiver read-only mounts. Never reuse prior done markers or B/C proofs in the new database epoch. Existing receiver acknowledgments imply custody obligations in the preserved epoch; do not delete old custody. New traffic enters only the native path. All four stage configs must set slot_mode=true. Old mixed database upgrade instructions are historical, not an activation procedure for this runtime. No automatic reset is performed.

For an existing cluster use -v PF_REUSE_RETAINED_ROLES=I_APPROVE_EXISTING_RESTRICTED_ROLES when running the two role SQL files against the EMPTY replacement database. Existing role attributes and memberships are checked; no role is dropped or recreated. Use PF_SLOT_UPGRADE=I_APPROVE_FRESH_PATHFINDER_SLOTS with the NEW database OID and exact retained contract. This rejects any existing batch or completion and revokes the legacy row reclamation entry point. Shared typed tables remain empty schema templates and catalog contracts. Use the packaged preflight immediately after provisioning. All old database/custody obligations remain preserved separately.

For a fresh native epoch with reused login roles, run retained-preflight.sql with PF_REUSE_RETAINED_ROLES=I_APPROVE_EXISTING_RESTRICTED_ROLES, and the post-slot gate with PF_NATIVE_ONLY=yes. Both remain read-only.
