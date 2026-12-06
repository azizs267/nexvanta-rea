\set ON_ERROR_STOP on
-- Dedicated disposable CI roles. No real credentials.
CREATE ROLE nx_test_manager LOGIN;
CREATE ROLE nx_test_technician LOGIN;
CREATE ROLE nx_test_viewer LOGIN;
CREATE ROLE nx_test_unbound LOGIN;
CREATE ROLE nx_test_ingest LOGIN PASSWORD 'disposable-ingest-only';
CREATE ROLE nx_test_worker LOGIN PASSWORD 'disposable-worker-only';
GRANT nexvanta_manager TO nx_test_manager,nx_test_unbound;
GRANT nexvanta_technician TO nx_test_technician;
GRANT nexvanta_viewer TO nx_test_viewer;
GRANT nexvanta_ingest TO nx_test_ingest;
GRANT nexvanta_worker TO nx_test_worker;
INSERT INTO nexvanta.tenant(tenant_id) VALUES
('00000000-0000-0000-0000-000000000081'),('00000000-0000-0000-0000-000000000082');
INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES
('00000000-0000-0000-0000-000000000081','00000000-0000-0000-0000-000000000083'),
('00000000-0000-0000-0000-000000000082','00000000-0000-0000-0000-000000000083'),
('00000000-0000-0000-0000-000000000082','00000000-0000-0000-0000-000000000084');
INSERT INTO nexvanta.tenant_principal(role_oid,role_name,tenant_id,access_role)
SELECT oid,rolname,CASE WHEN rolname='nx_test_technician' THEN '00000000-0000-0000-0000-000000000082'::uuid ELSE '00000000-0000-0000-0000-000000000081'::uuid END,
CASE rolname WHEN 'nx_test_manager' THEN 'manager' WHEN 'nx_test_technician' THEN 'technician' ELSE 'viewer' END
FROM pg_roles WHERE rolname IN ('nx_test_manager','nx_test_technician','nx_test_viewer');
INSERT INTO nexvanta.endpoint_certificate(fingerprint,tenant_id,device_id) VALUES
(decode(repeat('ab',32),'hex'),'00000000-0000-0000-0000-000000000081','00000000-0000-0000-0000-000000000083');

SET SESSION AUTHORIZATION nx_test_ingest;
DO $$
DECLARE a record;
BEGIN
    SELECT * INTO a FROM nexvanta.accept_authenticated_telemetry(decode(repeat('ab',32),'hex'),'heartbeat','00000000-0000-0000-0000-000000000085','2026-01-01T00:00:00Z',convert_to('{}','UTF8'));
    IF a.duplicate THEN RAISE EXCEPTION 'unexpected duplicate'; END IF;
    PERFORM nexvanta.accept_authenticated_telemetry(decode(repeat('ab',32),'hex'),'heartbeat','00000000-0000-0000-0000-000000000086','2026-01-01T00:00:01Z',convert_to('{"boot_id":"00000000-0000-0000-0000-000000000083","version":"lab","capabilities":["heartbeat"],"policy_revision":0,"spool_depth":0}','UTF8'));
    BEGIN
        PERFORM nexvanta.accept_telemetry('00000000-0000-0000-0000-000000000082','00000000-0000-0000-0000-000000000083','heartbeat','00000000-0000-0000-0000-000000000085','2026-01-01T00:00:00Z',convert_to('{}','UTF8'));
        RAISE EXCEPTION 'direct tenant selection allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        PERFORM payload FROM nexvanta.telemetry_inbox;
        RAISE EXCEPTION 'ingress raw read allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        PERFORM nexvanta.claim_telemetry();
        RAISE EXCEPTION 'ingress worker claim allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET SESSION AUTHORIZATION;
SET SESSION AUTHORIZATION nx_test_worker;
DO $$
DECLARE j record;
BEGIN
    SELECT * INTO j FROM nexvanta.claim_telemetry();
    IF NOT FOUND OR j.tenant_id<>'00000000-0000-0000-0000-000000000081'::uuid THEN RAISE EXCEPTION 'restricted worker claim missing'; END IF;
    IF NOT nexvanta.finish_telemetry(j.tenant_id,j.receipt_id,j.lease_token,'invalid_payload') THEN RAISE EXCEPTION 'restricted worker finish denied'; END IF;
    SELECT * INTO j FROM nexvanta.claim_telemetry();
    IF NOT FOUND OR j.tenant_id<>'00000000-0000-0000-0000-000000000081'::uuid THEN RAISE EXCEPTION 'restricted worker second claim missing'; END IF;
    IF NOT nexvanta.finish_telemetry(j.tenant_id,j.receipt_id,j.lease_token,'validated_heartbeat') THEN RAISE EXCEPTION 'restricted worker projection denied'; END IF;
    PERFORM nexvanta.worker_stats();
    BEGIN
        PERFORM payload FROM nexvanta.telemetry_inbox;
        RAISE EXCEPTION 'worker arbitrary raw read allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        PERFORM nexvanta.accept_authenticated_telemetry(decode(repeat('ab',32),'hex'),'heartbeat','00000000-0000-0000-0000-000000000085','2026-01-01T00:00:00Z',convert_to('{}','UTF8'));
        RAISE EXCEPTION 'worker ingress allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET SESSION AUTHORIZATION;

