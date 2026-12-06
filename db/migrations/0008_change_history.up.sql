-- S8.3.2: bounded read-only change evidence on retained inbox.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 7 THEN RAISE EXCEPTION 'expected schema 7'; END IF;
END $$;
CREATE INDEX inventory_history_order ON nexvanta.telemetry_inbox(tenant_id,device_id,stream,collected_at DESC,accepted_at DESC,receipt_id DESC)
 WHERE stream IN ('drivers','software','inventory');
-- Bound raw candidates BEFORE filtering by job and source. Overflow is
-- deliberately conservative; pending and other-source rows count toward cap.
CREATE FUNCTION nexvanta.diagnostic_change_history(p_tenant uuid,p_device uuid,p_stream text,p_source text,p_latest uuid)
RETURNS TABLE(kind text,receipt_id uuid,collected_at timestamptz,accepted_at timestamptz,payload bytea)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE latest timestamptz; candidates int;
BEGIN
 IF p_stream IS NULL OR p_stream NOT IN ('drivers','software','inventory') OR p_source IS NULL THEN RETURN; END IF;
 SELECT p.collected_at INTO latest FROM nexvanta.telemetry_projection p JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 WHERE e.enabled AND p.tenant_id=p_tenant AND p.device_id=p_device AND p.stream=p_stream AND p.source=p_source AND p.receipt_id=p_latest;
 IF NOT FOUND THEN RETURN; END IF;
 SELECT count(*) INTO candidates FROM (
 SELECT 1 FROM nexvanta.telemetry_inbox i WHERE i.tenant_id=p_tenant AND i.device_id=p_device AND i.stream=p_stream
 AND i.stream IN ('drivers','software','inventory') AND i.collected_at BETWEEN latest-interval '24 hours' AND latest
 ORDER BY i.collected_at DESC,i.accepted_at DESC,i.receipt_id DESC LIMIT 65) bounded;
 IF candidates>64 THEN
  RETURN QUERY SELECT 'overflow'::text,NULL::uuid,NULL::timestamptz,NULL::timestamptz,NULL::bytea; RETURN;
 END IF;
 RETURN QUERY
 WITH bounded AS MATERIALIZED (
  SELECT i.* FROM nexvanta.telemetry_inbox i WHERE i.tenant_id=p_tenant AND i.device_id=p_device AND i.stream=p_stream
   AND i.stream IN ('drivers','software','inventory') AND i.collected_at BETWEEN latest-interval '24 hours' AND latest
  ORDER BY i.collected_at DESC,i.accepted_at DESC,i.receipt_id DESC LIMIT 64
 ), validated AS MATERIALIZED (
  SELECT i.* FROM bounded i JOIN nexvanta.telemetry_job j USING(tenant_id,receipt_id)
  WHERE j.status='processed' AND j.outcome=('validated_'||p_stream)
 )
 SELECT 'snapshot'::text,i.receipt_id,i.collected_at,i.accepted_at,i.payload
 FROM validated i WHERE (convert_from(i.payload,'UTF8')::jsonb->>'source')=p_source
 ORDER BY i.collected_at DESC,i.accepted_at DESC,i.receipt_id DESC;
END $$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.diagnostic_change_history(uuid,uuid,text,text,uuid) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.diagnostic_change_history(uuid,uuid,text,text,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.diagnostic_change_history(uuid,uuid,text,text,uuid) TO nexvanta_diagnostics;
INSERT INTO nexvanta.schema_version(version) VALUES(8);
COMMIT;
