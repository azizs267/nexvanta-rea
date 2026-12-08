#!/usr/bin/env bash
set -euo pipefail
container="${1:?disposable CI postgres container required}"
db=nx_platform_tx_disposable
# This script is for an isolated CI container only; never use a real cluster.
docker exec "$container" createdb -U nexvanta_test "$db"
tmp=$(mktemp -d)
cleanup() {
  rm -rf "$tmp"
  docker exec "$container" dropdb -U nexvanta_test "$db" || true
  docker exec "$container" psql -X -v ON_ERROR_STOP=1 -U nexvanta_test -d nexvanta_test -c 'DROP ROLE IF EXISTS nx_platform_writer_login, nx_platform_worker_login, nx_platform_receiver_login, nx_platform_tx_lab, nx_platform_delivery_lab, nx_platform_receiver_lab' || true
}
trap cleanup EXIT
psql_lab() { docker exec -i "$container" psql -X -v ON_ERROR_STOP=1 -U nexvanta_test -d "$db" "$@"; }
psql_lab < db/lab/platform_transaction_contract.sql
psql_lab < db/lab/platform_delivery_contract.sql
psql_lab < db/lab/platform_transaction_test.sql
# Competing writers both expect revision 2. Exactly one can commit.
set +e
psql_lab -c "SET ROLE nx_platform_tx_lab; SELECT * FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000005',2,'writerA'::bytea,'A'::bytea)" >"$tmp/a" 2>&1 &
a=$!
psql_lab -c "SET ROLE nx_platform_tx_lab; SELECT * FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000006',2,'writerB'::bytea,'B'::bytea)" >"$tmp/b" 2>&1 &
b=$!
wait "$a"; ra=$?
wait "$b"; rb=$?
set -e
cat "$tmp/a" "$tmp/b"
if [[ "$ra" == 0 && "$rb" != 0 ]]; then grep -q 'stale revision' "$tmp/b"
elif [[ "$rb" == 0 && "$ra" != 0 ]]; then grep -q 'stale revision' "$tmp/a"
else exit 1; fi
result=$(psql_lab -qAt -c "SELECT (SELECT revision FROM nx_platform_tx_lab.state)=3 AND (SELECT count(*) FROM nx_platform_tx_lab.operation)=3 AND (SELECT count(*) FROM nx_platform_tx_lab.operation WHERE notice IS NOT NULL)=2")
test "$result" = t
# Test bound and exact replay even when full, in a disposable transaction.
psql_lab <<'SQL'
BEGIN;
SET ROLE nx_platform_tx_lab;
DO $$
DECLARE i bigint; r record;
BEGIN
 FOR i IN 3..255 LOOP
  PERFORM nx_platform_tx_lab.commit_state(gen_random_uuid(),i,'fill'::bytea,NULL);
 END LOOP;
 BEGIN
  PERFORM nx_platform_tx_lab.commit_state(gen_random_uuid(),256,'full'::bytea,NULL);
  RAISE EXCEPTION 'full ledger accepted';
 EXCEPTION WHEN program_limit_exceeded THEN NULL;
 END;
 SELECT * INTO r FROM nx_platform_tx_lab.commit_state('00000000-0000-0000-0000-000000000001',0,'state1'::bytea,'notice1'::bytea);
 IF r.revision<>1 OR NOT r.replayed THEN RAISE EXCEPTION 'full ledger replay failed'; END IF;
END
$$;
ROLLBACK;
SQL

# Two independent workers claim the two committed notices, not the rolled-back one.
psql_lab -qAt -c "SET ROLE nx_platform_delivery_lab; SELECT operation_id FROM nx_platform_tx_lab.claim_notice()" >"$tmp/claim-a" &
a=$!
psql_lab -qAt -c "SET ROLE nx_platform_delivery_lab; SELECT operation_id FROM nx_platform_tx_lab.claim_notice()" >"$tmp/claim-b" &
b=$!
wait "$a"
wait "$b"
test -s "$tmp/claim-a"
test -s "$tmp/claim-b"
test "$(cat "$tmp/claim-a")" != "$(cat "$tmp/claim-b")"
result=$(psql_lab -qAt -c "SELECT count(*)=2 AND bool_and(state='in_flight' AND attempts=1) FROM nx_platform_tx_lab.delivery")
test "$result" = t
psql_lab < db/lab/platform_delivery_test.sql

psql_lab < db/lab/platform_receiver_contract.sql
psql_lab < db/lab/platform_receiver_test.sql
psql_lab < db/lab/platform_runtime_contract.sql
bash tools/platform_restore_lab.sh "$container" "$db"

# Only CI disposable credentials. No owner connection in the Go adapter.
psql_lab <<'SQL'
UPDATE nx_platform_tx_lab.delivery SET state='dead',attempts=3,lease_until=NULL,lease_token=NULL
 WHERE operation_id='00000000-0000-0000-0000-000000000008';
CREATE ROLE nx_platform_writer_login LOGIN PASSWORD 'disposable-platform-writer' IN ROLE nx_platform_tx_lab;
CREATE ROLE nx_platform_worker_login LOGIN PASSWORD 'disposable-platform-worker' IN ROLE nx_platform_delivery_lab;
CREATE ROLE nx_platform_receiver_login LOGIN PASSWORD 'disposable-platform-receiver' IN ROLE nx_platform_receiver_lab;
SQL
test -n "${NEXVANTA_PLATFORM_LAB_PORT:-}"
go test -race -count=1 -v ./internal/managementqueue -run '^TestPostgresPlatformLabRuntime$'
