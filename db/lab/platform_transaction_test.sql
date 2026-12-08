\set ON_ERROR_STOP on
SET ROLE nx_platform_tx_lab;
DO $$
DECLARE r record;
BEGIN
 SELECT * INTO r FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000001',0,'state1'::bytea,'notice1'::bytea);
 IF r.revision<>1 OR r.replayed THEN RAISE EXCEPTION 'opening commit'; END IF;
 SELECT * INTO r FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000002',1,'state2'::bytea,NULL);
 IF r.revision<>2 OR r.replayed THEN RAISE EXCEPTION 'second commit'; END IF;
 SELECT * INTO r FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000001',0,'state1'::bytea,'notice1'::bytea);
 IF r.revision<>1 OR NOT r.replayed THEN RAISE EXCEPTION 'old replay'; END IF;
 BEGIN
  PERFORM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000001',0,'state1'::bytea,NULL);
  RAISE EXCEPTION 'conflicting replay accepted';
 EXCEPTION WHEN invalid_parameter_value THEN NULL;
 END;
 BEGIN
  PERFORM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000003',1,'stale'::bytea,NULL);
  RAISE EXCEPTION 'stale update accepted';
 EXCEPTION WHEN serialization_failure THEN NULL;
 END;
 BEGIN
  PERFORM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000003',2,convert_to(repeat('x',131073),'UTF8'),NULL);
  RAISE EXCEPTION 'oversize accepted';
 EXCEPTION WHEN invalid_parameter_value THEN NULL;
 END;
 BEGIN
  PERFORM count(*) FROM nx_platform_tx_lab.operation;
  RAISE EXCEPTION 'raw ledger exposed';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END
$$;
BEGIN;
SELECT * FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000004',2,'rollback'::bytea,'rollback'::bytea);
ROLLBACK;
DO $$
DECLARE r record;
BEGIN
 SELECT * INTO r FROM nx_platform_tx_lab.read_state();
 IF r.revision<>2 OR r.snapshot<>'state2'::bytea THEN RAISE EXCEPTION 'rollback failed'; END IF;
END
$$;
RESET ROLE;
DO $$
BEGIN
 IF (SELECT count(*) FROM nx_platform_tx_lab.operation)<>2 OR
    (SELECT count(*) FROM nx_platform_tx_lab.operation WHERE notice IS NOT NULL)<>1 THEN
  RAISE EXCEPTION 'outbox atomicity failed';
 END IF;
END
$$;
