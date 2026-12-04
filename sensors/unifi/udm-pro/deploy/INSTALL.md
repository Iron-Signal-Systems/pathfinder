# Managed Pathfinder UDM-Pro deployment — development package

This package is **not authorized for live deployment yet**. The managed runtime transports V5 observation records; V6 remains experimental. It does not replace the legacy ring automatically. RP1 is unchanged.

## Package and target checks

Build on a clean, trusted source checkout using `sh deploy/build-package.sh /absolute/new/stage` from the sensor module. Output is Linux ARM64 with two binaries, two service units, paired example JSON, source commit and SHA256SUMS. Verify the exact source commit and trusted package digest out of band; SHA256SUMS alone is not publisher authentication.

The proposed native supervisor is systemd. On the actual UDM-Pro, confirm architecture, systemd availability/version, filesystem persistence and the intended data mount before staging. The proposed path is /data/pathfinder-managed; it is not a verified existing target directory. Confirm realpath, filesystem identity, available bytes, mount behavior across firmware upgrades/reboots, and existing sensor process/service names. Do not move or delete the existing ring. Do not run two packet collectors against the same observation scope during an acceptance run.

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

The package is a development staging artifact. Receiver-side client revocation, automatic enrollment, target install/rollback scripts, complete V6 backend support and full device acceptance are still required.
