# Pathfinder UDM-Pro sensor

Linux ARM64 managed network sensor using the shared Pathfinder capture and sender engine. The Gateway profile is the full four-stream profile: passive packet observations (schema 7), kernel conntrack (schema 1), lease-derived identity (schema 1), and sensor health (schema 2). No packet payload archive or active network discovery is introduced.

## Data flow

```mermaid
flowchart TD
 P[Configured capture interfaces] --> O[V7 observations]
 N[Kernel conntrack] --> C[Conntrack]
 L[Configured DHCP lease source] --> I[Identity]
 H[Local telemetry] --> S[Health]
 O --> Q[Independent durable lanes]
 C --> Q
 I --> Q
 S --> Q
 Q --> T[Sender: gzip bulk / mTLS]
 T --> R[Shared receiver]
```

The capture scope is configured, not discovered as a complete network topology. Bridge/uplink interfaces can observe the same traffic; do not infer unique packets or complete switch visibility. Hardware offload can bypass capture. Lease and conntrack information is evidence, not definitive endpoint attribution. Unknown or truncated protocol evidence remains bounded.

## Deployment and data reference

- [V7 deployment](deploy/INSTALL.md)
- [Producer example](deploy/producer.example.json) and [sender example](deploy/sender.example.json)
- [Shared sensor data map](../../../docs/SENSOR-DATA-MAP.md)
- [V7 protocol contract](../../../docs/NETWORK-CONTROL-OBSERVATION-CONTRACT.md)
- [Native acceptance and outstanding gates](../../../docs/SENSOR-OPERATIONAL-ACCEPTANCE.md)

The running Gateway is an isolated development installation; no general release or arbitrary UniFi firmware compatibility is claimed. Preserve custody and PKI state on upgrades. The fresh-install package is not an in-place updater. See the deployment guide for explicit version/admission checks.
