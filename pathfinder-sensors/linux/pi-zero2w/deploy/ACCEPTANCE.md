# Raspberry Pi Zero 2 W — V7 deployment and acceptance

Build a source-pinned Linux ARM64 package from a clean checkout with `sh pathfinder-sensors/linux/pi-zero2w/deploy/build-package.sh /absolute/new/stage`. Verify BUILD-INFO, trusted SHA256SUMS and every member. Run inspect-target.sh on the target. This is an isolated development profile, not a general release.

## Resource profile

| Setting | Starting example |
| --- | --- |
| Capture | eth0, socket-scoped promiscuous membership |
| Sender | wlan0, explicit bound TCP and DNS sockets |
| Observation rollover | 250,000 records / 300 seconds / 128 MiB safety |
| Observation release | 1 GiB |
| Health | 60-second sampling, 64 MiB release |
| Bulk / pool | 256 MiB / 8 GiB |
| Free-space floor / settlement reserve | 10 GiB / 32 MiB |
| Capture queue / socket buffer | 4096 / 4 MiB |
| Go producer memory / CPU settings | GOMEMLIMIT=96MiB, GOMAXPROCS=2 |
| Go sender memory / CPU settings | GOMEMLIMIT=48MiB, GOMAXPROCS=1 |

Memory settings are runtime hints, not hard RSS caps. Capacity for the 12-hour backlog target depends on actual traffic and free space. Only observations and health are enabled. Do not activate another schema or profile on the same custody root.

## Prepare and check

Use a private /var/lib/pathfinder-pi-v7 root with bin/config/custody, and separate /var/lib/pathfinder-pi-pki with state. Stage binaries and paired V7 JSON examples as producer.json and sender.json; substitute actual sensor ID, receiver endpoint, server name, URI and trusted certificate paths. Check matching schema/root/floors/reserve/release settings. Verify Ethernet capture and Wi-Fi route, DNS reachability, complete certificate chain/CRL and permissions. Preserve sealed custody and CRL checkpoint.

```sh
sudo /var/lib/pathfinder-pi-v7/bin/pathfinder-sensor observe-managed --config /var/lib/pathfinder-pi-v7/config/producer.json --expected-root /var/lib/pathfinder-pi-v7/custody --candidate-local-only --check-config
sudo /var/lib/pathfinder-pi-v7/bin/pathfinder-sender --config /var/lib/pathfinder-pi-v7/config/sender.json --producer-config /var/lib/pathfinder-pi-v7/config/producer.json --expected-root /var/lib/pathfinder-pi-v7/custody --enable-v7-bulk --check-config
```

Use the paired V7 units from the verified package; do not replace an active unit blindly. Start collector first and inspect capture/health/rollover; start sender only after explicit V7 receiver/SoR admission and registered sensor identity. V7 units support independent restart on failure and explicit operator-approved boot enablement after native acceptance; staging never enables either service. V6 fixtures remain static. V6 compatibility test fixtures must not be started alongside V7. The running lab collector uses a separately reviewed persistent startup configuration; sender boot acceptance is outstanding.

## Acceptance

Verify native ARM collection, record/time/size rollover, interruption/recovery, bound Wi-Fi traffic, receiver receipt, exact A indexing, independent B proof and reclamation. Confirm no unexpected capture of management transport; follow [self-exclusion](SELF-EXCLUSION.md). Preserve evidence during rollback. Check free space, capture drops, queue pressure, pending custody, sender failures and source identity. Native dual-sensor observations are recorded in [operational acceptance](../../../../docs/SENSOR-OPERATIONAL-ACCEPTANCE.md); sustained load, reboot and tier aging are separate gates.
