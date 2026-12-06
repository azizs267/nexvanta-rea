-- S8.3.3a: durable coalesced diagnostic evaluation foundation.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 8 THEN RAISE EXCEPTION 'expected schema 8'; END IF;
END $$;
CREATE ROLE nexvanta_evaluator NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
GRANT nexvanta_diagnostics TO nexvanta_evaluator;
CREATE TABLE nexvanta.diagnostic_work (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL CHECK(source_class IN ('native','synthetic')),
 generation bigint NOT NULL DEFAULT 1 CHECK(generation>0),
 completed_generation bigint NOT NULL DEFAULT 0 CHECK(completed_generation>=0 AND completed_generation<=generation),
 changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 attempts int NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 3),
 lease_token uuid,lease_until timestamptz,leased_generation bigint,
 PRIMARY KEY(tenant_id,device_id,source_class),
 FOREIGN KEY(tenant_id,device_id) REFERENCES nexvanta.endpoint(tenant_id,device_id),
 CHECK((lease_token IS NULL AND lease_until IS NULL AND leased_generation IS NULL) OR
 (lease_token IS NOT NULL AND lease_until IS NOT NULL AND leased_generation IS NOT NULL AND leased_generation>completed_generation AND leased_generation<=generation))
);
CREATE INDEX diagnostic_work_pending ON nexvanta.diagnostic_work(changed_at,tenant_id,device_id,source_class)
 WHERE generation>completed_generation AND attempts<3;
CREATE TABLE nexvanta.diagnostic_report (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,generation bigint NOT NULL,
 evaluated_at timestamptz NOT NULL,report jsonb NOT NULL CHECK(octet_length(report::text)<=262144),
 PRIMARY KEY(tenant_id,device_id,source_class),
 FOREIGN KEY(tenant_id,device_id,source_class) REFERENCES nexvanta.diagnostic_work(tenant_id,device_id,source_class)
);
CREATE TABLE nexvanta.warning_incident (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,rule text NOT NULL CHECK(rule IN ('EW-RESTART','EW-APP','EW-CPU','EW-RAM')),
 opened_at timestamptz NOT NULL,opening_generation bigint NOT NULL,last_qualifying_generation bigint NOT NULL,
 opening_signal jsonb NOT NULL,last_signal jsonb NOT NULL,
 PRIMARY KEY(tenant_id,device_id,source_class,rule),
 FOREIGN KEY(tenant_id,device_id,source_class) REFERENCES nexvanta.diagnostic_work(tenant_id,device_id,source_class),
 CHECK(last_qualifying_generation>=opening_generation)
);
CREATE TABLE nexvanta.warning_outbox (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,rule text NOT NULL,
 created_at timestamptz NOT NULL,event_id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
 PRIMARY KEY(tenant_id,device_id,source_class,rule),
 FOREIGN KEY(tenant_id,device_id,source_class,rule) REFERENCES nexvanta.warning_incident(tenant_id,device_id,source_class,rule)
);
ALTER TABLE nexvanta.diagnostic_work ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.diagnostic_report ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.warning_incident ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.warning_outbox ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_diagnostic_work ON nexvanta.diagnostic_work TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_diagnostic_report ON nexvanta.diagnostic_report TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_warning_incident ON nexvanta.warning_incident TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_warning_outbox ON nexvanta.warning_outbox TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT,UPDATE ON nexvanta.diagnostic_work,nexvanta.diagnostic_report,nexvanta.warning_incident TO nexvanta_executor;
GRANT SELECT,INSERT ON nexvanta.warning_outbox TO nexvanta_executor;
CREATE FUNCTION nexvanta.dirty_diagnostic_work() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER
SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE obs record;cls text;
BEGIN
 SELECT i.tenant_id,i.device_id,convert_from(i.payload,'UTF8')::jsonb->>'source' AS source INTO STRICT obs
 FROM nexvanta.telemetry_inbox i WHERE i.tenant_id=NEW.tenant_id AND i.receipt_id=NEW.receipt_id;
 cls:=CASE WHEN obs.source='synthetic_fixture' THEN 'synthetic' ELSE 'native' END;
 INSERT INTO nexvanta.diagnostic_work AS w(tenant_id,device_id,source_class) VALUES(obs.tenant_id,obs.device_id,cls)
 ON CONFLICT(tenant_id,device_id,source_class) DO UPDATE SET generation=w.generation+1,changed_at=clock_timestamp(),attempts=0;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.dirty_diagnostic_work() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.dirty_diagnostic_work() TO nexvanta_executor;
