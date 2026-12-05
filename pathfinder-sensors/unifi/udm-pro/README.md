# Pathfinder UDM-Pro Sensor

The Pathfinder UDM-Pro Sensor observes network activity visible from a UniFi UDM-Pro and preserves those observations for later Pathfinder analysis and threat-intelligence correlation.

The sensor is intentionally conservative about what it claims.

Direct packet observations, DNS observations, TLS observations, endpoint identity, connection-tracking state, and derived relationships remain distinct.

## Role in Pathfinder

The sensor answers:

> **What did this observation point actually see?**

Pathfinder core later answers:

> **Does what the sensor saw intersect with threat intelligence, does that intelligence apply, and what should Pathfinder conclude?**

The sensor does not classify traffic as malicious merely because it observes a domain, IP, connection pattern, or future threat-intelligence match.

```text
sensor observation
    != threat assertion
    != maliciousness
    != compromise
    != campaign attribution
```

## Observation Sources

The sensor currently supports:

- packet observation on explicitly configured interfaces
- DNS questions and responses observed in packet traffic
- plaintext TLS SNI when visible in a complete ClientHello
- endpoint identity history
- Linux conntrack history
- collection-health evidence and coverage
- independently bounded managed custody and compressed delivery

NAT and path interpretation must remain derived from the underlying evidence. Historical ring/diagnostic commands are retained for development and replay; they are not the managed transport architecture.

The currently validated UDM-Pro observation points are:

```text
br0
    LAN-side observation

eth8
    WAN-side observation
```

Interface names are deployment-specific and must remain explicitly configured.

## Interpretation Boundary

Pathfinder preserves the distinction between:

```text
What the source said
What was actually observed
What Pathfinder concluded
```

For this sensor:

```text
packet observation
    destination IP, protocol, ports, interface, direction, and timestamp
    directly observed by the sensor

DNS observation
    DNS question or answer directly observed by the sensor

TLS observation
    plaintext SNI directly observed in a complete TLS ClientHello

identity observation
    endpoint identity information available at the recorded time

conntrack observation
    connection state reported by Linux conntrack

correlation
    relationship derived between independent observations
```

A DNS name, SNI value, endpoint identity, or NAT relationship does not replace the underlying packet observation.

Missing information is not manufactured.

## Managed collection and custody

The integrated managed runtime consists of two independent processes: `pathfinder-sensor observe-managed` and `pathfinder-sender`. Four producer lanes independently collect, synchronize and seal releases. The sender discovers completed releases, verifies and compresses their contents into bounded durable containers, and transfers them to the receiver using mTLS. There is no all-lane release barrier.

```mermaid
flowchart TB
  subgraph S["UDM-Pro: managed producer"]
    O["Observations / DNS / TLS"] --> OR["Observation lane"]
    C["Conntrack"] --> CR["Conntrack lane"]
    I["Endpoint identity"] --> IR["Identity lane"]
    H["Health / coverage"] --> HR["Health lane"]
    OR --> L["Durable sealed raw releases"]
    CR --> L
    IR --> L
    HR --> L
  end
  subgraph X["Independent sender"]
    P["Discover and verify releases"] --> K["Durable compressed container pool"]
    K --> W["Single delivery worker"]
    D["Authenticate and settle receipts"] --> F["Retire settled custody"]
  end
  L --> P
  K -->|"Durable local custody transfer"| L
  W -->|"mTLS: original batch identities"| R["Pathfinder receiver / durable READY"]
  R -->|"Authenticated durable receipt"| D
```

Raw custody may be retired only after the sender has durably established equivalent compressed custody. A failed transfer retains compressed custody; an authenticated, matching receiver receipt permits sender settlement. Receiver custody retirement is a separate backend event gated on exact B-side verification. Backpressure and health evidence remain visible; no age-based eviction or silent discard is authorized.

### Packaged development configuration

| Setting | Main example |
|---|---:|
| Producer record limit per lane | 1,000,000 |
| Producer time rollover per lane | 300 s |
| Active evidence synchronization | 15 s |
| Raw safety ceiling per original | 1 GiB |
| Raw release allowance per lane | 2 GiB |
| Sender compressed pool | 20 GiB |
| Free-space floor | 200 GiB |
| Sender release discovery/rollover interval | 300 s |
| Prepared container delivery poll | 1 s |
| Delivery retry | 5 s |
| Delivery workers | 1 |
| Backlog planning target | 12 h |

