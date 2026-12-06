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
| LLDP / LLDP-MED | Chassis/port ID and subtype, TTL, system name, capability bits, management addresses |
| EAPOL / 802.1X | EAPOL version/type, EAP code/type/identifier and observable non-secret identity; no credential material |
| RADIUS | Observable message code/identifier and selected non-secret attributes; no authentication secrets or authenticators retained |
| DHCPv6 | Transaction ID, client/server DUID, IA addresses, lifetimes and selected non-secret options |
| LLMNR / NBNS | Observed name questions and response metadata |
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
SPB and unknown TLV values require additional typed support. The initial
model does not expose partially read individual fields inside an incomplete
fixed configuration block. The caller must bound the LLC input to its declared
IEEE 802.3 length rather than pass padding. Frame integration and versioned
wire/SoR admission are subsequent work.

## CDP implementation

The standalone CDP decoder recognizes Cisco SNAP PID 0x2000, preserves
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
Frame integration and wire/SoR admission remain pending.

## LLDP and LLDP-MED implementation

The standalone decoder consumes EtherType 0x88cc payloads, checks mandatory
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
Frame integration, wire/SoR admission and acceptance remain pending.

## DHCP observation implementation

Standalone DHCPv4 and DHCPv6 parsers preserve transaction headers and ordered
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
an address was assigned. Frame dispatch, canonical versioned wire admission,
typed relational verification and runtime acceptance remain open.

## IPv6 ND and authentication metadata implementation

Initial ICMPv6 ND parsing covers router solicitation/advertisement, neighbor
solicitation/advertisement and redirect. Typed options cover link-layer
address bytes, prefix information, MTU, route information, recursive DNS
servers and DNS search names. Preserve flags and lifetimes without inferring
trust or reachability. IPv6 extension-header dispatch, checksum and
hop-limit/context validation remain open.

EAPOL retains version/type, declared length, EAP request/response/success/
failure codes, identifiers, method and expanded vendor identifiers.
The initial privacy boundary records identity length, not identity contents,
and no method data or key bodies. RADIUS retains message framing and selected
NAS, endpoint, session/accounting and address attributes. User name,
authenticators, passwords, EAP data, vendor payloads and unknown attribute
values are excluded; vendor ID and attribute headers remain visible.
No authentication decision is inferred. Identity collection policy, further
attribute support, transport dispatch and wire/SoR admission remain open.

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
integrity. All are standalone parsers awaiting frame and wire/SoR admission.

## Local name resolution and MSTP implementation

LLMNR and NBNS preserve ordered questions, resource record headers, transaction
flags and selected answers. LLMNR supports IPv4/IPv6 and CNAME/PTR targets;
NBNS supports encoded NetBIOS names including all 16 original name octets,
suffix and padding, and NB address/flag records. Unsupported record bodies
(e.g. node status) are not retained. Compression pointers are bounded and
backward-only. The caller must supply complete datagram/message boundaries.
MSTP version 3 preserves configuration selector/name/revision/digest, CIST
bridge/internal cost/hops and ordered MST instance fields. Unknown versions
and extensions remain explicit. These are standalone implementations;
dispatch, complete wire admission and exact SoR verification remain open.

## Shared frame dispatch

The candidate common dispatcher selects the protocol from Ethernet/LLC/SNAP,
IP protocol and transport ports. It preserves ordered VLAN TPID/TCI words
(including priority and DEI), bounds IEEE 802.3 data by declared length,
validates IP/UDP/TCP boundaries and traverses bounded IPv6 extension chains.
Non-atomic fragments are marked unsupported without application decoding;
no IP or TCP reassembly, jumbogram handling or encrypted payload inspection
is introduced. UDP ports are a selection hint, not proof of protocol validity.
TCP LLMNR supports a single complete framed message. Unsupported stacked-tag
depth and extension depth are explicit. The sensor exposes a candidate
FrameWithProtocols entry point retaining the existing generic V6 evidence
and independent typed extension view. The deployed capture path still calls
FrameV6 only: enabling unadmitted data would silently lose it at serialization.
No production packet-processing overhead is introduced by this step.
Canonical wire encoding and backend admission are the next gates.

