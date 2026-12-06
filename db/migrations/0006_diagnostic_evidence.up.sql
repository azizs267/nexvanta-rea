-- S8.3 read-only diagnostic evidence boundary; disposable lab only.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 5 THEN
  RAISE EXCEPTION 'expected schema 5';
 END IF;
END $$;
CREATE ROLE nexvanta_diagnostics NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
GRANT USAGE ON SCHEMA nexvanta TO nexvanta_diagnostics;
GRANT SELECT ON nexvanta.schema_version TO nexvanta_diagnostics;
-- Trusted backend role, never granted to tenant users. Reads one explicit
-- device/source class; no arbitrary inbox query or modification.
CREATE FUNCTION nexvanta.diagnostic_evidence(p_tenant uuid,p_device uuid,p_class text)
RETURNS TABLE(enabled boolean,as_of timestamptz,stream text,source text,coverage text,
 receipt_id uuid,collected_at timestamptz,accepted_at timestamptz,payload bytea)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT e.enabled,statement_timestamp(),p.stream,p.source,p.coverage,
        i.receipt_id,i.collected_at,i.accepted_at,i.payload
 FROM nexvanta.endpoint e
 LEFT JOIN nexvanta.telemetry_projection p
   ON e.enabled AND p.tenant_id=e.tenant_id AND p.device_id=e.device_id
   AND p.stream<>'heartbeat'
   AND ((p_class='synthetic' AND p.source='synthetic_fixture')
     OR (p_class='native' AND p.source IN ('windows_performance_snapshot','windows_system_snapshot',
          'windows_application_snapshot','windows_inventory_snapshot','windows_pnp_driver_snapshot',
          'windows_machine_software_snapshot')))
 LEFT JOIN nexvanta.telemetry_inbox i ON i.tenant_id=p.tenant_id AND i.receipt_id=p.receipt_id
   AND i.device_id=p.device_id AND i.stream=p.stream
 LEFT JOIN nexvanta.telemetry_job j ON j.tenant_id=i.tenant_id AND j.receipt_id=i.receipt_id
 WHERE e.tenant_id=p_tenant AND e.device_id=p_device AND p_class IN ('native','synthetic')
   AND (p.receipt_id IS NULL OR (j.status='processed' AND j.outcome=('validated_'||p.stream)
     AND i.collected_at=p.collected_at AND i.accepted_at=p.accepted_at))
 ORDER BY p.stream
 LIMIT 7
$$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.diagnostic_evidence(uuid,uuid,text) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.diagnostic_evidence(uuid,uuid,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.diagnostic_evidence(uuid,uuid,text) TO nexvanta_diagnostics;
INSERT INTO nexvanta.schema_version(version) VALUES(6);
COMMIT;
