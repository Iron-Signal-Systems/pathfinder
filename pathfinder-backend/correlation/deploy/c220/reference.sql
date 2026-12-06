-- The isolated native jail does not require LLVM/JIT dependencies.
-- Disable JIT in the reference session only; projection settings unchanged.
SET jit=off;
\if :mixed
-- Independently derive the expected RP2 rows from the fixture contract.
SELECT set_config('fixture.originals', :'originals', false);
SELECT set_config('fixture.records', :'records', false);
CREATE TEMP TABLE expected_contribution AS
WITH params AS (
 SELECT current_setting('fixture.originals')::int n,current_setting('fixture.records')::int r,
 (extract(epoch FROM timestamptz '2026-12-06 12:00:00+00')::bigint/3600) AS h
), names AS (
 SELECT i,hr,format('s%s.fixture.example',lpad(k::text,2,'0')) name,k,
 r/200 AS observations,k::bigint AS first_offset,(r/2-100+k)::bigint AS last_offset,h
 FROM params CROSS JOIN LATERAL generate_series(0,n-1) i
 CROSS JOIN generate_series(0,1) hr CROSS JOIN generate_series(0,99) k
 WHERE k%10<>9
 UNION ALL
 SELECT i,j/(r/2),format('u%s.fixture.example',lpad((i*r+j)::text,greatest(7,length((i*r+j)::text)),'0')),i*r+j,
 1,j%(r/2),j%(r/2),h
 FROM params CROSS JOIN LATERAL generate_series(0,n-1) i
 CROSS JOIN LATERAL generate_series(9,r-1,10) j
)
SELECT 'correlation-'||lpad(i::text,4,'0') AS batch_id,
 kind,name,CASE kind WHEN 'sni_destination' THEN format('192.0.2.%s',k%200+1)
 WHEN 'dns_answer_a' THEN format('198.51.100.%s',k%200+1)
 ELSE format('2001:db8::%s',to_hex(k%200+1)) END::inet ip,
 h+hr AS utc_hour,observations::bigint AS observation_count,
 (h+hr)*3600000000000+first_offset AS first_ns,
 (h+hr)*3600000000000+last_offset AS last_ns
FROM names CROSS JOIN (VALUES('sni_destination'),('dns_answer_a'),('dns_answer_aaaa')) kinds(kind);

CREATE TEMP TABLE expected_hourly AS
 SELECT kind,name,ip,utc_hour,sum(observation_count)::bigint AS observation_count,
 min(first_ns) AS first_ns,max(last_ns) AS last_ns FROM expected_contribution GROUP BY 1,2,3,4;
DO $oracle$
DECLARE n bigint:=current_setting('fixture.originals')::bigint;
 r bigint:=current_setting('fixture.records')::bigint;
BEGIN
 IF (SELECT count(*) FROM correlation.projected_original)<>n+1
 OR (SELECT sum(source_records) FROM correlation.projected_original)<>n*r+1
 OR (SELECT count(*) FROM correlation.pending_original)<>0
 OR (SELECT count(*) FROM correlation.projected_original WHERE coverage='supported' AND source_records=r AND contribution_rows=540+3*r/10)<>n
 OR (SELECT count(*) FROM correlation.projected_original WHERE coverage='unsupported_stream' AND source_records=1 AND contribution_rows=0)<>1
 OR (SELECT count(*) FROM correlation.relationship)<>270+3*n*r/10
 OR (SELECT count(*) FROM correlation.hourly_activity)<>540+3*n*r/10
 OR (SELECT count(*) FROM correlation.original_contribution)<>n*(540+3*r/10)
 OR (SELECT sum(observation_count) FROM correlation.hourly_activity)<>3*n*r
 THEN RAISE EXCEPTION 'RP2 cardinality or coverage mismatch'; END IF;
 IF EXISTS (SELECT 1 FROM correlation.relationship
 WHERE sensor_id<>'correlation-native-fixture' OR interface_name<>'fixture0' OR interface_index<>2 OR vlan<>20)
 THEN RAISE EXCEPTION 'RP2 vantage mismatch'; END IF;
 IF EXISTS (
  (SELECT * FROM expected_contribution
   EXCEPT ALL
   SELECT a.source_pin->>'wire_batch_id',x.kind,x.name,x.ip,c.utc_hour,c.observation_count,c.first_ns,c.last_ns
   FROM correlation.original_contribution c JOIN correlation.original_candidate a USING(discovery_id)
   JOIN correlation.relationship x USING(relationship_id))
 ) THEN RAISE EXCEPTION 'RP2 exact original lineage mismatch'; END IF;
 IF EXISTS (
  (SELECT * FROM expected_hourly EXCEPT ALL
   SELECT x.kind,x.name,x.ip,h.utc_hour,h.observation_count,h.first_ns,h.last_ns
   FROM correlation.hourly_activity h JOIN correlation.relationship x USING(relationship_id))
 ) THEN RAISE EXCEPTION 'RP2 exact hourly relationship mismatch'; END IF;
