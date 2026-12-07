# Active SoR retention and correlation dictionary

This overlay supplements the [embedded migration dictionary](DB-DATA-DICTIONARY.md). Physical DDL in the guarded SQL scripts is authoritative. It is not an independently inventoried live catalog; reconcile against native catalog before release. The active observation/control roster is in the [sensor map](../../../docs/SENSOR-DATA-MAP.md). Embedded migrations 0017 and 0018 define sensor_control_cohort (provisioned membership) and sensor_control_demand (pending requests), both documented in the embedded dictionary.

## pathfinder.sensor_retention_floor

Source: [retention-admission-fence.sql](../sql/retention-admission-fence.sql).

| Column | Type | Nullability | Meaning |
| --- | --- | --- | --- |
| stream | text | PK | observations, conntrack, identity, health |
| admitted_from | timestamptz | Required | Committed minimum admitted observation time; negative infinity allowed |

A acquires the stream floor using a restricted SECURITY DEFINER function with a shared row lock through the original transaction. B reads the floor independently. Maintenance advances the floor through guarded retirement.

## pathfinder.sensor_batch additions

Source: [retention-mixed-admission.sql](../sql/retention-mixed-admission.sql).

| Column | Type | Nullability | Meaning |
| --- | --- | --- | --- |
| retention_mixed_floor | timestamptz | Nullable | Stable committed floor used for mixed selection |
| retention_original_records | bigint | Nullable | Original count before retained subset |
| retention_ordinal_sha256 | text | Nullable | Exact retained ordinal digest |

All three are absent for normal admission or present together for a valid mixed selection; original count exceeds retained count. V7 admission constraint permits compatible V6 and V7 observation records; other stream versions stay independent.

## pathfinder_correlation.hourly_relationship

Source: [retention-correlation-schema.sql](../sql/retention-correlation-schema.sql). Range partitioned by hour_start; UTC daily cohort management. Unique NULLS NOT DISTINCT on hour_start, ip, kind, name, sensor_id, interface_name, interface_index, vlan_id. Full-key name and IP indexes support scoped lookups.

| Column | Type | Nullability | Meaning |
| --- | --- | --- | --- |
| hour_start | timestamptz | Required | UTC hour derived from observed nanoseconds |
| sensor_id | uuid | Required | FK pathfinder.sensor |
| interface_name | text | Required | Observation point |
| interface_index | integer | Nullable | Source interface index |
| vlan_id | integer | Nullable | Observed VLAN context |
| kind | text | Required | sni_destination, dns_answer_a, dns_answer_aaaa |
| name | text | Required | Normalized observed name |
| ip | inet | Required | Host address |
| sightings | bigint | Required | Positive count |
| first_ns | bigint | Required | Earliest observed nanoseconds |
| last_ns | bigint | Required | Latest observed nanoseconds |

DNS owner/answer relationship is not evidence of contact. Identical DNS answers in one observation count once. SNI requires an observed ClientHello and destination IP. No threat or endpoint attribution is inferred.

## pathfinder_correlation.batch_coverage

| Column | Type | Nullability | Meaning |
| --- | --- | --- | --- |
| batch_id | uuid | PK | FK pathfinder.sensor_batch |
| source_records | bigint | Required | Exact retained source count |
| relationship_keys | bigint | Required | Nonnegative distinct relationship key count |
| relationship_sightings | bigint | Required | Nonnegative projected sightings |
| completed_at | timestamptz | Required | Server completion time |
| projection_version | integer | Required | Version 1 |

Coverage and rollup commit atomically. No permanent per-packet contribution copy. Retention coordinates coverage, source cohorts and relationship partitions. See [runtime architecture](../../docs/OBSERVATION-RETENTION.md).