## Low-power efficiency gate

The same protocol coverage applies to all sensor models. Device capacity
changes queue/storage/scheduling limits, not the evidence roster. The Pi
Zero 2 W target is four Cortex-A53 cores and approximately 415 MiB of
OS-visible RAM; measure on the actual device rather than infer throughput.

The candidate dispatch keeps scalar header values inline with presence
bits, instead of allocating pointers for ordinary Ethernet and IP traffic.
A zero-allocation regression gate covers untagged normal TCP/UDP and unknown
EtherTypes, and dispatch benchmarks cover ordinary, VLAN-tagged, DHCP and
LLDP paths. Tagged and selected protocol records may allocate only as needed
for their observed evidence.

Before live integration:
- Share one bounded frame-header traversal with generic evidence decoding.
  The candidate now uses ScanFrame for both projections; it remains gated
  on versioned wire admission and measured device acceptance.
- Encode directly to a reusable bounded buffer, omit absent blocks and
  redundant header facts, avoid marshal/unmarshal roundtrips, per-record
  compression, per-record sync or unbounded packet retention.
- Use a single capture pass and bounded queues, keep sender independent,
  preserve drop/backpressure counters, and never silently suppress protocol
  types as a response to load.
- Keep protocol parsing synchronous with ownership of the reusable capture
  buffer; queued evidence must not reference packet bytes.
- Compare allocations/frame, bytes/frame, CPU, peak RSS, capture drops and
  sustained records/second against the existing native path using ordinary
  and control-heavy traffic, on both ARM64 Pi and Gateway. Record the actual
  baseline and regression results. No unmeasured performance claims.
- Prefer straightforward measured optimizations over additional workers,
  copies or caches. No new goroutine or dedicated queue per protocol.

The inline candidate presence flags are not a final wire representation.
The canonical schema must preserve absence versus observed zero without
serializing redundant booleans or duplicate protocol identifiers per record.

## Single-pass candidate decoder

ScanFrame returns a scalar layout with a fixed-size VLAN tag array, validated
offsets, addresses, network fields and transport fields. No packet bytes
or heap-backed collections are retained by the layout. DecodeScannedProtocols
and FrameWithProtocols consume that layout in the same synchronous ownership
scope; neither re-walks Ethernet, IP or TCP/UDP headers. Generic DNS/TLS and
new protocol parsers consume only bounded payload ranges. Generic ARP and
unrecognized LLC retain their existing dedicated parsers. Fragmented payloads
are not decoded without reassembly. The candidate intentionally improves
generic metadata for stacked tags, IPv6 extensions and declared lengths;
it must not be silently substituted for the deployed schema-6 producer.
A benchmark compares the candidate with the former double traversal.
Device measurements, full wire admission and verification remain required.

## Candidate expanded wire record

Schema 7 is a separate, unadmitted candidate. It reuses the native base
canonical encoder and appends a sparse typed control extension into the
same caller-owned buffer. Complete ordinary untagged observations omit
the extension entirely. Frame-state is omitted for complete framing;
optional pointers preserve observed zero; required collection null/empty
semantics and child order follow the typed JSON roster. Generic IP and
EtherType identifiers are not repeated in the extension. Raw ordered VLAN
TPID/TCI words preserve additional evidence beyond the legacy VLAN projection.
ND type/code currently overlap generic ICMP metadata; eliminating that
overlap requires an explicit reconstruction contract. The direct encoder
uses no per-protocol JSON marshal or reflection. Independent standard JSON
parity tests cover field order, escaping, zero and nested collections.
Schema 6 producer/admission remains unchanged. The candidate does not yet
have receiver semantic validation, independent B decode, archive admission,
typed SoR persistence or live deployment approval.

## Candidate receiver validation

