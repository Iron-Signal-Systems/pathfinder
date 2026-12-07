# Network control observation contract

## Current V7 admission

Both managed sensors use the same shared Linux frame engine and V7 canonical record. Generic base observations remain present when optional protocol decoding is unsupported, truncated or malformed. V7 adds a sparse control object; ordinary complete untagged packets omit it. Capture is passive, bounded and limited to delivered frames; a trunk is not a SPAN port. No PCAP retention, general application payload capture, IP/TCP reassembly or encrypted payload inspection is introduced.

V7 transport is explicitly gated at producer, sender, receiver and A/B. The receiver performs typed semantic validation before READY custody, A writes typed evidence, and B independently decodes source and verifies relational readback. Migrations 0015–0018 support 34 typed protocol tables, sparse per-day cohort membership and durable provisioning demand. Missing tables defer the whole ingest transaction; maintenance creates dependency-closed tables, not per-packet DDL. See [complete column map](SENSOR-DATA-MAP.md) and [native acceptance](SENSOR-OPERATIONAL-ACCEPTANCE.md).

## Protocol coverage and limits

## Initial spanning-tree implementation

The parser recognizes IEEE LLC and Cisco SNAP PVST encapsulations.
It parses STP configuration and topology-change notifications and RSTP
configuration, preserving raw priority/system-ID words and flags rather than
asserting their interpretation. BPDU timers are exact 1/256-second integers.
PVST originating VLAN is distinct from the outer captured Ethernet tag; the
values may disagree and neither overwrites the other. Unsupported versions,
unknown extensions, malformed and truncated inputs are distinguished.
SPB and unknown TLV values require additional typed support. The initial
model does not expose partially read individual fields inside an incomplete
fixed configuration block. The caller must bound the LLC input to its declared
IEEE 802.3 length rather than pass padding. 

## CDP implementation

The CDP decoder recognizes Cisco SNAP PID 0x2000, preserves
version, TTL and the received checksum (not validated), and ordered TLVs
including repeated claims. Typed values cover device/port identifiers,
software/platform, VTP domain, system name, external port ID, capability
bits, native VLAN, duplex, MTU and ordinary/management IPv4 and IPv6
address lists. Address protocol descriptors remain visible when unsupported.
Unknown TLV types and lengths are retained without copying unknown values.
Invalid UTF-8 in selected text identifiers uses reversible hex representation.
Malformed and truncated framing are explicit; no advertised count controls
allocation. Additional TLVs and checksum verification remain open.
CDP assertions do not establish authoritative identity or native VLAN.


## LLDP and LLDP-MED implementation

The decoder consumes EtherType 0x88cc payloads, checks mandatory
TLV order, and stops at the End TLV rather than interpreting Ethernet padding.
Ordered TLVs preserve repeated claims, identifier subtypes and exact identifier
bytes, TTL, system descriptions/capabilities, management addresses and their
interface/OID context. Organizational extensions cover IEEE port VLAN ID,
MED capabilities/device class, application policy (including VLAN, tagging,
priority and DSCP), and MED inventory text. Unknown organizational OUI/subtype
and TLV headers remain visible; unsupported values are not retained wholesale.
MED location and power, further 802.1/802.3 extensions and full semantic
validation remain open. Advertised VLAN and management address are claims,
not evidence of the actual forwarding configuration. No active discovery.


## DHCP observation implementation

DHCPv4 and DHCPv6 parsers preserve transaction headers and ordered
options, including duplicate claims. DHCPv4 captures client hardware identifier,
BOOTP address fields, requested IP, server identifier, lease/T1/T2, hostname,
domain, vendor class, client identifier, router, DNS and selected address lists.
Option overload is decoded in file then sname order; unsupported option headers
are retained. Concatenated option semantics, relay-agent suboptions, classless
routes and other option families remain open. DHCPv6 retains client/server DUID,
IA_NA/legacy IA_TA/IA_PD, address and prefix lifetimes, status code, DNS servers,
requested option codes and recursively bounded relay messages. Other message
types and options remain unsupported. No authentication or key material is
retained. Parsing is structural, not a DHCP server state machine or proof that
an address was assigned. 

