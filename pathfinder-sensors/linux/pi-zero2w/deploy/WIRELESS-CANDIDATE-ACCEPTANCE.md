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
