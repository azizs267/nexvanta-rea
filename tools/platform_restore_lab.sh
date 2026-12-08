#!/usr/bin/env bash
set -euo pipefail
source_id="${1:?disposable CI source required}"
db="${2:?disposable database required}"
test "$db" = nx_platform_tx_disposable
umask 077
tmp=$(mktemp -d)
dest=""
cleanup(){ if [[ -n "$dest" ]]; then docker rm -f "$dest" >/dev/null 2>&1 || true; fi; rm -rf "$tmp"; }
trap cleanup EXIT
src(){ docker exec -i "$source_id" psql -X -qAt -v ON_ERROR_STOP=1 -U nexvanta_test -d "$db" "$@"; }
dst(){ docker exec -i "$dest" psql -X -qAt -v ON_ERROR_STOP=1 -U nexvanta_test -d "$db" "$@"; }
cat >"$tmp/digest.sql" <<'SQL'
SET timezone='UTC';
SELECT 'state',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY singleton),'')) FROM nx_platform_tx_lab.state t;
SELECT 'operation',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY operation_id),'')) FROM nx_platform_tx_lab.operation t;
SELECT 'delivery',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY operation_id),'')) FROM nx_platform_tx_lab.delivery t;
SELECT 'receipt',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY operation_id),'')) FROM nx_platform_tx_lab.receipt t;
SELECT 'gate',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY singleton),'')) FROM nx_platform_tx_lab.recovery_gate t;
SQL
src <"$tmp/digest.sql" >"$tmp/source"
docker exec "$source_id" pg_dump -U nexvanta_test -d "$db" --format=custom --schema=nx_platform_tx_lab >"$tmp/backup.dump"
image=$(docker inspect --format '{{.Image}}' "$source_id")
dest=$(docker run -d --network none -e POSTGRES_USER=nexvanta_test -e POSTGRES_PASSWORD=disposable-platform-restore-only -e POSTGRES_DB="$db" "$image")
for i in $(seq 1 30); do
 if docker exec "$dest" pg_isready -h 127.0.0.1 -U nexvanta_test -d "$db" >/dev/null 2>&1 && dst -c 'SELECT 1' >/dev/null 2>&1; then break; fi
 sleep 1
done
dst -c 'SELECT 1' >/dev/null
dst -c 'CREATE ROLE nx_platform_tx_lab NOLOGIN; CREATE ROLE nx_platform_delivery_lab NOLOGIN; CREATE ROLE nx_platform_receiver_lab NOLOGIN;'
docker exec -i "$dest" pg_restore -U nexvanta_test -d "$db" --exit-on-error --single-transaction <"$tmp/backup.dump"
dst <"$tmp/digest.sql" >"$tmp/restored"
diff -u "$tmp/source" "$tmp/restored"
# Before any worker is allowed to connect, close the recovery gate.
# No automatic unblocking API; reconciliation is a future release gate.
dst <<'SQL'
UPDATE nx_platform_tx_lab.recovery_gate SET blocked=true WHERE singleton;
DO $$
DECLARE x record;
BEGIN
 SELECT * INTO STRICT x FROM nx_platform_tx_lab.delivery WHERE operation_id='00000000-0000-0000-0000-000000000008';
 IF x.state<>'in_flight' OR x.lease_token IS NULL THEN RAISE EXCEPTION 'missing restored lease'; END IF;
 IF EXISTS(SELECT 1 FROM nx_platform_tx_lab.claim_notice()) THEN RAISE EXCEPTION 'restore claim allowed'; END IF;
 IF nx_platform_tx_lab.finish_notice(x.operation_id,x.attempts,x.lease_token,true) THEN RAISE EXCEPTION 'restore finish allowed'; END IF;
END
$$;
SET ROLE nx_platform_receiver_lab;
DO $$
BEGIN
 IF NOT (SELECT replayed FROM nx_platform_tx_lab.accept_notice('00000000-0000-0000-0000-000000000007','stable-payload'::bytea)) THEN RAISE EXCEPTION 'restored receipt lost'; END IF;
END
$$;
RESET ROLE;
SET ROLE nx_platform_delivery_lab;
DO $$
BEGIN
 IF EXISTS(SELECT 1 FROM nx_platform_tx_lab.claim_notice()) THEN RAISE EXCEPTION 'worker restore claim'; END IF;
 IF NOT has_function_privilege(current_user,'nx_platform_tx_lab.finish_receipted_notice(uuid,integer,uuid,uuid)','EXECUTE') THEN RAISE EXCEPTION 'receipt completion grant lost'; END IF;
 IF has_function_privilege(current_user,'nx_platform_tx_lab.finish_notice(uuid,integer,uuid,boolean)','EXECUTE') THEN RAISE EXCEPTION 'boolean completion restored'; END IF;
 IF nx_platform_tx_lab.finish_receipted_notice('00000000-0000-0000-0000-000000000007',2,gen_random_uuid(),gen_random_uuid()) THEN RAISE EXCEPTION 'invalid restored completion'; END IF;
 BEGIN
  PERFORM nx_platform_tx_lab.claim_notice_unchecked();
  RAISE EXCEPTION 'restored bypass';
 EXCEPTION WHEN insufficient_privilege THEN NULL;
 END;
END
$$;
RESET ROLE;
SQL
echo "Platform isolated restore: five table digests, receipt replay and closed delivery gate verified"
