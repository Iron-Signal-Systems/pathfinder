# C220 development live archive integration

Use source-pinned live package after isolated native acceptance. Replaces the current receiver executable in its existing runtime directory, preserving TLS/CRL/identity settings, READY, A/B, existing relational evidence and checkpoint state. Provision a network-disabled archive jail, warm socket-only PostgreSQL 18 cluster, cold originals and fast feed state. Read-only READY and receiver proof mounts; distinct archive service identities with shared existing reader group. No fixture executable in live package. No B proof fabrication. Existing already-retired legacy evidence is not retroactively archived. Legacy interrupted retirements block cutover. Do not restart old receiver after new policy marker. If cutover fails, inspect retained state and logs; no automatic destructive rollback. Native functional and first live delivery acceptance passed on C220. Sustained throughput and reboot recovery remain target acceptance. Physical relational tiering and correlation are not part of this cutover.

Run on host root from trusted package with independently pinned manifest digest:

    sh /absolute/package/integrate-live.sh /absolute/package EXACT_SHA TRUSTED_MANIFEST_SHA256

The script stops only the receiver for replacement; sender retains backlog normally, A/B remain running. Starts archive roles and new receiver, reports live status. Paths and effective flags validated; unexpected state fails closed. No data deletion outside governed receiver retirement and normal feed cleanup.

## Persistent startup

After live processing acceptance, run enable-live-boot.sh as host root. It verifies the active policy, all seven service states, persistent and active nullfs mounts, dataset sync, actual rcorder (catalog after archive PostgreSQL) and nonempty verified catalog. It enables the four archive services in their existing rc.conf.d files and appends only the archive jail to the host's existing explicit jail_list. No restart, rebuild or reset. Existing jail order remains intact; receiver and archive mounts use persistent host roots, so a later archive start merely delays retirement. The host must include /etc/jail.conf.d/*.conf. Full reboot and sustained workload still require target acceptance. Do not use the old receiver after tiered policy activation.
