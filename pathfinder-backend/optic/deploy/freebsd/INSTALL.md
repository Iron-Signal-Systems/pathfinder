# OPTIC FreeBSD installation package

Development-only, no deployment by build or file installation. Build from a clean pinned commit:
```sh
sh pathfinder-backend/optic/deploy/freebsd/build-package.sh "$(git rev-parse HEAD)" /absolute/new/optic-stage
```
Verify the SHA from a trusted checkout before executing the package. Copy the package into the intended host or dedicated jail; use `sh install-files.sh host EXPECTED_SHA` on the host and `sh install-files.sh jail EXPECTED_SHA` inside the OPTIC jail. File installation refuses existing destinations; upgrades require explicit quiescent replacement. Neither script starts anything or creates accounts.

## Fresh target provisioning

From the verified package, on the host as root:

```sh
./bin/pathfinder-opticctl prepare -foundation examples/optic-foundation.json \
  -runtime-template examples/optic-runtime.json -scope c220-optic \
  -out /absolute/new/optic-prepared
sh provision-host.sh plan EXPECTED_SHA /absolute/new/optic-prepared \
  /absolute/base.txz TRUSTED_BASE_SHA256 BRIDGE EPAIR_ID RESERVED_IPV4/CIDR GATEWAY /etc/resolv.conf
```

Use the existing warm pool in the foundation (example: work). Supply an existing approved bridge, reserved unused epair number, reserved IPv4/prefix, same-subnet gateway and verified matching FreeBSD release base archive. The read-only plan verifies address syntax, bridge identity/MTU and host interface conflicts; it cannot prove an address is unused inside other VNETs or elsewhere on the network. Verify IPAM, existing jail addresses and net-core policy before apply. No address, bridge, NAT or firewall changes are made by plan. Confirm the target inventory and rerun with `apply`. It creates only a fresh dedicated ZFS parent and five child datasets, private host signing key, idle config, jail definition and host sampler files. It refuses existing destinations. A partial failure leaves dedicated resources intact for inspection, not destructive rollback.

```sh
sh start-jail.sh EXPECTED_SHA
```

This explicitly starts the isolated VNET jail. Its prestart hook creates only its reserved epair, matches the bridge MTU and attaches the host end to the approved existing bridge. The peer moves into the jail and its static IPv4/default route are set by its own rc.conf. The poststop hook destroys only the OPTIC-owned epair after checking its description. No physical interface is moved, no bridge is created, and no host address alias is used. The default adaptive mode does not require RACCT and installs no RCTL rules. Only `resources.require_racct=true` requires already enabled RACCT and installs its dedicated rules. No global jail.conf or rctl.conf edits, no automatic boot activation, no PF/NAT changes. In enforced mode the configured percentage of total logical CPU capacity and memory budget are used for RCTL rules. In adaptive mode neither value is a hard jail-wide limit. Verify actual limits and behavior on C220.

Copy the verified package into the dedicated jail. Install PostgreSQL 18 server/client and zstd from the approved FreeBSD package repository inside that jail, then from the package directory run `sh provision-database.sh EXPECTED_SHA`. The jail must have private System V IPC namespaces (`sysvshm=new`, `sysvsem=new`, `sysvmsg=new`); fresh host provisioning sets these, without exposing host IPC. The script checks IPC availability before creating accounts or initializing the cluster. The script initializes a dedicated cluster, sets socket-only peer authentication, applies migrations and grants, tests the runtime identity, installs binaries, and stops PostgreSQL. It refuses an existing cluster. The dedicated `pathfinder_optic_db` service recreates its Unix socket directory on explicit start; all three services remain disabled. No provider is enabled.

After checking network reachability and the signed read-only resource mount, explicitly start the database in jail (`service pathfinder_optic_db onestart`), host sampler on host (`service pathfinder_optic_hostsample onestart`), then idle jail service (`service pathfinder_optic onestart`). Do not enable boot startup before live acceptance.

## Target provisioning checklist