CREATE TRIGGER dirty_diagnostic_work AFTER UPDATE OF status ON nexvanta.telemetry_job FOR EACH ROW
 WHEN(NEW.status='processed' AND OLD.status IS DISTINCT FROM NEW.status AND NEW.outcome IN ('validated_performance','validated_system','validated_application','validated_inventory','validated_drivers','validated_software'))
 EXECUTE FUNCTION nexvanta.dirty_diagnostic_work();
CREATE FUNCTION nexvanta.dirty_diagnostic_endpoint() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER
SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 UPDATE nexvanta.diagnostic_work SET generation=generation+1,changed_at=clock_timestamp(),attempts=0 WHERE tenant_id=NEW.tenant_id AND device_id=NEW.device_id;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.dirty_diagnostic_endpoint() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.dirty_diagnostic_endpoint() TO nexvanta_executor;
CREATE TRIGGER dirty_diagnostic_endpoint AFTER UPDATE OF enabled ON nexvanta.endpoint FOR EACH ROW WHEN(OLD.enabled IS DISTINCT FROM NEW.enabled) EXECUTE FUNCTION nexvanta.dirty_diagnostic_endpoint();
-- Seed one dirty item per already existing source scope.
INSERT INTO nexvanta.diagnostic_work(tenant_id,device_id,source_class)
 SELECT DISTINCT tenant_id,device_id,CASE WHEN source='synthetic_fixture' THEN 'synthetic' ELSE 'native' END FROM nexvanta.telemetry_projection WHERE stream<>'heartbeat';
CREATE FUNCTION nexvanta.claim_diagnostic()
RETURNS TABLE(tenant_id uuid,device_id uuid,source_class text,generation bigint,lease_token uuid)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE w nexvanta.diagnostic_work%ROWTYPE;stamp timestamptz;
BEGIN
 stamp:=clock_timestamp();
 SELECT x.* INTO w FROM nexvanta.diagnostic_work x WHERE x.generation>x.completed_generation AND x.attempts<3
 AND (x.lease_until IS NULL OR x.lease_until<=stamp)
 ORDER BY x.changed_at,x.tenant_id,x.device_id,x.source_class LIMIT 1 FOR UPDATE SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 RETURN QUERY UPDATE nexvanta.diagnostic_work x SET attempts=x.attempts+1,leased_generation=x.generation,lease_token=gen_random_uuid(),lease_until=stamp+interval '30 seconds'
 WHERE (x.tenant_id,x.device_id,x.source_class)=(w.tenant_id,w.device_id,w.source_class)
 RETURNING x.tenant_id,x.device_id,x.source_class,x.generation,x.lease_token;
