-- S8.4.2c: bounded security work and latched potential-match incidents.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 13 THEN RAISE EXCEPTION 'expected schema 13'; END IF;
END $$;
CREATE TABLE nexvanta.security_catalog_head (
 tenant_id uuid NOT NULL,source text NOT NULL,revision int NOT NULL,
 PRIMARY KEY(tenant_id,source),
 FOREIGN KEY(tenant_id,source,revision) REFERENCES nexvanta.advisory_bundle_revision(tenant_id,source,revision)
);
CREATE TABLE nexvanta.security_work (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL CHECK(source_class IN ('native','synthetic')),
 generation bigint NOT NULL DEFAULT 1 CHECK(generation>0),
 completed_generation bigint NOT NULL DEFAULT 0 CHECK(completed_generation BETWEEN 0 AND generation),
 completed_revision int NOT NULL DEFAULT 0 CHECK(completed_revision BETWEEN 0 AND 32),
 attempt_revision int NOT NULL DEFAULT 0 CHECK(attempt_revision BETWEEN 0 AND 32),
 attempts int NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 3),
 changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 lease_token uuid,lease_until timestamptz,lease_generation bigint,lease_revision int,
 PRIMARY KEY(tenant_id,device_id,source_class),
 FOREIGN KEY(tenant_id,device_id) REFERENCES nexvanta.endpoint(tenant_id,device_id),
 CHECK((lease_token IS NULL AND lease_until IS NULL AND lease_generation IS NULL AND lease_revision IS NULL)
 OR (lease_token IS NOT NULL AND lease_until IS NOT NULL AND lease_generation BETWEEN 1 AND generation AND lease_revision BETWEEN 1 AND 32))
);
CREATE TABLE nexvanta.security_report (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,
 generation bigint NOT NULL,catalog_revision int NOT NULL,inventory_receipt uuid,evaluated_at timestamptz NOT NULL,
 report jsonb NOT NULL CHECK(octet_length(report::text)<=131072),
 PRIMARY KEY(tenant_id,device_id,source_class),
 FOREIGN KEY(tenant_id,device_id,source_class) REFERENCES nexvanta.security_work(tenant_id,device_id,source_class),
 FOREIGN KEY(tenant_id,inventory_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id)
);
CREATE TABLE nexvanta.security_incident (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,
 cve text NOT NULL CHECK(cve ~ '^CVE-[0-9]{4}-[0-9]{4,}$' AND length(cve)<=32),
 opened_at timestamptz NOT NULL,opening_revision int NOT NULL,opening_receipt uuid NOT NULL,
 last_qualifying_at timestamptz NOT NULL,last_revision int NOT NULL,last_receipt uuid NOT NULL,
 review_queue text NOT NULL CHECK(review_queue IN ('urgent_review','elevated_review','evidence_review','standard_review')),
 PRIMARY KEY(tenant_id,device_id,source_class,cve),
 FOREIGN KEY(tenant_id,device_id,source_class) REFERENCES nexvanta.security_work(tenant_id,device_id,source_class),
 FOREIGN KEY(tenant_id,opening_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id),
 FOREIGN KEY(tenant_id,last_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id)
);
ALTER TABLE nexvanta.security_catalog_head ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.security_work ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.security_report ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.security_incident ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_security_head ON nexvanta.security_catalog_head TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_security_work ON nexvanta.security_work TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_security_report ON nexvanta.security_report TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_security_incident ON nexvanta.security_incident TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT,UPDATE ON nexvanta.security_catalog_head,nexvanta.security_work,nexvanta.security_report,nexvanta.security_incident TO nexvanta_executor;
CREATE INDEX security_work_order ON nexvanta.security_work(changed_at,tenant_id,device_id,source_class);
CREATE FUNCTION nexvanta.advance_security_catalog() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 INSERT INTO nexvanta.security_catalog_head AS h(tenant_id,source,revision) VALUES(NEW.tenant_id,NEW.source,NEW.revision)
 ON CONFLICT(tenant_id,source) DO UPDATE SET revision=EXCLUDED.revision WHERE h.revision<EXCLUDED.revision;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.advance_security_catalog() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.advance_security_catalog() TO nexvanta_executor;