The producer rollover and sender release discovery timers are independent. The delivery poll is not the raw release discovery timer. The selected serial hard-link publication mode avoids copying sealed raw payloads; no fallback or live mode conversion is authorized. Values are configuration examples, not verified live settings or outage guarantees. See [installation and configuration](deploy/INSTALL.md). The Gateway development results and proposed observation write coalescing / faster release discovery are tracked in [PR #8](https://github.com/Iron-Signal-Systems/pathfinder/pull/8); do not infer those changes are merged or production accepted.

Broad historical queries belong to a separate verified reporting projection, not the sensor ring or the ingest SoR. See the [sensor ingestion contract](../../../pathfinder-backend/docs/SENSOR-OBSERVATION-INGESTION.md).

## Threat-Intelligence Correlation

The sensor may observe something such as:

```text
endpoint:     Living-Room-2
source:       192.168.1.172
destination:  207.121.116.20:443
TLS SNI:      siloh-ns1.plutotv.net
time:         T
```

That observation says the SNI was visible in a TLS ClientHello for that connection.

It does not say the hostname is good, bad, C2, compromised, or associated with a campaign.

If threat intelligence later contains an attributable Assertion about that Observable, Pathfinder core may correlate the records, evaluate time/platform/role applicability, and create a new Assessment.

The original sensor record remains unchanged.

See [`../../../docs/CORRELATION-HISTORICAL-REPROCESSING.md`](../../../docs/CORRELATION-HISTORICAL-REPROCESSING.md).

## UDM-Pro Limitations

The sensor does not claim:

- authoritative UniFi firewall-decision history
- complete WAN-local processing visibility
- authoritative reconstruction of unsolicited WAN ingress
- application identity when it was not directly observable
- hostname identity merely because an IP address was contacted
- forwarding latency from differences between observation timestamps
- authoritative full packet capture
- payload-level reconstruction after the fact

Observed timestamp differences between interfaces are observation-point deltas, not forwarding-latency measurements.

The sensor can preserve high-fidelity communication context without preserving full payloads. Full PCAP remains a different observation authority.

## Capture Health

Sensor health is part of the observation context.

Kernel capture/socket drops, queue pressure, decoding failures, storage failures, and coverage interruptions must remain visible because they affect what Pathfinder can safely claim about absence or completeness.

```text
no matching observation under degraded coverage
    !=
proof that no activity occurred
```

## UniFi Internal Telemetry

The production sensor does not depend on UniFi's internal RabbitMQ / AMQP telemetry.

Diagnostic research for that interface is maintained separately under:

```text
tools/mqprobe
```

Failure or absence of that proprietary telemetry therefore does not prevent the core sensor from collecting its supported observations.

## Server ingestion and interpretation

The implemented path is managed sensor → independent sender → mTLS receiver → durable READY → A-side atomic typed evidence → B-side independent exact verification. The receiver retires original custody only after exact verification proof, preserving replay identity. Sensors never write directly to database tables.

The verified evidence projection, derived Sightings, OPTIC correlation, applicability, Assessments and query services are downstream work, not active SoR functions. See the [backend architecture](../../../pathfinder-backend/docs/EVIDENCE-BACKEND-ARCHITECTURE.md) and [product architecture](../../../docs/OPERATIONAL-INTELLIGENCE-ARCHITECTURE.md).

## Module

```text
github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go
```

## Validation

Native development-host validation:

```sh
cd go
GOWORK=off go test ./...
GOWORK=off go vet ./...
```

UDM-Pro target build:

```sh
cd go
GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o pathfinder-sensor ./cmd/pathfinder-sensor
GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o pathfinder-sender ./cmd/pathfinder-sender
```

## Pathfinder Boundary

This sensor is an observation source hosted in the Pathfinder repository.

Its presence does not make Pathfinder core a firewall, SIEM, EDR, enforcement system, or authoritative packet-capture platform.

Observations remain attributable to the sensor and its observation points, while later Pathfinder interpretation remains distinct from what the sensor directly observed.