END $$;
CREATE FUNCTION nexvanta.finish_diagnostic(p_tenant uuid,p_device uuid,p_class text,p_generation bigint,p_token uuid,p_report jsonb)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE w nexvanta.diagnostic_work%ROWTYPE;enabled_now boolean;stamp timestamptz;asof timestamptz;signals jsonb;s jsonb;opened int;
BEGIN
 SELECT e.enabled INTO enabled_now FROM nexvanta.endpoint e WHERE e.tenant_id=p_tenant AND e.device_id=p_device FOR SHARE;
 IF NOT FOUND THEN RETURN false; END IF;
 SELECT x.* INTO w FROM nexvanta.diagnostic_work x WHERE (x.tenant_id,x.device_id,x.source_class)=(p_tenant,p_device,p_class) FOR UPDATE;
 stamp:=clock_timestamp();
 IF NOT FOUND OR w.lease_token IS NULL OR w.lease_token IS DISTINCT FROM p_token OR w.leased_generation IS DISTINCT FROM p_generation OR w.lease_until<=stamp THEN RETURN false; END IF;
 IF w.generation<>p_generation THEN
  UPDATE nexvanta.diagnostic_work x SET lease_token=NULL,lease_until=NULL,leased_generation=NULL WHERE (x.tenant_id,x.device_id,x.source_class)=(p_tenant,p_device,p_class);
  RETURN false;
 END IF;
 IF p_report IS NULL OR jsonb_typeof(p_report)<>'object' OR octet_length(p_report::text)>262144 OR
 p_report->>'tenant_id' IS DISTINCT FROM p_tenant::text OR p_report->>'source_class' IS DISTINCT FROM p_class OR
 p_report#>>'{diagnostics,device_id}' IS DISTINCT FROM p_device::text OR p_report#>>'{diagnostics,root_cause}' IS DISTINCT FROM 'unknown' OR
 p_report#>>'{early_warnings,device_id}' IS DISTINCT FROM p_device::text THEN RAISE EXCEPTION 'invalid diagnostic report' USING ERRCODE='22023'; END IF;
 asof:=(p_report#>>'{diagnostics,as_of}')::timestamptz;
 signals:=p_report#>'{early_warnings,current_signals}';
 IF asof IS NULL OR asof>stamp OR asof<stamp-interval '30 seconds' OR
 (p_report#>>'{early_warnings,as_of}')::timestamptz IS DISTINCT FROM asof OR
 jsonb_typeof(signals) IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'invalid diagnostic timestamp or signals' USING ERRCODE='22023'; END IF;
 IF jsonb_array_length(signals)>4 OR (NOT enabled_now AND (p_report#>>'{diagnostics,status}' IS DISTINCT FROM 'device_disabled' OR jsonb_array_length(signals)<>0)) THEN RAISE EXCEPTION 'invalid disabled scope or signal count' USING ERRCODE='22023'; END IF;
 IF (SELECT count(DISTINCT value->>'rule') FROM jsonb_array_elements(signals))<>jsonb_array_length(signals) THEN RAISE EXCEPTION 'duplicate signal' USING ERRCODE='22023'; END IF;
 FOR s IN SELECT value FROM jsonb_array_elements(signals) LOOP
  IF s->>'rule' IS NULL OR s->>'rule' NOT IN ('EW-RESTART','EW-APP','EW-CPU','EW-RAM') OR s->>'source_class' IS DISTINCT FROM p_class THEN RAISE EXCEPTION 'invalid signal scope' USING ERRCODE='22023'; END IF;
  INSERT INTO nexvanta.warning_incident(tenant_id,device_id,source_class,rule,opened_at,opening_generation,last_qualifying_generation,opening_signal,last_signal)
  VALUES(p_tenant,p_device,p_class,s->>'rule',stamp,p_generation,p_generation,s,s) ON CONFLICT DO NOTHING;
  GET DIAGNOSTICS opened=ROW_COUNT;
  IF opened=1 THEN
   INSERT INTO nexvanta.warning_outbox(tenant_id,device_id,source_class,rule,created_at) VALUES(p_tenant,p_device,p_class,s->>'rule',stamp);
  ELSE
   UPDATE nexvanta.warning_incident i SET last_qualifying_generation=p_generation,last_signal=s WHERE (i.tenant_id,i.device_id,i.source_class,i.rule)=(p_tenant,p_device,p_class,s->>'rule');
  END IF;
 END LOOP;
 INSERT INTO nexvanta.diagnostic_report(tenant_id,device_id,source_class,generation,evaluated_at,report) VALUES(p_tenant,p_device,p_class,p_generation,asof,p_report)
 ON CONFLICT(tenant_id,device_id,source_class) DO UPDATE SET generation=EXCLUDED.generation,evaluated_at=EXCLUDED.evaluated_at,report=EXCLUDED.report;
 UPDATE nexvanta.diagnostic_work x SET completed_generation=p_generation,lease_token=NULL,lease_until=NULL,leased_generation=NULL,attempts=0 WHERE (x.tenant_id,x.device_id,x.source_class)=(p_tenant,p_device,p_class);
 RETURN true;
END $$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.claim_diagnostic() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.finish_diagnostic(uuid,uuid,text,bigint,uuid,jsonb) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.claim_diagnostic(),nexvanta.finish_diagnostic(uuid,uuid,text,bigint,uuid,jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.claim_diagnostic(),nexvanta.finish_diagnostic(uuid,uuid,text,bigint,uuid,jsonb) TO nexvanta_evaluator;
INSERT INTO nexvanta.schema_version(version) VALUES(9);
COMMIT;