SET SESSION AUTHORIZATION nx_test_manager;
-- Caller-supplied session variables and SET ROLE do not select tenant.
SET nexvanta.tenant_id='00000000-0000-0000-0000-000000000082';
SET ROLE nexvanta_manager;
DO $$
BEGIN
    IF nexvanta.session_tenant() IS DISTINCT FROM '00000000-0000-0000-0000-000000000081'::uuid OR (SELECT count(*) FROM nexvanta.endpoint)<>1 THEN RAISE EXCEPTION 'manager tenant binding failed'; END IF;
    IF EXISTS(SELECT 1 FROM nexvanta.endpoint WHERE tenant_id='00000000-0000-0000-0000-000000000082') THEN RAISE EXCEPTION 'cross tenant read'; END IF;
    IF (SELECT count(receipt_id) FROM nexvanta.telemetry_job)<>2 OR (SELECT count(*) FROM nexvanta.processing_outbox)<>1 THEN RAISE EXCEPTION 'tenant job scope wrong'; END IF;
    IF (SELECT count(*) FROM nexvanta.telemetry_projection)<>1 THEN RAISE EXCEPTION 'manager projection missing'; END IF;
    IF nexvanta.set_endpoint_enabled('00000000-0000-0000-0000-000000000084',true,false) THEN RAISE EXCEPTION 'cross tenant write'; END IF;
    IF NOT nexvanta.set_endpoint_enabled('00000000-0000-0000-0000-000000000083',true,false) THEN RAISE EXCEPTION 'own manager write failed'; END IF;
    IF nexvanta.set_endpoint_enabled('00000000-0000-0000-0000-000000000083',true,false) THEN RAISE EXCEPTION 'stale write accepted'; END IF;
    IF (SELECT count(*) FROM nexvanta.endpoint_access_audit WHERE actor='nx_test_manager' AND old_enabled AND NOT new_enabled)<>1 THEN RAISE EXCEPTION 'audit missing'; END IF;
    BEGIN
        UPDATE nexvanta.endpoint SET enabled=true;
        RAISE EXCEPTION 'direct endpoint write allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        PERFORM lease_token FROM nexvanta.telemetry_job;
        RAISE EXCEPTION 'lease token exposed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        PERFORM payload FROM nexvanta.telemetry_inbox;
        RAISE EXCEPTION 'tenant raw payload exposed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        PERFORM role_name FROM nexvanta.tenant_principal;
        RAISE EXCEPTION 'principal map exposed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET ROLE;
RESET SESSION AUTHORIZATION;
RESET nexvanta.tenant_id;

SET SESSION AUTHORIZATION nx_test_technician;
DO $$
BEGIN
    IF (SELECT count(*) FROM nexvanta.endpoint WHERE enabled)<>2 THEN RAISE EXCEPTION 'other tenant was modified or hidden'; END IF;
    IF EXISTS(SELECT 1 FROM nexvanta.telemetry_projection) THEN RAISE EXCEPTION 'cross tenant projection leakage'; END IF;
    IF (SELECT count(receipt_id) FROM nexvanta.telemetry_job)<>0 OR (SELECT count(*) FROM nexvanta.processing_outbox)<>0 THEN RAISE EXCEPTION 'cross tenant job leakage'; END IF;
    BEGIN
        PERFORM nexvanta.set_endpoint_enabled('00000000-0000-0000-0000-000000000083',true,false);
        RAISE EXCEPTION 'technician privileged action allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        PERFORM actor FROM nexvanta.endpoint_access_audit;
        RAISE EXCEPTION 'technician audit exposed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET SESSION AUTHORIZATION;

SET SESSION AUTHORIZATION nx_test_viewer;
DO $$
BEGIN
    IF (SELECT count(*) FROM nexvanta.endpoint)<>1 THEN RAISE EXCEPTION 'viewer own tenant missing'; END IF;
    IF (SELECT count(*) FROM nexvanta.telemetry_projection)<>1 THEN RAISE EXCEPTION 'viewer projection missing'; END IF;
    BEGIN
        PERFORM receipt_id FROM nexvanta.telemetry_job;
        RAISE EXCEPTION 'viewer job details allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET SESSION AUTHORIZATION;

SET SESSION AUTHORIZATION nx_test_unbound;
DO $$
BEGIN
    IF nexvanta.session_tenant() IS NOT NULL OR EXISTS(SELECT 1 FROM nexvanta.endpoint) THEN RAISE EXCEPTION 'unbound access allowed'; END IF;
    BEGIN
        PERFORM nexvanta.set_endpoint_enabled('00000000-0000-0000-0000-000000000083',false,true);
        RAISE EXCEPTION 'unbound privileged action allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET SESSION AUTHORIZATION;

-- Revocation should deny the very next query, without changing group role.
UPDATE nexvanta.tenant_principal SET enabled=false WHERE role_name='nx_test_manager';
SET SESSION AUTHORIZATION nx_test_manager;
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM nexvanta.endpoint) THEN RAISE EXCEPTION 'revoked manager read allowed'; END IF;
    BEGIN
        PERFORM nexvanta.set_endpoint_enabled('00000000-0000-0000-0000-000000000083',false,true);
        RAISE EXCEPTION 'revoked manager write allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END $$;
RESET SESSION AUTHORIZATION;
