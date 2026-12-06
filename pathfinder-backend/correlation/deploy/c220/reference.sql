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
