# OPTIC revision 29 threat-only C220 acceptance

Status: candidate gates, not evidence of a live PASS. No automated deployment, service restart, dataset deletion, feed activation, or main merge authorized by this document.

## Before upgrade

1. Record exact installed binary/source SHA and PostgreSQL revision; take a consistent backup of the independent OPTIC database, artifact custody, receipts, configuration and resource keys. Verify restore procedure. Do not back up or modify Pathfinder SoR as part of this change.
2. Verify receiver, A/B verification, C correlation and FI are healthy; take comparable baseline CPU, memory, I/O and ingest-throughput measurements under representative load.
3. Confirm retired publisher is stopped and not enabled at boot, its handoff mounts are disconnected, SoR publisher login cannot connect, and all OPTIC projection bindings are disabled. Preserve existing experimental data. Stop OPTIC acquisition gracefully and disconnect clients. Use upgrade-existing.sh plan before apply; do not apply until current CI passes and backup is verified.
4. Preserve the approved provider configuration and schedule. Version 1 foundation remains compatible; new deployments use version 2 with explicit maintenance and no correlation policy. Do not rewrite the installed config automatically.

## After controlled upgrade

Run the packaged report-threat-status.sh as root inside pathfinder-optic. It is read-only and does not contact providers. Retain timestamped output at each measurement. Require revision 29, existing provider approvals intact, no active projection binding and no retired runtime execution grants. Row estimates are diagnostics, not exact acceptance proof.

| Gate | Evidence required |
|---|---|
| Provider acceptance | Each approved collection reaches successful retrieval, accepted job and reconciled snapshot. Count and source metadata agree; verify nonempty real artifacts and preservation digest. KEV CSV release freshness remains explicitly UNVERIFIED, not FRESH. |
| Deduplication | Compare unchanged real snapshot deliveries; no extra canonical version or new lifecycle transition unless provider semantics changed. Confirm no growth in retired work or observations across equivalent measurement intervals. |
| Restart recovery | Stop/start only OPTIC at a controlled boundary; validate receipt/schedule replay and no duplicate acceptance. |
| Retention | Prove eligible stage/source/obsolete/dictionary/artifact reclamation against configured limits using disposable fixtures, then observe natural eligible operations on C220. Active listed intelligence, pinned evidence and pending custody stay protected. Do not shorten live retention to manufacture PASS. |
| Independence | Compare host and Pathfinder/FI throughput before, during and after active provider acquisition/processing. Record measured degradation and agree an acceptable tolerance before approval; no invented threshold. |
| Upgrade safety | Verify new binary and exact revision, restricted role, package manifest, shutdown and rollback documentation. Retired publisher must not ship or be re-enabled. |

No new provider activation, external integration, production acceptance or main merge until explicit evidence and review. The three-commit-behind status must be reconciled against main before a merge; resolve conflicts on a reviewed branch and rerun all gates.

Revision 29 rejects empty snapshots when a collection already has listed intelligence. The scheduler records a durable collection-local proof block; prior membership remains intact. A zero-record initial snapshot alone is not adequate for live acceptance. Inspect any block and verify provider custody before an owner-authorized recovery; do not automatically clear it.

Before physical retirement, follow [retired custody archival gates](RETIRED-CUSTODY-ARCHIVE.md). Run the read-only inventory from the verified package; retain its output with the upgrade backup and restore proof.
