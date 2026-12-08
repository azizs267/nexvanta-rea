-- Disposable single-database receiver model only; no external delivery.
BEGIN;
CREATE ROLE nx_platform_receiver_lab NOLOGIN;
CREATE TABLE nx_platform_tx_lab.receipt(
 operation_id uuid PRIMARY KEY REFERENCES nx_platform_tx_lab.operation(operation_id),
 payload bytea NOT NULL CHECK(octet_length(payload) BETWEEN 1 AND 8192),
 receipt_id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
 accepted_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON nx_platform_tx_lab.receipt FROM PUBLIC;
CREATE FUNCTION nx_platform_tx_lab.accept_notice(p_id uuid,p_payload bytea)
RETURNS TABLE(receipt_id uuid,accepted_at timestamptz,replayed boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE
 expected bytea;
 prior nx_platform_tx_lab.receipt%ROWTYPE;
BEGIN
 IF p_id IS NULL OR p_payload IS NULL OR octet_length(p_payload) NOT BETWEEN 1 AND 8192 THEN
  RAISE EXCEPTION 'invalid receiver envelope' USING ERRCODE='22023';
 END IF;
 -- Lock immutable operation identity to serialize concurrent identical receipts.
 SELECT o.notice INTO expected FROM nx_platform_tx_lab.operation o
 WHERE o.operation_id=p_id FOR UPDATE;
 IF NOT FOUND OR expected IS NULL OR expected<>p_payload THEN
  RAISE EXCEPTION 'receiver identity or payload mismatch' USING ERRCODE='22023';
 END IF;
 SELECT r.* INTO prior FROM nx_platform_tx_lab.receipt r WHERE r.operation_id=p_id;
 IF FOUND THEN
  IF prior.payload<>p_payload THEN RAISE EXCEPTION 'receipt conflict' USING ERRCODE='22023'; END IF;
  RETURN QUERY SELECT prior.receipt_id,prior.accepted_at,true;
  RETURN;
 END IF;
 INSERT INTO nx_platform_tx_lab.receipt(operation_id,payload) VALUES(p_id,p_payload)
 RETURNING * INTO prior;
 RETURN QUERY SELECT prior.receipt_id,prior.accepted_at,false;
END
$$;
REVOKE ALL ON FUNCTION nx_platform_tx_lab.accept_notice(uuid,bytea) FROM PUBLIC;
GRANT USAGE ON SCHEMA nx_platform_tx_lab TO nx_platform_receiver_lab;
GRANT EXECUTE ON FUNCTION nx_platform_tx_lab.accept_notice(uuid,bytea) TO nx_platform_receiver_lab;
-- Explicit recovery gate. A restored database must remain offline until
-- inspected; the gate then fences all claim/finish calls, not just old tokens.
CREATE TABLE nx_platform_tx_lab.recovery_gate(
 singleton boolean PRIMARY KEY CHECK(singleton),
 blocked boolean NOT NULL
);
INSERT INTO nx_platform_tx_lab.recovery_gate VALUES(true,false);
REVOKE ALL ON nx_platform_tx_lab.recovery_gate FROM PUBLIC;
-- Preserve prior implementations under private names, wrap entry points.
ALTER FUNCTION nx_platform_tx_lab.claim_notice() RENAME TO claim_notice_unchecked;
ALTER FUNCTION nx_platform_tx_lab.finish_notice(uuid,integer,uuid,boolean) RENAME TO finish_notice_unchecked;
REVOKE ALL ON FUNCTION nx_platform_tx_lab.claim_notice_unchecked(),nx_platform_tx_lab.finish_notice_unchecked(uuid,integer,uuid,boolean) FROM nx_platform_delivery_lab;
CREATE FUNCTION nx_platform_tx_lab.claim_notice()
RETURNS TABLE(operation_id uuid,notice bytea,attempt integer,token uuid,expires_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE stopped boolean;
BEGIN
 SELECT g.blocked INTO STRICT stopped FROM nx_platform_tx_lab.recovery_gate g WHERE g.singleton FOR SHARE;
 IF stopped THEN RETURN; END IF;
 RETURN QUERY SELECT * FROM nx_platform_tx_lab.claim_notice_unchecked();
END
$$;
CREATE FUNCTION nx_platform_tx_lab.finish_notice(p_id uuid,p_attempt integer,p_token uuid,p_accepted boolean)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE stopped boolean;
BEGIN
 SELECT g.blocked INTO STRICT stopped FROM nx_platform_tx_lab.recovery_gate g WHERE g.singleton FOR SHARE;
 IF stopped THEN RETURN false; END IF;
 RETURN nx_platform_tx_lab.finish_notice_unchecked(p_id,p_attempt,p_token,p_accepted);
END
$$;
REVOKE ALL ON FUNCTION nx_platform_tx_lab.claim_notice(),nx_platform_tx_lab.finish_notice(uuid,integer,uuid,boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nx_platform_tx_lab.claim_notice(),nx_platform_tx_lab.finish_notice(uuid,integer,uuid,boolean) TO nx_platform_delivery_lab;
COMMIT;