- Dedicated `pathfinder-optic` jail on the configured warm ZFS pool. No SoR mount, credentials, socket, or database connection. Existing Pathfinder jails and services are outside scope.
- Parent dataset with configured quota; child datasets `database`, `artifacts`, `staging` with corresponding quotas; separate jail and runtime datasets. Reserve pool recovery headroom. Mount database inside jail only, artifacts and staging at runtime configured directories. Do not create or change datasets until target inventory and free capacity are verified.
- PostgreSQL 18 dedicated instance with `listen_addresses = ''`, Unix socket directory matching runtime config, peer authentication for `pathfinder_optic`, dedicated owner/migration role and distinct unprivileged OS/runtime identity. Restrict access to other databases. Apply migrations 0001 through 0027 in numeric order to fresh `pathfinder_optic` database, then runtime-grants.sql. Never apply to SoR. No disposable test fixtures.
- Install zstd in jail. Create root-owned config directory and protected runtime-owned lock, receipt, staging and artifact directories (0700). Config files must be readable by service identity and not writable by it.
- Provision host Ed25519 seed (32 random bytes encoded as lowercase hex, 0600) and pin corresponding public key hex in runtime configuration. Host-only signing key; read-only nullfs sample directory mounted inside jail. Foundation resource configuration identical on both sides. Verify parent and child dataset quotas before starting. RACCT and jail-wide limits are optional; adaptive mode requires no loader change or reboot.
- Set host rc variables for foundation, parent dataset, jail, scope, sample directory, seed path. Inside jail set runtime and foundation paths. Paths must be trusted absolute paths without spaces or shell metacharacters. Both rc services default to disabled.
- Validate configuration using `pathfinder-optic -foundation FILE -runtime FILE -check-config`. Start host sampler and confirm valid fresh signed sample before starting acquisition. Do not start until target preflight gates pass.

## Provider activation

`pathfinder-opticctl candidates` lists compiled candidates. Select an exact collection, endpoint, schedule, policy reference and rights in runtime JSON. Default example has zero collections. Record reviewed readiness and versioned policy as database owner, then generate exact binding SQL:
```sh
pathfinder-opticctl approval-sql -foundation FILE -runtime FILE -collection cisa/kev -policy-id REVIEWED_ID -review-ref REVIEW_REFERENCE > approval.sql
```
Inspect and execute as migration/configuration authority only against OPTIC. The runtime verifies approval at startup and each acquisition. No default provider activation. Use `optic_runtime.provider_status` as owner to verify retrieval and acceptance. Full live schema/format verification and target acceptance remain mandatory. No automated provider withdrawals or blocking.

## C220 acceptance

Before enabling boot startup, demonstrate host resource sampling, database socket/peer authentication, idle service startup/shutdown, one explicitly approved acquisition, artifact integrity, complete stage/metadata seal, relational intelligence acceptance, correlation work count, restart recovery, and resource pressure denial. Preserve original artifacts. Fresh jail/ZFS/database/key and RACCT provisioning scripts are included. Network policy, approved bridge/IP/gateway/epair reservation, package installation, trusted base selection and actual C220 acceptance require target verification. No automatic boot activation or existing installation upgrade is provided.

## Independent observation publisher

Install the publisher binary and disabled rc.d service only in the separately authorized SoR-side execution boundary: `sh install-files.sh publisher EXPECTED_SHA`. Never install it in the OPTIC jail. Use examples/optic-publisher.json as a template; the acknowledgment key placeholder deliberately fails validation. Configure the actual SoR database/socket and disjoint roots. Provision the dedicated OS and matching PostgreSQL peer login `pathfinder_optic_publisher` with no memberships or write privileges; grant only the source columns shown in the publisher connection preflight. Do not grant SoR credentials, mounts or socket access to OPTIC. The package includes a separate owner-only SQL grant transaction. It refuses an existing publisher login or unexpected database and rolls back if effective PUBLIC privileges exceed the source-column contract.

Use separate publisher and OPTIC acknowledgment seeds (32 random bytes, lowercase hex without newline, mode 0600). The publisher owns pending and completed custody; OPTIC sees pending through a read-only mount. OPTIC owns the acknowledgment directory; the publisher sees it read-only. Receiver-owned retired receipts must be mounted read-only to the publisher, not READY. Set group traversal/read permissions for 0440 handoff files and reserve bounded storage independently of C1. Review the configured epoch and both public key pins before explicitly running `-mode initialize` once under the publisher account; never initialize a lost active checkpoint. `-mode public-key` prints only the publisher public key; `-mode check` validates the existing checkpoint, keys and restricted database connection. Start the service explicitly after owner enrollment of the projection binding, exact mount and key verification, and target acceptance. The service fails closed on missing source coverage, exhausted metadata budget or unexpected errors; no automatic restart loop or acknowledgment bypass. Both native observation schema 6 and 7 require exact retired receipt and committed SQL metadata match. V7 added control/DHCP/DNS child data is not part of this projection profile.

