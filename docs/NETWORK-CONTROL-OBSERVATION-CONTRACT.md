# Network control observation contract

## Scope and admission

This branch expands the common packet engine, not a Pi-specific subset.
Preserve generic frame evidence even when a protocol extension is unsupported,
truncated or malformed. Capture only delivered traffic; trunk observation
does not establish full VLAN visibility. No application payload or PCAP
retention is introduced.

The candidate typed models in `pathfinder-framework/go/wire/observationprotocol`
are **not** a deployed wire schema. The existing schema-6 admission, producer
and receiver remain unchanged by this implementation step. No new extension
may be emitted until its canonical encoding, A decoder, independent B decoder,
typed relational projection, proof roster, migrations and acceptance fixtures
are aligned under a versioned contract. Do not reinterpret earlier evidence.

## Protocol evidence roster

| Family | Source fields |
| --- | --- |
| STP, RSTP, PVST | BPDU protocol/version/type, raw flags, root and bridge identifiers, path cost, port ID, exact timer values, independently asserted PVST PVID |
| CDP | Version, TTL, device/port ID, platform, capability bits, address TLVs |
| LLDP | Chassis/port ID and subtype, TTL, system name, capability bits, management addresses |
| DHCP | Message type, transaction ID, observed hardware address, offered/requested/client/server addresses, lease duration, hostname and selected non-secret options |
| IPv6 ND | ICMPv6 type/code, target address, link-layer options, router and prefix advertisements |
| EIGRP | Version/opcode, autonomous system, sequence/acknowledgement, typed route TLVs |
| OSPF | Version/type, router ID, area ID, neighbor and advertisement metadata; exclude authentication secrets |
| IGMP | Version/type, group address, source lists |
| Slow protocols | Subtype; LACP actor/partner fields and state |

This roster is a design target, not a claim of implemented collection.
Use optional typed blocks; absent does not mean zero. Unknown protocol
identifiers remain visible. No generic text field substitutes for typed evidence.
No inferred device identity, topology truth, or endpoint ownership enters SoR.

## Initial spanning-tree implementation

The standalone parser recognizes IEEE LLC and Cisco SNAP PVST encapsulations.
It parses STP configuration and topology-change notifications and RSTP
configuration, preserving raw priority/system-ID words and flags rather than
asserting their interpretation. BPDU timers are exact 1/256-second integers.
PVST originating VLAN is distinct from the outer captured Ethernet tag; the
values may disagree and neither overwrites the other. Unsupported versions,
unknown extensions, malformed and truncated inputs are distinguished.
MSTP/SPB and unknown TLV values require additional typed support. The initial
model does not expose partially read individual fields inside an incomplete
fixed configuration block. The caller must bound the LLC input to its declared
IEEE 802.3 length rather than pass padding. Frame integration and versioned
wire/SoR admission are subsequent work.

## Acceptance

For every protocol: use positive, malformed, truncated and unknown fixtures,
fuzz lengths, verify canonical encoding and independently compare all fields
and ordered child rows after SoR ingestion. Preserve original identity and
custody proof; do not retire source batches on incomplete verification.
Run existing Gateway regression and Pi ARM64 live acceptance before deployment.
