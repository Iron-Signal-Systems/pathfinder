-- Isolated C candidate. Full V6 primary disposition: exact childless UDP
-- facts in 300s UTC buckets; every other V6 occurrence remains individual.
-- Bucket width and eligibility are benchmark candidates, not live approval.
-- No C proof publication, cleanup, grants, legacy changes or automatic DDL.
SET LOCAL search_path=pg_catalog,pg_temp;
DO $guard$ BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR to_regnamespace('pathfinder_a_stage') IS NULL
 OR EXISTS(SELECT 1 FROM pathfinder.sensor_batch)
 THEN RAISE EXCEPTION 'empty isolated C candidate required'; END IF;
END $guard$;
CREATE SCHEMA pathfinder_c_retained;
REVOKE ALL ON SCHEMA pathfinder_c_retained FROM PUBLIC;
-- Explicit roster. Only occurrence time and source provenance are removed
-- from the repeatable tuple; every other typed source field is retained.
DO $fact$
DECLARE fields text[]:=ARRAY['sensor_id','timestamp_source','interface_name','interface_index','direction','vlan_id','zone','network_name','svi','network_family','protocol','source_ip','destination_ip','source_port','destination_port','source_mac','destination_mac','ethertype','captured_length','dns_message_type','dns_query_name','dns_query_type','tls_client_hello_observed','tls_sni','arp_operation','kernel_offload_suspected','wire_kind','wire_blocks','wire_unknown_text','wire_no_record_text','ethernet_frame_format','ethernet_ieee8023_length','ethernet_llc_protocol','ethernet_vlan_id','ethernet_vlan_priority','ip_dscp','ip_ecn','ip_fragmented','ip_hop_limit','ip_length','tcp_flags','icmp_type','icmp_code','residual_source_port','residual_destination_port','residual_tcp_flags','residual_icmp_type','residual_icmp_code','arp_sender_ip','arp_sender_mac','arp_target_ip','arp_target_mac','dns_authoritative','dns_recursion_available','dns_recursion_desired','dns_truncated','dns_response_code','dns_transaction_id','dns_response_addresses','dns_response_names','dns_collection_null_mask','dns_edns_present','dns_edns_dnssec_ok','dns_edns_extended_rcode','dns_edns_option_count','dns_edns_udp_size','dns_edns_version','enrichment_collection_null_mask','stream']; defs text;
BEGIN
 IF (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_observation'::regclass AND attnum>0 AND NOT attisdropped)<>75
 OR (SELECT count(*) FROM pg_attribute WHERE attrelid='pathfinder_a_stage.sensor_observation'::regclass AND attname::text=ANY(fields) AND attnum>0 AND NOT attisdropped)<>69
 THEN RAISE EXCEPTION 'C V6 source roster drift'; END IF;
 SELECT string_agg(format('%I %s',v.name,format_type(a.atttypid,a.atttypmod)),', ' ORDER BY v.ord) INTO defs
 FROM unnest(fields) WITH ORDINALITY v(name,ord) JOIN pg_attribute a ON a.attrelid='pathfinder_a_stage.sensor_observation'::regclass AND a.attname=v.name AND NOT a.attisdropped;
 EXECUTE 'CREATE TYPE pathfinder_c_retained.v6_fact_tuple AS ('||defs||')';
END $fact$;
CREATE TABLE pathfinder_c_retained.v6_fact (
 fact_key bytea PRIMARY KEY CHECK(octet_length(fact_key)=32),
 fact pathfinder_c_retained.v6_fact_tuple NOT NULL
);
CREATE TABLE pathfinder_c_retained.v6_summary (
 bucket_start_ns bigint NOT NULL CHECK(bucket_start_ns>=0 AND bucket_start_ns%300000000000=0),
 fact_key bytea NOT NULL REFERENCES pathfinder_c_retained.v6_fact ON DELETE RESTRICT,
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 occurrence_count bigint NOT NULL CHECK(occurrence_count>0),
 CHECK(first_ns>=bucket_start_ns AND last_ns>=first_ns AND last_ns::numeric<bucket_start_ns::numeric+300000000000),
 CHECK(occurrence_count<>1 OR first_ns=last_ns),
 PRIMARY KEY(bucket_start_ns,fact_key)
) PARTITION BY RANGE(bucket_start_ns);

CREATE TABLE pathfinder_c_retained.v6_event (LIKE pathfinder_a_stage.sensor_observation INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observed_at,observation_id),
 UNIQUE(observed_at,batch_id,record_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream) ON DELETE RESTRICT
) PARTITION BY RANGE(observed_at);
CREATE TABLE pathfinder_c_retained.v6_dns_question (LIKE pathfinder_a_stage.sensor_dns_question INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observation_at,observation_id,question_ordinal),
 FOREIGN KEY(observation_at,observation_id) REFERENCES pathfinder_c_retained.v6_event ON DELETE RESTRICT
) PARTITION BY RANGE(observation_at);
CREATE TABLE pathfinder_c_retained.v6_dns_record (LIKE pathfinder_a_stage.sensor_dns_record INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observation_at,observation_id,section,record_ordinal),
 FOREIGN KEY(observation_at,observation_id) REFERENCES pathfinder_c_retained.v6_event ON DELETE RESTRICT
) PARTITION BY RANGE(observation_at);
CREATE TABLE pathfinder_c_retained.v6_enrichment_name (LIKE pathfinder_a_stage.sensor_enrichment_name INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observation_at,observation_id,name_side,name_ordinal),
 FOREIGN KEY(observation_at,observation_id) REFERENCES pathfinder_c_retained.v6_event ON DELETE RESTRICT
) PARTITION BY RANGE(observation_at);

