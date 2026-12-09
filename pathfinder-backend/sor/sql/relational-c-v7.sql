-- Single V7 C observation path: exact childless UDP summaries; typed protocol evidence stays individual.
-- Shared base event tables, one database, no raw payload copy.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 OR to_regnamespace('pathfinder_c_retained') IS NULL
 THEN RAISE EXCEPTION 'empty isolated C candidate required'; END IF;
END $guard$;
CREATE FUNCTION pathfinder_c_retained.v7_children() RETURNS text[]
 LANGUAGE sql IMMUTABLE SET search_path=pg_catalog,pg_temp AS $$ SELECT ARRAY['sensor_observation_control',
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
  'sensor_observation_dhcp_v6_option']::text[] $$;
DO $ddl$
DECLARE t text; k record; def text; src oid; parent_name text;
 roster text[]:=pathfinder_c_retained.v7_children();
BEGIN
 FOREACH t IN ARRAY roster LOOP
  EXECUTE format('CREATE TABLE pathfinder_c_retained.%I (LIKE pathfinder_a_stage.%I INCLUDING ALL EXCLUDING INDEXES) PARTITION BY RANGE(observation_at)',t,t);
 END LOOP;
 FOREACH t IN ARRAY roster LOOP
  src:=format('pathfinder_a_stage.%I',t)::regclass;
  FOR k IN SELECT conname,contype,confrelid,pg_get_constraintdef(oid) AS ddl FROM pg_constraint WHERE conrelid=src AND contype IN ('p','u') LOOP
   EXECUTE format('ALTER TABLE pathfinder_c_retained.%I ADD CONSTRAINT %I %s',t,k.conname,k.ddl);
  END LOOP;
 END LOOP;
 FOREACH t IN ARRAY roster LOOP
  src:=format('pathfinder_a_stage.%I',t)::regclass;
  FOR k IN SELECT conname,confrelid,pg_get_constraintdef(oid) AS ddl FROM pg_constraint WHERE conrelid=src AND contype='f' LOOP
   SELECT c.relname INTO STRICT parent_name FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE c.oid=k.confrelid AND n.nspname='pathfinder_a_stage';
   IF parent_name<>'sensor_observation' AND NOT parent_name=ANY(roster) THEN RAISE EXCEPTION 'unexpected V7 parent %',parent_name; END IF;
   def:=replace(k.ddl,format('REFERENCES pathfinder_a_stage.%I(',parent_name),format('REFERENCES pathfinder_c_retained.%I(',CASE WHEN parent_name='sensor_observation' THEN 'observation_event' ELSE parent_name END));
   IF def=k.ddl THEN RAISE EXCEPTION 'unmapped V7 FK %',k.conname; END IF;
   EXECUTE format('ALTER TABLE pathfinder_c_retained.%I ADD CONSTRAINT %I %s',t,k.conname,def);
  END LOOP;
 END LOOP;
END $ddl$;
CREATE FUNCTION pathfinder_c_retained.commit_v7(p_batch uuid,p_pin text)
RETURNS TABLE(summarized bigint,individual bigint,replay boolean,expired bigint)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $commit$
DECLARE b pathfinder.sensor_batch%ROWTYPE; done pathfinder_c_retained.batch_completion%ROWTYPE;
 n bigint; events bigint; grouped bigint; t text;
 expired_count bigint; missing_count bigint; conflict_count bigint; keep_days date[];
 contract text; candidate_contract constant text:=encode(sha256(convert_to('pathfinder-c-terminal-candidate-v1','UTF8')),'hex');
