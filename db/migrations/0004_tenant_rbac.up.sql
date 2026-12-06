-- S7.5 candidate. Run as trusted migration administrator in disposable DB.
-- Group roles are cluster-global; fresh dedicated lab cluster required.
BEGIN;
CREATE ROLE nexvanta_ingest NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
CREATE ROLE nexvanta_worker NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
CREATE ROLE nexvanta_manager NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
CREATE ROLE nexvanta_technician NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
CREATE ROLE nexvanta_viewer NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
CREATE ROLE nexvanta_executor NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
GRANT USAGE ON SCHEMA nexvanta TO nexvanta_ingest,nexvanta_worker,nexvanta_manager,nexvanta_technician,nexvanta_viewer,nexvanta_executor;
REVOKE ALL ON ALL TABLES IN SCHEMA nexvanta FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA nexvanta FROM PUBLIC;

-- Provisioned by trusted operator, never writable by tenant users. Match both
-- role OID and name, not a caller-controlled GUC or supplied tenant identifier.
CREATE TABLE nexvanta.tenant_principal (
    role_oid oid PRIMARY KEY,
    role_name name UNIQUE NOT NULL,
    tenant_id uuid NOT NULL REFERENCES nexvanta.tenant(tenant_id),
    access_role text NOT NULL CHECK (access_role IN ('manager','technician','viewer')),
    enabled boolean NOT NULL DEFAULT true
);
CREATE TABLE nexvanta.endpoint_access_audit (
    audit_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    device_id uuid NOT NULL,
    actor name NOT NULL,
    old_enabled boolean NOT NULL,
    new_enabled boolean NOT NULL CHECK (new_enabled<>old_enabled),
    changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY(tenant_id,device_id) REFERENCES nexvanta.endpoint(tenant_id,device_id)
);
CREATE INDEX endpoint_access_audit_tenant_time ON nexvanta.endpoint_access_audit(tenant_id,changed_at DESC,audit_id);

-- Only these two lookup functions reveal the caller's own binding. session_user
-- survives SET ROLE and SECURITY DEFINER; provisioning is a trusted boundary.
CREATE FUNCTION nexvanta.session_access() RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
    SELECT p.access_role FROM nexvanta.tenant_principal p
    WHERE p.role_oid=(SELECT oid FROM pg_catalog.pg_roles WHERE rolname=session_user) AND p.role_name=session_user
      AND p.enabled
      AND CASE p.access_role
          WHEN 'manager' THEN pg_has_role(session_user,'nexvanta_manager','MEMBER')
          WHEN 'technician' THEN pg_has_role(session_user,'nexvanta_technician','MEMBER')
          WHEN 'viewer' THEN pg_has_role(session_user,'nexvanta_viewer','MEMBER')
          ELSE false END
$$;
CREATE FUNCTION nexvanta.session_tenant() RETURNS uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
    SELECT p.tenant_id FROM nexvanta.tenant_principal p
    WHERE p.role_oid=(SELECT oid FROM pg_catalog.pg_roles WHERE rolname=session_user) AND p.role_name=session_user
      AND p.enabled AND p.access_role=nexvanta.session_access()
$$;

-- No tenant-user grants on raw inbox, cert bindings, principal map or lease tokens.
ALTER TABLE nexvanta.tenant ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.endpoint ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.endpoint_certificate ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.telemetry_inbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.telemetry_job ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.telemetry_projection ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.processing_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.tenant_principal ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.endpoint_access_audit ENABLE ROW LEVEL SECURITY;

-- Executor has only the rights needed by fixed, non-dynamic SQL functions.
-- It is NOT granted to any login or service role.
GRANT SELECT ON nexvanta.tenant_principal,nexvanta.endpoint,nexvanta.endpoint_certificate,nexvanta.telemetry_inbox,nexvanta.telemetry_job,nexvanta.telemetry_projection TO nexvanta_executor;
GRANT UPDATE(enabled) ON nexvanta.endpoint,nexvanta.endpoint_certificate TO nexvanta_executor;
GRANT INSERT ON nexvanta.telemetry_inbox,nexvanta.telemetry_job,nexvanta.telemetry_projection,nexvanta.processing_outbox,nexvanta.endpoint_access_audit TO nexvanta_executor;
GRANT UPDATE ON nexvanta.telemetry_job,nexvanta.telemetry_projection TO nexvanta_executor;
CREATE POLICY executor_endpoint ON nexvanta.endpoint TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_certificate ON nexvanta.endpoint_certificate TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_inbox ON nexvanta.telemetry_inbox TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_job ON nexvanta.telemetry_job TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_projection ON nexvanta.telemetry_projection TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_outbox ON nexvanta.processing_outbox TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_principal ON nexvanta.tenant_principal FOR SELECT TO nexvanta_executor USING(true);
CREATE POLICY executor_audit ON nexvanta.endpoint_access_audit FOR INSERT TO nexvanta_executor WITH CHECK(true);

GRANT SELECT ON nexvanta.schema_version TO nexvanta_ingest,nexvanta_worker;
GRANT SELECT ON nexvanta.endpoint,nexvanta.telemetry_projection TO nexvanta_manager,nexvanta_technician,nexvanta_viewer;
GRANT SELECT(tenant_id,receipt_id,enqueued_at,status,attempts,finished_at,outcome) ON nexvanta.telemetry_job TO nexvanta_manager,nexvanta_technician;
GRANT SELECT ON nexvanta.processing_outbox TO nexvanta_manager,nexvanta_technician;
GRANT SELECT ON nexvanta.endpoint_access_audit TO nexvanta_manager;

