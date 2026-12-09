# C220 wireless backend upgrade candidate

Status: reconciled development candidate. The matched pinned C220 runtime passed initial native Pi admission on 2026-12-09; this combined source revision still requires CI and release review. Never reinstall or reapply admission to the active database merely to reconcile Git.

Build from a clean checkout at an explicitly selected commit:

    sh pathfinder-backend/dev/deploy/c220/build-wireless-package.sh EXACT_SHA /absolute/new/stage-directory

Verify BUILD-INFO and SHA256SUMS using the independently recorded manifest digest. From a trusted source checkout invoke `sh pathfinder-backend/dev/deploy/c220/stage-wireless-files.sh PACKAGE EXACT_SHA TRUSTED_MANIFEST_SHA256` on C220 as root after copying the package into a root-owned directory. The stage creates only new immutable runtime directories compatible with the installed rc.d scripts; it never replaces current executables, edits configuration or changes services. No service, jail or database is modified by the builder. Reuse existing receiver, A/B and retention binaries, roles, paths and configuration; do not start another service.

## Offline acceptance sequence

1. Confirm prior V7 acceptance and actual runtime configuration. Record exact deployed checksums, service arguments, database roles and partition tablespaces. Keep an independently restorable database and filesystem backup. Use a disposable database clone and separate READY/proof/state mounts first. Do not reuse live B checkpoint or receiver custody paths for acceptance.
2. Run sql/wireless-preflight.sql read-only on the intended clone. It requires PostgreSQL 18 and the existing V7 admission/floor authority.
3. Apply wireless-v1-retention-fence.sql, wireless-v1-stage.sql, wireless-v1-extract.sql wireless-v1-merge.sql and wireless-v1-cache-read-admission.sql in that order using psql -X -1 -v ON_ERROR_STOP=1. No wireless producer admission yet.
4. Apply wireless-v1-runtime-admission.sql in one transaction with explicit authorization I_APPROVE_WIRELESS_RELATIONAL_ADMISSION and the actual distinct existing writer_role and verifier_role. Never use owner credentials for A/B. Admission grants database TEMPORARY to A only for bounded COPY staging; B independently reads and has no TEMP requirement.
5. Set `wireless_admission: true` in the existing root-owned retention JSON (default false) and start matching maintenance with the existing rc.d service and policy; the explicit -development-wireless CLI flag remains supported for manual runs. Keep max_expirations_per_pass at zero during initial acceptance. Confirm current and ahead-days wireless partitions in configured FAST space. Start matching A/B with -development-wireless in addition to existing V7 relational flags. Existing B mixed and expired flags remain explicit. Start receiver last with -development-wireless in addition to V7 and SoR retirement. All roots remain the existing receiver-owned and B-only writable authorities.
6. On disposable clone verify mixed wired/wireless transport, adaptive A/B, real retirement, late dispositions, reboot, populated storage movement, physical expiration, stable dictionary cleanup, and sustained throughput. Verify Gateway/Pi processing and no regression. Do not enable production sender admission until native acceptance.

## Rollback boundary

Before any wireless traffic, stop admission first and revert service arguments/binaries using the recorded deployment snapshot. Additive schema can remain; do not drop data or rewind any retention floor. Once wireless READY or committed evidence exists, old binaries must not be reinstated without draining/reconciling all wireless originals and preserving retired receipts, B proofs, canonical source and correlation data. If that cannot be proven, keep admission stopped and use the matched new binaries to reconcile or restore the approved whole-stack backup in an isolated environment. Do not blindly restore an older database against newer receiver custody. No automatic destructive rollback.

Native deployment procedure remains subject to reviewed C220 configuration and actual acceptance results; these are staged package instructions.
