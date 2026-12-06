-- S8.4.2b: bounded source-specific tenant cohort evidence.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 12 THEN RAISE EXCEPTION 'expected schema 12'; END IF;
END $$;
CREATE FUNCTION nexvanta.advisory_cohort_evidence(p_tenant uuid,p_class text)
RETURNS TABLE(kind text,as_of timestamptz,device_id uuid,enabled boolean,source text,coverage text,receipt_id uuid,collected_at timestamptz,accepted_at timestamptz,payload bytea)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 WITH bounded AS MATERIALIZED (
  SELECT e.tenant_id,e.device_id,e.enabled FROM nexvanta.endpoint e
  WHERE e.tenant_id=p_tenant AND p_class IN ('native','synthetic')
  ORDER BY e.device_id LIMIT 257
 ), tally AS (SELECT count(*) AS n FROM bounded),
 eligible AS MATERIALIZED (
  SELECT b.* FROM bounded b CROSS JOIN tally t WHERE t.n<=256
 )
 SELECT CASE WHEN p.receipt_id IS NOT NULL AND (i.receipt_id IS NULL OR j.status IS DISTINCT FROM 'processed'
 OR j.outcome IS DISTINCT FROM 'validated_software' OR i.collected_at IS DISTINCT FROM p.collected_at OR i.accepted_at IS DISTINCT FROM p.accepted_at)
 THEN 'invalid_projection' ELSE 'endpoint' END,
 statement_timestamp(),b.device_id,b.enabled,p.source,p.coverage,p.receipt_id,i.collected_at,i.accepted_at,
 CASE WHEN j.status='processed' AND j.outcome='validated_software' AND i.collected_at=p.collected_at AND i.accepted_at=p.accepted_at THEN i.payload END
 FROM eligible b
 LEFT JOIN nexvanta.telemetry_projection p ON b.enabled AND p.tenant_id=b.tenant_id AND p.device_id=b.device_id AND p.stream='software'
 AND p.source=CASE p_class WHEN 'native' THEN 'windows_machine_software_snapshot' ELSE 'synthetic_fixture' END
 LEFT JOIN nexvanta.telemetry_inbox i ON i.tenant_id=p.tenant_id AND i.receipt_id=p.receipt_id AND i.device_id=p.device_id AND i.stream=p.stream
 LEFT JOIN nexvanta.telemetry_job j ON j.tenant_id=i.tenant_id AND j.receipt_id=i.receipt_id
 UNION ALL
 SELECT CASE WHEN t.n>256 THEN 'overflow' ELSE 'empty_or_unknown' END,statement_timestamp(),NULL::uuid,NULL::boolean,NULL::text,NULL::text,NULL::uuid,NULL::timestamptz,NULL::timestamptz,NULL::bytea
 FROM tally t WHERE t.n=0 OR t.n>256
$$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.advisory_cohort_evidence(uuid,text) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.advisory_cohort_evidence(uuid,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.advisory_cohort_evidence(uuid,text) TO nexvanta_diagnostics;
INSERT INTO nexvanta.schema_version(version) VALUES(13);
COMMIT;
