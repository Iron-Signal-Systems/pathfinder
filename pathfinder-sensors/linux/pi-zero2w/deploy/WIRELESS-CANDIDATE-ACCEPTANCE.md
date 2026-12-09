# Wireless candidate acceptance

The matched pinned Pi/C220 lab deployment passed initial five-stream delivery and relational ingestion, boot activation, and native reboot recovery through receiver settlement on 2026-12-09. See [native evidence](../../../../docs/WIRELESS-INTEGRATION-20261209.md). These procedures are for a new staging/cutover or explicitly approved recovery; do not rerun them on the active installation.

## Canonical deployment contract

The deployment candidate uses the authoritative wirelessv1 record roster:
observations/7, health/2, wifi/1 (explicit cache_read), bluetooth_classic/1,
and bluetooth_le/1. Radio reports are bounded, exact-value summaries;
cache-read time is API report time, not a fresh RF sighting. The combined
bluetooth stream and raw diagnostic wire format are not deployable.
See BACKEND-CONTRACT-RECONCILIATION.md and C220-CACHE-READ-CONTRACT.md.
The pinned C220 base is 3763742d1870fa0d0c9837c2833f7252900e1704.
Use the matching canonical validator and cache-read SQL migration on that
backend; never install the alternate diagnostic schema from this branch.

Independent managed active/release custody feeds the existing shared
streamed sender, mTLS READY receiver and relational A/B. CI validates actual
sender container bytes against the pinned receiver and extended validator,
plus independent PostgreSQL readback. Native deployment remains a separate
gate. No correlation engine is enabled by this candidate.

## Staged package
Build from a clean exact commit on the Mac with
`sh build-wireless-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY`.
The package uses a distinct root and private runtime socket, three radio
lanes, dynamic eligible Ethernet capture, static systemd units, and
SHA256SUMS. It does not install, stop or start services. The configured
Wi-Fi interval, Bluetooth windows, 8-worker ceiling and per-radio release
capacity of 128 MiB are candidate starting values, not measured maxima.
Replace hostname and endpoint/URI/credential paths with site settings.
Create the private candidate PKI checkpoint parent before sender startup.
Do not run alongside the existing collector on the same radio.

## Native installation and cutover gate
The package's `stage-wireless.sh PACKAGE_DIRECTORY EXACT_SHA` is an explicit
root-only staging operation on the Pi. It verifies the fixed checksum roster
and source identity; provenance still depends on obtaining the trusted build.
It derives settings from the live V7 configuration, preserving hostname,
receiver endpoint, TLS identity, trusted CA, CRL policy, capture/storage limits
and the accepted CRL checkpoint snapshot. Only the candidate paths, radio
lanes, automatic interface policy and precise upload registration are changed.
It validates both executables with check-config, places static candidate units,
and does not start, enable, stop or remove services. If staging fails after the
root is placed, leave it intact and review the error; do not blindly delete it.
The original V7 custody root is never moved or deleted.

Do not activate until the matching backend has passed wireless admission tests.
For cutover, stop the existing collector gracefully, leave its sender running
until a fresh complete telemetry snapshot shows zero release and pending
batches and records in both lanes and zero pending containers. Stop the old
sender; retain its root and confirm both old units are inactive. Start the new
collector then sender manually; the sender's preflight waits for collector
custody and socket readiness. Keep the original boot configuration until
native acceptance is reviewed. Do not reboot during this manual candidate
test; static candidate units do not establish persistent boot activation.
Run `sudo sh /var/lib/pathfinder-pi-wireless/inspect-managed-wireless.sh`
after at least two configured publication intervals. Require all five lanes
to settle, no producer failure, current association and healthy resource
counters. A live Bluetooth discovery session is expected while running.
Receiver and independent SoR acceptance are separate from sender settlement.
Rollback requires stopping candidate services and preserving pending custody
for a later compatible sender; review delivery state before stopping them and restoring the old services without
deleting either custody root. Reconcile the newest authenticated CRL
checkpoint before restarting either older sender generation; never
roll back revocation state. Pending candidate custody remains preserved
and requires a later compatible sender to deliver it.

## Explicit cutover commands

For the prior unused staging only, verify the new package manifest before
running archive-inactive-candidate.sh with the exact prior source SHA.
The helper requires both V7 services active, candidate services inactive,
static and never started in the current manager, and a completely empty
candidate custody tree. It archives the root and units without deletion.
Then stage the new package using its exact source SHA. Do not reuse any
nonempty or previously activated candidate.

After independently verifying the deployed C220 matching contract, SQL
constraints, receiver and A/B readiness, the operator must explicitly attest
that acceptance by installing the candidate CONTRACT-INFO as root-owned
0600 backend-acceptance in the candidate root. This is an operator gate,
not a network attestation. Do not create it before the backend checks.
After backend admission and native preflight, run:
```
sudo sh /var/lib/pathfinder-pi-wireless/cutover-wireless.sh I_VERIFIED_WIRELESS_BACKEND_READY
```
This requires the old V7 pair active, gracefully stops its collector, and
checks fresh invocation-specific sender telemetry for a bounded 10-minute
drain. It requires a clean final sender snapshot and imports the latest
authenticated advancing CRL checkpoint before starting the candidate.
Failure stops the sequence; review the printed state and do not rerun
blindly. Both custody roots remain intact. No reboot or boot changes.

After native five-stream delivery and backend A/B acceptance:
```
sudo sh /var/lib/pathfinder-pi-wireless/activate-wireless-boot.sh I_VERIFIED_PI_WIRELESS_END_TO_END
```
This disables V7 boot entries and adds static candidate units to
multi-user.target. Reboot acceptance is a separate test.

For rollback, inspect and drain the candidate where possible, then:
```
sudo sh /var/lib/pathfinder-pi-wireless/rollback-wireless.sh I_APPROVE_WIRELESS_ROLLBACK
```
The script stops the candidate, imports its authenticated advancing CRL
checkpoint into the old configuration, restores V7 boot and runtime,
and leaves pending candidate custody untouched. Any CRL validation
failure blocks restart; resolve revocation state before proceeding.

## Upload registration recovery
The sender authenticates the collector's local Unix peer UID. Loss of
the registration connection closes the corresponding TCP upload, so
the next delivery attempt requires a fresh exact tuple acknowledgement.
The immutable container is retained until a valid receiver settlement.
Late teardown packets and the short interval before disconnect detection
may be retained as ordinary evidence; ambiguous traffic is never broadly
excluded. Delayed native Ethernet enumeration and normal reboot recovery through receiver settlement passed on the Pi. Crash recovery and physical hot-unplug/replug under sustained load remain separate tests.
