# S4.3 — Notification outbox and loopback receiver (s4-lab.3)

**Status:** isolated partial lab implementation; S0 approval and production gates remain open. Canonical Source of Truth v1.0-rc1 preserved byte-for-byte. This release adds no endpoint agent or live system changes.

## Scope and evidence

- `cmd/eop/notification.go`: durable-in-existing-JSON-store outbox records, same commit as capacity incident transitions; opt-in single worker and admin JSON view. Opening, warning-to-high severity escalation, and warning clearing are supported. Other incident families not integrated.
- `cmd/eop/performance.go`: queue transition before save, return 503 on overflow; no partial commit. `cmd/eop/main.go`: optional `serve-notify`, dashboard link, route, version and state field.
- 76 top-level Go tests passed (69 previous + 7 new), including subtests for HTTP response classes; actual logs `tests/go-test.log`, `tests/go-race.log`, `tests/go-vet.log`, `tests/windows-build.log`. Windows compilation only, no native execution.
- New tests cover transition/dedup, bounded outbox, receiver restrictions, retry/restart, terminal failure and redirect suppression, authenticated API/persistence, and overflow atomicity.
- `tests/notification-smoke.log`: actual Linux loopback TLS CLI flow, pending after first server shutdown, receiver 503 then 204 on restart with stable key and payload, persisted attempt count, no resend after recorded delivery. Prior smoke scripts rerun successfully (`smoke.log`, `performance-smoke.log`, `capacity-smoke.log`, `incident-smoke.log`).

## Decisions and blockers

Provisional 256-record global cap, five recorded attempts, 5/10/20/40-second retry delay from attempt start and one-second polling. Delivered entries pruned on demand; failed/pending records retained; overflow blocks new transition-associated telemetry instead of dropping notification. Must separate ingestion pressure and notification lifecycle with durable DB queue, bounded retention and operational alerts before production. Dedupe bounded to retained entries; reopening uses new incident ID. No exactly-once guarantee; stable receiver idempotency key required. No existing-incident backfill. Older binary would discard new JSON field on write: do not downgrade state without migration/backup. Receiver restricted to literal IPv4 loopback and explicit opt-in; no external endpoint, SMTP, signing or external credentials. Delivery 2xx means HTTP acceptance, not confirmed human receipt. No automatic rollback, remediation, email, chat, ticketing, user assignment or time-based escalation. No administrator retry UI or dead-letter lifecycle. No protection against abrupt crash during remote acceptance or power-loss durability beyond existing file sync/rename. No multi-writer support. Source of Truth release candidate remains unapproved.

## Next increment

Automatic incidents from repeated restart/application fault patterns, with source/coverage/freshness guards and deduplication; then approved notification routing/SMTP with isolated protocol tests, secure credentials, redaction and operational dead-letter handling. PostgreSQL migration, native Windows service and runtime, actual local AI model integration and enterprise load/security gates remain pending.
