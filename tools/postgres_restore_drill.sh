#!/usr/bin/env bash
set -euo pipefail
# Only the dedicated CI container and a second disposable isolated cluster.
source_id="${1:?source disposable CI container required}"
test "${NEXVANTA_RESTORE_DRILL:-}" = "1"
umask 077
tmp="$(mktemp -d)"
dest=""
cleanup() { if [ -n "$dest" ]; then docker rm -f "$dest" >/dev/null 2>&1 || true; fi; rm -rf "$tmp"; }
trap cleanup EXIT
src() { docker exec -i "$source_id" psql -X -qAt -v ON_ERROR_STOP=1 -U nexvanta_test -d nexvanta_test "$@"; }
dst() { docker exec -i "$dest" psql -X -qAt -v ON_ERROR_STOP=1 -U nexvanta_test -d nexvanta_test "$@"; }
# Fixed fixture schema only; full data hashes are compared privately.
cat > "$tmp/digest.sql" <<'SQL'
SELECT 'schema_version',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY version),'')) FROM nexvanta.schema_version t;
SELECT 'tenant',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id),'')) FROM nexvanta.tenant t;
SELECT 'endpoint',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id),'')) FROM nexvanta.endpoint t;
SELECT 'certificate',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY fingerprint),'')) FROM nexvanta.endpoint_certificate t;
SELECT 'inbox',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,receipt_id),'')) FROM nexvanta.telemetry_inbox t;
SELECT 'job',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,receipt_id),'')) FROM nexvanta.telemetry_job t;
SELECT 'projection',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,stream,source),'')) FROM nexvanta.telemetry_projection t;
SELECT 'outbox',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,receipt_id),'')) FROM nexvanta.processing_outbox t;
SELECT 'principal',count(*),md5(coalesce(string_agg((to_jsonb(t)-'role_oid')::text,'' ORDER BY role_name),'')) FROM nexvanta.tenant_principal t;
SELECT 'performance_sample',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source,sample_at),'')) FROM nexvanta.performance_sample t;
SELECT 'diagnostic_work',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class),'')) FROM nexvanta.diagnostic_work t;
SELECT 'diagnostic_report',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class),'')) FROM nexvanta.diagnostic_report t;
SELECT 'warning_incident',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class,rule),'')) FROM nexvanta.warning_incident t;
SELECT 'warning_outbox',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class,rule),'')) FROM nexvanta.warning_outbox t;
SELECT 'warning_workflow_audit',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class,rule,revision),'')) FROM nexvanta.warning_workflow_audit t;
SELECT 'warning_delivery',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY delivery_id),'')) FROM nexvanta.warning_delivery t;
SELECT 'warning_delivery_attempt',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY delivery_id,attempt),'')) FROM nexvanta.warning_delivery_attempt t;
SELECT 'advisory_bundle_revision',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,source,revision),'')) FROM nexvanta.advisory_bundle_revision t;
SELECT 'security_catalog_head',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,source),'')) FROM nexvanta.security_catalog_head t;
SELECT 'security_work',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class),'')) FROM nexvanta.security_work t;
SELECT 'security_report',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class),'')) FROM nexvanta.security_report t;
SELECT 'security_incident',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class,cve),'')) FROM nexvanta.security_incident t;
SELECT 'security_maintenance_audit',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class,cve,revision),'')) FROM nexvanta.security_maintenance_audit t;
SELECT 'security_outbox',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class,cve),'')) FROM nexvanta.security_outbox t;
SELECT 'security_delivery',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY delivery_id),'')) FROM nexvanta.security_delivery t;
SELECT 'security_delivery_attempt',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY delivery_id,attempt),'')) FROM nexvanta.security_delivery_attempt t;
SELECT 'warning_action_observation',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class,rule,action_revision,outcome),'')) FROM nexvanta.warning_action_observation t;
SELECT 'security_action_observation',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY tenant_id,device_id,source_class,cve,action_revision,outcome),'')) FROM nexvanta.security_action_observation t;
SELECT 'audit',count(*),md5(coalesce(string_agg(to_jsonb(t)::text,'' ORDER BY audit_id),'')) FROM nexvanta.endpoint_access_audit t;
SQL
src < "$tmp/digest.sql" > "$tmp/before"
start="$(date +%s%N)"
docker exec "$source_id" pg_dump -U nexvanta_test -d nexvanta_test --format=custom --schema=nexvanta > "$tmp/backup.dump"
( cd "$tmp"; sha256sum backup.dump > backup.sha256; sha256sum -c backup.sha256 )
dump_end="$(date +%s%N)"
# Reuse exact already-present service image, no external network or published ports.
image="$(docker inspect --format '{{.Image}}' "$source_id")"
dest="$(docker run -d --network none -e POSTGRES_USER=nexvanta_test -e POSTGRES_PASSWORD=disposable-restore-only -e POSTGRES_DB=nexvanta_test "$image")"
for i in $(seq 1 60); do
  if docker exec "$dest" pg_isready -h 127.0.0.1 -U nexvanta_test -d nexvanta_test >/dev/null 2>&1 && dst -c "SELECT 1" >/dev/null 2>&1; then break; fi
  sleep 1
