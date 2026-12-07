-- Bounded V7 control-partition demand and maintenance-only provisioner.
-- No raw source payload or per-record scheduling state.
CREATE TABLE pathfinder.sensor_control_demand (
 cohort_day date PRIMARY KEY CHECK (isfinite(cohort_day)),
 members text[] NOT NULL CHECK (cardinality(members) BETWEEN 1 AND 34 AND array_position(members,NULL::text) IS NULL)
);
REVOKE ALL ON pathfinder.sensor_control_demand FROM PUBLIC;

CREATE FUNCTION pathfinder.ensure_sensor_control_cohort(p_day date,p_space text,p_members text[])
RETURNS void LANGUAGE plpgsql SECURITY INVOKER
SET search_path=pg_catalog,pg_temp SET timezone='UTC' SET datestyle='ISO, YMD'
AS $cohort$
DECLARE
 d date := p_day;
 sp text := p_space;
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
 message_leaf text;
 option_leaf text;
 floor timestamptz;
 requested text[];
 declared text[];
 actual text[];
 desired text[];
 missing_manifest boolean;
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
 -- One membership record per day. An absent record is only a new day
 -- if no candidate leaves already exist. Missing declared leaves or extra
 -- leaves are drift, not safe to recreate automatically.
 requested:=p_members;
 IF requested IS NULL OR cardinality(requested)>34 OR EXISTS(
  SELECT 1 FROM unnest(requested) AS x(n) WHERE n IS NULL OR NOT n=ANY(table_roster)
 ) THEN RAISE EXCEPTION 'invalid requested control roster'; END IF;
 SELECT members INTO declared FROM pathfinder.sensor_control_cohort WHERE cohort_day=d FOR UPDATE;
 missing_manifest:=NOT FOUND;
 IF missing_manifest THEN declared:=ARRAY[]::text[]; END IF;

 -- Catalog identity/bounds are checked independently of leaf names.
 -- Any default, nested, detached-pending or overlapping nonexact child
 -- blocks provisioning rather than silently hiding historical data.
 IF EXISTS (
 SELECT 1 FROM pg_inherits h JOIN pg_class p ON p.oid=h.inhparent
 JOIN pg_class c ON c.oid=h.inhrelid
 WHERE p.relnamespace='pathfinder'::regnamespace AND p.relname::text=ANY(table_roster)
 AND (c.relkind<>'r' OR c.relnamespace<>p.relnamespace OR h.inhdetachpending
 OR pg_get_expr(c.relpartbound,c.oid) !~ $re$^FOR VALUES FROM \('[^']+'\) TO \('[^']+'\)$re$)
 ) THEN RAISE EXCEPTION 'unclassified control partition blocks provisioning'; END IF;
 WITH leaves AS (
 SELECT p.relname::text parent,c.relname::text leaf_name,
 regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \('([^']+)'\) TO \('([^']+)'\)$re$) b
 FROM pg_inherits h JOIN pg_class p ON p.oid=h.inhparent JOIN pg_class c ON c.oid=h.inhrelid
 WHERE p.relnamespace='pathfinder'::regnamespace AND p.relname::text=ANY(table_roster)
 ), overlapping_leaves AS (
 SELECT parent,leaf_name,b FROM leaves WHERE b[1]::timestamptz<hi AND b[2]::timestamptz>lo
 )
 SELECT coalesce(array_agg(parent ORDER BY array_position(table_roster,parent)),ARRAY[]::text[])
 INTO actual FROM overlapping_leaves;
 IF declared IS DISTINCT FROM actual THEN RAISE EXCEPTION 'control cohort membership drift: %',d; END IF;

 -- Recursively close the requested set under the exact FK dependencies.
 -- UNION (not UNION ALL) terminates the deliberate DHCPv6 cycle.
 WITH RECURSIVE deps(child,parent) AS (VALUES
    ('sensor_observation_vlan_tag','sensor_observation_control'),
    ('sensor_observation_fragment','sensor_observation_control'),
    ('sensor_observation_stp','sensor_observation_control'),
    ('sensor_observation_stp_mstp_instances','sensor_observation_stp'),
    ('sensor_observation_cdp','sensor_observation_control'),
    ('sensor_observation_cdp_tlvs','sensor_observation_cdp'),
    ('sensor_observation_cdp_tlvs_addresses','sensor_observation_cdp_tlvs'),
    ('sensor_observation_lldp','sensor_observation_control'),
    ('sensor_observation_lldp_tlvs','sensor_observation_lldp'),
    ('sensor_observation_dhcp_v4','sensor_observation_control'),
    ('sensor_observation_dhcp_v4_options','sensor_observation_dhcp_v4'),
    ('sensor_observation_nd','sensor_observation_control'),
    ('sensor_observation_nd_options','sensor_observation_nd'),
    ('sensor_observation_eapol','sensor_observation_control'),
    ('sensor_observation_radius','sensor_observation_control'),
    ('sensor_observation_radius_attributes','sensor_observation_radius'),
    ('sensor_observation_llmnr','sensor_observation_control'),
    ('sensor_observation_llmnr_questions','sensor_observation_llmnr'),
    ('sensor_observation_llmnr_records','sensor_observation_llmnr'),
    ('sensor_observation_llmnr_records_nb_addresses','sensor_observation_llmnr_records'),
    ('sensor_observation_nbns','sensor_observation_control'),
    ('sensor_observation_nbns_questions','sensor_observation_nbns'),
    ('sensor_observation_nbns_records','sensor_observation_nbns'),
    ('sensor_observation_nbns_records_nb_addresses','sensor_observation_nbns_records'),
    ('sensor_observation_eigrp','sensor_observation_control'),
    ('sensor_observation_eigrp_tlvs','sensor_observation_eigrp'),
    ('sensor_observation_ospf','sensor_observation_control'),
    ('sensor_observation_igmp','sensor_observation_control'),
    ('sensor_observation_igmp_groups','sensor_observation_igmp'),
    ('sensor_observation_lacp','sensor_observation_control'),
    ('sensor_observation_lacp_tlvs','sensor_observation_lacp'),
    ('sensor_observation_dhcp_v6','sensor_observation_control'),
    ('sensor_observation_dhcp_v6','sensor_observation_dhcp_v6_option'),
    ('sensor_observation_dhcp_v6_option','sensor_observation_dhcp_v6')
 ), need(n) AS (
 SELECT unnest(declared||requested)
 UNION
 SELECT deps.parent FROM need JOIN deps ON deps.child=need.n
 )
 SELECT coalesce(array_agg(n ORDER BY array_position(table_roster,n)),ARRAY[]::text[])
 INTO desired FROM need;
 IF NOT declared <@ desired THEN RAISE EXCEPTION 'cannot remove membership by provisioning'; END IF;
 PERFORM set_config('default_tablespace',sp,true);
 FOREACH tbl IN ARRAY desired LOOP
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
 -- Recursive FKs are strictly local to the two UTC leaves. They must be
 -- installed before any evidence enters either leaf.
 IF 'sensor_observation_dhcp_v6'=ANY(desired) THEN
  message_leaf:='sensor_observation_dhcp_v6_'||to_char(d,'YYYYMMDD');
  option_leaf:='sensor_observation_dhcp_v6_option_'||to_char(d,'YYYYMMDD');
  IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid=format('pathfinder.%I',option_leaf)::regclass AND conname='pf_dhcpv6_option_parent_local') THEN
   EXECUTE format('ALTER TABLE pathfinder.%I ADD CONSTRAINT pf_dhcpv6_option_parent_local FOREIGN KEY (observation_at,observation_id,message_ordinal,parent_option_ordinal) REFERENCES pathfinder.%I(observation_at,observation_id,message_ordinal,option_ordinal) ON DELETE RESTRICT',option_leaf,option_leaf);
  END IF;
  IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid=format('pathfinder.%I',message_leaf)::regclass AND conname='pf_dhcpv6_relay_parent_local') THEN
   EXECUTE format('ALTER TABLE pathfinder.%I ADD CONSTRAINT pf_dhcpv6_relay_parent_local FOREIGN KEY (observation_at,observation_id,parent_message_ordinal,parent_option_ordinal) REFERENCES pathfinder.%I(observation_at,observation_id,message_ordinal,option_ordinal) DEFERRABLE INITIALLY DEFERRED',message_leaf,option_leaf);
  END IF;
 END IF;
 INSERT INTO pathfinder.sensor_control_cohort(cohort_day,members) VALUES (d,desired)
 ON CONFLICT (cohort_day) DO UPDATE SET members=excluded.members
 WHERE pathfinder.sensor_control_cohort.members IS DISTINCT FROM excluded.members;
