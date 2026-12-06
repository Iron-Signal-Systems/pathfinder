-- Separate archive catalog database only, as schema owner, psql -1.
-- Append-only discovery is not B acceptance. Correlation checks receiver
-- completion independently before reading/projecting any original.
-- Migration and membership inserts serialize, so backfill cannot miss a
-- concurrent registration. No changes to the existing evidence SoR.
LOCK TABLE archive_catalog.membership_completion IN SHARE ROW EXCLUSIVE MODE;

CREATE TABLE archive_catalog.correlation_feed_head (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 catalog_id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
 last_id bigint NOT NULL CHECK(last_id>=0)
);
INSERT INTO archive_catalog.correlation_feed_head(last_id) VALUES(0);

CREATE TABLE archive_catalog.correlation_discovery_entry (
 discovery_id bigint PRIMARY KEY CHECK(discovery_id>0),
 original_key archive_catalog.sha256 NOT NULL UNIQUE
  REFERENCES archive_catalog.membership_completion(original_key)
);
-- Existing exact membership registrations become candidates once.
-- Historical order is deterministic, not an event-time completeness claim.
INSERT INTO archive_catalog.correlation_discovery_entry(discovery_id,original_key)
SELECT row_number() OVER (ORDER BY completed_at,original_key),original_key
FROM archive_catalog.membership_completion;
UPDATE archive_catalog.correlation_feed_head
 SET last_id=coalesce((SELECT max(discovery_id) FROM archive_catalog.correlation_discovery_entry),0);

CREATE FUNCTION archive_catalog.append_correlation_discovery()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,archive_catalog,pg_temp AS $feed$
DECLARE next_id bigint;
BEGIN
 -- This row lock lasts until commit, unlike a standalone sequence.
 -- No later ID can become visible before an earlier committed ID.
 -- A rolled-back registration consumes no ID.
 UPDATE archive_catalog.correlation_feed_head SET last_id=last_id+1
  WHERE singleton RETURNING last_id INTO STRICT next_id;
 INSERT INTO archive_catalog.correlation_discovery_entry(discovery_id,original_key)
 VALUES(next_id,NEW.original_key);
 RETURN NEW;
END;
$feed$;
CREATE TRIGGER membership_correlation_discovery
 AFTER INSERT ON archive_catalog.membership_completion
 FOR EACH ROW EXECUTE FUNCTION archive_catalog.append_correlation_discovery();

CREATE VIEW archive_catalog.correlation_feed_status AS
 SELECT catalog_id,last_id FROM archive_catalog.correlation_feed_head WHERE singleton;
CREATE VIEW archive_catalog.correlation_discovery AS
 SELECT d.discovery_id,o.original_key,o.sensor_id,o.stream,o.wire_batch_id,
 o.schema_version,o.original_sha256,o.original_bytes,o.record_count,
 o.receipt_sha256,o.manifest_sha256,o.encoded_sha256,o.encoded_bytes,
 m.membership_sha256,o.archive_locator,
 encode(sha256(convert_to(o.completion_text,'UTF8')),'hex') AS completion_sha256,
 encode(sha256(convert_to(o.proof_text,'UTF8')),'hex') AS proof_sha256
 FROM archive_catalog.correlation_discovery_entry d
 JOIN archive_catalog.archive_original o USING(original_key)
 JOIN archive_catalog.membership_completion m USING(original_key);
REVOKE ALL ON archive_catalog.correlation_feed_head,archive_catalog.correlation_discovery_entry,
 archive_catalog.correlation_feed_status,archive_catalog.correlation_discovery FROM PUBLIC;
REVOKE ALL ON FUNCTION archive_catalog.append_correlation_discovery() FROM PUBLIC;
