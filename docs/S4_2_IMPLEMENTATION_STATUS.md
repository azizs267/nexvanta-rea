# S4.2 — Capacity incident intelligence (s4-lab.2)

Status: isolated lab prototype, not an approved phase exit or production release.

## Implemented
- New `incident.go`: deterministic per-device capacity incident evaluation, bounded closed-warning history, admin-only JSON and HTML list. Uses current capacity model and new accepted observations; no LLM.
- Ingestion evaluates before persisting incident and performance history together under existing store mutex. Same warning ID updated; no new incident per reading. Sample timestamp regression rejected; equal timestamp does not advance lifecycle.
- Source and evidence timestamps retained. Stale, missing, disabled and inconclusive data displayed separately. Observed threshold 95% high, conditional crossing within seven days warning. Latest severity can change as evidence changes.
- Recovery rule: two or more qualifying fresh readings with at least one minute elapsed from first, maximum five minute gap, usage <=90%, and quality-gated non-rising/outside-horizon trend. Uncertainty keeps incident open. Clearing the warning is not verification of root cause or remediation; a later warning creates a new ID. Maximum 32 closed episodes per device. This is bounded state, not a complete immutable audit log.
- All changes are central server-side; endpoint remains one Go agent. No new dependency.

## Evidence
- `tests/go-test.log`: 69 top-level Go tests passed, seven new incident tests. Includes synthetic projected-warning opening, deduplication, clearing and reopening, interrupted recovery, stale and disabled states, history bounds, authenticated API and reload, timestamp regression. Multi-day recovery/forecast test fixtures directly construct historical state, not live multi-day collection.
- `tests/go-race.log`, `go-vet.log`, `windows-build.log`: passed. Windows compilation only.
- `tests/incident-smoke.log`: actual Linux loopback enrollment and mTLS fixture ingestion; insufficient history no incident; 97% creates one incident; 98% retains ID; admin authentication required; server process restarted and same incident retrieved. Existing three smoke scripts rerun.
- Historical S4.1 logs are retained in `tests/prior-s41/`. Canonical Source of Truth unchanged.

## Decisions and blockers
- Ingestion-triggered evaluation instead of independent background incident scan. Existing warnings are not backfilled until new observations; no external notification queue. One capacity incident per device (OS volume identity unavailable). Recovery threshold 90%, 1–5 min gap rules and 32 history cap are provisional defaults, not owner-approved policies.
- No email, webhook, escalation, acknowledgements, human assignment, external ticket integration, immutable audit, recovery verification, or alerting for restart/application faults yet. No independent alerting on silence; stale is computed at read time.
- JSON persistence, lab Basic auth, loopback only, short-lived certs, Windows native runtime, PostgreSQL, tenancy, signed service installer, durable event replay and benchmark gates remain open. The full list is unpaginated and not suitable for fleet scale. No production rollout, no real user telemetry, no AI inference.
- Next slice: durable notification outbox with stable idempotency keys, synthetic delivery sink, retry/failure and redaction tests; only then external delivery adapters. Follow with restart/application incident rules and fleet correlation. Test real Windows in authorized lab before claiming endpoint readiness.
