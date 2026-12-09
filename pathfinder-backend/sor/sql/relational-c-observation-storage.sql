-- Shared retained observation storage for the V7-only C path. Exact childless UDP
-- facts in 300s UTC buckets; every other V7 occurrence remains individual.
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
 THEN RAISE EXCEPTION 'C observation source roster drift'; END IF;
 SELECT string_agg(format('%I %s',v.name,format_type(a.atttypid,a.atttypmod)),', ' ORDER BY v.ord) INTO defs
 FROM unnest(fields) WITH ORDINALITY v(name,ord) JOIN pg_attribute a ON a.attrelid='pathfinder_a_stage.sensor_observation'::regclass AND a.attname=v.name AND NOT a.attisdropped;
 EXECUTE 'CREATE TYPE pathfinder_c_retained.observation_fact_tuple AS ('||defs||')';
END $fact$;
CREATE TABLE pathfinder_c_retained.observation_fact (
 fact_key bytea PRIMARY KEY CHECK(octet_length(fact_key)=32),
 fact pathfinder_c_retained.observation_fact_tuple NOT NULL
);
CREATE TABLE pathfinder_c_retained.observation_summary (
 bucket_start_ns bigint NOT NULL CHECK(bucket_start_ns>=0 AND bucket_start_ns%300000000000=0),
 fact_key bytea NOT NULL REFERENCES pathfinder_c_retained.observation_fact ON DELETE RESTRICT,
 first_ns bigint NOT NULL,
 last_ns bigint NOT NULL,
 occurrence_count bigint NOT NULL CHECK(occurrence_count>0),
 CHECK(first_ns>=bucket_start_ns AND last_ns>=first_ns AND last_ns::numeric<bucket_start_ns::numeric+300000000000),
 CHECK(occurrence_count<>1 OR first_ns=last_ns),
 PRIMARY KEY(bucket_start_ns,fact_key)
) PARTITION BY RANGE(bucket_start_ns);

CREATE TABLE pathfinder_c_retained.observation_event (LIKE pathfinder_a_stage.sensor_observation INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observed_at,observation_id),
 UNIQUE(observed_at,batch_id,record_ordinal),
 FOREIGN KEY(batch_id,sensor_id,stream) REFERENCES pathfinder.sensor_batch(batch_id,sensor_id,stream) ON DELETE RESTRICT
) PARTITION BY RANGE(observed_at);
CREATE TABLE pathfinder_c_retained.observation_dns_question (LIKE pathfinder_a_stage.sensor_dns_question INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observation_at,observation_id,question_ordinal),
 FOREIGN KEY(observation_at,observation_id) REFERENCES pathfinder_c_retained.observation_event ON DELETE RESTRICT
) PARTITION BY RANGE(observation_at);
CREATE TABLE pathfinder_c_retained.observation_dns_record (LIKE pathfinder_a_stage.sensor_dns_record INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observation_at,observation_id,section,record_ordinal),
 FOREIGN KEY(observation_at,observation_id) REFERENCES pathfinder_c_retained.observation_event ON DELETE RESTRICT
) PARTITION BY RANGE(observation_at);
CREATE TABLE pathfinder_c_retained.observation_enrichment_name (LIKE pathfinder_a_stage.sensor_enrichment_name INCLUDING ALL EXCLUDING INDEXES,
 PRIMARY KEY(observation_at,observation_id,name_side,name_ordinal),
 FOREIGN KEY(observation_at,observation_id) REFERENCES pathfinder_c_retained.observation_event ON DELETE RESTRICT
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
 AS $$ SELECT encode(sha256(convert_to('pathfinder-c-v7-udp-300s-wired-individual-wireless-terminal-v1','UTF8')),'hex') $$;

-- Called once per candidate C connection. Reuse bounded per-original
-- grouped delta storage, not a permanent per-record contribution ledger.
CREATE FUNCTION pathfinder_c_retained.prepare_observation_worker() RETURNS void
 LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $prepare$
BEGIN
 CREATE TEMP TABLE pf_c_observation_delta(
  bucket_start_ns bigint NOT NULL, fact_key bytea NOT NULL,
  fact pathfinder_c_retained.observation_fact_tuple NOT NULL,
  first_ns bigint NOT NULL,last_ns bigint NOT NULL,occurrence_count bigint NOT NULL
 ) ON COMMIT DELETE ROWS;
END $prepare$;

-- Caller C must read actual B-owned proof file and take shared original
-- advisory lock before calling. This SQL function is not a B authority.
-- A staging must be immutable; future reclaimer uses same identity lock.
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA pathfinder_c_retained FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA pathfinder_c_retained FROM PUBLIC;
