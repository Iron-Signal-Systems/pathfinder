# Wireless candidate acceptance

Branch-only, no existing Pi, receiver or C220 configuration is modified.

## Contracts

- wifi/1: BSS cache evidence, kernel freshness fields, scan-cycle identity,
  nullable typed facts, raw BSS/IE bytes and ordered IE identifiers/values.
- bluetooth/1: Linux management discovery events, native address type,
  transport, nullable RSSI, flags, raw EIR and ordered element identifiers/values.
- Sensor identity, kernel boot ID, acquisition ID and source timestamps are
  preserved. Cache reads are not fresh RF sightings and discovery events are
  not unique devices or individual air packets.
- The existing packet observation and health schemas are unchanged.

## Data path

Independent radio producers -> existing per-lane active writer/release spool
-> existing bounded durable container pool -> mTLS streaming bulk receiver
-> immutable READY -> bounded C1-A typed COPY -> independent C1-B original
read and read-only exact ordered SQL comparison.

The SQL parent tables are sensor_wifi_bss and sensor_bluetooth_discovery.
Each has deterministic record UUID, sensor/batch foreign key, source ordinal,
nanosecond timestamp, boot and acquisition identity, typed fields and raw
radio bytes (bytea and ordered arrays, no raw JSON/JSONB fallback).

## Activation order

1. Complete CI and disposable PostgreSQL integration/negative acceptance.
2. Apply wireless-candidate-admission.sql transactionally to an isolated
   pathfinder_c1_clone after V7 admission with explicit writer/verifier roles.
3. Receiver: explicit --development-wireless in addition to V7 bulk gates.
4. C1-A and C1-B: --development-wireless in relational mode.
5. Producer: V7 candidate plus --enable-wireless-bulk and an explicitly
   designated root and private upload registration socket.
6. Sender: matching producer root/configuration, wireless_admission=true,
   --enable-v7-bulk and --enable-wireless-bulk.
7. Verify authenticated READY, exact A counts and independent B row proof,
   duplicate replay, malformed/mismatched sensor rejection and outage recovery.

After receiver/A/B acceptance, explicitly add --wireless-verified-retirement
to B and the receiver to enable normal verified transport-copy reclamation.
Daily UTC partitions are provisioned by existing maintenance; historical missing days defer A with a durable demand rather than losing READY. Verified closed partitions use existing tier relocation. Age-based database expiry is not yet enabled.
Wireless admission floors stay at negative infinity.
Do not use this schema activation on production or overwrite deployed V7
custody. Bluetooth and Wi-Fi acquisition hardware has been tested; the
new integrated runtime and SQL path have not yet been tested on the Pi/C220.

## Staged package
Build from a clean exact commit on the Mac with
`sh build-wireless-package.sh EXACT_SHA ABSOLUTE_NEW_DIRECTORY`.
The package uses a distinct root and private runtime socket, both radio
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
after at least two configured publication intervals. Require all four lanes
to settle, no producer failure, current association and healthy resource
counters. A live Bluetooth discovery session is expected while running.
Receiver and independent SoR acceptance are separate from sender settlement.
Rollback requires stopping candidate collector and draining candidate sender
where possible, then stopping it and restoring the old services without
deleting either custody root. Reconcile the newest authenticated CRL
checkpoint before restarting either older sender generation; never
roll back revocation state. Pending candidate custody remains preserved
and requires a later compatible sender to deliver it.

## Explicit cutover commands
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

After native four-stream delivery and backend A/B acceptance:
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
excluded. Native hotplug and actual restart recovery still require Pi
acceptance.