CREATE POLICY tenant_endpoint ON nexvanta.endpoint FOR SELECT TO nexvanta_manager,nexvanta_technician,nexvanta_viewer USING(tenant_id=nexvanta.session_tenant());
CREATE POLICY tenant_projection ON nexvanta.telemetry_projection FOR SELECT TO nexvanta_manager,nexvanta_technician,nexvanta_viewer USING(tenant_id=nexvanta.session_tenant());
CREATE POLICY tenant_job ON nexvanta.telemetry_job FOR SELECT TO nexvanta_manager,nexvanta_technician USING(tenant_id=nexvanta.session_tenant() AND nexvanta.session_access() IN ('manager','technician'));
CREATE POLICY tenant_outbox ON nexvanta.processing_outbox FOR SELECT TO nexvanta_manager,nexvanta_technician USING(tenant_id=nexvanta.session_tenant() AND nexvanta.session_access() IN ('manager','technician'));
CREATE POLICY tenant_audit ON nexvanta.endpoint_access_audit FOR SELECT TO nexvanta_manager USING(tenant_id=nexvanta.session_tenant() AND nexvanta.session_access()='manager');

CREATE FUNCTION nexvanta.set_endpoint_enabled(p_device uuid,p_expected boolean,p_enabled boolean)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE
    t uuid;
BEGIN
    -- Lock the binding so concurrent revocation is ordered with this change.
    SELECT p.tenant_id INTO t FROM nexvanta.tenant_principal p
    WHERE p.role_oid=(SELECT oid FROM pg_catalog.pg_roles WHERE rolname=session_user) AND p.role_name=session_user
      AND p.enabled AND p.access_role='manager'
      AND pg_has_role(session_user,'nexvanta_manager','MEMBER') FOR SHARE;
    IF NOT FOUND THEN RAISE EXCEPTION 'manager required' USING ERRCODE='42501'; END IF;
    IF p_device IS NULL OR p_expected IS NULL OR p_enabled IS NULL OR p_expected=p_enabled THEN RETURN false; END IF;
    UPDATE nexvanta.endpoint e SET enabled=p_enabled
    WHERE e.tenant_id=t AND e.device_id=p_device AND e.enabled=p_expected;
    IF NOT FOUND THEN RETURN false; END IF;
    INSERT INTO nexvanta.endpoint_access_audit(tenant_id,device_id,actor,old_enabled,new_enabled)
    VALUES(t,p_device,session_user,p_expected,p_enabled);
    RETURN true;
END;
$$;
-- Row lock in manager mutation requires UPDATE privilege, but no UPDATE
-- policy or function exposes principal changes.
GRANT UPDATE(enabled) ON nexvanta.tenant_principal TO nexvanta_executor;
CREATE POLICY executor_principal_lock ON nexvanta.tenant_principal FOR UPDATE TO nexvanta_executor USING(true) WITH CHECK(false);

CREATE FUNCTION nexvanta.worker_stats()
RETURNS TABLE(pending bigint,leased bigint,processed bigint,quarantined bigint,exhausted bigint,oldest_seconds double precision)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
    SELECT count(*) FILTER (WHERE status='pending'),count(*) FILTER (WHERE status='leased'),
    count(*) FILTER (WHERE status='processed'),count(*) FILTER (WHERE status='quarantined'),
    count(*) FILTER (WHERE status='exhausted'),
    COALESCE(GREATEST(0,extract(epoch FROM clock_timestamp()-min(enqueued_at) FILTER (WHERE status IN ('pending','leased')))),0)::double precision
    FROM nexvanta.telemetry_job
$$;

-- Temporary CREATE is only needed for ownership transfer; revoke before commit.
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.session_access() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.session_tenant() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.set_endpoint_enabled(uuid,boolean,boolean) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.worker_stats() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.accept_authenticated_telemetry(bytea,text,uuid,timestamptz,bytea) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.accept_authenticated_telemetry(bytea,text,uuid,timestamptz,bytea) SECURITY DEFINER;
ALTER FUNCTION nexvanta.accept_authenticated_telemetry(bytea,text,uuid,timestamptz,bytea) SET search_path=pg_catalog,nexvanta,pg_temp;
ALTER FUNCTION nexvanta.claim_telemetry() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.claim_telemetry() SECURITY DEFINER;
ALTER FUNCTION nexvanta.claim_telemetry() SET search_path=pg_catalog,nexvanta,pg_temp;
ALTER FUNCTION nexvanta.finish_telemetry(uuid,uuid,uuid,text) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.finish_telemetry(uuid,uuid,uuid,text) SECURITY DEFINER;
ALTER FUNCTION nexvanta.finish_telemetry(uuid,uuid,uuid,text) SET search_path=pg_catalog,nexvanta,pg_temp;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA nexvanta FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.accept_telemetry(uuid,uuid,text,uuid,timestamptz,bytea),nexvanta.enqueue_telemetry() TO nexvanta_executor;
GRANT EXECUTE ON FUNCTION nexvanta.accept_authenticated_telemetry(bytea,text,uuid,timestamptz,bytea) TO nexvanta_ingest;
GRANT EXECUTE ON FUNCTION nexvanta.claim_telemetry(),nexvanta.finish_telemetry(uuid,uuid,uuid,text),nexvanta.worker_stats() TO nexvanta_worker;
GRANT EXECUTE ON FUNCTION nexvanta.session_access(),nexvanta.session_tenant() TO nexvanta_manager,nexvanta_technician,nexvanta_viewer;
GRANT EXECUTE ON FUNCTION nexvanta.set_endpoint_enabled(uuid,boolean,boolean) TO nexvanta_manager;
INSERT INTO nexvanta.schema_version(version) VALUES(4);
COMMIT;
