-- Owner-only isolated development candidate. No retirement authorization,
-- live scheduler dispatch or production installation. Caller must supply an
-- already independently verified retained original; CI uses typed fixtures.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres' THEN
  RAISE EXCEPTION 'authorized isolated SoR required';
 END IF;
END $guard$;

CREATE FUNCTION pathfinder_correlation.merge_wireless_candidate_batch(wanted uuid, window_records integer DEFAULT 128, max_batch_keys integer DEFAULT 1000000)
RETURNS TABLE(source_records bigint,represented_reports bigint,relationship_keys bigint,relationship_sightings bigint,already_complete boolean)
LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog,pg_temp
SET timezone='UTC' SET bytea_output='hex' SET lock_timeout='2s'
AS $merge$
DECLARE
 family text; parent_name text; expected bigint; original_count bigint; lo date; hi date;
 actual bigint; distinct_ord bigint; min_ord bigint; max_ord bigint; reports bigint;
 exact_first bigint; exact_last bigint; floor_at timestamptz;
 offset_ord bigint; end_ord bigint; nkeys bigint; sightings bigint;
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR wanted IS NULL OR window_records IS NULL OR window_records NOT BETWEEN 1 AND 256
 OR max_batch_keys IS NULL OR max_batch_keys NOT BETWEEN 1 AND 1000000
 OR current_setting('transaction_isolation')<>'read committed' THEN
  RAISE EXCEPTION 'invalid isolated wireless merge authority or limits';
 END IF;
 -- Take the existing shared stream floor before locking the original.
 -- Expiration must acquire the same row exclusively before any drop.
 SELECT b.stream INTO STRICT family FROM pathfinder.sensor_batch b WHERE b.batch_id=wanted;
 IF family NOT IN ('wifi','bluetooth_classic','bluetooth_le') THEN RAISE EXCEPTION 'invalid wireless source family'; END IF;
 SELECT f.admitted_from INTO STRICT floor_at FROM pathfinder.sensor_retention_floor f WHERE f.stream=family FOR SHARE;
 -- Same batch reservation serializes replay.
 SELECT b.stream,b.record_count,coalesce(b.retention_original_records,b.record_count),(b.first_observed_at-interval '1 microsecond')::date,b.last_observed_at::date
 INTO STRICT family,expected,original_count,lo,hi
 FROM pathfinder.sensor_batch b JOIN pathfinder.sensor_batch_index_completion c
 ON c.batch_id=b.batch_id AND c.indexed_record_count=b.record_count
 WHERE b.batch_id=wanted AND b.schema_version='1' FOR UPDATE OF b;
 parent_name:=CASE family WHEN 'wifi' THEN 'sensor_wifi_observation'
 WHEN 'bluetooth_classic' THEN 'sensor_bt_classic_observation'
 WHEN 'bluetooth_le' THEN 'sensor_ble_observation' ELSE NULL END;
 IF parent_name IS NULL OR expected NOT BETWEEN 1 AND 1000000 OR original_count NOT BETWEEN expected AND 1000000 OR NOT isfinite(lo) OR NOT isfinite(hi) OR hi-lo NOT BETWEEN 0 AND 32 THEN
  RAISE EXCEPTION 'invalid wireless source family or range';
 END IF;
 SELECT p.source_records,p.represented_reports,p.relationship_keys,p.relationship_sightings
 INTO source_records,represented_reports,relationship_keys,relationship_sightings
 FROM pathfinder_correlation.wireless_batch_coverage p WHERE p.batch_id=wanted AND p.projection_version=1;
 IF FOUND THEN
  IF source_records<>expected THEN RAISE EXCEPTION 'wireless coverage conflict'; END IF;
  already_complete:=true;RETURN NEXT;RETURN;
 END IF;
 -- Batch indexes restrict both membership checks. Exact ordinals must
 -- cover 1..expected; extra rows outside the declared date range reject.
 EXECUTE format('SELECT count(*),count(DISTINCT source_ordinal),min(source_ordinal),max(source_ordinal),sum(report_count)::bigint,min(first_ns),max(last_ns) FROM pathfinder.%I WHERE batch_id=$1 AND cohort_day BETWEEN $2 AND $3',parent_name)
 INTO actual,distinct_ord,min_ord,max_ord,reports,exact_first,exact_last USING wanted,lo,hi;
 IF actual<>expected OR distinct_ord<>expected OR min_ord<1 OR max_ord>original_count OR (original_count=expected AND (min_ord<>1 OR max_ord<>expected)) OR reports IS NULL THEN RAISE EXCEPTION 'wireless source coverage mismatch'; END IF;
 EXECUTE format('SELECT count(*) FROM pathfinder.%I WHERE batch_id=$1',parent_name) INTO actual USING wanted;
 IF actual<>expected THEN RAISE EXCEPTION 'unexpected wireless source rows'; END IF;
 PERFORM pathfinder.lock_wireless_retention_range(family,exact_first,exact_last);
 -- One batch-local delta table, never a permanent contribution history.
 -- Key ceiling is fail-closed; SQL may spill to temporary disk.
 CREATE TEMP TABLE wireless_merge_delta (LIKE pathfinder_correlation.wireless_hourly_relationship INCLUDING CONSTRAINTS INCLUDING INDEXES) ON COMMIT DROP;
 offset_ord:=min_ord;
 nkeys:=0;
 WHILE offset_ord<=max_ord LOOP
  end_ord:=least(max_ord,offset_ord+window_records-1);
  CREATE TEMP TABLE wireless_merge_claim ON COMMIT DROP AS
   SELECT e.*,CASE WHEN e.kind='wifi_bssid_security' THEN sha256(convert_to(jsonb_build_array('pathfinder-wireless-security-v1',e.capability_bits,e.rsn_version,e.rsn_capabilities,e.group_cipher,e.group_management_cipher,e.pairwise_ciphers,e.akm_suites)::text,'UTF8')) END AS security_digest
   FROM pathfinder_correlation.extract_wireless_window(wanted,family,lo,hi,offset_ord,end_ord) e;
  -- Typed security tuple equality is independent of its digest. No
  -- mutation of existing dictionary rows and no per-record SQL requests.
  CREATE TEMP TABLE wireless_merge_security ON COMMIT DROP AS
   SELECT DISTINCT security_digest AS fact_sha256,capability_bits,rsn_version,rsn_capabilities,group_cipher,group_management_cipher,pairwise_ciphers,akm_suites FROM pg_temp.wireless_merge_claim WHERE security_digest IS NOT NULL;
  INSERT INTO pathfinder_correlation.wireless_security_fact(fact_sha256,capability_bits,rsn_version,rsn_capabilities,group_cipher,group_management_cipher,pairwise_ciphers,akm_suites)
   SELECT fact_sha256,capability_bits,rsn_version,rsn_capabilities,group_cipher,group_management_cipher,pairwise_ciphers,akm_suites FROM pg_temp.wireless_merge_security ORDER BY fact_sha256
   ON CONFLICT(fact_sha256) DO NOTHING;
  PERFORM d.security_id FROM pathfinder_correlation.wireless_security_fact d JOIN pg_temp.wireless_merge_security s USING(fact_sha256) ORDER BY d.fact_sha256 FOR KEY SHARE OF d;
  IF EXISTS(SELECT 1 FROM pg_temp.wireless_merge_security s LEFT JOIN pathfinder_correlation.wireless_security_fact d USING(fact_sha256)
   WHERE d.security_id IS NULL OR ROW(s.capability_bits,s.rsn_version,s.rsn_capabilities,s.group_cipher,s.group_management_cipher,s.pairwise_ciphers,s.akm_suites) IS DISTINCT FROM ROW(d.capability_bits,d.rsn_version,d.rsn_capabilities,d.group_cipher,d.group_management_cipher,d.pairwise_ciphers,d.akm_suites)) THEN RAISE EXCEPTION 'wireless security tuple conflict'; END IF;

  CREATE TEMP TABLE wireless_merge_resolved ON COMMIT DROP AS
   SELECT c.*,d.security_id,1::integer AS schema_version,
   sha256(convert_to(jsonb_build_array('pathfinder-wireless-relationship-v1',c.stream,1,c.kind,c.subject_kind,c.subject_value,c.subject_namespace,c.object_bytes,c.object_number,c.object_uuid_width,c.security_digest,c.association_kind,c.association_status)::text,'UTF8')) AS relationship_sha256
   FROM pg_temp.wireless_merge_claim c LEFT JOIN pathfinder_correlation.wireless_security_fact d ON d.fact_sha256=c.security_digest;
  CREATE TEMP TABLE wireless_merge_relationship ON COMMIT DROP AS
   SELECT DISTINCT c.relationship_sha256,c.stream COLLATE "C" AS stream,c.schema_version AS schema_version,c.kind COLLATE "C" AS kind,c.subject_kind COLLATE "C" AS subject_kind,c.subject_value AS subject_value,c.subject_namespace COLLATE "C" AS subject_namespace,c.object_bytes AS object_bytes,c.object_number AS object_number,c.object_uuid_width AS object_uuid_width,c.security_id AS security_id,c.association_kind COLLATE "C" AS association_kind,c.association_status AS association_status FROM pg_temp.wireless_merge_resolved c;
  INSERT INTO pathfinder_correlation.wireless_relationship(relationship_sha256,stream,schema_version,kind,subject_kind,subject_value,subject_namespace,object_bytes,object_number,object_uuid_width,security_id,association_kind,association_status)
   SELECT relationship_sha256,stream,schema_version,kind,subject_kind,subject_value,subject_namespace,object_bytes,object_number,object_uuid_width,security_id,association_kind,association_status FROM pg_temp.wireless_merge_relationship ORDER BY relationship_sha256
   ON CONFLICT(relationship_sha256) DO NOTHING;
  PERFORM d.relationship_id FROM pathfinder_correlation.wireless_relationship d JOIN pg_temp.wireless_merge_relationship s USING(relationship_sha256) ORDER BY d.relationship_sha256 FOR KEY SHARE OF d;
  IF EXISTS(SELECT 1 FROM pg_temp.wireless_merge_relationship s LEFT JOIN pathfinder_correlation.wireless_relationship d USING(relationship_sha256)
   WHERE d.relationship_id IS NULL OR ROW(s.stream,s.schema_version,s.kind,s.subject_kind,s.subject_value,s.subject_namespace,s.object_bytes,s.object_number,s.object_uuid_width,s.security_id,s.association_kind,s.association_status) IS DISTINCT FROM ROW(d.stream,d.schema_version,d.kind,d.subject_kind,d.subject_value,d.subject_namespace,d.object_bytes,d.object_number,d.object_uuid_width,d.security_id,d.association_kind,d.association_status)) THEN RAISE EXCEPTION 'wireless relationship tuple conflict'; END IF;

  WITH applied AS (
  INSERT INTO pg_temp.wireless_merge_delta AS h(cohort_day,hour_start_ns,relationship_id,sensor_id,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,projection_version,first_ns,last_ns,report_count,rssi_count,rssi_min,rssi_max,rssi_sum,tx_count,tx_min,tx_max,tx_sum)
   SELECT c.cohort_day,c.hour_start_ns,d.relationship_id,c.sensor_id,c.capture_instance COLLATE "C",c.interface_name COLLATE "C",c.interface_index,c.radio_id COLLATE "C",c.capture_method COLLATE "C",c.timestamp_source COLLATE "C",1,min(c.first_ns),max(c.last_ns),sum(c.report_count)::bigint,sum(c.rssi_count)::bigint,min(c.rssi_min),max(c.rssi_max),sum(c.rssi_sum)::bigint,sum(c.tx_count)::bigint,min(c.tx_min),max(c.tx_max),sum(c.tx_sum)::bigint
   FROM pg_temp.wireless_merge_resolved c JOIN pathfinder_correlation.wireless_relationship d USING(relationship_sha256)
   GROUP BY 1,2,3,4,5,6,7,8,9,10
   ON CONFLICT(cohort_day,hour_start_ns,relationship_id,sensor_id,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,projection_version) DO UPDATE SET first_ns=least(h.first_ns,excluded.first_ns),
 last_ns=greatest(h.last_ns,excluded.last_ns),
 report_count=h.report_count+excluded.report_count,
 rssi_count=CASE WHEN h.rssi_count IS NULL AND excluded.rssi_count IS NULL THEN NULL ELSE coalesce(h.rssi_count,0)+coalesce(excluded.rssi_count,0) END,
 rssi_min=least(h.rssi_min,excluded.rssi_min),
 rssi_max=greatest(h.rssi_max,excluded.rssi_max),
 rssi_sum=CASE WHEN h.rssi_sum IS NULL AND excluded.rssi_sum IS NULL THEN NULL ELSE coalesce(h.rssi_sum,0)+coalesce(excluded.rssi_sum,0) END,
 tx_count=CASE WHEN h.tx_count IS NULL AND excluded.tx_count IS NULL THEN NULL ELSE coalesce(h.tx_count,0)+coalesce(excluded.tx_count,0) END,
 tx_min=least(h.tx_min,excluded.tx_min),
 tx_max=greatest(h.tx_max,excluded.tx_max),
 tx_sum=CASE WHEN h.tx_sum IS NULL AND excluded.tx_sum IS NULL THEN NULL ELSE coalesce(h.tx_sum,0)+coalesce(excluded.tx_sum,0) END
  RETURNING (old.relationship_id IS NULL) AS inserted
  ) SELECT nkeys+count(*) FILTER(WHERE inserted) INTO nkeys FROM applied;
  -- Count only newly inserted scoped keys (PostgreSQL 18 OLD/NEW).
  -- No repeated scan of the accumulating batch-local delta table.
  IF nkeys>max_batch_keys THEN RAISE EXCEPTION 'wireless batch key capacity exceeded'; END IF;
  DROP TABLE pg_temp.wireless_merge_relationship,pg_temp.wireless_merge_resolved,pg_temp.wireless_merge_security,pg_temp.wireless_merge_claim;
  offset_ord:=end_ord+1;
 END LOOP;
 SELECT coalesce(sum(d.report_count),0)::bigint INTO sightings FROM pg_temp.wireless_merge_delta d;
 INSERT INTO pathfinder_correlation.wireless_hourly_relationship AS h(cohort_day,hour_start_ns,relationship_id,sensor_id,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,projection_version,first_ns,last_ns,report_count,rssi_count,rssi_min,rssi_max,rssi_sum,tx_count,tx_min,tx_max,tx_sum)
 SELECT cohort_day,hour_start_ns,relationship_id,sensor_id,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,projection_version,first_ns,last_ns,report_count,rssi_count,rssi_min,rssi_max,rssi_sum,tx_count,tx_min,tx_max,tx_sum FROM pg_temp.wireless_merge_delta
 ORDER BY cohort_day,hour_start_ns,relationship_id,sensor_id,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,projection_version
 ON CONFLICT(cohort_day,hour_start_ns,relationship_id,sensor_id,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,projection_version) DO UPDATE SET first_ns=least(h.first_ns,excluded.first_ns),
 last_ns=greatest(h.last_ns,excluded.last_ns),
 report_count=h.report_count+excluded.report_count,
 rssi_count=CASE WHEN h.rssi_count IS NULL AND excluded.rssi_count IS NULL THEN NULL ELSE coalesce(h.rssi_count,0)+coalesce(excluded.rssi_count,0) END,
 rssi_min=least(h.rssi_min,excluded.rssi_min),
 rssi_max=greatest(h.rssi_max,excluded.rssi_max),
 rssi_sum=CASE WHEN h.rssi_sum IS NULL AND excluded.rssi_sum IS NULL THEN NULL ELSE coalesce(h.rssi_sum,0)+coalesce(excluded.rssi_sum,0) END,
 tx_count=CASE WHEN h.tx_count IS NULL AND excluded.tx_count IS NULL THEN NULL ELSE coalesce(h.tx_count,0)+coalesce(excluded.tx_count,0) END,
 tx_min=least(h.tx_min,excluded.tx_min),
 tx_max=greatest(h.tx_max,excluded.tx_max),
 tx_sum=CASE WHEN h.tx_sum IS NULL AND excluded.tx_sum IS NULL THEN NULL ELSE coalesce(h.tx_sum,0)+coalesce(excluded.tx_sum,0) END;
 INSERT INTO pathfinder_correlation.wireless_batch_coverage(batch_id,source_records,represented_reports,relationship_keys,relationship_sightings,projection_version)
 VALUES(wanted,expected,reports,nkeys,sightings,1);
 DROP TABLE pg_temp.wireless_merge_delta;
 source_records:=expected;represented_reports:=reports;relationship_keys:=nkeys;relationship_sightings:=sightings;already_complete:=false;
 RETURN NEXT;
END
$merge$;
REVOKE ALL ON FUNCTION pathfinder_correlation.merge_wireless_candidate_batch(uuid,integer,integer) FROM PUBLIC;
SELECT 'WIRELESS_HOURLY_MERGE_CANDIDATE_STAGED' AS result;
