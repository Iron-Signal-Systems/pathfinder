-- Apply as dedicated non-login correlation schema owner.
-- Fixed search paths, fully qualified objects, no dynamic SQL.
ALTER FUNCTION correlation.stage_page(uuid,bigint,bigint,jsonb,jsonb) SECURITY DEFINER;
CREATE FUNCTION correlation.finish_pending(p_id bigint)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER
SET search_path=pg_catalog,correlation,pg_temp AS $finish$
DECLARE removed bigint;
BEGIN
 IF p_id IS NULL OR p_id<1 THEN RAISE EXCEPTION 'invalid original ID'; END IF;
 PERFORM pg_advisory_xact_lock(-p_id);
 IF NOT EXISTS (
  SELECT 1 FROM correlation.projected_original p
  JOIN correlation.original_candidate c USING(discovery_id)
  WHERE p.discovery_id=p_id
   AND p.source_records=(c.source_pin->>'record_count')::bigint
   AND (p.coverage='supported')=(c.source_pin->>'stream'='observations')
   AND p.contribution_rows=(SELECT count(*) FROM correlation.original_contribution x WHERE x.discovery_id=p_id)
 ) THEN RAISE EXCEPTION 'pending removal requires complete projection'; END IF;
 DELETE FROM correlation.pending_original WHERE discovery_id=p_id;
 GET DIAGNOSTICS removed=ROW_COUNT;
 RETURN removed=1;
END;
$finish$;
REVOKE ALL ON FUNCTION correlation.finish_pending(bigint) FROM PUBLIC;
