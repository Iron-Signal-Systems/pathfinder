# Retained backend — isolated acceptance package

This is a **fresh-clone-only candidate**, not an upgrade of the currently running C220. Do not reset the existing database, reuse existing READY, retire old evidence, change live firewall/PKI, or start services from this package. The existing runtime and custody remain intact. The build never installs or enables anything.

## Build and verify

From a trusted clean checkout at the full approved commit, invoke `sh build-retained-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY`. Obtain the printed SHA256SUMS digest from the trusted build separately from the transferred package. Verify using a trusted checkout copy of `verify-retained-package.sh PACKAGE EXACT_SHA TRUSTED_MANIFEST_SHA256`. Exact file roster and digests, no symlinks or extras. SHA256 integrity is not a code signature. Keep package root-owned and non-writable by other users before staging.

Three FreeBSD amd64 executables and six disabled startup definitions are included. SQL-ORDER is the exact fresh schema sequence tested in CI. No automatic installer, role activation, secret generation or destructive migration is included.

## Database prerequisite

Require a separately authorized empty PostgreSQL 18 instance/database named pathfinder_c1_clone. Never use the existing populated clone or a second database with that name in the same instance. A separately isolated PostgreSQL cluster is required if the existing clone remains running. Explicitly provision pathfinder_app NOLOGIN and the empty pathfinder schema, and pathfinder_correlation schema (compatibility namespace). Run each listed SQL file transactionally with psql -X -1 -v ON_ERROR_STOP=1 against the empty candidate only. Stop on the first error. Run retained-preflight.sql after schema application and before enabling logins. Register actual sensor roster separately. Keep the seven-family admission trigger enabled. Do not apply old wireless runtime grants or relax metadata constraints.

## Required filesystem and identity acceptance

Dedicated non-root OS identities pf_retained_receiver, pf_retained_a, pf_retained_b, pf_retained_c, pf_retained_reclaim, pf_retained_maintenance. Explicit peer mappings to matching five PostgreSQL roles, no password/network fallback. Enable LOGIN only after testing privilege isolation and denying live database access. Grant maintenance CREATE only on the three configured tablespaces. Actual group IDs and nullfs mount paths must be verified on target; never assume current live mount paths are safe for this candidate.

Receiver owns fresh READY (0750); B owns B proof root (0750); C owns C completion root (0750). Files 0440. Receiver sees B/C read-only, SoR reads READY read-only. A, reclaimer and other consumers have read-only access to proof directories; only B and C can publish their respective proof files. Verify actual access as each user, including negative write tests. Separate 0700 state directories; root-owned 0555 executable and root-controlled config. Use example JSON only after filling verified roster and contract from preflight. Preserve receiver CRL state; use dedicated approved mTLS endpoint and certificate trust. No shared existing READY epoch.

## Gates before activation

Native populated partition movement/expiration; historical partition demand and late-original handling; complete authenticated receiver-to-C runtime test; proof cleanup lifecycle; real FreeBSD startup/stop and peer/mount acceptance; storage headroom and backlog acceptance on C220. Do not enable expiration or deploy against existing evidence until these pass. Configured target retention 7/14/90, initial worker and maintenance budgets are adjustable. No measured throughput for this candidate yet. Target 50k source records/sec with realistic simultaneous capture, indexing and maintenance.