END
$cohort$;
REVOKE ALL ON FUNCTION pathfinder.ensure_sensor_control_cohort(date,text,text[]) FROM PUBLIC;

-- A may publish only a bounded set of canonical relation names for a
-- non-expired UTC cohort. It cannot create partitions or alter membership.
CREATE FUNCTION pathfinder.request_sensor_control_cohort(p_day date,p_members text[])
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp
AS $demand$
DECLARE
 allowed constant text[] := ARRAY[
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
 floor timestamptz;
 wanted text[];
 have text[];
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR p_day IS NULL OR NOT isfinite(p_day)
 OR p_members IS NULL OR cardinality(p_members) NOT BETWEEN 1 AND 34
 OR EXISTS(SELECT 1 FROM unnest(p_members) AS u(n) WHERE n IS NULL OR NOT n=ANY(allowed))
 THEN RAISE EXCEPTION 'invalid control demand'; END IF;
 SELECT admitted_from INTO STRICT floor FROM pathfinder.sensor_retention_floor WHERE stream='observations' FOR SHARE;
 IF (p_day::timestamp AT TIME ZONE 'UTC')<floor THEN RETURN; END IF;
 SELECT members INTO have FROM pathfinder.sensor_control_cohort WHERE cohort_day=p_day;
 SELECT array_agg(n ORDER BY array_position(allowed,n)) INTO wanted
 FROM (SELECT DISTINCT n FROM unnest(p_members) AS u(n) WHERE NOT n=ANY(coalesce(have,ARRAY[]::text[]))) x;
 IF wanted IS NULL THEN RETURN; END IF;
 INSERT INTO pathfinder.sensor_control_demand AS q(cohort_day,members) VALUES(p_day,wanted)
 ON CONFLICT(cohort_day) DO UPDATE SET members=ARRAY(
 SELECT n FROM (SELECT DISTINCT n FROM unnest(q.members||excluded.members) AS u(n)) d ORDER BY array_position(allowed,n))
 WHERE NOT excluded.members <@ q.members;
END
$demand$;
REVOKE ALL ON FUNCTION pathfinder.request_sensor_control_cohort(date,text[]) FROM PUBLIC;
