# Wireless observation contract

**Backend integration status:** the current retained C220 pipeline and measured evidence acceptance are documented in [backend acceptance](../pathfinder-backend/docs/SENSOR-SOR-ACCEPTANCE.md). Backend acceptance does not certify sensor devices. Earlier candidate statements below describe their original test scope, not the active deployment.

Status: initial typed Go implementation under development; no runtime admission, schema migration or sensor activation. Base: current main (86a920476a38c9788d32be8358512c1070c103d2).

## Governing rule

Record exact observed facts, their collection scope, time and multiplicity. Correlation is deterministic grouping of exact observed relationships, not interpretation. No inferred physical device identity, inferred presence interval, topology, ownership, distance, roaming, device type or maliciousness. An address, SSID, advertised name, company identifier or service is a reported value, not a verified device identity. Equal observed identifiers in separate namespaces are not equal keys. Absence of observation is not evidence of absence.

## Stream authority

| Stream | Version | First supported record families |
| --- | --- | --- |
| wifi | 1 | Beacon, probe response, scan result, association/reassociation frame metadata |
| bluetooth_classic | 1 | Inquiry result, extended inquiry result, locally reported connection event |
| bluetooth_le | 1 | Advertisement report, scan response report, locally reported connection event |

The initial supported set is deliberately bounded. Unsupported or unexposed information is not synthesized. Future explicit typed extensions may require a new schema version. Existing observations/7, conntrack/1, identity/1 and health/2 are unchanged. No wireless admission until producer/sender/receiver/A/B capability gates and maintenance support all pass.

## Collection authority

Distinguish passive_frame, passive_report, active_discovery, local_stack_event, cached_report. Each adapter declares its source and actual mode, including unknown/unsupported capability and OS filtering. Cached reports without trustworthy observation time do not enter historical observation counts; report their availability as health. API report time must not be relabeled as RF arrival time. Never claim a scan result is a received raw frame. No active discovery by default; any active operation requires explicit config and separate provenance. No association, pairing, remote service enumeration or arbitrary application payload capture required by this contract. No keys, credentials, decrypted traffic or full packet capture. Only collect on authorized interfaces and scope.

## Exact aggregation

A producer publishes canonical typed facts, not raw transmissions. For repeatable report/frame families it may aggregate identical complete semantic tuples in fixed UTC windows. An initial proposed window is 300 seconds, configurable to a positive whole-second divisor of 3600; the window must never straddle UTC midnight or an hourly correlation boundary. Bucket width is part of the record, not assumed from current config. Nonrepeatable association and local connection events are individual observed events (count=1), with actual timestamps and exact status facts. A repeat of such an event is still another source report; do not infer a single session.

Key equality includes stream/version, sensor identity, stable capture-instance namespace, interface/index, radio identifier, capture method, timestamp source, observation kind, decode state, exact typed fields and ordered children including multiplicity and presence/null/empty distinctions. Do not case-fold names or SSIDs, sort a source-ordered list, infer a missing address role, or equate unavailable with zero. Dynamic per-report time and signal measurements are excluded from equality and instead represented by exact time extrema, count and separately measured statistics. Other per-frame fields not represented in the contract are not claims of equivalence. Aggregate only the explicitly defined source facts.

One record for each exact tuple per window is desirable, not required. Bounded memory pressure, configuration change, restart or publication may flush partial summaries; merge identical keys in the backend by exact integer addition and extrema. A flush must preserve every already accepted report or explicitly account for loss. Repeated delivery of the same original must be idempotent; separate genuinely observed reports are never deduplicated across sensors or interfaces. No retention of unbounded in-memory identifiers; configurable cardinality, memory and queue limits; no silent evictions.

## Wire framing and common record

Use the existing authenticated, bounded original batch envelope and NDJSON transport. The record fields below are proposed strict V1 logical schema; the wirelessv1 package uses canonical compact Go JSON with explicit null keys, lowercase hexadecimal bytes, exact typed fields, and byte-for-byte re-encoding on decode (rejects missing, duplicate, unknown and noncanonical input). Source records are bounded to 256 KiB, ordered lists to 256 items and scope strings to 256 bytes. CI and native acceptance are required before activation. No compatibility acceptance via loose JSON maps. Source ordinal is one-based line position; batch and sensor UUID authority come from receiver registration and existing original identity rules.

| Field | Wire representation / semantics |
| --- | --- |
| schema_version | integer 1 |
| sensor_id | exact registered wire sensor identifier |
| capture_instance | nonempty source-assigned capture epoch identifier, stable across reports within an instance |
| interface_name | nonempty source interface name |
| interface_index | nullable nonnegative integer, no fabricated value |
| radio_id | nullable source-local opaque radio identifier |
| capture_method | enum above |
| timestamp_source | rf_clock, driver_clock, host_receive, api_report; adapter declares actual source |
| kind | stream-specific record kind |
| decode_state | complete, partial, truncated, malformed, unsupported |
| window_start_ns | signed integer Unix UTC ns, aligned to width |
| window_seconds | positive divisor of 3600 |
| first_ns / last_ns | exact minimum and maximum observed/report timestamps, within half-open window |
| count | positive integer number of source reports represented, not estimated RF transmissions |
| rssi | nullable measurement summary: count, minimum_dbm, maximum_dbm, sum_dbm |
| tx_power | nullable summary with same integer measurement semantics, distinct from RSSI |
| facts | exactly one stream-specific typed facts object |

Measurement summaries represent integral dBm values exposed by the adapter only; unavailable, fractional or other-unit readings are not silently rounded into the initial integer-dBm profile. A missing measurement summary means no representable readings. Count must be positive and <= source count; min<=max; sum must lie within count*min and count*max using checked arithmetic. Canonical wire integer bounds must fit PostgreSQL bigint for individual counts and sums, with checked addition. No NaN, saturation, averaged means, last-only values, invented samples or floating point sum. Individual source events use count=1 and first=last. Report exact original record count separately from represented report count. Record-level timestamp range is first..last, not bucket start or publication time. Correlation counts report occurrences, not individual unique devices.

## Backend authority

A and B independently traverse the same durable original and verify every typed value, summary, child row, order and original identity. B verifies what the producer published, not unretained RF frames. Use the shared receiver and exact receipt retirement; only canonical committed B-proven/retired originals enter correlation. Partial/expired original handling follows explicit retention dispositions and never masquerades as full acceptance.

See [field map](WIRELESS-DATA-MAP.md), [backend design](../pathfinder-backend/docs/WIRELESS-RELATIONAL-CORRELATION.md) and [acceptance gates](WIRELESS-ACCEPTANCE.md).