### Publisher database authority

From an independently verified source database owner session, apply `sql/publisher-grants.sql` with `psql -X -v ON_ERROR_STOP=1 -v publisher_database=REVIEWED_DB -d REVIEWED_DB -f sql/publisher-grants.sql`. This is **not** an OPTIC migration. The login has no password, memberships, write privileges or table-wide SELECT; only the named columns on the four source relations. Confirm the actual pg_hba.conf matches local peer for this database and login and rejects other database/network access before starting. Do not replace the running cluster's authentication file or revoke privileges from unrelated roles. The script does not edit authentication files. Any inherited PUBLIC authority violation is a blocker for owner review, not permission to silently alter existing ACLs.

### Independent signing keys and mount preflight

Create two dedicated 0700 signing directories owned by their respective service accounts, outside all handoff mounts. Under the publisher UID, run `pathfinder-optic-publisher -mode keygen -seed-file ABSOLUTE_NEW_SEED`; under the OPTIC UID, run `pathfinder-opticctl projection-key -out ABSOLUTE_NEW_ACK_SEED`. Each command writes a fresh 0600 lowercase-hex seed without newline, returns only its public key, and refuses replacement. Configure the respective private seed paths and pin the OPTIC acknowledgment public key in the publisher config. Never copy private keys across boundaries. Reserve a unique epoch and use `pathfinder-opticctl projection-enrollment-sql -authority AUTHORITY -scope SCOPE -epoch EPOCH -publisher-key PUB_HEX -ack-key ACK_HEX -review-ref REVIEW` to generate owner SQL for a new **disabled** binding. Review before execution in OPTIC only; activation remains explicit. Existing binding or lost checkpoint requires owner recovery, not re-enrollment.

On the FreeBSD host, after independently provisioning the mounts, use `verify-publisher-mounts.sh RETIRED_SOURCE PUBLISHER_RETIRED PENDING_SOURCE OPTIC_PENDING ACK_SOURCE PUBLISHER_ACK` with the actual host-visible source/destination paths. It requires exact read-only nullfs mappings for the three custody paths, rejects overlapping paths and nested mounts, and makes no changes. Ensure the owning service can write its own pending/ack directory, while the receiving service sees only the read-only mount. Verify UID/GID and 0440 file readability from both jails; mount inventory cannot establish service identity or ACL correctness. Keep completed receipts and both private seeds outside the handoff trees. Persist mounts in the respective owner-reviewed jail configuration; no existing jail configuration is edited by the preflight.

### Persistent publisher handoff configuration and final acceptance

With the intended jails and storage allocated, provision the dedicated publisher account and its private writable pending/completed/seed roots. Allocate a separate quota for publisher state; do not put it in C1 custody. Use existing receiver retired storage as a read-only source. With all six actual host-visible roots created and destination directories empty and unmounted, run `prepare-publisher-mounts.sh NEW_OUTPUT_DIR RETIRED_SOURCE PUBLISHER_RETIRED PENDING_SOURCE OPTIC_PENDING ACK_SOURCE PUBLISHER_ACK`. The tool writes two new 0600 fstab fragments, never modifies the existing jail definitions or mounts anything. Review jail root ownership, existing fstab entries, source provenance and numeric UID/GID access before merging each fragment into its respective persistent jail configuration. Verify mounted paths with the separate read-only mount preflight. Do not mount publisher database sockets, completed custody or signing roots into OPTIC.

Acceptance sequence: (1) verify source schema/permissions and local peer identity, (2) verify independent keys, mounts and disabled binding enrollment, (3) explicitly initialize the fresh publisher checkpoint only after confirming no previous sequence exists, (4) configure OPTIC projection and explicitly enable the owner-reviewed binding, (5) start the publisher and confirm the first accepted window and exact signed acknowledgment, (6) stop/restart the publisher mid-batch and verify contiguous sequence, exact ordinal coverage, no duplicate observations and unchanged source custody, (7) confirm Engine A/B and findings advance while provider work continues, (8) verify pressure, storage and throughput on C220 before enabling persistent services. Any mismatch or missing retained history blocks acceptance; do not reset or skip custody to pass a test. CI uses disposable databases and synthetic retired receipts; real FreeBSD mount behavior, peer authentication, actual receiver-retired provenance and target performance are separate required gates.
