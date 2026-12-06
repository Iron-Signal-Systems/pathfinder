# Raspberry Pi Zero 2 W — candidate deployment and acceptance

The Linux ARM64 binaries are shared with UDM-Pro; no fork of the packet
decoder or sender. These are source-controlled templates, not a released
package and not permission to install. V6 is for end-to-end transport
tests against an explicitly approved receiver; V7 is local-only. Do not
run both capture services, or any existing overlapping collector, at
the same time. V7 has an explicitly gated bulk sender candidate. Do not activate it until the receiver and SoR support V7. The static units are not boot-enabled.

## Starting resource profile

| Setting | Value |
|---|---|
| Capture / sender | eth0 / wlan0 |
| Promiscuous | Socket-scoped, enabled |
| Enabled lanes | Observations and health |
| Requested socket buffer | 4 MiB |
| Observation queue | 4096 |
| Coalescing | 64 KiB |
| Observation rollover | 250000 records / 300 s / 128 MiB safety |
| Sync | 15 s |
| Observation / health release capacity | 1 GiB / 64 MiB |
| V6 streaming bulk / pool | 512 MiB / 8 GiB |
| Minimum free space / settlement reserve | 10 GiB / 32 MiB |
| Go soft heap targets | Producer 96 MiB, sender 48 MiB |
| GOMAXPROCS | Producer 2, sender 1 |
| Backlog objective | 12 h, subject to measured traffic and compression |

These are initial tuning values, not measured throughput or hard RSS
guarantees. GOMEMLIMIT is a soft runtime target, not a process cap.
The kernel may double or clamp SO_RCVBUF; measure the actual value.
No hard systemd memory limit is imposed before measurement because OOM
termination can interrupt custody. Root service identities are retained
for the current shared private custody design; the sender has only
CAP_NET_RAW for socket binding, not CAP_NET_ADMIN. No changes to routes,
VLANs, global interface flags, firewall, SD partitioning or boot services.

## Build and offline staging

From a clean authorized branch checkout run
`sh pathfinder-sensors/linux/pi-zero2w/deploy/build-package.sh /absolute/new/stage`.
Use the required Go 1.27.4 toolchain; compare BUILD-INFO to the approved
commit and verify SHA256SUMS with an independently obtained manifest
digest. Checksums alone do not authenticate the package. This does not
register units or create custody on the Pi.

Run the read-only inspect-target.sh on the Pi. Confirm actual SD free
space, persistent writable filesystem, real paths, architecture and
service conflicts. Unlike UDM-Pro, an explicitly approved Pi root
filesystem is acceptable; never assume a separate data mount exists.
Check hard-link and file/directory fsync support in an isolated sibling
probe before using custody; never probe inside existing evidence.

Use fresh private root-owned directories under the selected
/var/lib/pathfinder-pi-v6 or /var/lib/pathfinder-pi-v7, mode 0700, with
bin and config subdirectories. V6 also needs pki and pki-state, with
approved client certificate and key, CA and current signed CRL.
Configuration and private key mode 0600. Replace hostname and all PKI
and receiver placeholders with authorized values; do not invent a
native VLAN or automatically enroll credentials. The root/custody paths
must agree exactly with the selected unit. Do not reuse an existing V6
root for V7. Verify binary hashes after copying.

Offline checks (no capture, network or custody activation):

    /var/lib/pathfinder-pi-v7/bin/pathfinder-sensor observe-managed --config /var/lib/pathfinder-pi-v7/config/producer.json --expected-root /var/lib/pathfinder-pi-v7/custody --candidate-local-only --check-config

    /var/lib/pathfinder-pi-v6/bin/pathfinder-sensor observe-managed --config /var/lib/pathfinder-pi-v6/config/producer.json --expected-root /var/lib/pathfinder-pi-v6/custody --check-config

    /var/lib/pathfinder-pi-v6/bin/pathfinder-sender --config /var/lib/pathfinder-pi-v6/config/sender.json --producer-config /var/lib/pathfinder-pi-v6/config/producer.json --expected-root /var/lib/pathfinder-pi-v6/custody --check-config

Use systemd-analyze verify on the selected staged units after binaries
exist. Register and start only under separate explicit authorization.
Do not start a V7 sender against a V6-only receiver or change shared receiver admission from this branch. The V7 sender requires matching observation_schema 7, --enable-v7-bulk, --producer-config and --expected-root. Offline --check-config may be used with these arguments. Its version-independent PKI directory is /var/lib/pathfinder-pi-pki; create the private state subdirectory for the CRL checkpoint before activation. Use the approved receiver maximum (256 MiB in this template).

## Acceptance measurements

1. Source-pinned compile, framework/sensor/backend tests and ARM64 build.
2. Measure idle, 60-second sample, 15-minute normal capture, and a
   representative burst. Observe process RSS, CPU, SD writes, free
   space, queue high-water, kernel packet/drop counters, actual socket
   buffer, timestamp coverage, capture write calls and release counts.
3. Validate restored stacked VLAN tags, priority zero, observed protocol
   families and malformed/truncated evidence; compare against an
   independently collected sample of frames delivered to eth0. The
   open switch trunk is not a SPAN port and cannot reveal all unicast.
4. V7 local-only: prove record/time/size rollover, reopen after controlled
   stop, exact immutable release identities and bytes. Preserve all
   custody. Do not claim 12-hour delivery acceptance from local capture.
5. V6 transport: confirm bound Wi-Fi TCP and DNS, receiver receipt,
   sender pool reclamation, matching A/B backend proof, and no silent
   fallback onto eth0. During an explicitly approved Wi-Fi outage
   confirm backlog growth and recovery without changing management
   routes. Check actual service socket binding permissions.
6. Measure compressed backlog bytes/hour, oldest pending age and
   catch-up rate. 12-hour sizing must use measured bytes/hour and
   storage overhead, not only the configured pool limit. Avoid a hard
   RSS kill threshold until sustained measurement.
7. V7 network acceptance remains a separate gate: backend admission,
   A/B exact verification, retention and replay must pass before a
   compatible sender is enabled.

Rollback stops only the authorized test units, preserves all custody,
configs, certificates and checkpoint state, and leaves network settings
unchanged. No destructive cleanup, auto-registration or boot activation.
