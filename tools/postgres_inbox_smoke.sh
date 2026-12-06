#!/usr/bin/env bash
set -euo pipefail
# Disposable CI service only. Never point this at an existing database.
container="${1:?disposable CI PostgreSQL container ID required}"
psql_ci() { docker exec -i "$container" psql -X -v ON_ERROR_STOP=1 -U nexvanta_test -d nexvanta_test "$@"; }
psql_ci < db/migrations/0001_telemetry_inbox.up.sql
psql_ci < db/tests/telemetry_inbox.sql
# Independent concurrent connections race on one new submission.
q="SELECT receipt_id::text || '|' || duplicate::text FROM nexvanta.accept_telemetry('00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000003','system','00000000-0000-0000-0000-000000000006','2026-01-01T00:00:00Z',convert_to('{}','UTF8'))"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
pids=()
for i in 1 2 3 4 5 6 7 8; do
  psql_ci -Atc "$q" > "$tmp/$i" &
  pids+=("$!")
done
for pid in "${pids[@]}"; do wait "$pid"; done
test "$(cut -d'|' -f1 "$tmp"/[1-8] | sort -u | wc -l)" -eq 1
test "$(grep -h -c '|false$' "$tmp"/[1-8] | awk '{s+=$1} END{print s}')" -eq 1
test "$(grep -h -c '|true$' "$tmp"/[1-8] | awk '{s+=$1} END{print s}')" -eq 7
test "$(psql_ci -Atc "SELECT count(*) FROM nexvanta.telemetry_inbox")" -eq 3
echo "PostgreSQL inbox smoke: migration, duplicate/conflict, tenant keys, rollback and concurrent replay passed"
