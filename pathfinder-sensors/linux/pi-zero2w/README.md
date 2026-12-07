# Pathfinder Raspberry Pi Zero 2 W sensor

Linux ARM64 low-resource passive sensor using the same Go capture, V7 canonical wire encoding and sender engine as the Gateway. Enabled streams are observations (7) and health (2); there is no configured kernel conntrack or lease-identity lane in this profile.

```mermaid
flowchart TD
 E[eth0 passive capture] --> O[V7 observation lane]
 H[Local health] --> Q[Durable custody]
 O --> Q
 Q --> W[wlan0 bound sender]
 W --> R[Shared mTLS receiver]
```

Ethernet promiscuous membership is socket-scoped. A trunk is not automatically a mirror/SPAN destination. The Wi-Fi interface is the explicit transport path: no unbound fallback. Capture scope, VLAN visibility and resource use depend on the deployment.

- [Deployment and acceptance](deploy/ACCEPTANCE.md)
- [Self-exclusion](deploy/SELF-EXCLUSION.md)
- [Producer example](deploy/producer-v7.example.json) and [sender example](deploy/sender-v7.example.json)
- [Shared sensor data map](../../../docs/SENSOR-DATA-MAP.md)
- [Native acceptance](../../../docs/SENSOR-OPERATIONAL-ACCEPTANCE.md)

V7 package units support independent restart on failure and explicit operator-approved boot enablement; building a package never activates either service. The tested lab collector has been boot-enabled using a local override; the sender has been live-tested but persistent sender startup has not yet been accepted. No general release or native reboot acceptance is claimed.