CREATE TRIGGER advance_security_catalog AFTER INSERT ON nexvanta.advisory_bundle_revision FOR EACH ROW EXECUTE FUNCTION nexvanta.advance_security_catalog();
INSERT INTO nexvanta.security_catalog_head SELECT tenant_id,source,max(revision) FROM nexvanta.advisory_bundle_revision GROUP BY tenant_id,source;
CREATE FUNCTION nexvanta.dirty_security_work() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 INSERT INTO nexvanta.security_work AS w(tenant_id,device_id,source_class)
 VALUES(NEW.tenant_id,NEW.device_id,CASE NEW.source WHEN 'synthetic_fixture' THEN 'synthetic' ELSE 'native' END)
 ON CONFLICT(tenant_id,device_id,source_class) DO UPDATE SET generation=w.generation+1,attempts=0,changed_at=clock_timestamp();
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.dirty_security_work() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.dirty_security_work() TO nexvanta_executor;
CREATE TRIGGER dirty_security_work AFTER INSERT OR UPDATE ON nexvanta.telemetry_projection FOR EACH ROW WHEN(NEW.stream='software') EXECUTE FUNCTION nexvanta.dirty_security_work();
CREATE FUNCTION nexvanta.dirty_security_endpoint() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 UPDATE nexvanta.security_work SET generation=generation+1,attempts=0,changed_at=clock_timestamp() WHERE tenant_id=NEW.tenant_id AND device_id=NEW.device_id;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.dirty_security_endpoint() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.dirty_security_endpoint() TO nexvanta_executor;
CREATE TRIGGER dirty_security_endpoint AFTER UPDATE OF enabled ON nexvanta.endpoint FOR EACH ROW WHEN(OLD.enabled IS DISTINCT FROM NEW.enabled) EXECUTE FUNCTION nexvanta.dirty_security_endpoint();
INSERT INTO nexvanta.security_work(tenant_id,device_id,source_class)
 SELECT tenant_id,device_id,CASE source WHEN 'synthetic_fixture' THEN 'synthetic' ELSE 'native' END FROM nexvanta.telemetry_projection WHERE stream='software';

CREATE FUNCTION nexvanta.claim_security_review()
RETURNS TABLE(tenant_id uuid,device_id uuid,source_class text,generation bigint,catalog_revision int,lease_token uuid)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE w nexvanta.security_work%ROWTYPE;rev int;stamp timestamptz:=clock_timestamp();
BEGIN
 SELECT x.* INTO w FROM nexvanta.security_work x JOIN nexvanta.security_catalog_head h ON h.tenant_id=x.tenant_id AND h.source=CASE x.source_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'operator_curated' END
 WHERE (x.generation>x.completed_generation OR h.revision<>x.completed_revision)
 AND (x.attempt_revision<>h.revision OR x.attempts<3) AND (x.lease_until IS NULL OR x.lease_until<=stamp)
 ORDER BY x.changed_at,x.tenant_id,x.device_id,x.source_class LIMIT 1 FOR UPDATE OF x SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 SELECT h.revision INTO STRICT rev FROM nexvanta.security_catalog_head h WHERE h.tenant_id=w.tenant_id AND h.source=CASE w.source_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'operator_curated' END;
 RETURN QUERY UPDATE nexvanta.security_work x SET attempts=CASE WHEN x.attempt_revision=rev THEN x.attempts+1 ELSE 1 END,attempt_revision=rev,
 lease_token=gen_random_uuid(),lease_until=stamp+interval '30 seconds',lease_generation=x.generation,lease_revision=rev
 WHERE (x.tenant_id,x.device_id,x.source_class)=(w.tenant_id,w.device_id,w.source_class)
 RETURNING x.tenant_id,x.device_id,x.source_class,x.generation,rev,x.lease_token;
END $$;

