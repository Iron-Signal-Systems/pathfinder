-- CI regression fixture only; not a current deployment or reporting tool.
-- DEVELOPMENT ONLY: export the exact roster from the independently accepted
-- November 24 C220 replay, never from the partial current benchmark clone.
-- Use psql -X -qAt -v ON_ERROR_STOP=1. This file does NOT unlock the accepted
-- database, change privileges, write SQL, read archive payloads, or reset data.
-- A separately approved administrator connection must already be available.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
WITH
pins AS (
    SELECT
        'Gateway'::text AS sensor_key,
        '01a20308-5a77-7af7-8d07-79c7b1b34f6b'::uuid AS sensor_id,
        '/mnt/udm-pro-20261120-0500EST/'::text AS root,
        'f3e796d8230215a28072d28d5a4afd329ea2dbc0b997e3cea11efd899c758c8d'::text AS manifest
),
segments AS (
    SELECT s.*, substr(s.custody_reference,length(p.root)+1) AS rel
    FROM pathfinder.sensor_segment s CROSS JOIN pins p
    WHERE s.sensor_id=p.sensor_id
),
batch_roster AS (
    SELECT b.segment_id,
        count(*) AS batches,
        sum(b.record_count) AS records,
        bool_and(c.indexed_record_count IS NOT NULL
            AND c.indexed_record_count=b.record_count
            AND b.sensor_id=p.sensor_id
            AND b.stream=s.stream
            AND b.payload_bytes BETWEEN 1 AND 4194304
            AND b.record_count BETWEEN 1 AND 2500
            AND b.custody_reference='frozen-replay:'||s.custody_reference||'#'||b.wire_batch_id
            AND b.wire_batch_id ~ '^frozen-v1-[0-9a-f]{32}-[0-9]{4}$') AS valid,
        jsonb_agg(jsonb_build_object(
            'UUID',b.batch_id::text,
            'WireID',b.wire_batch_id,
            'SHA256',b.payload_sha256::text,
            'Bytes',b.payload_bytes,
            'Records',b.record_count) ORDER BY b.wire_batch_id) AS roster
    FROM pathfinder.sensor_batch b
    JOIN segments s ON s.segment_id=b.segment_id
    CROSS JOIN pins p
    LEFT JOIN pathfinder.sensor_batch_index_completion c ON c.batch_id=b.batch_id
    GROUP BY b.segment_id
),
assembled AS (
    SELECT count(*) AS files,sum(b.batches) AS batches,sum(b.records) AS records,
        bool_and(b.valid AND s.record_count=b.records
            AND s.stored_bytes>0
            AND s.custody_reference=p.root||s.rel
            AND s.rel<>''
            AND s.source_filename=regexp_replace(s.rel,'^.*/','')) AS valid,
        sum(s.record_count) FILTER(WHERE s.stream='observations') AS observations,
        sum(s.record_count) FILTER(WHERE s.stream='conntrack') AS conntrack,
        sum(s.record_count) FILTER(WHERE s.stream='identity') AS identity,
        sum(s.record_count) FILTER(WHERE s.stream='health') AS health,
        jsonb_agg(jsonb_build_object(
            'RelativePath',s.rel,
            'SHA256',s.stored_sha256::text,
            'StoredBytes',s.stored_bytes,
            'Records',s.record_count,
            'Batches',b.roster) ORDER BY s.rel) AS roster
    FROM segments s JOIN batch_roster b ON b.segment_id=s.segment_id
    CROSS JOIN pins p
)
SELECT jsonb_build_object(
    'SensorID',p.sensor_key,
    'SensorUUID',p.sensor_id::text,
    'ManifestSHA256',p.manifest,
    'Files',a.files,'Batches',a.batches,'Records',a.records,
    'Segments',a.roster
)::text AS roster
FROM assembled a CROSS JOIN pins p
WHERE current_database() IN ('pathfinder_c1_accepted_20261124','pathfinder_c1_roster_export')
  AND current_user='postgres'
  AND current_setting('transaction_read_only')='on'
  AND a.files=9 AND a.batches=281 AND a.records=685218 AND a.valid
  AND a.observations=569671 AND a.conntrack=111842 AND a.identity=2446 AND a.health=1259
  AND (SELECT count(*) FROM pathfinder.sensor)=1
  AND EXISTS(SELECT 1 FROM pathfinder.sensor s WHERE s.sensor_id=p.sensor_id AND s.sensor_key=p.sensor_key)
  AND (SELECT count(*) FROM pathfinder.sensor_segment)=9
  AND (SELECT count(*) FROM pathfinder.sensor_batch)=281
  AND (SELECT count(*) FROM pathfinder.sensor_batch_index_completion)=281
  AND (SELECT sum(indexed_record_count) FROM pathfinder.sensor_batch_index_completion)=685218
  AND (SELECT count(*) FROM pathfinder.sensor_observation)=569671
  AND (SELECT count(*) FROM pathfinder.sensor_conntrack_event)=111842
  AND (SELECT count(*) FROM pathfinder.sensor_identity_snapshot)=2446
  AND (SELECT count(*) FROM pathfinder.sensor_health)=1259
  AND (SELECT count(*) FROM pathfinder.sensor_dns_question)=6592
  AND (SELECT count(*) FROM pathfinder.sensor_dns_record)=11860
  AND (SELECT count(*) FROM pathfinder.sensor_identity_endpoint)=48947
\gset
COMMIT;
\echo :roster