The explicit V7 validator decodes a bounded typed JSON record once, checks
version/identity, frame state, outer VLAN consistency, fragment state and
selected protocol consistency, compares exact canonical compact bytes using
reusable worker-local scratch, then restores existing base text masks using
the shared base semantic validator. A depth preflight bounds recursive
decoding. The receiver adapter returns only identity/version/time metadata.
This is a strict reference implementation, not the final optimized native
decode path; it still scans and re-encodes records. Per-field nested semantic
validation, independent B decoding, performance measurements and typed
relational persistence are still open. Do not enable V7 READY admission or
issue V7 custody receipts until full A/B proof and storage support exist.
V5/V6 admission remains unchanged.

## Candidate relational projection

Migration 0015 adds 32 dedicated typed tables under the existing
(observed_at, observation_id) observation identity. No common sensor/time/IP
metadata is copied to protocol rows apart from the required composite FK.
A sparse control root records frame-state, VLAN count, fragment presence and
selected protocol. VLAN tags and repeated structured protocol fields preserve
ordinal order. Protocol parents flatten bounded singleton headers with explicit
presence flags; typed child tables preserve repeated options/advertisements.
Native inet/macaddr, unsigned-range integer/bigint, boolean, bytea and typed
arrays preserve source fields without generic JSON or EAV. Arbitrary protocol
text bytes are not silently stripped or sanitized to fit PostgreSQL text.
A/B must enforce exact counts, presence and no extra rows. The recursive DHCPv6
message/option tables are supplied by migration 0016. Candidate migration is
unregistered, isolated-clone-only and does not enable V7 batch admission.
No reporting indexes or runtime grants are added. Correlation consumes verified
typed evidence through a separate governed projection, not inferred columns
in these tables. Retention integration must remove descendants in FK order.

## DHCPv6 relational tree

Migration 0016 completes the candidate typed table roster (34 new tables
in total). Each observation has a root DHCPv6 message at ordinal zero.
Nested relay messages have compact message ordinals and parent message/option
references. Options have an ordinal within their message, a nullable parent
option and original sibling ordinal. Every message and option is stored
once; no repeated ancestor paths, recursive JSON or separate table per depth.
The two tables retain DUID octets, IAID, timers, addresses, prefixes, status,
requested options and exact relay context. Required nil vs empty option lists
use nullable message counts; optional empty lists use canonical omission.
All unsigned lifetimes fit bigint, including infinity. Parent and message
FKs prevent cross-observation links; only the relay back-reference is deferred
to permit bulk message then option COPY in one transaction. A and B must
prove exact ordering, child counts, root and relay multiplicity, and typed
values. No secondary indexes, runtime grants or V7 batch admission changes.
Retention must delete the whole affected tree transactionally. The schema
dictionary checker now includes digits in table names (DHCPv4 and DHCPv6).
SQL execution and live storage admission are not yet performed.

## Candidate A typed row projection

The candidate writer projects the expanded record into native row values
and a separate, explicit 34-table COPY roster. Reuse the existing base
observation projection and deterministic observation identity, with no
second JSON decode or legacy V5 conversion. Only present protocol rows
are allocated; absent singleton fields retain SQL NULL and explicit
presence, and repeated rows use ordered keys. DHCPv6 uses message and
option preorder ordinals without duplicating ancestor paths. Protocol
hex and address conversions fail closed on noncanonical source values.
No runtime reflection, JSONB, SQL-per-record or protocol workers.
The row projection is not yet wired into the live COPY transaction,
catalog checks, completion counts or retention; keep V7 admission closed.
On any projection error discard the entire candidate window, as with
existing native projection failures. SQL and Go acceptance remain open.

## Candidate transactional COPY integration

