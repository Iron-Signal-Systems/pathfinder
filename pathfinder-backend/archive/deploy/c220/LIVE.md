# C220 development live archive integration

Use source-pinned live package after isolated native acceptance. Replaces the current receiver executable in its existing runtime directory, preserving TLS/CRL/identity settings, READY, A/B, existing relational evidence and checkpoint state. Provision a network-disabled archive jail, warm socket-only PostgreSQL 18 cluster, cold originals and fast feed state. Read-only READY and receiver proof mounts; distinct archive service identities with shared existing reader group. No fixture executable in live package. No B proof fabrication. Existing already-retired legacy evidence is not retroactively archived. Legacy interrupted retirements block cutover. Do not restart old receiver after new policy marker. If cutover fails, inspect retained state and logs; no automatic destructive rollback. Native provisioning and live throughput remain target acceptance. Boot enablement unchanged until operator validates continuous processing. Physical relational tiering and correlation are not part of this cutover.

Run on host root from trusted package with independently pinned manifest digest:

    sh /absolute/package/integrate-live.sh /absolute/package EXACT_SHA TRUSTED_MANIFEST_SHA256

The script stops only the receiver for replacement; sender retains backlog normally, A/B remain running. Starts archive roles and new receiver, reports live status. Paths and effective flags validated; unexpected state fails closed. No data deletion outside governed receiver retirement and normal feed cleanup.