CREATE TABLE pathfinder_c_retained.batch_completion (
 batch_id uuid PRIMARY KEY REFERENCES pathfinder.sensor_batch ON DELETE RESTRICT,
 receipt_proof text NOT NULL CHECK(receipt_proof ~ '^[0-9a-f]{64}$'),
 contract_sha256 text NOT NULL CHECK(contract_sha256 ~ '^[0-9a-f]{64}$'),
 source_records bigint NOT NULL CHECK(source_records>0),
 summarized_records bigint NOT NULL CHECK(summarized_records>=0),
 individual_records bigint NOT NULL CHECK(individual_records>=0 AND individual_records<=source_records),
 expired_records bigint NOT NULL DEFAULT 0 CHECK(expired_records>=0 AND expired_records<=source_records-individual_records),
 CHECK(summarized_records=source_records-individual_records-expired_records),
 committed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
-- Versioned contract is local to the database's typed binary representation.
-- A change to eligibility, fact roster or bucket requires a distinct epoch.
CREATE FUNCTION pathfinder_c_retained.retained_contract() RETURNS text
 LANGUAGE sql IMMUTABLE SET search_path=pg_catalog,pg_temp
 AS $$ SELECT encode(sha256(convert_to('pathfinder-c-v6-udp-300s-wired-individual-wireless-exact-v1','UTF8')),'hex') $$;

-- Called once per candidate C connection. Reuse bounded per-original
-- grouped delta storage, not a permanent per-record contribution ledger.
CREATE FUNCTION pathfinder_c_retained.prepare_v6_worker() RETURNS void
 LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $prepare$
BEGIN
 CREATE TEMP TABLE pf_c_v6_delta(
  bucket_start_ns bigint NOT NULL, fact_key bytea NOT NULL,
  fact pathfinder_c_retained.v6_fact_tuple NOT NULL,
  first_ns bigint NOT NULL,last_ns bigint NOT NULL,occurrence_count bigint NOT NULL
 ) ON COMMIT DELETE ROWS;
END $prepare$;

-- Caller C must read actual B-owned proof file and take shared original
-- advisory lock before calling. This SQL function is not a B authority.
-- A staging must be immutable; future reclaimer uses same identity lock.
CREATE FUNCTION pathfinder_c_retained.commit_v6(p_batch uuid,p_pin text)
RETURNS TABLE(summarized bigint,individual bigint,replay boolean)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $commit$
DECLARE b pathfinder.sensor_batch%ROWTYPE; done pathfinder_c_retained.batch_completion%ROWTYPE;
 n bigint; events bigint; grouped bigint; children bigint;
BEGIN
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 IF b.stream<>'observations' OR b.schema_version<>'6' THEN RAISE EXCEPTION 'unmapped C family'; END IF;
 SELECT * INTO done FROM pathfinder_c_retained.batch_completion WHERE batch_id=p_batch;
 IF FOUND THEN
  IF done.receipt_proof<>p_pin OR done.contract_sha256<>pathfinder_c_retained.retained_contract() OR done.source_records<>b.record_count THEN RAISE EXCEPTION 'C replay conflict'; END IF;
  RETURN QUERY SELECT done.summarized_records,done.individual_records,true; RETURN;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion c WHERE c.batch_id=p_batch AND c.receipt_proof=p_pin AND c.source_records=b.record_count)
 THEN RAISE EXCEPTION 'C requires exact A completion and B receipt pin'; END IF;
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_v6_delta) THEN RAISE EXCEPTION 'C worker delta not empty'; END IF;
 -- V7 children are not part of this version; never discard them.
 IF EXISTS(SELECT 1 FROM pathfinder_a_stage.sensor_observation_control c JOIN pathfinder_a_stage.sensor_observation o ON c.observation_at=o.observed_at AND c.observation_id=o.observation_id WHERE o.batch_id=p_batch) THEN RAISE EXCEPTION 'unmapped V7 evidence'; END IF;
 -- Read the original's typed parent rows once. Repeatable eligibility
 -- excludes DNS/TLS/ARP/enrichment/residual and non-UDP evidence.
 -- Exact nanoseconds used for bucket and extrema. Source identity for
 -- repeatable occurrences lives at batch coverage, not one row per packet.
 WITH source AS MATERIALIZED (
  SELECT o.*, (o.wire_kind='udp' AND o.wire_blocks=5 AND o.observed_at_ns>=0
    AND NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.sensor_dns_question q WHERE q.observation_at=o.observed_at AND q.observation_id=o.observation_id)
    AND NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.sensor_dns_record q WHERE q.observation_at=o.observed_at AND q.observation_id=o.observation_id)
    AND NOT EXISTS(SELECT 1 FROM pathfinder_a_stage.sensor_enrichment_name q WHERE q.observation_at=o.observed_at AND q.observation_id=o.observation_id)) AS repeatable
  FROM pathfinder_a_stage.sensor_observation o WHERE o.batch_id=p_batch
 ), retained AS (
  INSERT INTO pathfinder_c_retained.v6_event(observed_at,observation_id,sensor_id,batch_id,record_ordinal,segment_record_ordinal,observed_at_ns,timestamp_source,interface_name,interface_index,direction,vlan_id,zone,network_name,svi,network_family,protocol,source_ip,destination_ip,source_port,destination_port,source_mac,destination_mac,ethertype,captured_length,dns_message_type,dns_query_name,dns_query_type,tls_client_hello_observed,tls_sni,arp_operation,kernel_offload_suspected,wire_kind,wire_blocks,wire_unknown_text,wire_no_record_text,ethernet_frame_format,ethernet_ieee8023_length,ethernet_llc_protocol,ethernet_vlan_id,ethernet_vlan_priority,ip_dscp,ip_ecn,ip_fragmented,ip_hop_limit,ip_length,tcp_flags,icmp_type,icmp_code,residual_source_port,residual_destination_port,residual_tcp_flags,residual_icmp_type,residual_icmp_code,arp_sender_ip,arp_sender_mac,arp_target_ip,arp_target_mac,dns_authoritative,dns_recursion_available,dns_recursion_desired,dns_truncated,dns_response_code,dns_transaction_id,dns_response_addresses,dns_response_names,dns_collection_null_mask,dns_edns_present,dns_edns_dnssec_ok,dns_edns_extended_rcode,dns_edns_option_count,dns_edns_udp_size,dns_edns_version,enrichment_collection_null_mask,stream)
  SELECT o.observed_at,o.observation_id,o.sensor_id,o.batch_id,o.record_ordinal,o.segment_record_ordinal,o.observed_at_ns,o.timestamp_source,o.interface_name,o.interface_index,o.direction,o.vlan_id,o.zone,o.network_name,o.svi,o.network_family,o.protocol,o.source_ip,o.destination_ip,o.source_port,o.destination_port,o.source_mac,o.destination_mac,o.ethertype,o.captured_length,o.dns_message_type,o.dns_query_name,o.dns_query_type,o.tls_client_hello_observed,o.tls_sni,o.arp_operation,o.kernel_offload_suspected,o.wire_kind,o.wire_blocks,o.wire_unknown_text,o.wire_no_record_text,o.ethernet_frame_format,o.ethernet_ieee8023_length,o.ethernet_llc_protocol,o.ethernet_vlan_id,o.ethernet_vlan_priority,o.ip_dscp,o.ip_ecn,o.ip_fragmented,o.ip_hop_limit,o.ip_length,o.tcp_flags,o.icmp_type,o.icmp_code,o.residual_source_port,o.residual_destination_port,o.residual_tcp_flags,o.residual_icmp_type,o.residual_icmp_code,o.arp_sender_ip,o.arp_sender_mac,o.arp_target_ip,o.arp_target_mac,o.dns_authoritative,o.dns_recursion_available,o.dns_recursion_desired,o.dns_truncated,o.dns_response_code,o.dns_transaction_id,o.dns_response_addresses,o.dns_response_names,o.dns_collection_null_mask,o.dns_edns_present,o.dns_edns_dnssec_ok,o.dns_edns_extended_rcode,o.dns_edns_option_count,o.dns_edns_udp_size,o.dns_edns_version,o.enrichment_collection_null_mask,o.stream FROM source o WHERE NOT repeatable RETURNING 1
 ), exact_facts AS (
  SELECT observed_at_ns,(observed_at_ns/300000000000)*300000000000 AS bucket,
  ROW(o.sensor_id,o.timestamp_source,o.interface_name,o.interface_index,o.direction,o.vlan_id,o.zone,o.network_name,o.svi,o.network_family,o.protocol,o.source_ip,o.destination_ip,o.source_port,o.destination_port,o.source_mac,o.destination_mac,o.ethertype,o.captured_length,o.dns_message_type,o.dns_query_name,o.dns_query_type,o.tls_client_hello_observed,o.tls_sni,o.arp_operation,o.kernel_offload_suspected,o.wire_kind,o.wire_blocks,o.wire_unknown_text,o.wire_no_record_text,o.ethernet_frame_format,o.ethernet_ieee8023_length,o.ethernet_llc_protocol,o.ethernet_vlan_id,o.ethernet_vlan_priority,o.ip_dscp,o.ip_ecn,o.ip_fragmented,o.ip_hop_limit,o.ip_length,o.tcp_flags,o.icmp_type,o.icmp_code,o.residual_source_port,o.residual_destination_port,o.residual_tcp_flags,o.residual_icmp_type,o.residual_icmp_code,o.arp_sender_ip,o.arp_sender_mac,o.arp_target_ip,o.arp_target_mac,o.dns_authoritative,o.dns_recursion_available,o.dns_recursion_desired,o.dns_truncated,o.dns_response_code,o.dns_transaction_id,o.dns_response_addresses,o.dns_response_names,o.dns_collection_null_mask,o.dns_edns_present,o.dns_edns_dnssec_ok,o.dns_edns_extended_rcode,o.dns_edns_option_count,o.dns_edns_udp_size,o.dns_edns_version,o.enrichment_collection_null_mask,o.stream)::pathfinder_c_retained.v6_fact_tuple AS fact FROM source o WHERE repeatable
 ), deltas AS (
  INSERT INTO pg_temp.pf_c_v6_delta
  SELECT bucket,sha256(record_send(fact)),fact,min(observed_at_ns),max(observed_at_ns),count(*)
  FROM exact_facts GROUP BY bucket,sha256(record_send(fact)),fact RETURNING occurrence_count
 )
 SELECT (SELECT count(*) FROM source),(SELECT count(*) FROM retained),(SELECT coalesce(sum(occurrence_count),0)::bigint FROM deltas) INTO n,events,grouped;
 IF n<>b.record_count OR grouped<>n-events THEN RAISE EXCEPTION 'C primary disposition count mismatch'; END IF;
 -- Retain exact typed child rows of nonmergeable events. FK rejects
 -- any child without its retained event. No child data is summarized.
 INSERT INTO pathfinder_c_retained.v6_dns_question SELECT q.* FROM pathfinder_a_stage.sensor_dns_question q JOIN pathfinder_a_stage.sensor_observation o ON q.observation_at=o.observed_at AND q.observation_id=o.observation_id WHERE o.batch_id=p_batch;
 INSERT INTO pathfinder_c_retained.v6_dns_record SELECT q.* FROM pathfinder_a_stage.sensor_dns_record q JOIN pathfinder_a_stage.sensor_observation o ON q.observation_at=o.observed_at AND q.observation_id=o.observation_id WHERE o.batch_id=p_batch;
 INSERT INTO pathfinder_c_retained.v6_enrichment_name SELECT q.* FROM pathfinder_a_stage.sensor_enrichment_name q JOIN pathfinder_a_stage.sensor_observation o ON q.observation_at=o.observed_at AND q.observation_id=o.observation_id WHERE o.batch_id=p_batch;
 -- Insert immutable dictionary entries once; no no-op update on conflict.
 INSERT INTO pathfinder_c_retained.v6_fact(fact_key,fact)
 SELECT DISTINCT fact_key,fact FROM pg_temp.pf_c_v6_delta ORDER BY fact_key
 ON CONFLICT(fact_key) DO NOTHING;
 -- Fresh READ COMMITTED statement sees a competing successful insertion.
 -- Digest is a lookup key, not sufficient evidence of equality.
 IF EXISTS(SELECT 1 FROM pg_temp.pf_c_v6_delta d LEFT JOIN pathfinder_c_retained.v6_fact f USING(fact_key) WHERE f.fact_key IS NULL OR record_send(f.fact) IS DISTINCT FROM record_send(d.fact))
 THEN RAISE EXCEPTION 'C exact fact digest collision'; END IF;
 INSERT INTO pathfinder_c_retained.v6_summary(bucket_start_ns,fact_key,first_ns,last_ns,occurrence_count)
 SELECT bucket_start_ns,fact_key,first_ns,last_ns,occurrence_count FROM pg_temp.pf_c_v6_delta ORDER BY bucket_start_ns,fact_key
 ON CONFLICT(bucket_start_ns,fact_key) DO UPDATE SET first_ns=least(v6_summary.first_ns,excluded.first_ns),last_ns=greatest(v6_summary.last_ns,excluded.last_ns),occurrence_count=v6_summary.occurrence_count+excluded.occurrence_count;
 INSERT INTO pathfinder_c_retained.batch_completion(batch_id,receipt_proof,contract_sha256,source_records,summarized_records,individual_records)
 VALUES(p_batch,p_pin,pathfinder_c_retained.retained_contract(),n,grouped,events);
 RETURN QUERY SELECT grouped,events,false;
END $commit$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA pathfinder_c_retained FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA pathfinder_c_retained FROM PUBLIC;