A clone-only candidate writer extends the existing bounded native COPY loop,
using the separate candidate table catalog and per-worker types. Binary
bytea, bytea[], inet[] and integer[] codecs and their byte estimates are
included. An explicit candidate transaction locks/registers the original,
streams LF-delimited source through bounded projection windows, proves the
whole original SHA256, size, count and observed range, checks COPY counts
and deferred constraints, inserts candidate completion and commits once.
Any late failure rolls back earlier windows. No live service calls this
entry point; the existing schema-7 batch constraint remains closed and
candidate completions do not notify the running V6 verifier. Replays are
deliberately rejected in this candidate entry until independent proof is
available. Compilation, SQL execution and B integration remain open.

## Candidate B streaming comparison

The candidate B worker independently rereads the original using the
standard-library canonical JSON oracle, rather than A's direct encoder
comparison. It opens one repeatable-read, read-only snapshot and advances
one forward cursor per applicable base/child table (all 34 control tables
are covered). Every typed cell, exact order and row count is checked;
one final fetch per cursor detects unexpected rows even for absent types.
New array comparators preserve dimensions, order, NULL vs empty and host
address prefix semantics. DHCPv6 option rows are ordered per observation
by message and option ordinal, correcting interleaved relay traversal.
The current candidate still shares typed projection and semantic mapping
with A, as V6 does. Independent mapping/roundtrip coverage and executed
tamper/SQL acceptance tests are required before a real B custody proof.
No live verifier registration, receipt or retirement proof is enabled.

## Candidate mapping audit

The independent test-only reflection walker compares native A rows against
wire struct tags and the SQL column type roster using distinct populated
field values, ordered nested children, and sparse/zero-valued cases. It does
not run in sensor or backend production code. DHCPv6 remains covered by
its explicit tree test; complete independent recursive-field coverage and
executed database tamper tests remain required. The IGMP group column is
named group_address to avoid a reserved SQL keyword. V6 direct canonical
encoding now escapes invalid UTF-8 as the standard JSON encoder does.
A static branch check matched all 34 SQL table column lists to the A
projection roster; Go compilation and PostgreSQL execution remain open.

## Candidate direct validation path

V7 receiver validation and A now share a direct typed compact ASCII decoder.
The base prefix reuses the existing V6 plain parser; the generated control
parser consumes the typed field roster in canonical order, rejects duplicate,
unknown, missing, optional-null and redundant-empty fields, and bounds
recursive descent. The common path skips whole-record JSON validation and
re-encoding. Uncommon escaped/non-ASCII/enrichment inputs still use the
strict reference boundary. B retains its independent standard-library
oracle. Parity, malformed-prefix, fuzz and allocation/throughput benchmark
tests are committed; results have not been measured. No live READY admission,
schema version gate or deployed sensor configuration is changed.

## Retention integration boundary

The separate retention branch (reviewed at 4d0bca9) defines a single
PostgreSQL SoR with cumulative UTC ages (FAST 0–2, WARM 2–7,
COLD 7–90 days by current policy), daily cohorts and an admission floor.
Candidate protocol parents now partition by observation_at and require
the base retention cutover, admission fence and removal of shadow/rollback
schemas before creation. Provision aligned FAST children using the explicit
candidate SQL script, never an independent expiration clock or default
partition. No historical conversion or automatic execution is included.

The parent-first cohort roster contains 38 observation relations; reverse
order is only a proposed expiration plan, not a runnable deletion path.
DHCPv6 has a cyclic relay FK: retain the constraint pending a tested
partition retirement solution; do not weaken referential integrity based
on an untested assumption. The retention branch recognizes only four
observation parents and has a 2048-leaf inventory limit. At 90 fully
provisioned days the expanded observation roster requires 3420 leaves
(3510 with 90 conntrack leaves), before future-day margin. Catalog/lock
costs need measurement; do not blindly raise the limit or create historical
empty partitions. A merge must define the V7 activation cohort boundary,
legacy versus expanded roster handling, extend inventory/move/expiry and
prove FK/index/TOAST handling and the admission floor. Do not run old
retention executors against V7 evidence. No expiration or tier movement
is authorized or performed here.

## Sparse control cohort provisioning

