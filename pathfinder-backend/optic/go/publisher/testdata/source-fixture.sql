-- Disposable native source-column fixture, not a production migration.
CREATE SCHEMA pathfinder;
CREATE TABLE pathfinder.sensor(sensor_id uuid PRIMARY KEY,sensor_key text UNIQUE,private_value text);
CREATE TABLE pathfinder.sensor_batch(batch_id uuid PRIMARY KEY,sensor_id uuid,stream text,schema_version text,wire_batch_id text,payload_sha256 char(64),record_count bigint,payload_bytes bigint,preserved_at timestamptz);
CREATE TABLE pathfinder.sensor_batch_index_completion(batch_id uuid PRIMARY KEY,indexed_record_count bigint);
CREATE TABLE pathfinder.sensor_observation(observation_id uuid,record_ordinal integer,observed_at_ns bigint,interface_name text,vlan_id integer,protocol text,source_ip inet,destination_ip inet,source_port integer,destination_port integer,dns_query_name text,tls_sni text,batch_id uuid,sensor_id uuid,private_value text);
CREATE TABLE pathfinder.secret(private_value text);
INSERT INTO pathfinder.sensor VALUES('00000000-0000-4000-8000-000000000010','sensor-ci','not projected');
INSERT INTO pathfinder.sensor_batch
 SELECT ('00000000-0000-4000-8000-00000000000'||s)::uuid,'00000000-0000-4000-8000-000000000010','observations',s,'wire-'||s,repeat('a',64),2,100,(CASE s WHEN '6' THEN '2026-12-06T12:00:00.084956207Z' ELSE '2026-12-06T12:00:00.084956707Z' END)::timestamptz
 FROM unnest(ARRAY['6','7']) s;
INSERT INTO pathfinder.sensor_batch_index_completion SELECT batch_id,record_count FROM pathfinder.sensor_batch;
INSERT INTO pathfinder.sensor_observation
 SELECT (substr(h,1,8)||'-'||substr(h,9,4)||'-'||'4'||substr(h,14,3)||'-'||substr('89ab',((get_byte(decode(h,'hex'),8)>>4)&3)+1,1)||substr(h,18,3)||'-'||substr(h,21,12))::uuid,
 i,1796570000000000000+i,'eth0',NULL,'tcp',CASE WHEN i=1 THEN '192.0.2.1'::inet END,NULL,NULL,NULL,CASE WHEN i=1 THEN 'example.org' END,NULL,batch_id,sensor_id,'not projected'
 FROM pathfinder.sensor_batch CROSS JOIN generate_series(1,2) i
 CROSS JOIN LATERAL (SELECT encode(sha256(convert_to('sensor-source-record-v1','UTF8')||decode('00','hex')||convert_to(batch_id::text,'UTF8')||decode('00','hex')||convert_to(i::text,'UTF8')),'hex') h) q;
