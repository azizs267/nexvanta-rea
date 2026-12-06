-- S8.4.3c: bounded security notices, separate typed queue; isolated lab only.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 16 THEN RAISE EXCEPTION 'expected schema 16'; END IF;
END $$;
CREATE TABLE nexvanta.security_outbox (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,cve text NOT NULL,
 event_id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,device_id,source_class,cve),
 FOREIGN KEY(tenant_id,device_id,source_class,cve) REFERENCES nexvanta.security_incident(tenant_id,device_id,source_class,cve)
);
ALTER TABLE nexvanta.security_outbox ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_security_outbox ON nexvanta.security_outbox TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT ON nexvanta.security_outbox TO nexvanta_executor;
CREATE FUNCTION nexvanta.queue_security_incident() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 INSERT INTO nexvanta.security_outbox(tenant_id,device_id,source_class,cve) VALUES(NEW.tenant_id,NEW.device_id,NEW.source_class,NEW.cve) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.queue_security_incident() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.queue_security_incident() TO nexvanta_executor;
CREATE TRIGGER queue_security_incident AFTER INSERT ON nexvanta.security_incident FOR EACH ROW EXECUTE FUNCTION nexvanta.queue_security_incident();
INSERT INTO nexvanta.security_outbox(tenant_id,device_id,source_class,cve) SELECT tenant_id,device_id,source_class,cve FROM nexvanta.security_incident;
CREATE TABLE nexvanta.security_delivery (
 delivery_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 opening_event_id uuid NOT NULL REFERENCES nexvanta.security_outbox(event_id),
 sequence int NOT NULL CHECK(sequence BETWEEN 0 AND 2),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 available_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','leased','delivered','exhausted','suppressed')),
 attempts int NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 3),
 lease_token uuid,lease_until timestamptz,finished_at timestamptz,
 UNIQUE(opening_event_id,sequence),
 CHECK((status='leased')=(lease_token IS NOT NULL AND lease_until IS NOT NULL)),
 CHECK((lease_token IS NULL)=(lease_until IS NULL)),
 CHECK((status IN ('delivered','exhausted','suppressed'))=(finished_at IS NOT NULL))
);
CREATE INDEX security_delivery_due ON nexvanta.security_delivery(available_at,delivery_id) WHERE status='pending';
CREATE INDEX security_delivery_expiry ON nexvanta.security_delivery(lease_until,delivery_id) WHERE status='leased';
CREATE TABLE nexvanta.security_delivery_attempt (
 delivery_id uuid NOT NULL REFERENCES nexvanta.security_delivery(delivery_id),
 attempt int NOT NULL CHECK(attempt BETWEEN 1 AND 3),
 started_at timestamptz NOT NULL,finished_at timestamptz,
 outcome text NOT NULL CHECK(outcome IN ('in_progress','accepted','retry','lease_expired')),
 PRIMARY KEY(delivery_id,attempt),
 CHECK((outcome='in_progress')=(finished_at IS NULL))
);
ALTER TABLE nexvanta.security_delivery ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.security_delivery_attempt ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_security_delivery ON nexvanta.security_delivery TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_security_delivery_attempt ON nexvanta.security_delivery_attempt TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT,UPDATE ON nexvanta.security_delivery,nexvanta.security_delivery_attempt TO nexvanta_executor;
CREATE FUNCTION nexvanta.queue_security_opening() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER
SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 INSERT INTO nexvanta.security_delivery(opening_event_id,sequence) VALUES(NEW.event_id,0) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.queue_security_opening() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.queue_security_opening() TO nexvanta_executor;
CREATE TRIGGER queue_security_opening AFTER INSERT ON nexvanta.security_outbox FOR EACH ROW EXECUTE FUNCTION nexvanta.queue_security_opening();
INSERT INTO nexvanta.security_delivery(opening_event_id,sequence) SELECT event_id,0 FROM nexvanta.security_outbox;