END;
$oracle$;
SELECT 'CORRELATION_REFERENCE_PASS RP2' AS result;
\else
-- Native synthetic oracle. psql variables supplied by isolated host driver.
-- No use of the correlation Go extractor or its aggregate output.
SELECT set_config('fixture.originals', :'originals', false);
SELECT set_config('fixture.records', :'records', false);
DO $oracle$
DECLARE n bigint:=current_setting('fixture.originals')::bigint;
 r bigint:=current_setting('fixture.records')::bigint;
 edge bigint:=extract(epoch FROM timestamptz '2026-12-06 12:00:00+00')::bigint*1000000000;
BEGIN
 IF (SELECT count(*) FROM correlation.projected_original)<>n+1
 OR (SELECT sum(source_records) FROM correlation.projected_original)<>n*r+1
 OR (SELECT count(*) FROM correlation.pending_original)<>0
 OR (SELECT count(*) FROM correlation.projected_original WHERE coverage='supported' AND source_records=r AND contribution_rows=6)<>n
 OR (SELECT count(*) FROM correlation.projected_original WHERE coverage='unsupported_stream' AND source_records=1 AND contribution_rows=0)<>1
 OR (SELECT count(*) FROM correlation.relationship)<>3
 OR (SELECT count(*) FROM correlation.hourly_activity)<>6
 OR (SELECT count(*) FROM correlation.original_contribution)<>6*n THEN
  RAISE EXCEPTION 'fixture cardinality or coverage mismatch';
 END IF;
 IF EXISTS (
  SELECT 1 FROM correlation.relationship x WHERE
   x.sensor_id<>'correlation-native-fixture' OR x.interface_name<>'fixture0' OR x.interface_index<>2 OR x.vlan<>20 OR x.name<>'fixture.example'
   OR NOT ((x.kind='sni_destination' AND x.ip='192.0.2.10'::inet) OR (x.kind='dns_answer_a' AND x.ip='192.0.2.20'::inet) OR (x.kind='dns_answer_aaaa' AND x.ip='2001:db8::20'::inet))
 ) THEN RAISE EXCEPTION 'fixture relationship identity mismatch'; END IF;
 IF EXISTS (
  SELECT 1 FROM correlation.hourly_activity h WHERE
   h.utc_hour NOT IN (edge/3600000000000,edge/3600000000000+1)
   OR h.observation_count<>n*r/2 OR h.first_ns<>h.utc_hour*3600000000000
   OR h.last_ns<>h.first_ns+r/2-1
 ) THEN RAISE EXCEPTION 'fixture hourly counts or exact timestamps mismatch'; END IF;
 IF EXISTS (
  SELECT 1 FROM correlation.original_contribution c WHERE
   c.utc_hour NOT IN (edge/3600000000000,edge/3600000000000+1)
   OR c.observation_count<>r/2 OR c.first_ns<>c.utc_hour*3600000000000
   OR c.last_ns<>c.first_ns+r/2-1
 ) THEN RAISE EXCEPTION 'fixture lineage mismatch'; END IF;
END;
$oracle$;
SELECT 'CORRELATION_REFERENCE_PASS' AS result;
\endif
