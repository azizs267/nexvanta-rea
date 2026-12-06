-- S8.3.4a: durable lab notification delivery, no external destinations.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 10 THEN RAISE EXCEPTION 'expected schema 10'; END IF;
END $$;
CREATE ROLE nexvanta_notifier NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
GRANT USAGE ON SCHEMA nexvanta TO nexvanta_notifier;
GRANT SELECT ON nexvanta.schema_version TO nexvanta_notifier;
CREATE TABLE nexvanta.warning_delivery (
 delivery_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 opening_event_id uuid NOT NULL REFERENCES nexvanta.warning_outbox(event_id),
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
CREATE INDEX warning_delivery_due ON nexvanta.warning_delivery(available_at,delivery_id) WHERE status='pending';
CREATE INDEX warning_delivery_expiry ON nexvanta.warning_delivery(lease_until,delivery_id) WHERE status='leased';
CREATE TABLE nexvanta.warning_delivery_attempt (
 delivery_id uuid NOT NULL REFERENCES nexvanta.warning_delivery(delivery_id),
 attempt int NOT NULL CHECK(attempt BETWEEN 1 AND 3),
 started_at timestamptz NOT NULL,finished_at timestamptz,
 outcome text NOT NULL CHECK(outcome IN ('in_progress','accepted','retry','lease_expired')),
 PRIMARY KEY(delivery_id,attempt),
 CHECK((outcome='in_progress')=(finished_at IS NULL))
);
ALTER TABLE nexvanta.warning_delivery ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.warning_delivery_attempt ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_delivery ON nexvanta.warning_delivery TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_delivery_attempt ON nexvanta.warning_delivery_attempt TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT,UPDATE ON nexvanta.warning_delivery,nexvanta.warning_delivery_attempt TO nexvanta_executor;
CREATE FUNCTION nexvanta.queue_warning_opening() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER
SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 INSERT INTO nexvanta.warning_delivery(opening_event_id,sequence) VALUES(NEW.event_id,0) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.queue_warning_opening() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.queue_warning_opening() TO nexvanta_executor;
CREATE TRIGGER queue_warning_opening AFTER INSERT ON nexvanta.warning_outbox FOR EACH ROW EXECUTE FUNCTION nexvanta.queue_warning_opening();
INSERT INTO nexvanta.warning_delivery(opening_event_id,sequence) SELECT event_id,0 FROM nexvanta.warning_outbox;

-- Reminder policy: only unacknowledged, enabled incidents with recent
-- qualifying evidence; previous delivery must have been acknowledged.
CREATE FUNCTION nexvanta.queue_warning_reminders() RETURNS integer
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE n int;
BEGIN
 INSERT INTO nexvanta.warning_delivery(opening_event_id,sequence)
 SELECT o.event_id,prev.sequence+1 FROM nexvanta.warning_outbox o
 JOIN nexvanta.warning_incident i USING(tenant_id,device_id,source_class,rule)
 JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 JOIN nexvanta.diagnostic_work w USING(tenant_id,device_id,source_class)
 JOIN nexvanta.diagnostic_report r USING(tenant_id,device_id,source_class)
 JOIN nexvanta.warning_delivery prev ON prev.opening_event_id=o.event_id AND prev.status='delivered' AND prev.sequence<2
 WHERE e.enabled AND i.stage='proposed' AND w.generation=w.completed_generation AND r.generation=w.generation
 AND r.evaluated_at>statement_timestamp()-interval '60 seconds' AND r.evaluated_at<=statement_timestamp()
 AND (r.report#>'{early_warnings,current_signals}') @> jsonb_build_array(jsonb_build_object('rule',i.rule))
 AND prev.finished_at<=statement_timestamp()-CASE prev.sequence WHEN 0 THEN interval '15 minutes' ELSE interval '45 minutes' END
 AND NOT EXISTS(SELECT 1 FROM nexvanta.warning_delivery d WHERE d.opening_event_id=o.event_id AND d.sequence=prev.sequence+1)
 ORDER BY prev.finished_at,o.event_id LIMIT 16
 ON CONFLICT DO NOTHING;
 GET DIAGNOSTICS n=ROW_COUNT;RETURN n;
END $$;

CREATE FUNCTION nexvanta.claim_warning_delivery()
RETURNS TABLE(delivery_id uuid,lease_token uuid,attempt int,tenant_id uuid,device_id uuid,source_class text,rule text,sequence int)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE d nexvanta.warning_delivery%ROWTYPE;stamp timestamptz:=clock_timestamp();
BEGIN
 -- Bounded recovery. Unknown network outcome is not a delivery acknowledgement.
 FOR d IN SELECT x.* FROM nexvanta.warning_delivery x WHERE x.status='leased' AND x.lease_until<=stamp
 ORDER BY x.lease_until,x.delivery_id LIMIT 16 FOR UPDATE SKIP LOCKED LOOP
  UPDATE nexvanta.warning_delivery_attempt a SET outcome='lease_expired',finished_at=stamp WHERE a.delivery_id=d.delivery_id AND a.attempt=d.attempts AND a.outcome='in_progress';
  UPDATE nexvanta.warning_delivery x SET status=CASE WHEN d.attempts>=3 THEN 'exhausted' ELSE 'pending' END,
   lease_token=NULL,lease_until=NULL,available_at=stamp+interval '5 seconds',finished_at=CASE WHEN d.attempts>=3 THEN stamp END WHERE x.delivery_id=d.delivery_id;
 END LOOP;
 -- Suppress pending notices once acknowledged/assigned or disabled. In-flight
 -- delivery cannot be recalled; finish records the actual receiver outcome.
 FOR d IN SELECT x.* FROM nexvanta.warning_delivery x JOIN nexvanta.warning_outbox o ON o.event_id=x.opening_event_id
 JOIN nexvanta.warning_incident i USING(tenant_id,device_id,source_class,rule) JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 WHERE x.status='pending' AND (NOT e.enabled OR i.stage<>'proposed')
 ORDER BY x.available_at,x.delivery_id LIMIT 16 FOR UPDATE OF x SKIP LOCKED LOOP
  UPDATE nexvanta.warning_delivery x SET status='suppressed',finished_at=stamp WHERE x.delivery_id=d.delivery_id;
 END LOOP;
 SELECT x.* INTO d FROM nexvanta.warning_delivery x JOIN nexvanta.warning_outbox o ON o.event_id=x.opening_event_id
 JOIN nexvanta.warning_incident i USING(tenant_id,device_id,source_class,rule) JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 JOIN nexvanta.diagnostic_work w USING(tenant_id,device_id,source_class)
 LEFT JOIN nexvanta.diagnostic_report r USING(tenant_id,device_id,source_class)
 WHERE x.status='pending' AND x.attempts<3 AND x.available_at<=stamp AND e.enabled AND i.stage='proposed'
 AND (x.sequence=0 OR (w.generation=w.completed_generation AND r.generation=w.generation AND r.evaluated_at>stamp-interval '60 seconds'
 AND r.evaluated_at<=stamp AND (r.report#>'{early_warnings,current_signals}') @> jsonb_build_array(jsonb_build_object('rule',i.rule))))
 ORDER BY x.available_at,x.delivery_id LIMIT 1 FOR UPDATE OF x SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 UPDATE nexvanta.warning_delivery x SET status='leased',attempts=x.attempts+1,lease_token=gen_random_uuid(),lease_until=stamp+interval '30 seconds'
 WHERE x.delivery_id=d.delivery_id RETURNING x.* INTO d;
 INSERT INTO nexvanta.warning_delivery_attempt(delivery_id,attempt,started_at,outcome) VALUES(d.delivery_id,d.attempts,stamp,'in_progress');
 RETURN QUERY SELECT d.delivery_id,d.lease_token,d.attempts,o.tenant_id,o.device_id,o.source_class,o.rule,d.sequence FROM nexvanta.warning_outbox o WHERE o.event_id=d.opening_event_id;
END $$;
CREATE FUNCTION nexvanta.finish_warning_delivery(p_id uuid,p_token uuid,p_accepted boolean) RETURNS boolean
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE d nexvanta.warning_delivery%ROWTYPE;stamp timestamptz;
BEGIN
 IF p_accepted IS NULL THEN RETURN false; END IF;
 SELECT x.* INTO d FROM nexvanta.warning_delivery x WHERE x.delivery_id=p_id FOR UPDATE;
 stamp:=clock_timestamp();
 IF NOT FOUND OR d.status<>'leased' OR d.lease_token IS DISTINCT FROM p_token OR d.lease_until<=stamp THEN RETURN false; END IF;
 UPDATE nexvanta.warning_delivery_attempt a SET outcome=CASE WHEN p_accepted THEN 'accepted' ELSE 'retry' END,finished_at=stamp
 WHERE a.delivery_id=d.delivery_id AND a.attempt=d.attempts AND a.outcome='in_progress';
 UPDATE nexvanta.warning_delivery x SET status=CASE WHEN p_accepted THEN 'delivered' WHEN d.attempts>=3 THEN 'exhausted' ELSE 'pending' END,
 lease_token=NULL,lease_until=NULL,finished_at=CASE WHEN p_accepted OR d.attempts>=3 THEN stamp END,
 available_at=stamp+CASE d.attempts WHEN 1 THEN interval '5 seconds' ELSE interval '30 seconds' END WHERE x.delivery_id=d.delivery_id;
 RETURN true;
END $$;
-- Manager sees only own-tenant delivery metadata, no lease credentials.
CREATE FUNCTION nexvanta.review_warning_deliveries(p_device uuid)
RETURNS TABLE(source_class text,rule text,sequence int,status text,attempts int,created_at timestamptz,finished_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT o.source_class,o.rule,d.sequence,d.status,d.attempts,d.created_at,d.finished_at
 FROM nexvanta.warning_outbox o JOIN nexvanta.warning_delivery d ON d.opening_event_id=o.event_id
 WHERE o.tenant_id=nexvanta.session_tenant() AND nexvanta.session_access()='manager' AND o.device_id=p_device
 ORDER BY o.source_class,o.rule,d.sequence LIMIT 24
$$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.queue_warning_reminders() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.claim_warning_delivery() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.finish_warning_delivery(uuid,uuid,boolean) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.review_warning_deliveries(uuid) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.queue_warning_reminders(),nexvanta.claim_warning_delivery(),nexvanta.finish_warning_delivery(uuid,uuid,boolean),nexvanta.review_warning_deliveries(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.queue_warning_reminders(),nexvanta.claim_warning_delivery(),nexvanta.finish_warning_delivery(uuid,uuid,boolean) TO nexvanta_notifier;
GRANT EXECUTE ON FUNCTION nexvanta.review_warning_deliveries(uuid) TO nexvanta_manager;
INSERT INTO nexvanta.schema_version(version) VALUES(11);
COMMIT;
