\set ON_ERROR_STOP on
-- Run against a disposable database after migration 0001.
INSERT INTO nexvanta.tenant(tenant_id) VALUES
('00000000-0000-0000-0000-000000000001'),('00000000-0000-0000-0000-000000000002');
INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES
('00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000003'),
('00000000-0000-0000-0000-000000000002','00000000-0000-0000-0000-000000000003');
DO $$
DECLARE
    a record; b record; c record;
    t1 uuid := '00000000-0000-0000-0000-000000000001';
    t2 uuid := '00000000-0000-0000-0000-000000000002';
    d uuid := '00000000-0000-0000-0000-000000000003';
    k uuid := '00000000-0000-0000-0000-000000000004';
    ts timestamptz := '2026-01-01 00:00:00+00';
BEGIN
    SELECT * INTO a FROM nexvanta.accept_telemetry(t1,d,'performance',k,ts,convert_to('{}','UTF8'));
    SELECT * INTO b FROM nexvanta.accept_telemetry(t1,d,'performance',k,ts,convert_to('{}','UTF8'));
    IF a.duplicate OR NOT b.duplicate OR a.receipt_id<>b.receipt_id OR a.accepted_at<>b.accepted_at THEN
        RAISE EXCEPTION 'duplicate receipt mismatch';
    END IF;
    SELECT * INTO c FROM nexvanta.accept_telemetry(t2,d,'performance',k,ts,convert_to('{}','UTF8'));
    IF c.duplicate OR c.receipt_id=a.receipt_id THEN RAISE EXCEPTION 'tenant scope mismatch'; END IF;
    BEGIN
        PERFORM nexvanta.accept_telemetry(t1,d,'performance',k,ts,convert_to('{"changed":true}','UTF8'));
        RAISE EXCEPTION 'accepted conflicting payload';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        PERFORM nexvanta.accept_telemetry(t1,d,'performance',k,ts+interval '1 second',convert_to('{}','UTF8'));
        RAISE EXCEPTION 'accepted conflicting timestamp';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        PERFORM nexvanta.accept_telemetry(t1,'00000000-0000-0000-0000-000000000099','performance',k,ts,convert_to('{}','UTF8'));
        RAISE EXCEPTION 'unknown endpoint accepted';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    BEGIN
        PERFORM nexvanta.accept_telemetry(t1,d,'unknown',k,ts,convert_to('{}','UTF8'));
        RAISE EXCEPTION 'unknown stream accepted';
    EXCEPTION WHEN invalid_parameter_value THEN NULL;
    END;
    BEGIN
        PERFORM nexvanta.accept_telemetry(t1,d,'system',k,ts,convert_to(repeat('x',32769),'UTF8'));
        RAISE EXCEPTION 'oversized payload accepted';
    EXCEPTION WHEN invalid_parameter_value THEN NULL;
    END;
    UPDATE nexvanta.endpoint SET enabled=false WHERE tenant_id=t2 AND device_id=d;
    BEGIN
        PERFORM nexvanta.accept_telemetry(t2,d,'performance',k,ts,convert_to('{}','UTF8'));
        RAISE EXCEPTION 'disabled endpoint replay accepted';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    IF (SELECT count(*) FROM nexvanta.telemetry_inbox)<>2 THEN RAISE EXCEPTION 'unexpected row count'; END IF;
END;
$$;
BEGIN;
SELECT * FROM nexvanta.accept_telemetry(
'00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000003',
'heartbeat','00000000-0000-0000-0000-000000000005','2026-01-01T00:00:00Z',convert_to('{}','UTF8'));
ROLLBACK;
DO $$
BEGIN
    IF (SELECT count(*) FROM nexvanta.telemetry_inbox)<>2 THEN RAISE EXCEPTION 'rollback retained receipt'; END IF;
    IF (SELECT count(*) FROM nexvanta.schema_version WHERE version=1)<>1 THEN RAISE EXCEPTION 'schema version missing'; END IF;
END;
$$;
