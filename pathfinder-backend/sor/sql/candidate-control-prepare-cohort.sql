-- Candidate extension provisioning only. No activation, movement or expiry.
-- psql -X -1 -v ON_ERROR_STOP=1 -v day=YYYY-MM-DD -v fast_space=NAME -f ...
SET LOCAL timezone='UTC';
SET LOCAL datestyle='ISO, YMD';
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='60s';
SELECT set_config('pathfinder.control_cohort_day', :'day',true),
       set_config('pathfinder.control_cohort_fast_space', :'fast_space',true);
DO $cohort$
DECLARE
 d date := current_setting('pathfinder.control_cohort_day')::date;
 sp text := current_setting('pathfinder.control_cohort_fast_space');
 lo timestamptz;
 hi timestamptz;
 tbl text;
 leaf text;
 parent_oid oid;
 base_oid oid;
 base_name text;
 base_bound text;
 base_space text;
 leaf_oid oid;
 floor timestamptz;
 table_roster text[] := ARRAY[
  'sensor_observation_control',
  'sensor_observation_vlan_tag',
  'sensor_observation_fragment',
  'sensor_observation_stp',
  'sensor_observation_stp_mstp_instances',
  'sensor_observation_cdp',
  'sensor_observation_cdp_tlvs',
  'sensor_observation_cdp_tlvs_addresses',
  'sensor_observation_lldp',
  'sensor_observation_lldp_tlvs',
  'sensor_observation_dhcp_v4',
  'sensor_observation_dhcp_v4_options',
  'sensor_observation_nd',
  'sensor_observation_nd_options',
  'sensor_observation_eapol',
  'sensor_observation_radius',
  'sensor_observation_radius_attributes',
  'sensor_observation_llmnr',
  'sensor_observation_llmnr_questions',
  'sensor_observation_llmnr_records',
  'sensor_observation_llmnr_records_nb_addresses',
  'sensor_observation_nbns',
  'sensor_observation_nbns_questions',
  'sensor_observation_nbns_records',
  'sensor_observation_nbns_records_nb_addresses',
  'sensor_observation_eigrp',
  'sensor_observation_eigrp_tlvs',
  'sensor_observation_ospf',
  'sensor_observation_igmp',
  'sensor_observation_igmp_groups',
  'sensor_observation_lacp',
  'sensor_observation_lacp_tlvs',
  'sensor_observation_dhcp_v6',
  'sensor_observation_dhcp_v6_option'
 ];
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR d IS NULL OR NOT isfinite(d)
 OR NOT EXISTS(SELECT 1 FROM pg_tablespace WHERE spcname=sp)
 OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspname IN ('pathfinder_retention_previous','pathfinder_retention_stage'))
 THEN RAISE EXCEPTION 'approved clone and explicit FAST cohort required'; END IF;
 IF NOT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass
 AND tgname='sensor_batch_retention_admission' AND tgenabled IN ('O','A'))
 THEN RAISE EXCEPTION 'retention admission fence required'; END IF;
 SELECT admitted_from INTO STRICT floor FROM pathfinder.sensor_retention_floor WHERE stream='observations' FOR UPDATE;
 lo:=d::timestamp AT TIME ZONE 'UTC'; hi:=(d+1)::timestamp AT TIME ZONE 'UTC';
 IF lo<floor THEN RAISE EXCEPTION 'cannot provision expired cohort'; END IF;
 LOCK TABLE ONLY pathfinder.sensor_observation IN SHARE UPDATE EXCLUSIVE MODE;
 base_name:='sensor_observation_'||to_char(d,'YYYYMMDD');
 SELECT c.oid,pg_get_expr(c.relpartbound,c.oid),t.spcname
 INTO STRICT base_oid,base_bound,base_space
 FROM pg_inherits h JOIN pg_class c ON c.oid=h.inhrelid
 JOIN pg_database db ON db.datname=current_database()
 JOIN pg_tablespace t ON t.oid=coalesce(nullif(c.reltablespace,0),db.dattablespace)
 WHERE h.inhparent='pathfinder.sensor_observation'::regclass
 AND c.relname=base_name AND c.relnamespace='pathfinder'::regnamespace AND c.relkind='r' AND NOT h.inhdetachpending;
 IF base_bound<>format('FOR VALUES FROM (%L) TO (%L)',lo,hi) OR base_space<>sp
 THEN RAISE EXCEPTION 'base bounds or FAST tablespace mismatch'; END IF;
 EXECUTE format('LOCK TABLE ONLY pathfinder.%I IN SHARE UPDATE EXCLUSIVE MODE',base_name);
 FOREACH tbl IN ARRAY table_roster LOOP
  parent_oid:=format('pathfinder.%I',tbl)::regclass;
  IF (SELECT relkind FROM pg_class WHERE oid=parent_oid)<>'p' THEN RAISE EXCEPTION 'unpartitioned control table %',tbl; END IF;
  EXECUTE format('LOCK TABLE ONLY pathfinder.%I IN SHARE UPDATE EXCLUSIVE MODE',tbl);
  leaf:=tbl||'_'||to_char(d,'YYYYMMDD');
  IF length(leaf)>63 THEN RAISE EXCEPTION 'unsafe partition identifier %',leaf; END IF;
  leaf_oid:=to_regclass(format('pathfinder.%I',leaf));
  IF leaf_oid IS NULL THEN
   EXECUTE format('CREATE TABLE pathfinder.%I PARTITION OF pathfinder.%I FOR VALUES FROM (%L) TO (%L) TABLESPACE %I',leaf,tbl,lo,hi,sp);
   leaf_oid:=format('pathfinder.%I',leaf)::regclass;
  END IF;
  IF NOT EXISTS(SELECT 1 FROM pg_inherits h JOIN pg_class c ON c.oid=h.inhrelid
   JOIN pg_database db ON db.datname=current_database()
   JOIN pg_tablespace t ON t.oid=coalesce(nullif(c.reltablespace,0),db.dattablespace)
   WHERE h.inhparent=parent_oid AND h.inhrelid=leaf_oid AND NOT h.inhdetachpending
   AND c.relkind='r' AND pg_get_expr(c.relpartbound,c.oid)=base_bound AND t.spcname=sp)
  THEN RAISE EXCEPTION 'control cohort bounds/placement mismatch %',leaf; END IF;
  IF EXISTS(SELECT 1 FROM pg_class c JOIN pg_database db ON db.datname=current_database()
    JOIN pg_tablespace t ON t.oid=coalesce(nullif(c.reltablespace,0),db.dattablespace)
    WHERE (c.oid=(SELECT reltoastrelid FROM pg_class WHERE oid=leaf_oid)
    OR c.oid IN (SELECT indexrelid FROM pg_index WHERE indrelid IN (leaf_oid,(SELECT reltoastrelid FROM pg_class WHERE oid=leaf_oid)))) AND t.spcname<>sp)
  OR EXISTS(SELECT 1 FROM pg_index WHERE indrelid IN (leaf_oid,(SELECT reltoastrelid FROM pg_class WHERE oid=leaf_oid)) AND NOT indisvalid)
  THEN RAISE EXCEPTION 'control cohort index/TOAST placement mismatch %',leaf; END IF;
 END LOOP;
END
$cohort$;
SELECT 'CONTROL_COHORT_PREPARED_CANDIDATE_ONLY' AS result;