-- Reminder policy: only unacknowledged, enabled incidents with recent
-- qualifying evidence; previous delivery must have been acknowledged.
CREATE FUNCTION nexvanta.queue_security_reminders() RETURNS integer
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE n int;
BEGIN
 INSERT INTO nexvanta.security_delivery(opening_event_id,sequence)
 SELECT o.event_id,prev.sequence+1 FROM nexvanta.security_outbox o
 JOIN nexvanta.security_incident i USING(tenant_id,device_id,source_class,cve)
 JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 JOIN nexvanta.security_work w USING(tenant_id,device_id,source_class)
 JOIN nexvanta.security_report r USING(tenant_id,device_id,source_class)
 JOIN nexvanta.security_catalog_head h ON h.tenant_id=w.tenant_id AND h.source=CASE w.source_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'operator_curated' END
 JOIN nexvanta.security_delivery prev ON prev.opening_event_id=o.event_id AND prev.status='delivered' AND prev.sequence<2
 WHERE e.enabled AND i.stage='proposed' AND w.generation=w.completed_generation AND r.generation=w.generation AND r.catalog_revision=h.revision AND w.completed_revision=h.revision
 AND r.evaluated_at>statement_timestamp()-interval '60 seconds' AND r.evaluated_at<=statement_timestamp()
 AND (r.report->'priorities') @> jsonb_build_array(jsonb_build_object('cve_id',i.cve))
 AND prev.finished_at<=statement_timestamp()-CASE prev.sequence WHEN 0 THEN interval '15 minutes' ELSE interval '45 minutes' END
 AND NOT EXISTS(SELECT 1 FROM nexvanta.security_delivery d WHERE d.opening_event_id=o.event_id AND d.sequence=prev.sequence+1)
 ORDER BY prev.finished_at,o.event_id LIMIT 16
 ON CONFLICT DO NOTHING;
 GET DIAGNOSTICS n=ROW_COUNT;RETURN n;
END $$;

CREATE FUNCTION nexvanta.claim_security_delivery()
RETURNS TABLE(delivery_id uuid,lease_token uuid,attempt int,tenant_id uuid,device_id uuid,source_class text,cve text,sequence int)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE d nexvanta.security_delivery%ROWTYPE;stamp timestamptz:=clock_timestamp();
BEGIN
 -- Bounded recovery. Unknown network outcome is not a delivery acknowledgement.
 FOR d IN SELECT x.* FROM nexvanta.security_delivery x WHERE x.status='leased' AND x.lease_until<=stamp
 ORDER BY x.lease_until,x.delivery_id LIMIT 16 FOR UPDATE SKIP LOCKED LOOP
  UPDATE nexvanta.security_delivery_attempt a SET outcome='lease_expired',finished_at=stamp WHERE a.delivery_id=d.delivery_id AND a.attempt=d.attempts AND a.outcome='in_progress';
  UPDATE nexvanta.security_delivery x SET status=CASE WHEN d.attempts>=3 THEN 'exhausted' ELSE 'pending' END,
   lease_token=NULL,lease_until=NULL,available_at=stamp+interval '5 seconds',finished_at=CASE WHEN d.attempts>=3 THEN stamp END WHERE x.delivery_id=d.delivery_id;
 END LOOP;
 -- Suppress pending notices once acknowledged/assigned or disabled. In-flight
 -- delivery cannot be recalled; finish records the actual receiver outcome.
 FOR d IN SELECT x.* FROM nexvanta.security_delivery x JOIN nexvanta.security_outbox o ON o.event_id=x.opening_event_id
 JOIN nexvanta.security_incident i USING(tenant_id,device_id,source_class,cve) JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 WHERE x.status='pending' AND (NOT e.enabled OR i.stage<>'proposed')
 ORDER BY x.available_at,x.delivery_id LIMIT 16 FOR UPDATE OF x SKIP LOCKED LOOP
  UPDATE nexvanta.security_delivery x SET status='suppressed',finished_at=stamp WHERE x.delivery_id=d.delivery_id;
 END LOOP;
 SELECT x.* INTO d FROM nexvanta.security_delivery x JOIN nexvanta.security_outbox o ON o.event_id=x.opening_event_id
 JOIN nexvanta.security_incident i USING(tenant_id,device_id,source_class,cve) JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 JOIN nexvanta.security_work w USING(tenant_id,device_id,source_class)
 LEFT JOIN nexvanta.security_report r USING(tenant_id,device_id,source_class)
 JOIN nexvanta.security_catalog_head h ON h.tenant_id=w.tenant_id AND h.source=CASE w.source_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'operator_curated' END
 WHERE x.status='pending' AND x.attempts<3 AND x.available_at<=stamp AND e.enabled AND i.stage='proposed'
 AND (w.generation=w.completed_generation AND r.generation=w.generation AND r.catalog_revision=h.revision AND w.completed_revision=h.revision AND r.evaluated_at>stamp-interval '60 seconds'
 AND r.evaluated_at<=stamp AND (r.report->'priorities') @> jsonb_build_array(jsonb_build_object('cve_id',i.cve)))
 ORDER BY x.available_at,x.delivery_id LIMIT 1 FOR UPDATE OF x SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 UPDATE nexvanta.security_delivery x SET status='leased',attempts=x.attempts+1,lease_token=gen_random_uuid(),lease_until=stamp+interval '30 seconds'
 WHERE x.delivery_id=d.delivery_id RETURNING x.* INTO d;
 INSERT INTO nexvanta.security_delivery_attempt(delivery_id,attempt,started_at,outcome) VALUES(d.delivery_id,d.attempts,stamp,'in_progress');
 RETURN QUERY SELECT d.delivery_id,d.lease_token,d.attempts,o.tenant_id,o.device_id,o.source_class,o.cve,d.sequence FROM nexvanta.security_outbox o WHERE o.event_id=d.opening_event_id;
