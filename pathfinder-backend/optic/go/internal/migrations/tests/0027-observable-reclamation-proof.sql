-- Disposable rollback-only proof; no production dictionary is modified.
BEGIN;
DO $test$
DECLARE ip bigint; ep bigint; dn bigint; shared bigint; newdn bigint; result record; i integer; total bigint:=0;
BEGIN
 IF NOT has_function_privilege('pathfinder_optic','optic_runtime.reclaim_observable_dictionary(integer)','EXECUTE')
 OR has_table_privilege('pathfinder_optic','optic_runtime.observable_reclamation_queue','INSERT')
 OR has_table_privilege('pathfinder_optic','optic_intelligence.domain_name','DELETE') THEN RAISE EXCEPTION 'observable reclamation authority'; END IF;
 SELECT domain_id INTO STRICT shared FROM optic_intelligence.domain_name WHERE canonical_name='example.org' AND normalization_profile='optic-native-v1';
 INSERT INTO optic_intelligence.domain_name(normalization_profile,canonical_name) VALUES('optic-native-v1','retirement-fixture.invalid') RETURNING domain_id INTO dn;
 INSERT INTO optic_intelligence.ip_address(normalization_profile,address) VALUES('optic-native-v1','203.0.113.97') RETURNING ip_address_id INTO ip;
 INSERT INTO optic_intelligence.endpoint(ip_address_id,port,protocol) VALUES(ip,65530,6) RETURNING endpoint_id INTO ep;
 -- First try the IP while its endpoint still references it.
 INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id) VALUES('IP_ADDRESS',ip);
 SELECT * INTO STRICT result FROM optic_runtime.reclaim_observable_dictionary(1);
 IF result.family<>'IP_ADDRESS' OR result.examined<>1 OR result.reclaimed<>0 OR NOT EXISTS(SELECT 1 FROM optic_intelligence.ip_address WHERE ip_address_id=ip) THEN RAISE EXCEPTION 'endpoint IP dependency'; END IF;
 INSERT INTO optic_runtime.observable_reclamation_queue(family,observable_id) VALUES('DOMAIN',dn),('DOMAIN',shared),('ENDPOINT',ep);
 FOR i IN 1..8 LOOP
  SELECT * INTO result FROM optic_runtime.reclaim_observable_dictionary(1);
  EXIT WHEN NOT FOUND;
  IF result.examined<>1 OR result.reclaimed NOT BETWEEN 0 AND 1 THEN RAISE EXCEPTION 'observable batch bound'; END IF;
  total:=total+result.reclaimed;
 END LOOP;
 IF total<>3 OR EXISTS(SELECT 1 FROM optic_runtime.observable_reclamation_queue)
 OR EXISTS(SELECT 1 FROM optic_intelligence.domain_name WHERE domain_id=dn)
 OR EXISTS(SELECT 1 FROM optic_intelligence.endpoint WHERE endpoint_id=ep)
 OR EXISTS(SELECT 1 FROM optic_intelligence.ip_address WHERE ip_address_id=ip)
 OR NOT EXISTS(SELECT 1 FROM optic_intelligence.domain_name WHERE domain_id=shared) THEN RAISE EXCEPTION 'observable dependency closure'; END IF;
 INSERT INTO optic_intelligence.domain_name(normalization_profile,canonical_name) VALUES('optic-native-v1','retirement-fixture.invalid') RETURNING domain_id INTO newdn;
 IF newdn=dn THEN RAISE EXCEPTION 'dictionary identity reused'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.reclaim_observable_dictionary(1)) THEN RAISE EXCEPTION 'observable reclamation replay'; END IF;
 RAISE NOTICE 'OPTIC bounded observable reclamation, shared reference protection, endpoint dependency and recreation: PASS';
END
$test$;
ROLLBACK;
