# Development and build

Development tools, shared backend acceptance, and the source-pinned C220 package. No deployed service or evidence is changed by this layout.

## Cleanup acceptance

The supported C220 package is [the retained backend package](deploy/c220/RETAINED-DEPLOYMENT.md). Build the exact reviewed source per supported target, preserve source and package hashes, and record native installation, lifecycle, data integrity, outage recovery, and resource/performance results. CI success alone is not native acceptance. Existing target acceptance covers the C220 backend (and separately Optic), UDM-Pro, and Raspberry Pi Zero 2 W. Orange Pi is a separate new hardware qualification and does not block acceptance of the existing targets. Do not activate a replacement or change protected main without operator approval.

## Retired volatile RAM transport

The former separate RAM work/receipt transport and mount probe have no retained-service callers. The receiver now preserves original READY custody; independent B and C publish their respective proofs, and reclamation requires both terminal authorities. The old transport, probe, FreeBSD-specific experimental mount gate and transport-specific tests are removed, not maintained as alternate implementations.

Retain current regression coverage through `TestRetainedMutualTLSBulk` (authenticated intake, exact custody, replay and V6 rejection), `TestRelationalTerminalLifecyclePostgres` (independent A/B/C progression, denial of premature retirement and reclaim, exact proof disposition and durable replay rejection), `TestRelationalSlotConcurrentPostgres` (concurrent conservation and terminal coverage), and `TestRetainedPeerRuntime` (dedicated role authority). These tests cover current interfaces rather than emulating the retired RAM protocol. Native FreeBSD mount and permission acceptance remains required by [the retained deployment contract](deploy/c220/RETAINED-DEPLOYMENT.md). Shared bundle, commit and frozen-replay helpers are not classified by this change.

The former in-memory family scheduler and dispatcher have also been removed. Remaining isolated clone recovery fixtures submit the exact reconstructed original reference directly and check the returned commit identity; shared commit acknowledgement validation remains independently tested. Neither the old scheduler nor dispatcher owns the current retained A/B/C worker pools. Current scheduling and reclamation coverage remains in the retained continuous, slot concurrency and terminal lifecycle tests.

The predecessor inter-jail HTTPS control endpoint, client and nonce replay fence are removed. Their only remaining callers were disposable PostgreSQL regression fixtures. Those fixtures now invoke independent processors directly, retaining the lost-response/restart, exact replay, conflicting-original and concurrent SQL collision assertions. The active receiver's mutual TLS, registered sensor identities, CRL validation and exact custody replay remain governed by its own tests, including `TestRetainedMutualTLSBulk`; the retained local PostgreSQL role and proof boundaries remain covered by the retained peer and terminal lifecycle gates. Removal of the inactive control endpoint does not relax those boundaries.

The unused single-record serialized handoff and cross-jail group publication path are removed. Remaining temporary bundle fixtures retain exact size, digest, identity, source projection and unsafe-directory checks for the isolated SQL regression path; they are not used to transfer retained evidence between active services. The active receiver custody and native stage proof validation are unchanged.