done
# Recreate trusted fixture roles; deliberately change role allocation ordering.
docker exec "$dest" pg_isready -h 127.0.0.1 -U nexvanta_test -d nexvanta_test >/dev/null
dst <<'SQL'
CREATE ROLE nx_restore_oid_padding_1 NOLOGIN;
CREATE ROLE nx_restore_oid_padding_2 NOLOGIN;
CREATE ROLE nexvanta_executor NOLOGIN;
CREATE ROLE nexvanta_diagnostics NOLOGIN;
CREATE ROLE nexvanta_evaluator NOLOGIN;
CREATE ROLE nexvanta_notifier NOLOGIN;
CREATE ROLE nexvanta_advisory_publisher NOLOGIN;
CREATE ROLE nexvanta_viewer NOLOGIN;
CREATE ROLE nexvanta_technician NOLOGIN;
CREATE ROLE nexvanta_manager NOLOGIN;
CREATE ROLE nexvanta_worker NOLOGIN;
CREATE ROLE nexvanta_ingest NOLOGIN;
CREATE ROLE nx_test_worker LOGIN;
CREATE ROLE nx_test_diagnostics LOGIN;
CREATE ROLE nx_test_evaluator LOGIN;
CREATE ROLE nx_test_notifier LOGIN;
CREATE ROLE nx_test_advisory_publisher LOGIN;
CREATE ROLE nx_test_ingest LOGIN;
CREATE ROLE nx_test_unbound LOGIN;
CREATE ROLE nx_test_viewer LOGIN;
CREATE ROLE nx_test_technician LOGIN;
CREATE ROLE nx_test_manager LOGIN;
GRANT nexvanta_manager TO nx_test_manager,nx_test_unbound;
GRANT nexvanta_technician TO nx_test_technician;
GRANT nexvanta_viewer TO nx_test_viewer;
GRANT nexvanta_ingest TO nx_test_ingest;
GRANT nexvanta_worker TO nx_test_worker;
GRANT nexvanta_diagnostics TO nx_test_diagnostics,nexvanta_evaluator;
GRANT nexvanta_evaluator TO nx_test_evaluator;
GRANT nexvanta_notifier TO nx_test_notifier;
GRANT nexvanta_advisory_publisher TO nx_test_advisory_publisher;
SQL
docker exec -i "$dest" pg_restore -U nexvanta_test -d nexvanta_test --exit-on-error --single-transaction < "$tmp/backup.dump" > /dev/null
# No public access or login during restore; first verify fixture map, then rebind
# explicit known roles. Disabled flag is preserved; no generic name-only trust.
dst <<'SQL'
DO $$
BEGIN
 IF (SELECT count(*) FROM nexvanta.tenant_principal)<>3 OR
    (SELECT count(*) FROM nexvanta.tenant_principal WHERE
      (role_name='nx_test_manager' AND access_role='manager' AND NOT enabled AND tenant_id='00000000-0000-0000-0000-000000000081') OR
      (role_name='nx_test_technician' AND access_role='technician' AND enabled AND tenant_id='00000000-0000-0000-0000-000000000082') OR
      (role_name='nx_test_viewer' AND access_role='viewer' AND enabled AND tenant_id='00000000-0000-0000-0000-000000000081'))<>3
 THEN RAISE EXCEPTION 'unapproved fixture binding'; END IF;
END $$;
BEGIN;
CREATE TEMP TABLE approved_bindings AS SELECT p.tenant_id,p.role_name,p.access_role,p.enabled,r.oid AS role_oid FROM nexvanta.tenant_principal p JOIN pg_roles r ON r.rolname=p.role_name;
DELETE FROM nexvanta.tenant_principal;
INSERT INTO nexvanta.tenant_principal(role_oid,role_name,tenant_id,access_role,enabled)
 SELECT role_oid,role_name,tenant_id,access_role,enabled FROM approved_bindings;
COMMIT;
SQL
dst < "$tmp/digest.sql" > "$tmp/after"
cmp -s "$tmp/before" "$tmp/after" || { echo "restore data comparison failed"; exit 1; }
dst < db/tests/restore_verify.sql > /dev/null
dst < "$tmp/digest.sql" > "$tmp/after-replay"
cmp -s "$tmp/before" "$tmp/after-replay" || { echo "replay changed restored data"; exit 1; }
end="$(date +%s%N)"
echo "RESTORE_RESULT tables=29 backup_bytes=$(wc -c < "$tmp/backup.dump") dump_ms=$(( (dump_end-start)/1000000 )) drill_ms=$(( (end-start)/1000000 )) receipt_replay=pass tenant_rebind=pass data_comparison=pass"
