\set ON_ERROR_STOP on
-- Two distinct leases were created in independent connections by the runner.
-- Owner fixture edits time fields only; no real elapsed retry SLA is tested.
DO $$
DECLARE a record; b record;
BEGIN
 SELECT * INTO STRICT a FROM nx_platform_tx_lab.delivery WHERE operation_id='00000000-0000-0000-0000-000000000001';
 SELECT * INTO STRICT b FROM nx_platform_tx_lab.delivery WHERE operation_id<>a.operation_id;
 IF nx_platform_tx_lab.finish_notice(a.operation_id,1,gen_random_uuid(),true) THEN RAISE EXCEPTION 'wrong token'; END IF;
 IF NOT nx_platform_tx_lab.finish_notice(b.operation_id,1,b.lease_token,true) THEN RAISE EXCEPTION 'accept'; END IF;
 IF nx_platform_tx_lab.finish_notice(b.operation_id,1,b.lease_token,true) THEN RAISE EXCEPTION 'duplicate finish'; END IF;
 UPDATE nx_platform_tx_lab.delivery SET lease_until=clock_timestamp()-interval '1 second' WHERE operation_id=a.operation_id;
 IF nx_platform_tx_lab.finish_notice(a.operation_id,1,a.lease_token,true) THEN RAISE EXCEPTION 'expired finish'; END IF;
 IF EXISTS(SELECT 1 FROM nx_platform_tx_lab.claim_notice()) THEN RAISE EXCEPTION 'retry too early'; END IF;
 IF NOT EXISTS(SELECT 1 FROM nx_platform_tx_lab.delivery WHERE operation_id=a.operation_id AND state='pending' AND attempts=1) THEN RAISE EXCEPTION 'expiry recovery'; END IF;
 UPDATE nx_platform_tx_lab.delivery SET due_at=clock_timestamp()-interval '1 second' WHERE operation_id=a.operation_id;
 SELECT * INTO STRICT b FROM nx_platform_tx_lab.claim_notice();
 IF b.operation_id<>a.operation_id OR b.attempt<>2 OR b.token=a.lease_token OR b.notice<>'notice1'::bytea THEN RAISE EXCEPTION 'retry identity'; END IF;
 IF nx_platform_tx_lab.finish_notice(a.operation_id,1,a.lease_token,true) THEN RAISE EXCEPTION 'stale token'; END IF;
 IF NOT nx_platform_tx_lab.finish_notice(b.operation_id,2,b.token,false) THEN RAISE EXCEPTION 'retry failure'; END IF;
 IF EXISTS(SELECT 1 FROM nx_platform_tx_lab.claim_notice()) THEN RAISE EXCEPTION 'second retry too early'; END IF;
 UPDATE nx_platform_tx_lab.delivery SET due_at=clock_timestamp()-interval '1 second' WHERE operation_id=a.operation_id;
 SELECT * INTO STRICT b FROM nx_platform_tx_lab.claim_notice();
 IF b.attempt<>3 THEN RAISE EXCEPTION 'third attempt'; END IF;
 IF NOT nx_platform_tx_lab.finish_notice(b.operation_id,3,b.token,false) THEN RAISE EXCEPTION 'final failure'; END IF;
 IF EXISTS(SELECT 1 FROM nx_platform_tx_lab.claim_notice()) THEN RAISE EXCEPTION 'dead replay'; END IF;
 IF NOT EXISTS(SELECT 1 FROM nx_platform_tx_lab.delivery WHERE operation_id=a.operation_id AND state='dead' AND attempts=3) THEN RAISE EXCEPTION 'dead retention'; END IF;
END
$$;
SET ROLE nx_platform_delivery_lab;
DO $$
BEGIN
 IF (SELECT total FROM nx_platform_tx_lab.delivery_status() WHERE state='dead')<>1 THEN RAISE EXCEPTION 'status'; END IF;
 BEGIN
  PERFORM count(*) FROM nx_platform_tx_lab.operation;
  RAISE EXCEPTION 'raw operation exposed';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
 BEGIN
  PERFORM nx_platform_tx_lab.commit_state(gen_random_uuid(),3,'bad'::bytea,NULL);
  RAISE EXCEPTION 'worker can change platform state';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END
$$;
RESET ROLE;
SET ROLE nx_platform_tx_lab;
DO $$
BEGIN
 BEGIN
  PERFORM nx_platform_tx_lab.claim_notice();
  RAISE EXCEPTION 'writer can claim';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END
$$;
RESET ROLE;
