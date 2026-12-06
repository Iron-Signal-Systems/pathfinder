# Independent cold archive verification

Development library only. The verifier is a separate authority from writer and B. Provision a separate service identity and proof root (0750), with read-only READY and cold mounts. The writer must not write verifier proofs. The receiver will read proof roots read-only. No deployment or permission changes in this commit.

Inputs: stable READY key, independently pinned receiver receipt, and canonical manifest SHA256 supplied after the writer's successful publication/directory fsync barriers. The durable writer completion feed (see WRITER-COMPLETION-FEED.md) preserves that pin across restart and reconciles uncertain publication; a visible cold directory alone is not a durable publication event. ManifestDigest is a helper on a returned writer manifest, not a proof of durability.

Verifier independently validates the manifest against the receipt, compressed and restored lengths and hashes, exact NDJSON termination/count, wire schema and identity for each record, and observed bounds when supplied by the receipt. It retains at most a bounded incomplete record and does not materialize a restored batch. It rechecks the manifest and receipt before publishing a deterministic proof via no-replace link and directory fsync. A retry verifies the payload again; a conflicting existing proof fails closed. A proof is evidence of a successful readback at that time, not proof against future media corruption. Historical integrity scrubs and operational recovery policy remain separate work.

Proof binds receipt SHA256, manifest SHA256, original and encoded SHA256/bytes, records, key, version. A digest is not a signature; filesystem trust boundaries and independently provisioned roles are mandatory. Never substitute this proof for B. Neither writer publication nor archive proof alone authorizes READY or relational detail deletion.

Remaining: durable feed acknowledgment and reclamation, service discovery and reconciliation (avoid repeated historical scans), proof root startup cleanup, catalog schema/transaction, receiver dual-proof retirement and recovery policy, actual cold pool acceptance. No existing receiver deletion path changed.