## IPv6 ND and authentication metadata implementation

Initial ICMPv6 ND parsing covers router solicitation/advertisement, neighbor
solicitation/advertisement and redirect. Typed options cover link-layer
address bytes, prefix information, MTU, route information, recursive DNS
servers and DNS search names. Preserve flags and lifetimes without inferring
trust or reachability. Checksum and hop-limit/context validation remain open.

EAPOL retains version/type, declared length, EAP request/response/success/
failure codes, identifiers, method and expanded vendor identifiers.
The initial privacy boundary records identity length, not identity contents,
and no method data or key bodies. RADIUS retains message framing and selected
NAS, endpoint, session/accounting and address attributes. User name,
authenticators, passwords, EAP data, vendor payloads and unknown attribute
values are excluded; vendor ID and attribute headers remain visible.
No authentication decision is inferred. Further attribute support remains open.

## Routing, multicast and aggregation implementation

EIGRP header and ordered TLV metadata include autonomous system, virtual router,
sequence and acknowledgment, metric coefficients, hold time and software
version. Route TLV bodies and authentication values are not yet decoded.
OSPFv2/v3 headers and Hello messages retain router/area IDs, neighbor lists,
priority, timers, designated and backup router fields. Other OSPF message
bodies and authentication material remain excluded. IGMP v1/v2 group messages
and v3 queries/reports preserve ordered group/source lists and raw timing
codes, not arbitrary auxiliary payloads. LACP v1 actor/partner and collector
TLVs retain system and port identity, key and state flags. Other slow protocol
subtypes/versions remain unsupported. Checksums are observations, not verified
integrity. 

## Local name resolution and MSTP implementation

LLMNR and NBNS preserve ordered questions, resource record headers, transaction
flags and selected answers. LLMNR supports IPv4/IPv6 and CNAME/PTR targets;
NBNS supports encoded NetBIOS names including all 16 original name octets,
suffix and padding, and NB address/flag records. Unsupported record bodies
(e.g. node status) are not retained. Compression pointers are bounded and
backward-only. The caller must supply complete datagram/message boundaries.
MSTP version 3 preserves configuration selector/name/revision/digest, CIST
bridge/internal cost/hops and ordered MST instance fields. Unknown versions
and extensions remain explicit. 


## Shared frame dispatch and wire boundaries

Ethernet/LLC/SNAP, IP protocol and transport ports select typed decoders. Ordered VLAN TPID/TCI words retain DEI and priority-tagged VLAN zero; IEEE 802.3 length bounds padding, IPv6 extension traversal is bounded. Non-atomic fragments remain marked without application decoding. Ports are selection hints. TCP LLMNR supports a single complete framed message. Unknown versions and unsupported bodies are not represented as successfully decoded facts. Header checksums are observed values, not proof of integrity.

V7 retains V6 base unknown/no-record text masks and exact nanosecond timestamps. Sparse extension presence, repeated children, decoded hex and exact typed fields remain proof obligations. Unknown TLV headers are not permission to retain arbitrary values. EAPOL identity length is retained, not identity content; RADIUS secrets/authenticators and authentication bodies are excluded.

## Managed producer and sender

The capture queue owns only the sparse extension and native base record, not a duplicate packet buffer. Managed V7 uses linked serial publication, configured count/size/time limits and durable independent lanes. The sender requires matching producer configuration and explicit V7 bulk admission. Pi egress uses SO_BINDTODEVICE for TCP and DNS UDP/TCP, including receiver and independent CRL fetch; absence of an interface or route fails closed, not unbound fallback. Gateway uses its configured routing. Never relabel old custody as V7.

No additional correlation coverage is implied by capture. See the data map for the actual typed projection and remaining native acceptance gates.
