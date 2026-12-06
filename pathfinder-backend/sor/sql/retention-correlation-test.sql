-- Run only against the disposable populated observation fixture.
SET LOCAL timezone='UTC';
SET LOCAL search_path=pg_catalog,pg_temp;
UPDATE pathfinder.sensor_observation SET tls_client_hello_observed=true,tls_sni='Retention.Invalid.',dns_message_type='response'
 WHERE batch_id='00000000-0000-0000-0000-000000000012';
INSERT INTO pathfinder.sensor_dns_record(observation_at,observation_id,section,record_ordinal,name,record_type,record_class,ttl_seconds,value)
SELECT observation_at,observation_id,section,1,upper(name)||'.',record_type,record_class,ttl_seconds,value
 FROM pathfinder.sensor_dns_record WHERE record_ordinal=0 AND section='answer';
INSERT INTO pathfinder.sensor_dns_record(observation_at,observation_id,section,record_ordinal,name,record_type,record_class,ttl_seconds,value)
SELECT observation_at,observation_id,'additional',0,'not-an-answer.invalid',record_type,record_class,ttl_seconds,value
 FROM pathfinder.sensor_dns_record WHERE record_ordinal=0 AND section='answer';
DO $test$
DECLARE n bigint; total bigint; a bigint; tls bigint;
BEGIN
 IF pathfinder_correlation.normalize_name('FOO.Example.',false) IS DISTINCT FROM 'foo.example'
 OR pathfinder_correlation.normalize_name('_dns.example',true) IS DISTINCT FROM '_dns.example'
 OR pathfinder_correlation.normalize_name('_dns.example',false) IS NOT NULL
 OR pathfinder_correlation.normalize_name('bad..example',true) IS NOT NULL
 OR pathfinder_correlation.host_address('bad') IS NOT NULL
 OR pathfinder_correlation.host_address('192.0.2.0/24') IS NOT NULL
 OR pathfinder_correlation.host_address('192.0.2.1') IS DISTINCT FROM '192.0.2.1'::inet
 THEN RAISE EXCEPTION 'normalization mismatch'; END IF;
 SELECT count(*),sum(sightings),sum(sightings) FILTER(WHERE kind='dns_answer_a'),sum(sightings) FILTER(WHERE kind='sni_destination')
 INTO n,total,a,tls
 FROM pathfinder_correlation.extract_batch('00000000-0000-0000-0000-000000000012','2026-12-06 00:00:00+00','2026-12-06 00:00:01+00');
 IF n<>2 OR total<>3 OR a<>1 OR tls<>2 THEN RAISE EXCEPTION 'correlation mismatch: % % % %',n,total,a,tls; END IF;
END
$test$;
SELECT 'SOR_CORRELATION_EXTRACTION_PASS' AS result;
