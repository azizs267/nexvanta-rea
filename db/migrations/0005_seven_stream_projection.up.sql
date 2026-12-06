-- S8.2: stop lab writers/workers; migrate disposable schema 4 to 5.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 4 THEN
  RAISE EXCEPTION 'expected schema version 4';
 END IF;
END $$;
ALTER TABLE nexvanta.telemetry_job DROP CONSTRAINT telemetry_job_outcome_check;
ALTER TABLE nexvanta.telemetry_job ADD CONSTRAINT telemetry_job_outcome_check
 CHECK(outcome IN ('validated_heartbeat','validated_performance','validated_system','validated_application','validated_inventory','validated_drivers','validated_software','invalid_payload','unsupported_stream','lease_exhausted'));

-- Never merge sources. Existing v4 processed rows are heartbeat/performance only.
ALTER TABLE nexvanta.telemetry_projection ADD COLUMN source text;
ALTER TABLE nexvanta.telemetry_projection ADD COLUMN coverage text;
UPDATE nexvanta.telemetry_projection p SET
 source=CASE WHEN p.stream='heartbeat' THEN 'not_applicable' ELSE convert_from(i.payload,'UTF8')::jsonb->>'source' END,
 coverage='observed'
FROM nexvanta.telemetry_inbox i WHERE i.tenant_id=p.tenant_id AND i.receipt_id=p.receipt_id;
ALTER TABLE nexvanta.telemetry_projection ALTER COLUMN source SET NOT NULL;
ALTER TABLE nexvanta.telemetry_projection ALTER COLUMN coverage SET NOT NULL;
ALTER TABLE nexvanta.telemetry_projection DROP CONSTRAINT telemetry_projection_pkey;
ALTER TABLE nexvanta.telemetry_projection ADD PRIMARY KEY(tenant_id,device_id,stream,source);
ALTER TABLE nexvanta.telemetry_projection ADD CONSTRAINT projection_source_check CHECK(
 (stream='heartbeat' AND source='not_applicable') OR
 (stream='performance' AND source IN ('synthetic_fixture','windows_performance_snapshot')) OR
 (stream='system' AND source IN ('synthetic_fixture','windows_system_snapshot')) OR
 (stream='application' AND source IN ('synthetic_fixture','windows_application_snapshot')) OR
 (stream='inventory' AND source IN ('synthetic_fixture','windows_inventory_snapshot')) OR
 (stream='drivers' AND source IN ('synthetic_fixture','windows_pnp_driver_snapshot')) OR
 (stream='software' AND source IN ('synthetic_fixture','windows_machine_software_snapshot'))
);
ALTER TABLE nexvanta.telemetry_projection ADD CONSTRAINT projection_coverage_check CHECK(
 (stream IN ('heartbeat','performance','inventory') AND coverage='observed') OR
 (stream IN ('system','application') AND coverage IN ('bounded','truncated')) OR
 (stream IN ('drivers','software') AND coverage IN ('complete','incomplete'))
);

CREATE OR REPLACE FUNCTION nexvanta.finish_telemetry(p_tenant uuid,p_receipt uuid,p_token uuid,p_outcome text)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE
    job nexvanta.telemetry_job%ROWTYPE;
    obs nexvanta.telemetry_inbox%ROWTYPE;
    stamp timestamptz;
    body jsonb;
    src text;
    cov text;
BEGIN
    IF p_outcome IS NULL OR p_outcome NOT IN ('validated_heartbeat','validated_performance','validated_system','validated_application','validated_inventory','validated_drivers','validated_software','invalid_payload','unsupported_stream') OR p_token IS NULL THEN RETURN false; END IF;
    SELECT j.* INTO job FROM nexvanta.telemetry_job j
        WHERE j.tenant_id=p_tenant AND j.receipt_id=p_receipt FOR UPDATE;
    stamp:=clock_timestamp();
    IF NOT FOUND OR job.status<>'leased' OR job.lease_token IS DISTINCT FROM p_token OR job.lease_until<=stamp THEN
        RETURN false;
    END IF;
    IF p_outcome IN ('validated_heartbeat','validated_performance','validated_system','validated_application','validated_inventory','validated_drivers','validated_software') THEN
        SELECT i.* INTO STRICT obs FROM nexvanta.telemetry_inbox i
        WHERE i.tenant_id=p_tenant AND i.receipt_id=p_receipt;
        IF p_outcome <> ('validated_' || obs.stream) THEN RETURN false; END IF;
        IF obs.stream<>'heartbeat' THEN body:=convert_from(obs.payload,'UTF8')::jsonb; END IF;
        src:=CASE WHEN obs.stream='heartbeat' THEN 'not_applicable' ELSE body->>'source' END;
        cov:=CASE WHEN obs.stream IN ('system','application') THEN
            CASE body->>'truncated' WHEN 'true' THEN 'truncated' WHEN 'false' THEN 'bounded' END
          WHEN obs.stream IN ('drivers','software') THEN
            CASE body->>'complete' WHEN 'true' THEN 'complete' WHEN 'false' THEN 'incomplete' END
          ELSE 'observed' END;
        IF src IS NULL OR cov IS NULL THEN RETURN false; END IF;
        -- Latest validated collection wins; acceptance and receipt break ties.
        INSERT INTO nexvanta.telemetry_projection AS p
        (tenant_id,device_id,stream,source,coverage,receipt_id,collected_at,accepted_at,evaluated_at)
        VALUES(obs.tenant_id,obs.device_id,obs.stream,src,cov,obs.receipt_id,obs.collected_at,obs.accepted_at,stamp)
        ON CONFLICT(tenant_id,device_id,stream,source) DO UPDATE
        SET coverage=EXCLUDED.coverage,receipt_id=EXCLUDED.receipt_id,collected_at=EXCLUDED.collected_at,
            accepted_at=EXCLUDED.accepted_at,evaluated_at=EXCLUDED.evaluated_at
        WHERE (EXCLUDED.collected_at,EXCLUDED.accepted_at,EXCLUDED.receipt_id)>(p.collected_at,p.accepted_at,p.receipt_id);
    ELSE
        INSERT INTO nexvanta.processing_outbox(tenant_id,receipt_id,kind,created_at)
        VALUES(p_tenant,p_receipt,'telemetry_quarantined',stamp);
    END IF;
    UPDATE nexvanta.telemetry_job j SET status=CASE WHEN p_outcome IN ('validated_heartbeat','validated_performance','validated_system','validated_application','validated_inventory','validated_drivers','validated_software') THEN 'processed' ELSE 'quarantined' END,
        lease_token=NULL,lease_until=NULL,finished_at=stamp,outcome=p_outcome WHERE j.tenant_id=p_tenant AND j.receipt_id=p_receipt;
    RETURN true;
END;
$$;
REVOKE ALL ON FUNCTION nexvanta.finish_telemetry(uuid,uuid,uuid,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.finish_telemetry(uuid,uuid,uuid,text) TO nexvanta_worker;
INSERT INTO nexvanta.schema_version(version) VALUES(5);
COMMIT;
