-- Disposable database only, run after schema creation as owner.
BEGIN;
SET TIME ZONE 'America/New_York';
DO $$
DECLARE
 k text; mh text; manifest text; completion text; proof text; membership text;
 cohort uuid;
BEGIN
 k:=encode(sha256(convert_to('pathfinder-receiver-ready-v1','UTF8')||decode('00','hex')||convert_to('sensor-a','UTF8')||decode('00','hex')||convert_to('observations','UTF8')||decode('00','hex')||convert_to('batch-a','UTF8')),'hex');
 manifest:=jsonb_build_object('format','pathfinder-cold-original-v1','key',k,
 'receipt',jsonb_build_object('format','pathfinder-receiver-ready-v1','already_preserved',false,'sensor_id','sensor-a','stream','observations','batch_id','batch-a','schema_version','6','sha256',repeat('a',64),'payload_bytes',600,'record_count',3,'preserved_at','2026-12-30T01:01:00Z','first_observed_at','2026-12-30T00:59:59.999999999Z','last_observed_at','2026-12-30T01:00:00.000000001Z'),
 'receipt_sha256',repeat('b',64),'codec','zstd','codec_version','1.5.7','level',8,'encoded_bytes',100,'encoded_sha256',repeat('c',64))::text;
 mh:=encode(sha256(convert_to(manifest,'UTF8')),'hex');
 completion:=jsonb_build_object('format','pathfinder-cold-writer-completion-v1','key',k,'manifest_sha256',mh)::text;
 membership:='[{"hour":"2026-12-30T00:00:00Z","records":2},{"hour":"2026-12-30T01:00:00Z","records":1}]';
 proof:=jsonb_build_object('membership_sha256',encode(sha256(convert_to(membership,'UTF8')),'hex'),'format','pathfinder-cold-readback-v2','key',k,'manifest_sha256',mh,'receipt_sha256',repeat('b',64),'original_sha256',repeat('a',64),'original_bytes',600,'records',3,'encoded_sha256',repeat('c',64),'encoded_bytes',100)::text;
 BEGIN
  PERFORM archive_catalog.register_original(manifest,completion,replace(proof,repeat('c',64),repeat('d',64)));
  RAISE EXCEPTION 'bad proof accepted' USING ERRCODE='ZX001';
 EXCEPTION WHEN SQLSTATE 'ZX001' THEN RAISE; WHEN OTHERS THEN NULL; END;
 BEGIN
  PERFORM archive_catalog.register_verified(manifest,completion,proof,'[{"hour":"2026-12-30T00:00:00Z","records":3}]');
  RAISE EXCEPTION 'unbound membership accepted' USING ERRCODE='ZX001';
 EXCEPTION WHEN SQLSTATE 'ZX001' THEN RAISE; WHEN OTHERS THEN NULL; END;
 IF EXISTS(SELECT 1 FROM archive_catalog.archive_original) THEN RAISE EXCEPTION 'partial original registration'; END IF;
 IF NOT archive_catalog.register_original(manifest,completion,proof) THEN RAISE EXCEPTION 'first registration did not insert'; END IF;
 IF archive_catalog.register_original(manifest,completion,proof) THEN RAISE EXCEPTION 'duplicate registration inserted'; END IF;
 IF (SELECT count(*) FROM archive_catalog.archive_availability_event)<>1 THEN RAISE EXCEPTION 'duplicate availability'; END IF;
 IF (SELECT membership_complete FROM archive_catalog.original_lookup WHERE original_key=k) THEN RAISE EXCEPTION 'unearned membership'; END IF;
 BEGIN
  PERFORM archive_catalog.register_membership(k,'[{"hour":"2026-12-30T00:00:00Z","records":1}]');
  RAISE EXCEPTION 'incomplete membership accepted' USING ERRCODE='ZX001';
 EXCEPTION WHEN SQLSTATE 'ZX001' THEN RAISE; WHEN OTHERS THEN NULL; END;
 IF EXISTS(SELECT 1 FROM archive_catalog.evidence_storage_catalog) THEN RAISE EXCEPTION 'partial cohort commit'; END IF;
 membership:='[{"hour":"2026-12-30T00:00:00Z","records":2},{"hour":"2026-12-30T01:00:00Z","records":1}]';
 IF NOT archive_catalog.register_verified(manifest,completion,proof,membership) THEN RAISE EXCEPTION 'membership not inserted'; END IF;
 IF archive_catalog.register_verified(manifest,completion,proof,membership) THEN RAISE EXCEPTION 'atomic replay inserted'; END IF;
 IF archive_catalog.register_membership(k,membership) THEN RAISE EXCEPTION 'duplicate membership inserted'; END IF;
 IF (SELECT sum(indexed_source_records) FROM archive_catalog.hourly_archive_inventory)<>3 THEN RAISE EXCEPTION 'cross-hour double count'; END IF;
 IF (SELECT count(*) FROM archive_catalog.hourly_archive_inventory)<>2 THEN RAISE EXCEPTION 'wrong cohort count'; END IF;
 IF EXISTS(SELECT 1 FROM archive_catalog.hourly_archive_inventory WHERE online_state<>'unassigned') THEN RAISE EXCEPTION 'fabricated online state'; END IF;
 SELECT cohort_id INTO STRICT cohort FROM archive_catalog.evidence_storage_catalog WHERE storage_name='batch-20261230-0000';
 IF (SELECT indexed_source_records FROM archive_catalog.hourly_archive_inventory WHERE cohort_id=cohort)<>2 THEN RAISE EXCEPTION 'UTC membership wrong'; END IF;
 IF (SELECT archive_locator FROM archive_catalog.original_lookup WHERE original_key=k)<>left(k,2)||'/'||k||'/original.ndjson.zst' THEN RAISE EXCEPTION 'invalid locator'; END IF;
 BEGIN
  PERFORM archive_catalog.register_membership(k,'[{"hour":"2026-12-30T00:00:00Z","records":3}]');
  RAISE EXCEPTION 'conflicting replay accepted' USING ERRCODE='ZX001';
 EXCEPTION WHEN SQLSTATE 'ZX001' THEN RAISE; WHEN OTHERS THEN NULL; END;
 IF NOT (SELECT membership_complete FROM archive_catalog.original_lookup WHERE original_key=k) THEN RAISE EXCEPTION 'missing coverage'; END IF;
 IF to_regclass('archive_catalog.correlation_discovery_entry') IS NOT NULL THEN
  IF (SELECT count(*) FROM archive_catalog.correlation_discovery_entry)<>1
   OR (SELECT last_id FROM archive_catalog.correlation_feed_status)<>1
   OR (SELECT discovery_id FROM archive_catalog.correlation_discovery WHERE original_key=k)<>1
  THEN RAISE EXCEPTION 'candidate feed missing or duplicated'; END IF;
  IF (SELECT membership_sha256 FROM archive_catalog.correlation_discovery WHERE original_key=k)<>encode(sha256(convert_to(membership,'UTF8')),'hex')
  THEN RAISE EXCEPTION 'candidate membership pin differs'; END IF;
 END IF;
END;
$$;
ROLLBACK;
SELECT 'ARCHIVE_CATALOG_SQL_PASS';