The daily full-roster count is an upper bound, not a target. Migration
0017 adds one maintenance-only membership row per explicitly provisioned
UTC day. The candidate provisioning script accepts an explicit list of
required typed tables, closes it under FK dependencies (including the
DHCPv6 relay cycle), creates only missing requested partitions and
updates membership atomically. Existing declared/catalog discrepancies
fail closed; a lost leaf is never silently replaced. No default partition,
per-packet DDL or independent policy is introduced. The Go helper can
derive a bounded per-day demand hint from an already-projected window,
using the same microsecond rounding as binary COPY. This is not a new
mandatory hot-path scan. The future maintenance handoff must retain
originals and retry whole transactions for missing partitions, and
provision known common tables ahead of time to avoid avoidable rollback.
The existing V6 inventory/move/expiry implementation still needs merged
manifest-aware logic, a durable activation boundary and tested FK-safe
retirement. A missing manifest must not be interpreted as an empty V7
day after activation. The 3420 full-roster leaf count remains the
worst-case planning figure; no actual savings are claimed until measured.
No migration, DDL or live sensor admission has been executed.

## Candidate Linux capture integration

The existing AF_PACKET engine now selects V7 once for explicit diagnostic
stdout capture. The restored VLAN frame is decoded once by FrameWithProtocols;
only a sparse control pointer is queued, not the whole dispatch structure
or raw packet bytes. The output reuses the native append buffer. V7 remains
blocked from managed V6 custody and rolling V5 output. Existing V5/V6
selection and managed grouping remain unchanged. A new opt-in
--promiscuous diagnostic flag and managed promiscuous config field request
socket-scoped PACKET_MR_PROMISC membership on selected interfaces; failure
is visible, and socket close releases membership. No global NIC flags,
trunk configuration, VLAN subinterfaces or routes are changed. Promiscuous
capture does not make a switched trunk a SPAN port. Tests cover membership
ABI, auxdata-restored stacked VLAN ownership and schema gates. Managed V7
publication, Wi-Fi egress binding and ARM acceptance remain pending.

## Candidate managed local publication

The V7 producer uses the existing active/release custody implementation,
with observation_schema=7 and explicit --candidate-local-only. Its
observation lane requires the bounded linked serial publication profile.
Native single/group writes consume the same sparse extension already
decoded by capture, reuse the coalesced writer and retain existing count,
time, safety-byte, fsync, pressure and recovery boundaries. The active
lane and origin bind sensor, stream and schema version; use a new private
root, never relabel existing custody. Arbitrary JSON is refused by the
V7 active writer. V6 remains the default. The operational sender rejects
producer configuration specifying V7; network/container admission
and receiver integration are not enabled by this change. No new worker,
compression pass or queue. Actual local recovery and ARM acceptance
remain required.

## Acceptance

For every protocol: use positive, malformed, truncated and unknown fixtures,
fuzz lengths, verify canonical encoding and independently compare all fields
and ordered child rows after SoR ingestion. Preserve original identity and
custody proof; do not retire source batches on incomplete verification.
Run existing Gateway regression and Pi ARM64 live acceptance before deployment.

## Linux sender egress configuration

The optional sender fields are `egress_interface` (e.g. `wlan0`) and
`egress_dns_server` (optional numeric IP:port, e.g. the configured
reachable DNS service). Linux binds each new TCP or DNS UDP/TCP socket
using SO_BINDTODEVICE. Receiver delivery, including the custom verified
TLS dialer and bulk delivery, and independent CRL acquisition share
the same policy. Go DNS uses interface-bound sockets; a local
resolv.conf stub may be unreachable under binding, so configure a
reachable numeric DNS endpoint if needed. No proxy, route edits,
static source IP or unbound fallback. Empty configuration retains
existing UDM-Pro defaults. Interface disappearance/down state, missing
route or bind permission causes failure and existing retry/custody
handling applies. Pi deployment must validate actual Wi-Fi routes,
DNS and kernel/service socket-binding permissions; no global
capability change is made to the existing UDM unit. V7 network
admission remains disabled. Tests are not yet executed.
