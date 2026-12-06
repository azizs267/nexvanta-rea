-- S7.4 disposable lab. Apply after migration 0002 with ingress stopped.
BEGIN;
CREATE TABLE nexvanta.telemetry_job (
    tenant_id uuid NOT NULL,
    receipt_id uuid NOT NULL,
    enqueued_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','leased','processed','quarantined','exhausted')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 3),
    lease_token uuid,
    lease_until timestamptz,
    finished_at timestamptz,
    outcome text CHECK (outcome IN ('validated_heartbeat','validated_performance','invalid_payload','unsupported_stream','lease_exhausted')),
    PRIMARY KEY (tenant_id,receipt_id),
    FOREIGN KEY (tenant_id,receipt_id) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id),
    CHECK ((status='leased')=(lease_token IS NOT NULL AND lease_until IS NOT NULL)),
    CHECK (status='leased' OR (lease_token IS NULL AND lease_until IS NULL)),
    CHECK ((status IN ('processed','quarantined','exhausted'))=(finished_at IS NOT NULL))
);
CREATE INDEX telemetry_job_pending ON nexvanta.telemetry_job(enqueued_at,tenant_id,receipt_id) WHERE status='pending';
CREATE INDEX telemetry_job_expired ON nexvanta.telemetry_job(lease_until,tenant_id,receipt_id) WHERE status='leased';
CREATE TABLE nexvanta.telemetry_projection (
    tenant_id uuid NOT NULL,
    device_id uuid NOT NULL,
    stream text NOT NULL,
    receipt_id uuid NOT NULL,
    collected_at timestamptz NOT NULL,
    accepted_at timestamptz NOT NULL,
    evaluated_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id,device_id,stream),
    FOREIGN KEY (tenant_id,device_id) REFERENCES nexvanta.endpoint(tenant_id,device_id),
    FOREIGN KEY (tenant_id,receipt_id) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id)
);
-- Internal operational event, not a delivered notification or health alert.
CREATE TABLE nexvanta.processing_outbox (
    tenant_id uuid NOT NULL,
    receipt_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('telemetry_quarantined','processing_exhausted')),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id,receipt_id),
    FOREIGN KEY (tenant_id,receipt_id) REFERENCES nexvanta.telemetry_job(tenant_id,receipt_id)
);
CREATE FUNCTION nexvanta.enqueue_telemetry() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog,nexvanta AS $$
BEGIN
    INSERT INTO nexvanta.telemetry_job(tenant_id,receipt_id,enqueued_at)
    VALUES(NEW.tenant_id,NEW.receipt_id,NEW.accepted_at);
    RETURN NEW;
END;
$$;
CREATE TRIGGER telemetry_enqueue AFTER INSERT ON nexvanta.telemetry_inbox
FOR EACH ROW EXECUTE FUNCTION nexvanta.enqueue_telemetry();
INSERT INTO nexvanta.telemetry_job(tenant_id,receipt_id,enqueued_at)
SELECT tenant_id,receipt_id,accepted_at FROM nexvanta.telemetry_inbox;

-- Each call reaps at most 16 exhausted leases and claims at most one job.
-- Database clock is authoritative; fresh random token fences every attempt.
CREATE FUNCTION nexvanta.claim_telemetry()
RETURNS TABLE(tenant_id uuid,receipt_id uuid,lease_token uuid,stream text,collected_at timestamptz,payload bytea)
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog,nexvanta AS $$
DECLARE
    stamp timestamptz := clock_timestamp();
    claimed nexvanta.telemetry_job%ROWTYPE;
