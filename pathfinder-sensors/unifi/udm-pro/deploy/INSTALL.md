# UDM-Pro V7 managed deployment

Scope: source-pinned Linux ARM64 development package, explicitly authorized V7 receiver and relational A/B backend. The package builds without installing or starting services. No automatic enrollment or firmware-independent installer is claimed.

## Stage and validate

From a clean checkout, run `sh deploy/build-package.sh /absolute/new/stage` from the sensor directory. Review BUILD-INFO, verify SHA256SUMS against a trusted digest and all packaged files with `sha256sum -c SHA256SUMS`. Run `sh discover-target.sh` on the actual target. Verify the /data mount, available space, capture interfaces, service registrations and actual lease source. Do not use placeholder endpoints or lease paths.

The fresh managed root is /data/pathfinder-managed, with private bin, config, pki, pki-state and custody directories. Stage the two binaries and root-controlled producer.json and sender.json using the packaged examples. Keep keys private. The sensor ID, root, observation schema, free-space floor, settlement reserve and per-lane release limits must match between producer and sender. Verify receiver trust, client URI mapping, complete CRL and checkpoint state. Never relabel or discard existing sealed evidence to make an installation pass.

## Profile and limits

Examples enable observations=7, conntrack=1, identity=1 and health=2. The example 250,000-record / 300-second / 128 MiB safety rollover and 256 MiB bulk envelope are conservative compatible starting values, not a claim that they are the current device's effective settings. Record, byte and timer bounds are configurable; leave room for the bulk envelope and compressed staging pool. Match receiver limits before increasing them. The Gateway example has a 200 GiB filesystem free-space floor, 64 MiB settlement reserve, 2 GiB per-lane release limit and 20 GiB sender pool; size these to available storage and outage goals. A 12-hour target is not guaranteed capacity.

## Guarded installation

Run the packaged install-services.sh with the trusted SHA256SUMS digest and each explicit action: plan, probe, register, activate. The installer requires fresh unit registrations, a verified private directory layout and interactive approvals. It never overwrites a live unit or accepts unexpected overrides. The V7 producer requires the existing explicit `--candidate-local-only` flag and the V7 sender requires `--enable-v7-bulk`; the producer flag names the capture gate, not a prohibition on the separately authorized sender. The sender must not start against a receiver without V7 admission.

Offline config checks run with the same flags as the packaged units. Registration does not start services. Activation starts the two verified units but does not enable boot startup. Only after native acceptance may the operator enable the exact reviewed services. Rollback stops/removes only exact verified registered units; custody, configs, PKI and binaries survive.

## Existing development Gateway

The live device was activated using source-pinned V7 binaries and explicit systemd overrides for the managed producer and sender; do not run the fresh registration installer over it. The effective running config takes precedence over examples. Inspect `systemctl cat pathfinder-managed-sensor.service pathfinder-managed-sender.service`, both process arguments and producer/sender telemetry. Confirm receiver ACK, A commit, B readback and custody retirement. Review current [native acceptance](../../../../docs/SENSOR-OPERATIONAL-ACCEPTANCE.md) before declaring a release.
