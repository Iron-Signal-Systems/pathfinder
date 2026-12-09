# Wireless and mixed-interface observation development contract

**Historical design notes — superseded for implementation.** Initial native five-stream Pi delivery and C220 relational admission passed on 2026-12-09. The actual contract is [canonical wireless V1](../../../docs/WIRELESS-OBSERVATION-CONTRACT.md); see [native results](../../../docs/WIRELESS-INTEGRATION-20261209.md). Proposed raw fields, scan timing and deployment gates below are historical context, not the deployed wire roster. No OPTIC or correlation redesign is authorized.

## Scope

* Acquire supported packet-derived metadata on every authorized eligible interface, including eth0, wlan0, VLAN and supported virtual interfaces. Enumerate the actual interface and link type; do not assume Ethernet framing on all devices. Discover and track MTU, link state and coverage separately. An explicit disabled interface or unsupported link type is visible in health.
* Keep source/destination addresses, ports and other existing V7 evidence for ordinary traffic. Exclude only the sensor's own authenticated receiver-upload transport, in both directions. Do not globally exclude a port, receiver IP, all WLAN traffic, SSH, DNS or another sensor's traffic. Existing interface/local-MAC/local-IP/remote-IP/remote-TCP-port rules can bootstrap lab testing; they are endpoint filters, not proof of process ownership. For exact transport exclusion, design sender-owned live connection tuple registration (local and remote IP/port, protocol, interface scope and connection lifecycle), including safe registration before capture of connection initiation, reconnects, IPv6, and cross-vantage ambiguity. If exact ownership is ambiguous retain the evidence and surface the ambiguity. No guessed NAT identity or broad filter. Retain fragmented/non-TCP evidence when tuple cannot be established.
* No full-packet retention or payload interception implied: preserve the existing V7 metadata contract. Additional typed wireless observation families must not masquerade as Ethernet frames.

## Native acquisition

Wi-Fi: use Linux nl80211/cfg80211 for BSS cache, association, scan results and capability information. Record BSSID, SSID bytes (including hidden/absent distinction), frequency, signal with units, beacon capability, advertised security and information elements where provided, scan source and result age. Cache reads do not create fresh sightings. Prefer an independent, bounded discovery worker. A timed passive scan is a separately approved operating mode; measure associated-radio disruption and sender health before enabling. Do not switch the uplink into monitor mode. Raw 802.11 frame acquisition is an optional separate adapter with explicit link type, channel coverage and radiotap metadata, requiring native capability acceptance.

Bluetooth: use BlueZ system D-Bus adapter/device discovery or a justified native HCI/mgmt acquisition interface. Retain controller identity, observed address and type where exposed, transport (LE/BR-EDR/unknown), name, RSSI, TX power, advertised service UUIDs, manufacturer/service data and other exposed advertisement fields, preserving presence and source semantics. Record fresh events separately from cached devices; a cached object or property update is not a complete over-the-air advertisement. Classic inquiry and active BLE discovery are explicit configurable modes; default to passive acquisition where supported. Never auto-pair, connect, advertise discoverability, inject frames, or bypass radio access controls.

The Pi onboard radio supports 2.4 GHz Wi-Fi and Bluetooth 4.2/BLE; 5/6 GHz, concurrent monitor mode, and complete radio visibility are not assumed. Radio coexistence is a native acceptance gate. No adapter or package installation is implicit.

## Evidence and lifecycle

Introduce versioned typed radio evidence contracts with sensor ID, acquisition interface/controller, timestamp and timestamp source, acquisition mode, observed fields and coverage state. Distinguish absent, unknown, stale, unavailable, truncated and malformed observations. Keep arbitrary advertised byte fields bounded and preserve supported bytes faithfully; don't fabricate device identity from rotating addresses or infer location from RSSI. No silent sample dropping or coalescing of fresh observations. Scope radio observations to the authorized lab/site, with configured retention and access control.

Use independent bounded queues and producer lanes, the existing durable sender and receipt-based custody model, with independent acquisition failure and telemetry. Proposed initial Wi-Fi discovery interval 60s, Classic inquiry interval 300s, BLE continuous where supported, all configurable and disabled until accepted. Preserve current Pi memory limits as a baseline; measure CPU, memory, radio disruption, drops, scan errors, queue depth and sender progress before tuning. Keep capture and transport MTU independent.

Before delivery: approve wire versions and data map, add receiver admission, typed SoR A ingestion, B independent exact verification, partition provisioning, retention and custody tests. Never publish a new stream to an unprepared receiver. OPTIC and the future correlation redesign remain separate. No exporter integration is required.

## Acceptance sequence

1. Run deploy/inspect-wireless.sh on the Pi; this only reads capabilities and cached discovery. Confirm current eth0/wlan0, actual route, sender endpoint and local identity (do not copy private keys).
2. Test multi-interface V7 acquisition with exact endpoint exclusions, validate both directions, and demonstrate that unrelated TCP/9443, DNS, SSH, other sensor uploads and unrelated UDP remain observable.
3. Implement bounded native radio acquisition with fixtures for missing/unknown fields, malformed lengths, cache age, repeated adverts and adapter loss.
4. Test associated Wi-Fi scans and BLE coexistence while capture and upload remain healthy; measure and report native coverage rather than claiming complete RF visibility.
5. Complete wire, receiver, SoR A/B, replay, retention and data dictionary integration before enabling radio publication.
6. Run sustained mixed-interface load, 12-hour receiver outage/recovery, restart, hot-plug, storage pressure, native packet loss and evidence equivalence tests. No main merge or deployment until acceptance is reviewed.
