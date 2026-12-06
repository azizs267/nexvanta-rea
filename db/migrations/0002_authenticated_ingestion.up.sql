-- Disposable PostgreSQL 16 candidate; apply after version 1.
BEGIN;
CREATE TABLE nexvanta.endpoint_certificate (
    fingerprint bytea PRIMARY KEY CHECK (octet_length(fingerprint)=32),
    tenant_id uuid NOT NULL,
    device_id uuid NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    FOREIGN KEY (tenant_id,device_id) REFERENCES nexvanta.endpoint(tenant_id,device_id)
);
CREATE INDEX endpoint_certificate_device ON nexvanta.endpoint_certificate(tenant_id,device_id);
CREATE FUNCTION nexvanta.accept_authenticated_telemetry(
    p_fingerprint bytea, p_stream text, p_submission uuid,
    p_collected timestamptz, p_payload bytea
) RETURNS TABLE(receipt_id uuid, accepted_at timestamptz, duplicate boolean)
LANGUAGE plpgsql VOLATILE SECURITY INVOKER
SET search_path = pg_catalog, nexvanta
AS $$
DECLARE
    binding nexvanta.endpoint_certificate%ROWTYPE;
BEGIN
    SELECT c.* INTO binding FROM nexvanta.endpoint_certificate c
        WHERE c.fingerprint=p_fingerprint FOR SHARE;
    IF NOT FOUND OR NOT binding.enabled THEN
        RAISE EXCEPTION 'certificate not authorized' USING ERRCODE='42501';
    END IF;
    RETURN QUERY SELECT a.receipt_id,a.accepted_at,a.duplicate
        FROM nexvanta.accept_telemetry(binding.tenant_id,binding.device_id,p_stream,p_submission,p_collected,p_payload) a;
END;
$$;
REVOKE ALL ON FUNCTION nexvanta.accept_authenticated_telemetry(bytea,text,uuid,timestamptz,bytea) FROM PUBLIC;
INSERT INTO nexvanta.schema_version(version) VALUES (2);
COMMIT;
