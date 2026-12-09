# Pathfinder Raspberry Pi Zero 2 W sensor

Linux ARM64 low-resource five-stream managed sensor. Initial native cutover on 2026-12-09 used Pi source 1a9fa0c9a2791826188ceee7ef8c99c8594462f0 and matched C220 base 3763742d1870fa0d0c9837c2833f7252900e1704 plus the explicit cache-read validator/SQL extension. Persistent startup and native reboot recovery through receiver settlement passed on 2026-12-09. Post-reboot SoR settlement remains to be checked.

```mermaid
flowchart TD
 E["Eligible packet interfaces (eth0, wlan0)"] --> O["observations/7"]
 W["nl80211 BSS cache"] --> Wi["wifi/1"]
 C["HCI Classic inquiry reports"] --> Cl["bluetooth_classic/1"]
 L["HCI LE reports"] --> Le["bluetooth_le/1"]
 H["Local health"] --> He["health/2"]
 O --> S["Independent active/release custody"]
 Wi --> S
 Cl --> S
 Le --> S
 He --> S
 S --> P["Shared durable container sender"]
 P --> R["mTLS C220 receiver"]
 R --> A["A: typed relational ingestion"]
 A --> B["B: independent original readback"]
 B --> X["Receiver proof-based reclamation"]
```

No configured conntrack or identity lane. Wi-Fi cache reads are not RF sightings; Bluetooth reports are not unique devices. The sender uses wlan0, without unbound fallback. Only registered exact upload tuples are excluded; ambiguous traffic is retained. The active capture uses eligible Ethernet-like interfaces, not arbitrary link types. Radio coverage is not complete RF visibility.

- [Canonical wireless contract](../../../docs/WIRELESS-OBSERVATION-CONTRACT.md)
- [Sensor data map](../../../docs/SENSOR-DATA-MAP.md)
- [Wireless data map](../../../docs/WIRELESS-DATA-MAP.md)
- [Deployment and acceptance](deploy/WIRELESS-CANDIDATE-ACCEPTANCE.md)
- [Native evidence and reconciliation](../../../docs/WIRELESS-INTEGRATION-20261209.md)
- [Five-stream producer and sender examples](deploy/producer-wireless.example.json)
- [Sender example](deploy/sender-wireless.example.json)

The older V7 two-stream profile remains a preserved recovery configuration. No general release, crash/power-loss recovery, extended outage or sustained stress acceptance is claimed.