BEGIN
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 IF b.stream<>'observations' OR b.schema_version<>'7' THEN RAISE EXCEPTION 'unmapped C family'; END IF;
 SELECT * INTO done FROM pathfinder_c_retained.batch_completion WHERE batch_id=p_batch;
 IF FOUND THEN
  contract:=CASE WHEN done.expired_records>0 AND current_user='postgres' THEN candidate_contract ELSE pathfinder_c_retained.retained_contract() END;
  IF done.receipt_proof IS DISTINCT FROM p_pin OR done.contract_sha256<>contract OR done.source_records<>b.record_count THEN RAISE EXCEPTION 'C replay conflict'; END IF;
  RETURN QUERY SELECT done.summarized_records,done.individual_records,true,done.expired_records; RETURN;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion c WHERE c.batch_id=p_batch AND c.receipt_proof=p_pin AND c.source_records=b.record_count AND c.reclaimed_at IS NULL)
 THEN RAISE EXCEPTION 'C requires exact A completion and B receipt pin'; END IF;
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_observation_delta) THEN RAISE EXCEPTION 'C worker delta not empty'; END IF;
 -- Read the original's typed parent rows once. Repeatable eligibility
 -- excludes DNS/TLS/ARP/enrichment/residual and non-UDP evidence.
 -- Exact nanoseconds used for bucket and extrema. Source identity for
 -- repeatable occurrences lives at batch coverage, not one row per packet.
 WITH source AS MATERIALIZED (
  SELECT o.*, (o.wire_kind='udp' AND o.wire_blocks=5 AND o.observed_at_ns>=0
    AND NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.sensor_observation_control q WHERE q.observation_at=o.observed_at AND q.observation_id=o.observation_id)
    AND NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.sensor_dns_question q WHERE q.observation_at=o.observed_at AND q.observation_id=o.observation_id)
    AND NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.sensor_dns_record q WHERE q.observation_at=o.observed_at AND q.observation_id=o.observation_id)
    AND NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.sensor_enrichment_name q WHERE q.observation_at=o.observed_at AND q.observation_id=o.observation_id)) AS repeatable
  FROM pathfinder_a_stage.sensor_observation o WHERE o.batch_id=p_batch
 ), routed AS (
  SELECT o.*,CASE WHEN repeatable THEN date '1970-01-01'+(observed_at_ns/86400000000000)::integer
   ELSE (observed_at AT TIME ZONE 'UTC')::date END AS destination_day FROM source o
 ), day_counts AS MATERIALIZED (
  SELECT destination_day,count(*) AS n FROM routed GROUP BY destination_day
 ), day_list AS (
  SELECT coalesce(array_agg(destination_day),ARRAY[]::date[]) AS days FROM day_counts
 ), day_classes AS MATERIALIZED (
  -- A family cohort is atomic: disagreement between the two anchors
  -- is corruption, never permission to expire or retain only one side.
  SELECT e.cohort_day,CASE WHEN e.disposition=s.disposition THEN e.disposition ELSE 'conflict' END AS disposition
  FROM day_list
  CROSS JOIN LATERAL pathfinder_c_retained.classify_destination_days('observations','observation_event',days) e
  JOIN LATERAL pathfinder_c_retained.classify_destination_days('observations','observation_summary',days) s USING(cohort_day)
 ), coverage AS (
  SELECT coalesce(sum(d.n),0)::bigint AS source_count,
   coalesce(sum(d.n) FILTER(WHERE c.disposition='expired'),0)::bigint AS expired_count,
   count(*) FILTER(WHERE c.disposition='missing') AS missing_count,
   count(*) FILTER(WHERE c.disposition IS NULL OR c.disposition NOT IN('retained','expired','missing')) AS conflict_count,
   coalesce(array_agg(d.destination_day) FILTER(WHERE c.disposition='retained'),ARRAY[]::date[]) AS keep_days
  FROM day_counts d LEFT JOIN day_classes c ON c.cohort_day=d.destination_day
 ), eligible AS NOT MATERIALIZED (
  SELECT o.* FROM routed o JOIN day_classes c ON c.cohort_day=o.destination_day WHERE c.disposition='retained'
 ), retained AS (
  INSERT INTO pathfinder_c_retained.observation_event(observed_at,observation_id,sensor_id,batch_id,record_ordinal,segment_record_ordinal,observed_at_ns,timestamp_source,interface_name,interface_index,direction,vlan_id,zone,network_name,svi,network_family,protocol,source_ip,destination_ip,source_port,destination_port,source_mac,destination_mac,ethertype,captured_length,dns_message_type,dns_query_name,dns_query_type,tls_client_hello_observed,tls_sni,arp_operation,kernel_offload_suspected,wire_kind,wire_blocks,wire_unknown_text,wire_no_record_text,ethernet_frame_format,ethernet_ieee8023_length,ethernet_llc_protocol,ethernet_vlan_id,ethernet_vlan_priority,ip_dscp,ip_ecn,ip_fragmented,ip_hop_limit,ip_length,tcp_flags,icmp_type,icmp_code,residual_source_port,residual_destination_port,residual_tcp_flags,residual_icmp_type,residual_icmp_code,arp_sender_ip,arp_sender_mac,arp_target_ip,arp_target_mac,dns_authoritative,dns_recursion_available,dns_recursion_desired,dns_truncated,dns_response_code,dns_transaction_id,dns_response_addresses,dns_response_names,dns_collection_null_mask,dns_edns_present,dns_edns_dnssec_ok,dns_edns_extended_rcode,dns_edns_option_count,dns_edns_udp_size,dns_edns_version,enrichment_collection_null_mask,stream)
  SELECT o.observed_at,o.observation_id,o.sensor_id,o.batch_id,o.record_ordinal,o.segment_record_ordinal,o.observed_at_ns,o.timestamp_source,o.interface_name,o.interface_index,o.direction,o.vlan_id,o.zone,o.network_name,o.svi,o.network_family,o.protocol,o.source_ip,o.destination_ip,o.source_port,o.destination_port,o.source_mac,o.destination_mac,o.ethertype,o.captured_length,o.dns_message_type,o.dns_query_name,o.dns_query_type,o.tls_client_hello_observed,o.tls_sni,o.arp_operation,o.kernel_offload_suspected,o.wire_kind,o.wire_blocks,o.wire_unknown_text,o.wire_no_record_text,o.ethernet_frame_format,o.ethernet_ieee8023_length,o.ethernet_llc_protocol,o.ethernet_vlan_id,o.ethernet_vlan_priority,o.ip_dscp,o.ip_ecn,o.ip_fragmented,o.ip_hop_limit,o.ip_length,o.tcp_flags,o.icmp_type,o.icmp_code,o.residual_source_port,o.residual_destination_port,o.residual_tcp_flags,o.residual_icmp_type,o.residual_icmp_code,o.arp_sender_ip,o.arp_sender_mac,o.arp_target_ip,o.arp_target_mac,o.dns_authoritative,o.dns_recursion_available,o.dns_recursion_desired,o.dns_truncated,o.dns_response_code,o.dns_transaction_id,o.dns_response_addresses,o.dns_response_names,o.dns_collection_null_mask,o.dns_edns_present,o.dns_edns_dnssec_ok,o.dns_edns_extended_rcode,o.dns_edns_option_count,o.dns_edns_udp_size,o.dns_edns_version,o.enrichment_collection_null_mask,o.stream FROM eligible o WHERE NOT repeatable RETURNING 1
 ), exact_facts AS (
  SELECT observed_at_ns,(observed_at_ns/300000000000)*300000000000 AS bucket,
  ROW(o.sensor_id,o.timestamp_source,o.interface_name,o.interface_index,o.direction,o.vlan_id,o.zone,o.network_name,o.svi,o.network_family,o.protocol,o.source_ip,o.destination_ip,o.source_port,o.destination_port,o.source_mac,o.destination_mac,o.ethertype,o.captured_length,o.dns_message_type,o.dns_query_name,o.dns_query_type,o.tls_client_hello_observed,o.tls_sni,o.arp_operation,o.kernel_offload_suspected,o.wire_kind,o.wire_blocks,o.wire_unknown_text,o.wire_no_record_text,o.ethernet_frame_format,o.ethernet_ieee8023_length,o.ethernet_llc_protocol,o.ethernet_vlan_id,o.ethernet_vlan_priority,o.ip_dscp,o.ip_ecn,o.ip_fragmented,o.ip_hop_limit,o.ip_length,o.tcp_flags,o.icmp_type,o.icmp_code,o.residual_source_port,o.residual_destination_port,o.residual_tcp_flags,o.residual_icmp_type,o.residual_icmp_code,o.arp_sender_ip,o.arp_sender_mac,o.arp_target_ip,o.arp_target_mac,o.dns_authoritative,o.dns_recursion_available,o.dns_recursion_desired,o.dns_truncated,o.dns_response_code,o.dns_transaction_id,o.dns_response_addresses,o.dns_response_names,o.dns_collection_null_mask,o.dns_edns_present,o.dns_edns_dnssec_ok,o.dns_edns_extended_rcode,o.dns_edns_option_count,o.dns_edns_udp_size,o.dns_edns_version,o.enrichment_collection_null_mask,o.stream)::pathfinder_c_retained.observation_fact_tuple AS fact FROM eligible o WHERE repeatable
 ), deltas AS (
  INSERT INTO pg_temp.pf_c_observation_delta
  SELECT bucket,sha256(record_send(fact)),fact,min(observed_at_ns),max(observed_at_ns),count(*)
  FROM exact_facts GROUP BY bucket,sha256(record_send(fact)),fact RETURNING occurrence_count
 )
 SELECT c.source_count,(SELECT count(*) FROM retained),(SELECT coalesce(sum(occurrence_count),0)::bigint FROM deltas),
 c.expired_count,c.missing_count,c.conflict_count,c.keep_days INTO n,events,grouped,expired_count,missing_count,conflict_count,keep_days FROM coverage c;
 IF conflict_count<>0 THEN RAISE EXCEPTION 'C observation destination conflict'; END IF;
 IF missing_count<>0 THEN RAISE EXCEPTION USING ERRCODE='PFC02',MESSAGE='retained observation destination not provisioned'; END IF;
 IF n<>b.record_count OR grouped<>n-events-expired_count THEN RAISE EXCEPTION 'C primary disposition count mismatch'; END IF;
 -- No operational terminal authorization until receiver and reclaim
 -- share the three-count contract. Only isolated native fixture owner
 -- can exercise the expired case, using this same transaction.
 IF expired_count>0 AND current_user<>'postgres' THEN
  RAISE EXCEPTION USING ERRCODE='PFC01',MESSAGE='retained original intersects permanently unavailable cohort';
 END IF;
 contract:=CASE WHEN expired_count>0 THEN candidate_contract ELSE pathfinder_c_retained.retained_contract() END;
 -- Retain exact typed child rows of nonmergeable events. FK rejects
 -- any child without its retained event. No child data is summarized.
 INSERT INTO pathfinder_c_retained.observation_dns_question SELECT q.* FROM pathfinder_a_stage.sensor_dns_question q JOIN pathfinder_a_stage.sensor_observation o ON q.observation_at=o.observed_at AND q.observation_id=o.observation_id WHERE o.batch_id=p_batch AND (o.observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
 INSERT INTO pathfinder_c_retained.observation_dns_record SELECT q.* FROM pathfinder_a_stage.sensor_dns_record q JOIN pathfinder_a_stage.sensor_observation o ON q.observation_at=o.observed_at AND q.observation_id=o.observation_id WHERE o.batch_id=p_batch AND (o.observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
 INSERT INTO pathfinder_c_retained.observation_enrichment_name SELECT q.* FROM pathfinder_a_stage.sensor_enrichment_name q JOIN pathfinder_a_stage.sensor_observation o ON q.observation_at=o.observed_at AND q.observation_id=o.observation_id WHERE o.batch_id=p_batch AND (o.observed_at AT TIME ZONE 'UTC')::date=ANY(keep_days);
 -- All typed control extensions remain individual. Their control row
 -- excludes them from summarization; FK constraints enforce the roster.
 FOREACH t IN ARRAY pathfinder_c_retained.v7_children() LOOP
  EXECUTE format('INSERT INTO pathfinder_c_retained.%I SELECT d.* FROM pathfinder_a_stage.%I d JOIN pathfinder_a_stage.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1 AND (o.observed_at AT TIME ZONE ''UTC'')::date=ANY($2)',t,t) USING p_batch,keep_days;
 END LOOP;
 SET CONSTRAINTS ALL IMMEDIATE;
 -- Insert immutable dictionary entries once; no no-op update on conflict.
 INSERT INTO pathfinder_c_retained.observation_fact(fact_key,fact)
 SELECT DISTINCT fact_key,fact FROM pg_temp.pf_c_observation_delta ORDER BY fact_key
 ON CONFLICT(fact_key) DO NOTHING;
 -- Fresh READ COMMITTED statement sees a competing successful insertion.
 -- Digest is a lookup key, not sufficient evidence of equality.
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_observation_delta d LEFT JOIN pathfinder_c_retained.observation_fact f USING(fact_key) WHERE f.fact_key IS NULL OR record_send(f.fact) IS DISTINCT FROM record_send(d.fact))
 THEN RAISE EXCEPTION 'C exact fact digest collision'; END IF;
 INSERT INTO pathfinder_c_retained.observation_summary(bucket_start_ns,fact_key,first_ns,last_ns,occurrence_count)
 SELECT bucket_start_ns,fact_key,first_ns,last_ns,occurrence_count FROM pg_temp.pf_c_observation_delta ORDER BY bucket_start_ns,fact_key
 ON CONFLICT(bucket_start_ns,fact_key) DO UPDATE SET first_ns=least(observation_summary.first_ns,excluded.first_ns),last_ns=greatest(observation_summary.last_ns,excluded.last_ns),occurrence_count=observation_summary.occurrence_count+excluded.occurrence_count;
 INSERT INTO pathfinder_c_retained.batch_completion(batch_id,receipt_proof,contract_sha256,source_records,summarized_records,individual_records,expired_records)
 VALUES(p_batch,p_pin,contract,n,grouped,events,expired_count);
 RETURN QUERY SELECT grouped,events,false,expired_count;
END $commit$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA pathfinder_c_retained FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA pathfinder_c_retained FROM PUBLIC;
