-- Disposable lab contract only. Never apply to the product database.
BEGIN;
CREATE ROLE nx_platform_tx_lab NOLOGIN;
CREATE SCHEMA nx_platform_tx_lab;
REVOKE ALL ON SCHEMA nx_platform_tx_lab FROM PUBLIC;
CREATE TABLE nx_platform_tx_lab.state (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 revision bigint NOT NULL CHECK(revision >= 0),
 snapshot bytea NOT NULL CHECK(octet_length(snapshot) BETWEEN 1 AND 131072)
);
INSERT INTO nx_platform_tx_lab.state VALUES(true,0,convert_to('{}','UTF8'));
-- One operation record per successful revision. Optional notice is a
-- transactional outbox envelope, not a delivered message.
CREATE TABLE nx_platform_tx_lab.operation (
 operation_id uuid PRIMARY KEY CHECK(operation_id <> '00000000-0000-0000-0000-000000000000'),
 expected_revision bigint NOT NULL CHECK(expected_revision >= 0),
 committed_revision bigint NOT NULL UNIQUE CHECK(committed_revision = expected_revision + 1),
 snapshot bytea NOT NULL CHECK(octet_length(snapshot) BETWEEN 1 AND 131072),
 notice bytea CHECK(octet_length(notice) BETWEEN 1 AND 8192),
 committed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON ALL TABLES IN SCHEMA nx_platform_tx_lab FROM PUBLIC;
CREATE FUNCTION nx_platform_tx_lab.read_state()
RETURNS TABLE(revision bigint,snapshot bytea)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT s.revision,s.snapshot FROM nx_platform_tx_lab.state s WHERE s.singleton
$$;
CREATE FUNCTION nx_platform_tx_lab.commit_state(p_id uuid,p_expected bigint,p_snapshot bytea,p_notice bytea)
RETURNS TABLE(revision bigint,replayed boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE
 current_revision bigint;
 prior nx_platform_tx_lab.operation%ROWTYPE;
BEGIN
 IF p_id IS NULL OR p_id='00000000-0000-0000-0000-000000000000' OR
    p_expected IS NULL OR p_expected<0 OR p_snapshot IS NULL OR
    octet_length(p_snapshot) NOT BETWEEN 1 AND 131072 OR
    (p_notice IS NOT NULL AND octet_length(p_notice) NOT BETWEEN 1 AND 8192) THEN
  RAISE EXCEPTION 'invalid operation' USING ERRCODE='22023';
 END IF;
 -- One serialized state writer. Exact old replay is checked before CAS.
 SELECT s.revision INTO STRICT current_revision FROM nx_platform_tx_lab.state s
 WHERE s.singleton FOR UPDATE;
 SELECT * INTO prior FROM nx_platform_tx_lab.operation o WHERE o.operation_id=p_id;
 IF FOUND THEN
  IF prior.expected_revision<>p_expected OR prior.snapshot<>p_snapshot OR
     prior.notice IS DISTINCT FROM p_notice THEN
   RAISE EXCEPTION 'operation identity conflict' USING ERRCODE='22023';
  END IF;
  RETURN QUERY SELECT prior.committed_revision,true;
  RETURN;
 END IF;
 IF current_revision<>p_expected THEN
  RAISE EXCEPTION 'stale revision' USING ERRCODE='40001';
 END IF;
 -- Hard bound: retain all replay evidence; no destructive eviction.
 IF current_revision>=256 THEN
  RAISE EXCEPTION 'lab ledger full' USING ERRCODE='54000';
 END IF;
 INSERT INTO nx_platform_tx_lab.operation(operation_id,expected_revision,committed_revision,snapshot,notice)
 VALUES(p_id,p_expected,current_revision+1,p_snapshot,p_notice);
 UPDATE nx_platform_tx_lab.state s SET revision=current_revision+1,snapshot=p_snapshot WHERE s.singleton;
 RETURN QUERY SELECT current_revision+1,false;
END
$$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA nx_platform_tx_lab FROM PUBLIC;
GRANT USAGE ON SCHEMA nx_platform_tx_lab TO nx_platform_tx_lab;
GRANT EXECUTE ON FUNCTION nx_platform_tx_lab.read_state(),nx_platform_tx_lab.commit_state(uuid,bigint,bytea,bytea) TO nx_platform_tx_lab;
COMMIT;