BEGIN
    WITH expired AS (
        SELECT j.tenant_id,j.receipt_id FROM nexvanta.telemetry_job j
        WHERE j.status='leased' AND j.lease_until<=stamp AND j.attempts>=3
        ORDER BY j.lease_until,j.tenant_id,j.receipt_id LIMIT 16 FOR UPDATE SKIP LOCKED
    ), done AS (
        UPDATE nexvanta.telemetry_job j SET status='exhausted',lease_token=NULL,lease_until=NULL,finished_at=stamp,outcome='lease_exhausted'
        FROM expired e WHERE j.tenant_id=e.tenant_id AND j.receipt_id=e.receipt_id
        RETURNING j.tenant_id,j.receipt_id
    )
    INSERT INTO nexvanta.processing_outbox(tenant_id,receipt_id,kind,created_at)
        SELECT d.tenant_id,d.receipt_id,'processing_exhausted',stamp FROM done d;
    SELECT j.* INTO claimed FROM nexvanta.telemetry_job j
    WHERE j.status='pending' OR (j.status='leased' AND j.lease_until<=stamp AND j.attempts<3)
    ORDER BY j.enqueued_at,j.tenant_id,j.receipt_id LIMIT 1 FOR UPDATE SKIP LOCKED;
    IF NOT FOUND THEN RETURN; END IF;
    UPDATE nexvanta.telemetry_job j SET status='leased',attempts=j.attempts+1,
        lease_token=gen_random_uuid(),lease_until=clock_timestamp()+interval '30 seconds'
    WHERE j.tenant_id=claimed.tenant_id AND j.receipt_id=claimed.receipt_id RETURNING j.* INTO claimed;
    RETURN QUERY SELECT i.tenant_id,i.receipt_id,claimed.lease_token,i.stream,i.collected_at,i.payload
        FROM nexvanta.telemetry_inbox i WHERE i.tenant_id=claimed.tenant_id AND i.receipt_id=claimed.receipt_id;
END;
$$;

CREATE FUNCTION nexvanta.finish_telemetry(p_tenant uuid,p_receipt uuid,p_token uuid,p_outcome text)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog,nexvanta AS $$
DECLARE
    job nexvanta.telemetry_job%ROWTYPE;
    obs nexvanta.telemetry_inbox%ROWTYPE;
    stamp timestamptz;
BEGIN
    IF p_outcome IS NULL OR p_outcome NOT IN ('validated_heartbeat','validated_performance','invalid_payload','unsupported_stream') OR p_token IS NULL THEN RETURN false; END IF;
    SELECT j.* INTO job FROM nexvanta.telemetry_job j
        WHERE j.tenant_id=p_tenant AND j.receipt_id=p_receipt FOR UPDATE;
    stamp:=clock_timestamp();
    IF NOT FOUND OR job.status<>'leased' OR job.lease_token IS DISTINCT FROM p_token OR job.lease_until<=stamp THEN
        RETURN false;
    END IF;
    IF p_outcome IN ('validated_heartbeat','validated_performance') THEN
        SELECT i.* INTO STRICT obs FROM nexvanta.telemetry_inbox i
        WHERE i.tenant_id=p_tenant AND i.receipt_id=p_receipt;
        IF (p_outcome='validated_heartbeat' AND obs.stream<>'heartbeat') OR (p_outcome='validated_performance' AND obs.stream<>'performance') THEN RETURN false; END IF;
        -- Latest validated collection wins; acceptance and receipt break ties.
        INSERT INTO nexvanta.telemetry_projection AS p
        (tenant_id,device_id,stream,receipt_id,collected_at,accepted_at,evaluated_at)
        VALUES(obs.tenant_id,obs.device_id,obs.stream,obs.receipt_id,obs.collected_at,obs.accepted_at,stamp)
        ON CONFLICT(tenant_id,device_id,stream) DO UPDATE
        SET receipt_id=EXCLUDED.receipt_id,collected_at=EXCLUDED.collected_at,
            accepted_at=EXCLUDED.accepted_at,evaluated_at=EXCLUDED.evaluated_at
        WHERE (EXCLUDED.collected_at,EXCLUDED.accepted_at,EXCLUDED.receipt_id)>(p.collected_at,p.accepted_at,p.receipt_id);
    ELSE
        INSERT INTO nexvanta.processing_outbox(tenant_id,receipt_id,kind,created_at)
        VALUES(p_tenant,p_receipt,'telemetry_quarantined',stamp);
    END IF;
    UPDATE nexvanta.telemetry_job j SET status=CASE WHEN p_outcome IN ('validated_heartbeat','validated_performance') THEN 'processed' ELSE 'quarantined' END,
        lease_token=NULL,lease_until=NULL,finished_at=stamp,outcome=p_outcome WHERE j.tenant_id=p_tenant AND j.receipt_id=p_receipt;
    RETURN true;
END;
$$;
REVOKE ALL ON FUNCTION nexvanta.enqueue_telemetry() FROM PUBLIC;
REVOKE ALL ON FUNCTION nexvanta.claim_telemetry() FROM PUBLIC;
REVOKE ALL ON FUNCTION nexvanta.finish_telemetry(uuid,uuid,uuid,text) FROM PUBLIC;
INSERT INTO nexvanta.schema_version(version) VALUES(3);
COMMIT;