END $$;
CREATE FUNCTION nexvanta.finish_security_delivery(p_id uuid,p_token uuid,p_accepted boolean) RETURNS boolean
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE d nexvanta.security_delivery%ROWTYPE;stamp timestamptz;
BEGIN
 IF p_accepted IS NULL THEN RETURN false; END IF;
 SELECT x.* INTO d FROM nexvanta.security_delivery x WHERE x.delivery_id=p_id FOR UPDATE;
 stamp:=clock_timestamp();
 IF NOT FOUND OR d.status<>'leased' OR d.lease_token IS DISTINCT FROM p_token OR d.lease_until<=stamp THEN RETURN false; END IF;
 UPDATE nexvanta.security_delivery_attempt a SET outcome=CASE WHEN p_accepted THEN 'accepted' ELSE 'retry' END,finished_at=stamp
 WHERE a.delivery_id=d.delivery_id AND a.attempt=d.attempts AND a.outcome='in_progress';
 UPDATE nexvanta.security_delivery x SET status=CASE WHEN p_accepted THEN 'delivered' WHEN d.attempts>=3 THEN 'exhausted' ELSE 'pending' END,
 lease_token=NULL,lease_until=NULL,finished_at=CASE WHEN p_accepted OR d.attempts>=3 THEN stamp END,
 available_at=stamp+CASE d.attempts WHEN 1 THEN interval '5 seconds' ELSE interval '30 seconds' END WHERE x.delivery_id=d.delivery_id;
 RETURN true;
END $$;
-- Manager sees only own-tenant delivery metadata, no lease credentials.
CREATE FUNCTION nexvanta.review_security_deliveries(p_device uuid,p_after_class text,p_after_cve text,p_after_sequence int)
RETURNS TABLE(source_class text,cve text,sequence int,status text,attempts int,created_at timestamptz,finished_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT o.source_class,o.cve,d.sequence,d.status,d.attempts,d.created_at,d.finished_at
 FROM nexvanta.security_outbox o JOIN nexvanta.security_delivery d ON d.opening_event_id=o.event_id
 WHERE o.tenant_id=nexvanta.session_tenant() AND nexvanta.session_access()='manager' AND o.device_id=p_device
 AND ((p_after_class IS NULL AND p_after_cve IS NULL AND p_after_sequence IS NULL) OR (p_after_class IN ('native','synthetic') AND p_after_cve IS NOT NULL AND length(p_after_cve)<=32 AND p_after_sequence BETWEEN 0 AND 2 AND (o.source_class,o.cve,d.sequence)>(p_after_class,p_after_cve,p_after_sequence)))
 ORDER BY o.source_class,o.cve,d.sequence LIMIT 50
$$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.queue_security_reminders() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.claim_security_delivery() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.finish_security_delivery(uuid,uuid,boolean) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.review_security_deliveries(uuid,text,text,int) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.queue_security_reminders(),nexvanta.claim_security_delivery(),nexvanta.finish_security_delivery(uuid,uuid,boolean),nexvanta.review_security_deliveries(uuid,text,text,int) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.queue_security_reminders(),nexvanta.claim_security_delivery(),nexvanta.finish_security_delivery(uuid,uuid,boolean) TO nexvanta_notifier;
GRANT EXECUTE ON FUNCTION nexvanta.review_security_deliveries(uuid,text,text,int) TO nexvanta_manager;
INSERT INTO nexvanta.schema_version(version) VALUES(17);
COMMIT;
