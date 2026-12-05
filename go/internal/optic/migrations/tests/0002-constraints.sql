-- Run only in a disposable OPTIC development database after migrations 0001/0002.
-- psql -X -v ON_ERROR_STOP=1 -d pathfinder_optic -f 0002-constraints.sql
-- All fixture rows are rolled back. Identity sequence gaps are expected.
BEGIN;
DO $test$
DECLARE
    p bigint; c bigint; other_c bigint; policy bigint; other_policy bigint;
    art bigint; retrieval bigint; other_retrieval bigint;
    rec bigint; other_rec bigint; ip bigint; dom bigint; a bigint; av bigint;
    evt bigint;
BEGIN
    IF current_database() <> 'pathfinder_optic' OR
        (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 2 THEN
        RAISE EXCEPTION 'requires disposable OPTIC revision 2 database';
    END IF;
    INSERT INTO optic_source.provider(provider_key,display_name,origin)
        VALUES ('optic-test-fixture','OPTIC constraint fixture','EXTERNAL') RETURNING provider_id INTO p;
    INSERT INTO optic_source.collection(provider_id,collection_key,adapter_key)
        VALUES (p,'test','test') RETURNING collection_id INTO c;
    INSERT INTO optic_source.collection(provider_id,collection_key,adapter_key)
        VALUES (p,'other','test') RETURNING collection_id INTO other_c;
    INSERT INTO optic_source.collection_policy(collection_id,revision,commercial_use,redistribution,handling)
        VALUES (c,1,'UNKNOWN','UNKNOWN','LOCAL_ONLY') RETURNING policy_id INTO policy;
    INSERT INTO optic_source.collection_policy(collection_id,revision,commercial_use,redistribution,handling)
        VALUES (other_c,1,'UNKNOWN','UNKNOWN','LOCAL_ONLY') RETURNING policy_id INTO other_policy;
    INSERT INTO optic_source.artifact(sha256,original_bytes,stored_bytes,compression)
        VALUES (sha256(convert_to('optic fixture','UTF8')),13,22,'ZSTD') RETURNING artifact_id INTO art;
    INSERT INTO optic_source.retrieval(collection_id,policy_id,started_at,completed_at,outcome,artifact_id)
        VALUES (c,policy,now(),now(),'ACQUIRED',art) RETURNING retrieval_id INTO retrieval;
    INSERT INTO optic_source.retrieval(collection_id,policy_id,started_at,completed_at,outcome,artifact_id)
        VALUES (other_c,other_policy,now(),now(),'ACQUIRED',art) RETURNING retrieval_id INTO other_retrieval;
    INSERT INTO optic_source.source_record(retrieval_id,artifact_id,collection_id,record_locator,parser_profile)
        VALUES (retrieval,art,c,'1','fixture-v1') RETURNING source_record_id INTO rec;
    INSERT INTO optic_source.source_record(retrieval_id,artifact_id,collection_id,record_locator,parser_profile)
        VALUES (other_retrieval,art,other_c,'1','fixture-v1') RETURNING source_record_id INTO other_rec;
    INSERT INTO optic_intelligence.ip_address(normalization_profile,address)
        VALUES ('fixture-v1','203.0.113.42') RETURNING ip_address_id INTO ip;
    INSERT INTO optic_intelligence.network_range(normalization_profile,network)
        VALUES ('fixture-v1','203.0.113.0/24');
    INSERT INTO optic_intelligence.endpoint(ip_address_id,port,protocol) VALUES (ip,443,6);
    INSERT INTO optic_intelligence.domain_name(normalization_profile,canonical_name)
        VALUES ('fixture-v1','example.test') RETURNING domain_id INTO dom;
    INSERT INTO optic_intelligence.url(normalization_profile,canonical_url,canonical_sha256)
        VALUES ('fixture-v1','https://example.test/',sha256(convert_to('https://example.test/','UTF8')));
    INSERT INTO optic_intelligence.file_hash(algorithm,digest) VALUES ('SHA256',sha256('fixture'::bytea));
    INSERT INTO optic_intelligence.certificate_fingerprint(sha256) VALUES (sha256('certificate'::bytea));
    INSERT INTO optic_intelligence.vulnerability(cve_id) VALUES ('CVE-2000-0001');
    INSERT INTO optic_intelligence.autonomous_system(asn) VALUES (64496);
    INSERT INTO optic_intelligence.email_address(normalization_profile,canonical_address)
        VALUES ('fixture-v1','test@example.test');
    INSERT INTO optic_intelligence.assertion(collection_id,source_assertion_key,identity_profile)
        VALUES (c,'fixture-assertion','fixture-v1') RETURNING assertion_id INTO a;
    INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,
        revision,classification,mapping_profile,semantic_sha256,validity_basis,ip_address_id)
        VALUES (a,c,rec,1,'TEST','fixture-v1',sha256('semantic'::bytea),'UNKNOWN',ip)
        RETURNING assertion_version_id INTO av;
    INSERT INTO optic_correlation.work(assertion_version_id,work_kind) VALUES (av,'NEW_VERSION');
    INSERT INTO optic_lifecycle.event(assertion_version_id,collection_id,event_key,event_type,
        policy_version,reason_code,source_record_id)
        VALUES (av,c,'withdraw-test','WITHDRAWN','fixture-v1','SOURCE_EXPLICIT',rec) RETURNING event_id INTO evt;
    INSERT INTO optic_correlation.work(assertion_version_id,lifecycle_event_id,work_kind)
        VALUES (av,evt,'LIFECYCLE_CHANGE');

    BEGIN
        INSERT INTO optic_intelligence.endpoint(ip_address_id,port,protocol) VALUES (ip,65536,6);
        RAISE EXCEPTION 'accepted invalid endpoint port';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO optic_intelligence.file_hash(algorithm,digest) VALUES ('SHA256','abc'::bytea);
        RAISE EXCEPTION 'accepted incorrect digest length';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO optic_intelligence.url(normalization_profile,canonical_url,canonical_sha256)
            VALUES ('fixture-v1','https://example.test/other',sha256('wrong'::bytea));
        RAISE EXCEPTION 'accepted incorrect URL digest';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,
            revision,classification,mapping_profile,semantic_sha256,validity_basis,ip_address_id,domain_id)
            VALUES (a,c,rec,2,'TEST','fixture-v1',sha256('semantic2'::bytea),'UNKNOWN',ip,dom);
        RAISE EXCEPTION 'accepted multiple typed subjects';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,
            revision,classification,mapping_profile,semantic_sha256,validity_basis,ip_address_id)
            VALUES (a,c,other_rec,2,'TEST','fixture-v1',sha256('semantic2'::bytea),'UNKNOWN',ip);
        RAISE EXCEPTION 'accepted cross-collection assertion provenance';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO optic_intelligence.assertion_version(assertion_id,collection_id,source_record_id,
            revision,classification,mapping_profile,semantic_sha256,validity_basis,ip_address_id,valid_from)
            VALUES (a,c,rec,2,'TEST','fixture-v1',sha256('semantic2'::bytea),'UNKNOWN',ip,now());
        RAISE EXCEPTION 'accepted invented validity for unknown basis';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO optic_correlation.work(assertion_version_id,work_kind) VALUES (av,'NEW_VERSION');
        RAISE EXCEPTION 'accepted duplicate new-version work';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO optic_correlation.work(assertion_version_id,work_kind) VALUES (av,'LIFECYCLE_CHANGE');
        RAISE EXCEPTION 'accepted lifecycle work without event';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    RAISE NOTICE 'OPTIC 0002 constraint fixture: PASS';
END
$test$;
ROLLBACK;
