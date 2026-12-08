-- Disposable database only; apply after platform_transaction_contract.sql.
BEGIN;
CREATE ROLE nx_platform_delivery_lab NOLOGIN;
CREATE TABLE nx_platform_tx_lab.delivery (
 operation_id uuid PRIMARY KEY REFERENCES nx_platform_tx_lab.operation(operation_id),
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','in_flight','accepted','dead')),
 attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 3),
 due_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 lease_until timestamptz,
 lease_token uuid,
 CHECK((state='in_flight')=(lease_until IS NOT NULL AND lease_token IS NOT NULL)),
 CHECK(state='in_flight' OR (lease_until IS NULL AND lease_token IS NULL)),
 CHECK(state<>'pending' OR attempts<3),
 CHECK(state<>'dead' OR attempts=3),
 CHECK(state NOT IN ('in_flight','accepted') OR attempts>0)
);
REVOKE ALL ON nx_platform_tx_lab.delivery FROM PUBLIC;
CREATE FUNCTION nx_platform_tx_lab.enqueue_delivery()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.notice IS NOT NULL THEN
  INSERT INTO nx_platform_tx_lab.delivery(operation_id) VALUES(NEW.operation_id);
 END IF;
 RETURN NEW;
END
$$;
CREATE TRIGGER operation_delivery AFTER INSERT ON nx_platform_tx_lab.operation
 FOR EACH ROW EXECUTE FUNCTION nx_platform_tx_lab.enqueue_delivery();
-- Backfill is only for preexisting lab operations; no acceptance inferred.
INSERT INTO nx_platform_tx_lab.delivery(operation_id)
 SELECT o.operation_id FROM nx_platform_tx_lab.operation o WHERE o.notice IS NOT NULL;

CREATE FUNCTION nx_platform_tx_lab.claim_notice()
RETURNS TABLE(operation_id uuid,notice bytea,attempt integer,token uuid,expires_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE
 picked uuid;
 t timestamptz;
BEGIN
 -- Recover at most 16 expired leases per poll, without waiting for another worker.
 WITH expired AS (
  SELECT d.operation_id FROM nx_platform_tx_lab.delivery d
  WHERE d.state='in_flight' AND d.lease_until<=clock_timestamp()
  ORDER BY d.lease_until,d.operation_id LIMIT 16 FOR UPDATE SKIP LOCKED
 )
 UPDATE nx_platform_tx_lab.delivery d
 SET state=CASE WHEN d.attempts=3 THEN 'dead' ELSE 'pending' END,
     due_at=clock_timestamp()+CASE WHEN d.attempts=1 THEN interval '5 seconds' ELSE interval '30 seconds' END,
     lease_until=NULL,lease_token=NULL
 FROM expired e WHERE d.operation_id=e.operation_id;
 SELECT d.operation_id INTO picked
 FROM nx_platform_tx_lab.delivery d JOIN nx_platform_tx_lab.operation o USING(operation_id)
 WHERE d.state='pending' AND d.due_at<=clock_timestamp()
 ORDER BY o.committed_revision LIMIT 1 FOR UPDATE OF d SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 t:=clock_timestamp();
 RETURN QUERY
 UPDATE nx_platform_tx_lab.delivery d
 SET state='in_flight',attempts=d.attempts+1,lease_token=gen_random_uuid(),lease_until=t+interval '30 seconds'
 FROM nx_platform_tx_lab.operation o
 WHERE d.operation_id=picked AND o.operation_id=picked
 RETURNING d.operation_id,o.notice,d.attempts,d.lease_token,d.lease_until;
END
$$;

CREATE FUNCTION nx_platform_tx_lab.finish_notice(p_id uuid,p_attempt integer,p_token uuid,p_accepted boolean)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE
 row_data nx_platform_tx_lab.delivery%ROWTYPE;
 t timestamptz;
BEGIN
 IF p_id IS NULL OR p_attempt IS NULL OR p_token IS NULL OR p_accepted IS NULL THEN RETURN false; END IF;
 SELECT d.* INTO row_data FROM nx_platform_tx_lab.delivery d WHERE d.operation_id=p_id FOR UPDATE;
 IF NOT FOUND THEN RETURN false; END IF;
 t:=clock_timestamp();
 IF row_data.state<>'in_flight' OR row_data.attempts<>p_attempt OR row_data.lease_token<>p_token OR t>=row_data.lease_until THEN RETURN false; END IF;
 UPDATE nx_platform_tx_lab.delivery d
 SET state=CASE WHEN p_accepted THEN 'accepted' WHEN d.attempts=3 THEN 'dead' ELSE 'pending' END,
     due_at=t+CASE WHEN d.attempts=1 THEN interval '5 seconds' ELSE interval '30 seconds' END,
     lease_until=NULL,lease_token=NULL
 WHERE d.operation_id=p_id;
 RETURN true;
END
$$;
CREATE FUNCTION nx_platform_tx_lab.delivery_status()
RETURNS TABLE(state text,total bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT d.state,count(*) FROM nx_platform_tx_lab.delivery d GROUP BY d.state
$$;
REVOKE ALL ON FUNCTION nx_platform_tx_lab.enqueue_delivery(),nx_platform_tx_lab.claim_notice(),nx_platform_tx_lab.finish_notice(uuid,integer,uuid,boolean),nx_platform_tx_lab.delivery_status() FROM PUBLIC;
GRANT USAGE ON SCHEMA nx_platform_tx_lab TO nx_platform_delivery_lab;
GRANT EXECUTE ON FUNCTION nx_platform_tx_lab.claim_notice(),nx_platform_tx_lab.finish_notice(uuid,integer,uuid,boolean),nx_platform_tx_lab.delivery_status() TO nx_platform_delivery_lab;
COMMIT;
