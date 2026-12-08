\set ON_ERROR_STOP on
-- New notice used to simulate receiver commit followed by lost confirmation.
SET ROLE nx_platform_tx_lab;
SELECT * FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000007',3,'receiver-test'::bytea,'stable-payload'::bytea);
RESET ROLE;
SET ROLE nx_platform_delivery_lab;
SELECT * FROM nx_platform_tx_lab.claim_notice();
RESET ROLE;
SET ROLE nx_platform_receiver_lab;
DO $$
DECLARE a record; b record;
BEGIN
 SELECT * INTO a FROM nx_platform_tx_lab.accept_notice('00000000-0000-0000-0000-000000000007','stable-payload'::bytea);
 IF a.replayed THEN RAISE EXCEPTION 'first receipt'; END IF;
 SELECT * INTO b FROM nx_platform_tx_lab.accept_notice('00000000-0000-0000-0000-000000000007','stable-payload'::bytea);
 IF NOT b.replayed OR a.receipt_id<>b.receipt_id OR a.accepted_at<>b.accepted_at THEN RAISE EXCEPTION 'receipt replay'; END IF;
 BEGIN
  PERFORM nx_platform_tx_lab.accept_notice('00000000-0000-0000-0000-000000000007','conflict'::bytea);
  RAISE EXCEPTION 'conflicting receipt';
 EXCEPTION WHEN invalid_parameter_value THEN NULL;
 END;
 BEGIN
  PERFORM nx_platform_tx_lab.accept_notice('00000000-0000-0000-0000-000000000099','unknown'::bytea);
  RAISE EXCEPTION 'unknown receipt';
 EXCEPTION WHEN invalid_parameter_value THEN NULL;
 END;
 BEGIN
  PERFORM count(*) FROM nx_platform_tx_lab.receipt;
  RAISE EXCEPTION 'raw receipt access';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END
$$;
RESET ROLE;
-- Simulate lost sender acknowledgment and retry using fixture time edits.
DO $$
DECLARE x record; y record;
BEGIN
 SELECT * INTO STRICT x FROM nx_platform_tx_lab.delivery WHERE operation_id='00000000-0000-0000-0000-000000000007';
 UPDATE nx_platform_tx_lab.delivery SET lease_until=clock_timestamp()-interval '1 second' WHERE operation_id=x.operation_id;
 PERFORM nx_platform_tx_lab.claim_notice();
 UPDATE nx_platform_tx_lab.delivery SET due_at=clock_timestamp()-interval '1 second' WHERE operation_id=x.operation_id;
 SELECT * INTO STRICT y FROM nx_platform_tx_lab.claim_notice();
 IF y.operation_id<>x.operation_id OR y.attempt<>2 OR y.token=x.lease_token THEN RAISE EXCEPTION 'retry lease'; END IF;
 IF NOT (SELECT replayed FROM nx_platform_tx_lab.accept_notice(y.operation_id,y.notice)) THEN RAISE EXCEPTION 'retry receipt'; END IF;
 IF nx_platform_tx_lab.finish_notice(x.operation_id,1,x.lease_token,true) THEN RAISE EXCEPTION 'old lease'; END IF;
 IF NOT nx_platform_tx_lab.finish_notice(y.operation_id,2,y.token,true) THEN RAISE EXCEPTION 'finish'; END IF;
END
$$;
-- Keep a live lease in backup to verify restore gate prevents stale finish.
SELECT * FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000008',4,'restore-test'::bytea,'uncertain-payload'::bytea);
SELECT * FROM nx_platform_tx_lab.claim_notice();
SET ROLE nx_platform_delivery_lab;
DO $$
BEGIN
 BEGIN
  PERFORM nx_platform_tx_lab.claim_notice_unchecked();
  RAISE EXCEPTION 'gate bypass';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
 BEGIN
  PERFORM nx_platform_tx_lab.accept_notice('00000000-0000-0000-0000-000000000007','stable-payload'::bytea);
  RAISE EXCEPTION 'worker receiver access';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END
$$;
RESET ROLE;