CREATE FUNCTION nexvanta.finish_security_review(p_tenant uuid,p_device uuid,p_class text,p_generation bigint,p_revision int,p_token uuid,p_report jsonb)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE w nexvanta.security_work%ROWTYPE;rev int;enabled_now boolean;receipt uuid;stamp timestamptz;asof timestamptz;src text;items jsonb;s jsonb;
BEGIN
 src:=CASE p_class WHEN 'synthetic' THEN 'synthetic_fixture' WHEN 'native' THEN 'operator_curated' END;
 -- Publication advances this head in its own transaction; hold it until finish.
 SELECT h.revision INTO rev FROM nexvanta.security_catalog_head h WHERE h.tenant_id=p_tenant AND h.source=src FOR SHARE;
 IF NOT FOUND THEN RETURN false; END IF;
 SELECT e.enabled INTO enabled_now FROM nexvanta.endpoint e WHERE e.tenant_id=p_tenant AND e.device_id=p_device FOR SHARE;
 IF NOT FOUND THEN RETURN false; END IF;
 SELECT x.* INTO w FROM nexvanta.security_work x WHERE (x.tenant_id,x.device_id,x.source_class)=(p_tenant,p_device,p_class) FOR UPDATE;
 IF NOT FOUND THEN RETURN false; END IF;
 stamp:=clock_timestamp();
 IF w.lease_token IS NULL OR w.lease_token IS DISTINCT FROM p_token OR w.lease_generation IS DISTINCT FROM p_generation OR w.lease_revision IS DISTINCT FROM p_revision OR w.lease_until<=stamp THEN RETURN false; END IF;
 IF w.generation<>p_generation OR rev<>p_revision THEN
  UPDATE nexvanta.security_work x SET lease_token=NULL,lease_until=NULL,lease_generation=NULL,lease_revision=NULL WHERE (x.tenant_id,x.device_id,x.source_class)=(p_tenant,p_device,p_class);
  RETURN false;
 END IF;
 IF enabled_now THEN
  SELECT p.receipt_id INTO receipt FROM nexvanta.telemetry_projection p WHERE p.tenant_id=p_tenant AND p.device_id=p_device AND p.stream='software'
  AND p.source=CASE p_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'windows_machine_software_snapshot' END;
 END IF;
 IF p_report IS NULL OR jsonb_typeof(p_report)<>'object' OR octet_length(p_report::text)>131072 OR
 p_report->>'tenant_id' IS DISTINCT FROM p_tenant::text OR p_report->>'device_id' IS DISTINCT FROM p_device::text OR p_report->>'source_class' IS DISTINCT FROM p_class OR
 (p_report->>'catalog_revision')::int IS DISTINCT FROM p_revision OR (p_report->>'inventory_receipt')::uuid IS DISTINCT FROM receipt OR
 p_report->>'bundle_sha256' IS DISTINCT FROM (SELECT encode(b.bundle_sha256,'hex') FROM nexvanta.advisory_bundle_revision b WHERE b.tenant_id=p_tenant AND b.source=src AND b.revision=p_revision)
 THEN RAISE EXCEPTION 'invalid security report envelope' USING ERRCODE='22023'; END IF;
 asof:=(p_report->>'as_of')::timestamptz;items:=p_report->'priorities';
 IF asof IS NULL OR asof>stamp OR asof<stamp-interval '30 seconds' OR jsonb_typeof(items) IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'invalid security report time' USING ERRCODE='22023'; END IF;
 IF jsonb_array_length(items)>50 OR (jsonb_array_length(items)>0 AND (receipt IS NULL OR p_report->>'status' IS DISTINCT FROM 'potential_matches_observed'))
 OR (NOT enabled_now AND (p_report->>'status' IS DISTINCT FROM 'device_disabled' OR jsonb_array_length(items)<>0)) THEN RAISE EXCEPTION 'invalid security priorities' USING ERRCODE='22023'; END IF;
 IF (SELECT count(DISTINCT value->>'cve_id') FROM jsonb_array_elements(items))<>jsonb_array_length(items) THEN RAISE EXCEPTION 'duplicate security priorities' USING ERRCODE='22023'; END IF;
 FOR s IN SELECT value FROM jsonb_array_elements(items) LOOP
  INSERT INTO nexvanta.security_incident(tenant_id,device_id,source_class,cve,opened_at,opening_revision,opening_receipt,last_qualifying_at,last_revision,last_receipt,review_queue)
  VALUES(p_tenant,p_device,p_class,s->>'cve_id',stamp,p_revision,receipt,stamp,p_revision,receipt,s->>'review_queue')
  ON CONFLICT(tenant_id,device_id,source_class,cve) DO UPDATE SET last_qualifying_at=EXCLUDED.last_qualifying_at,last_revision=EXCLUDED.last_revision,last_receipt=EXCLUDED.last_receipt,review_queue=EXCLUDED.review_queue;
 END LOOP;
 IF (SELECT count(*) FROM nexvanta.security_incident i WHERE (i.tenant_id,i.device_id,i.source_class)=(p_tenant,p_device,p_class))>128 THEN RAISE EXCEPTION 'security incident retention cap' USING ERRCODE='22023'; END IF;
 INSERT INTO nexvanta.security_report(tenant_id,device_id,source_class,generation,catalog_revision,inventory_receipt,evaluated_at,report)
 VALUES(p_tenant,p_device,p_class,p_generation,p_revision,receipt,asof,p_report)
 ON CONFLICT(tenant_id,device_id,source_class) DO UPDATE SET generation=EXCLUDED.generation,catalog_revision=EXCLUDED.catalog_revision,inventory_receipt=EXCLUDED.inventory_receipt,evaluated_at=EXCLUDED.evaluated_at,report=EXCLUDED.report;
 UPDATE nexvanta.security_work x SET completed_generation=p_generation,completed_revision=p_revision,attempts=0,lease_token=NULL,lease_until=NULL,lease_generation=NULL,lease_revision=NULL WHERE (x.tenant_id,x.device_id,x.source_class)=(p_tenant,p_device,p_class);
 RETURN true;
END $$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.claim_security_review() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.finish_security_review(uuid,uuid,text,bigint,int,uuid,jsonb) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.claim_security_review(),nexvanta.finish_security_review(uuid,uuid,text,bigint,int,uuid,jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.claim_security_review(),nexvanta.finish_security_review(uuid,uuid,text,bigint,int,uuid,jsonb) TO nexvanta_evaluator;
INSERT INTO nexvanta.schema_version(version) VALUES(14);
COMMIT;
