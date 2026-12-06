# Managed Pathfinder UDM-Pro deployment — development package

This is a pre-release development package, not blanket authorization for live installation or production release. The managed producer and sender are integrated in main and pass CI, including receiver integration. The managed observation lane uses schema 6; conntrack and identity use schema 1, and health uses schema 2. Gateway is running the managed development profile with observation write coalescing and immediate release discovery, as documented in [PR #8](https://github.com/Iron-Signal-Systems/pathfinder/pull/8). The current operational reference is that running profile; these improvements are integrated in main and pass repository CI. Full device and production acceptance remain open. Existing deployments require explicit change approval; this fresh-install procedure does not replace or remove legacy or managed custody.

## Package and target checks

Build on a clean, trusted source checkout using `sh deploy/build-package.sh /absolute/new/stage` from the sensor component root. Output is Linux ARM64 with two binaries, two service units, paired example JSON, source commit and SHA256SUMS. Verify the exact source commit and trusted package digest out of band; SHA256SUMS alone is not publisher authentication.

The managed service supervisor is systemd. On the actual UDM-Pro, confirm architecture, systemd availability/version, filesystem persistence and the intended data mount before staging. The package uses /data/pathfinder-managed; verify the actual target directory and mount before each new installation. Confirm realpath, filesystem identity, available bytes, mount behavior across firmware upgrades/reboots, and existing sensor process/service names. Do not move or delete the existing ring. Do not run two packet collectors against the same observation scope during an acceptance run.

## Fresh staging only

Use an operator-owned private directory layout:

    /data/pathfinder-managed/bin/
    /data/pathfinder-managed/config/
    /data/pathfinder-managed/pki/
    /data/pathfinder-managed/pki-state/
    /data/pathfinder-managed/custody/

All five directories and their parent must be real directories, root-owned and mode 0700. Binaries must be executable and root-owned, configuration/private key mode 0600. Provision PKI using approved enrollment, not this package. Use the actual hostname, approved interface and DHCP lease path, exact receiver endpoint and registered URI SAN. The examples contain placeholders and are not runnable defaults. Match release limits and volume policies across the two configs. The service definitions intentionally run as root for this prototype's shared private custody namespace; sender capabilities are empty and network address families restricted. A separate service UID/ACL design remains a later hardening gate.

The package's files are staged only; this document does not supply an automatic overwriting installer. Do not copy units into /etc/systemd/system until the preflight and acceptance approval. Neither unit has a Requires= or BindsTo= dependency on the other. The sender has ordering only and retries startup if producer origins have not been initialized. The sender service intentionally does not run strict offline credential preflight on every restart: its own runtime must be able to recover an expired cache via configured CRL acquisition. Initial installation preflight is mandatory.

## Offline preflight (on target, after staging)

    /data/pathfinder-managed/bin/pathfinder-sensor observe-managed --config /data/pathfinder-managed/config/producer.json --check-config
    /data/pathfinder-managed/bin/pathfinder-sender --config /data/pathfinder-managed/config/sender.json --producer-config /data/pathfinder-managed/config/producer.json --check-config

Expected PASS markers explicitly indicate no capture/network/custody activation. These checks validate configuration and local credential material, not actual interface availability, mounted storage durability, receiver authorization or live TLS connectivity. Validate the actual unit syntax with systemd-analyze verify on the target. Check journald retention limits before service activation. Unit stop timeouts are initial defaults, not measured drain guarantees; filesystem stalls may exceed them.

## Acceptance and rollback gates

After explicit approval and verified legacy collector shutdown, install the new units with no replacement of existing service files; daemon-reload; start the managed sensor first, then the sender. Confirm four producer origins, live collection, sender mTLS, durable READY receipts, exact replay, queue/coverage metrics, storage pressure and service restart. Do not enable at boot until acceptance. Rollback stops the new collection and sender, retains all managed custody and PKI checkpoint artifacts, and restores the prior approved service without deleting either evidence history. Do not silently change origin roots or checkpoint directory. No backend SQL or schema changes are included.

The package is a development staging artifact. Automatic enrollment, full device acceptance and receiver-side CRL retrieval and checkpoint hardware acceptance are still required. Controlled install/rollback scripts and isolated continuous V6 backend support are present.

## Controlled registration and isolated activation

The package includes install-services.sh. Its only supported target is Linux ARM64 with systemd PID 1, a non-root-filesystem persistent data mount, GNU core utilities, flock and systemd-analyze. The script requires existing private operator-staged directories, binaries byte-identical to the package, explicit private configuration, and the independently obtained SHA256SUMS digest. No files are staged into custody by the script. From a trusted source, obtain the SHA256SUMS digest and supply it to each invocation (do not trust a digest transported alongside an untrusted package).

    sh install-services.sh plan PACKAGE EXPECTED_SHA256SUMS_DIGEST
    sh install-services.sh probe PACKAGE EXPECTED_SHA256SUMS_DIGEST
    sh install-services.sh register PACKAGE EXPECTED_SHA256SUMS_DIGEST
    sh install-services.sh activate PACKAGE EXPECTED_SHA256SUMS_DIGEST
    sh install-services.sh rollback PACKAGE EXPECTED_SHA256SUMS_DIGEST

Plan does not write service registrations. Register requires typed approval, refuses existing unit names/aliases and uses no-replace publication; a normal registration failure removes only units created by that attempt. Activate requires separate typed approval and explicit operator verification that legacy collection has stopped; the script cannot discover every legacy or manually launched capture process. It verifies exact unit fragments and absence of drop-ins, starts producers first and checks process state, never enables boot startup. Process-active is not evidence acceptance. Rollback requires typed approval, verifies managed unit identities, stops and disables only those units, removes their registrations and retains all binaries/config/PKI/evidence. It does not start or alter the legacy collector. Power loss or SIGKILL during registration can leave a partial registration that requires inspection; do not rerun register blindly. No live activation is authorized by this development package. The dedicated mount gate, root ownership, exact paths and systemd support must be confirmed on the device; no compatibility with UDM firmware upgrades is claimed.

## Selected device acceptance writer

The selected managed development profile uses serial hard-link publication; the other modes remain isolated comparison paths. All four independent lanes in the deployment example use `link_releases: true`, `pipeline_releases: false`, with illustrative bounded admission wait/retry values of 1000/25 ms. This preserves one active or sealed identity per lane (origin/1), avoids a second raw payload write, and requires complete independent sender proof before compressed custody is accepted. Live managed record/time rollover uses the accepted-input digest and sealed inode/header identity; recovery retains full source validation. Existing configurations without either switch retain serial-copy behavior. The asynchronous pipeline is still available for isolated development comparisons, not selected for device acceptance. Verify active and release directories are on the same filesystem and support hard links; do not silently fall back to copying. No conversion or deletion of existing evidence is authorized. Existing origin/2 pipeline custody cannot be reopened by merely turning pipeline off; retain and drain it with its matching mode or use a separately approved migration. No live deployment is authorized by this package.

## Read-only target discovery

Before staging, run `sh discover-target.sh` from the trusted, source-pinned package or checkout on the UDM-Pro. The script reports platform and required tools, data mount and available capacity, existing managed directory ownership/mounts, interface names/state/MTU, Pathfinder service registrations/process executable names, and existing candidate lease paths (no lease contents). It does not print private keys, certificate contents, process command lines or environment variables; review hostname and paths before sharing the output. It does not create files, change services, invoke network requests or start capture. PASS means only that the read-only platform/mount/namespace gates passed. Hard-link support, reboot persistence, correct packet capture scope, actual lease file, legacy shutdown, PKI and receiver connectivity remain separately verified. No installation or activation is authorized. BLOCKED is a diagnostic result, not permission to modify target storage or services.

## Controlled storage probe

After offline staging and before registration, run the `probe` action and type `PROBE_PATHFINDER_STORAGE`. It uses the existing verified package/configuration/mount preflight and requires both managed unit registrations absent. It creates a uniquely named temporary directory under the managed root (outside custody), writes a fixed non-evidence marker, synchronizes the file and directories, hard-links it across two subdirectories, checks device/inode and link counts, unlinks the original and checks the remaining exact bytes. It removes only its own named test files and directories. GNU-compatible `sync FILE` support is required. On any normal failure it attempts bounded cleanup and fails closed; sudden power loss or SIGKILL can leave an isolated `.storage-probe.*` directory for operator inspection. No service registration, capture or receiver traffic occurs. PASS demonstrates the tested mount's link/unlink and sync calls succeeded, not persistence through power loss or firmware updates. Actual active/release paths must still share a filesystem; no fallback to copying or automatic mode change is authorized. Perform this once before registration, not during live collection.

## Managed deployment wire profile

Managed producer and sender both bind the observation lane to schema 6; conntrack/identity remain 1 and health remains 2. There is no V5 fallback or runtime version selector for managed deployment. Use a fresh managed custody root; existing lane bindings and the sender pool check reject historical V5 observation artifacts. Preserve old custody separately; do not remove evidence to force startup. The transport library still supports V5 for historical replay and tests. The receiver must explicitly support V6 and the complete backend acceptance must pass before activation.

## Managed storage and delivery profile

The packaged examples select the linked serial producer profile, independently configurable record/time rollover (1,000,000 records or 300 seconds per lane), 1 GiB exceptional raw safety ceiling, 4 GiB maximum streaming container, one sender worker, 20 GiB logical compressed pool, 200 GiB free-space floor, and 12-hour backlog target. The pool includes receipt reserves and framing, not just encoded bytes. Each raw release lane initially has a separate 2 GiB allowance; active and temporary storage also consume real filesystem headroom. Verify the actual data volume and peak reservations before activation. The shared volume policy is bound on disk; changing it requires coordinated offline policy reconciliation, not merely editing one config. No age-based eviction is authorized. Backlog reports distinguish staging age from source event time and report an observed staging-rate estimate, not a guaranteed outage tolerance. A partial snapshot or zero measured staging rate is not proof that the target is met. A full pool retains raw releases and surfaces backpressure; capture may eventually be degraded if available storage is exhausted.

### Independent producer and sender timers

The current Gateway development profile uses independent producer rollover after 1,000,000 records or 300 seconds per lane, subject to byte limits. The sender scans completed raw releases at `rollover_seconds: 1`, prepares durable compressed custody and polls prepared containers at `poll_seconds: 1`. `retry_seconds: 5` governs failed transfer retry; one delivery worker is configured. These are separate timers; one-second discovery is a scheduling target, not an end-to-end latency guarantee.

The integrated managed sender example uses `rollover_seconds: 1` and `poll_seconds: 1`. The release-discovery cadence also governs receipt compaction. Existing installations require explicit configuration validation and approved application before restarting only the sender. Verify the exact binary and configuration on the target before any install or upgrade.

### Current observation write coalescing

The Gateway development profile uses `observation_write_bytes: 65536` (64 KiB) for the serial linked observation lane. The optional setting in the live-tested code supports 4096–262144 bytes; omitted or zero disables it. The existing queue is drained opportunistically up to 64 records without waiting for more traffic; records retain their individual encoding, ordering and batch boundaries. A complete filesystem write is required before counting records as accepted. An individually bounded record larger than the target is written alone. Writes split at every original record, byte or time boundary. Capacity timeouts retain single-record discard accounting and exact encoded retry bytes. Short or uncertain writes poison the writer and prevent publication or retry of that operation. No additional unsynced userspace queue, worker, wire schema change or sender change is introduced. Sync and final durable sealing are unchanged. `PATHFINDER_CAPTURE_WRITES` reports accepted records and payload write calls, excluding metadata and header I/O. Compare metric deltas over equal traffic windows; grouped writer latency describes a group, not one record. Existing installations must explicitly enable the setting. The integrated package supports this setting; no automatic installed configuration change is implied.

### Active evidence synchronization

The example sets `sync_seconds` to 15 independently for each of the four producer lanes. Values such as 5, 10, 15, or 30 seconds are suitable for development measurements; the existing configuration validator permits positive intervals no longer than the lane rollover interval. Periodic synchronization in serial mode runs outside the active writer mutex, with at most one operation in flight per file. Rollover and shutdown join outstanding synchronization and require final durable sealing before publication. This interval is a synchronization scheduling target, not a guaranteed maximum power-loss exposure. Actual durability depends on filesystem/device completion and write latency. Existing deployments must explicitly update their own producer configuration; installing a new binary does not overwrite it.
