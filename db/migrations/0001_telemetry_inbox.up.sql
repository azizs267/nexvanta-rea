-- S7.2 candidate. Apply once to a fresh, disposable PostgreSQL 16 database.
BEGIN;
CREATE SCHEMA nexvanta;
REVOKE ALL ON SCHEMA nexvanta FROM PUBLIC;
CREATE TABLE nexvanta.schema_version (
    version integer PRIMARY KEY CHECK (version > 0),
    applied_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE nexvanta.tenant (
    tenant_id uuid PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE nexvanta.endpoint (
    tenant_id uuid NOT NULL REFERENCES nexvanta.tenant(tenant_id),
    device_id uuid NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (tenant_id, device_id)
);
-- Receipt and immutable inbox payload share one row/transaction.
-- No retention deletion until receipt/tombstone policy is approved.
CREATE TABLE nexvanta.telemetry_inbox (
    tenant_id uuid NOT NULL,
    device_id uuid NOT NULL,
    stream text NOT NULL CHECK (stream IN ('heartbeat','performance','system','application','inventory','drivers','software')),
    submission_id uuid NOT NULL,
    receipt_id uuid NOT NULL DEFAULT gen_random_uuid(),
    collected_at timestamptz NOT NULL CHECK (isfinite(collected_at)),
    accepted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    payload bytea NOT NULL CHECK (octet_length(payload) BETWEEN 1 AND 32768),
    payload_sha256 bytea GENERATED ALWAYS AS (sha256(payload)) STORED,
    PRIMARY KEY (tenant_id,device_id,stream,submission_id),
    UNIQUE (tenant_id,receipt_id),
    FOREIGN KEY (tenant_id,device_id) REFERENCES nexvanta.endpoint(tenant_id,device_id)
);
CREATE INDEX telemetry_device_time ON nexvanta.telemetry_inbox(tenant_id,device_id,stream,collected_at DESC);
CREATE INDEX telemetry_acceptance_time ON nexvanta.telemetry_inbox(tenant_id,accepted_at,receipt_id);

-- Caller must supply an already authenticated tenant/device identity.
-- No application roles or production RLS in this phase.
CREATE FUNCTION nexvanta.accept_telemetry(
    p_tenant uuid, p_device uuid, p_stream text, p_submission uuid,
    p_collected timestamptz, p_payload bytea
) RETURNS TABLE(receipt_id uuid, accepted_at timestamptz, duplicate boolean)
LANGUAGE plpgsql VOLATILE SECURITY INVOKER
SET search_path = pg_catalog, nexvanta
AS $$
DECLARE
    existing nexvanta.telemetry_inbox%ROWTYPE;
    is_enabled boolean;
BEGIN
    IF p_tenant IS NULL OR p_device IS NULL OR p_submission IS NULL
       OR p_stream IS NULL OR p_stream NOT IN ('heartbeat','performance','system','application','inventory','drivers','software')
       OR p_collected IS NULL OR NOT isfinite(p_collected)
       OR p_payload IS NULL OR octet_length(p_payload) NOT BETWEEN 1 AND 32768 THEN
        RAISE EXCEPTION 'invalid telemetry envelope' USING ERRCODE = '22023';
    END IF;
    -- Prevent disable/delete racing with acceptance; shared locks allow concurrent admissions.
    SELECT e.enabled INTO is_enabled FROM nexvanta.endpoint e
        WHERE e.tenant_id=p_tenant AND e.device_id=p_device FOR SHARE;
    IF NOT FOUND OR NOT is_enabled THEN
        RAISE EXCEPTION 'endpoint not authorized' USING ERRCODE = '42501';
    END IF;
    INSERT INTO nexvanta.telemetry_inbox AS i
        (tenant_id,device_id,stream,submission_id,collected_at,payload)
        VALUES (p_tenant,p_device,p_stream,p_submission,p_collected,p_payload)
        ON CONFLICT (tenant_id,device_id,stream,submission_id) DO NOTHING
        RETURNING i.* INTO existing;
    IF FOUND THEN
        RETURN QUERY SELECT existing.receipt_id,existing.accepted_at,false;
        RETURN;
    END IF;
    -- Separate statement sees the winning transaction at READ COMMITTED.
    SELECT i.* INTO existing FROM nexvanta.telemetry_inbox i
        WHERE i.tenant_id=p_tenant AND i.device_id=p_device
          AND i.stream=p_stream AND i.submission_id=p_submission;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'retry transaction' USING ERRCODE = '40001';
    END IF;
    IF existing.collected_at IS DISTINCT FROM p_collected
        OR existing.payload_sha256 IS DISTINCT FROM sha256(p_payload)
        OR existing.payload IS DISTINCT FROM p_payload THEN
        RAISE EXCEPTION 'submission identity conflict' USING ERRCODE = '23505';
    END IF;
    RETURN QUERY SELECT existing.receipt_id,existing.accepted_at,true;
END;
$$;
REVOKE ALL ON FUNCTION nexvanta.accept_telemetry(uuid,uuid,text,uuid,timestamptz,bytea) FROM PUBLIC;
INSERT INTO nexvanta.schema_version(version) VALUES (1);
COMMIT;
