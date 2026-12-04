# S4.5 — Diagnostic incident operator lifecycle (partial)

Baseline: GitHub main `f5a391052a1197825450d6b4d02911824a90d61e`; all 184 local baseline blob hashes matched the imported manifest. Canonical Source of Truth v1.0-rc1 is unchanged. This lab release does not approve production deployment.

## Implemented

For diagnostic incidents REL-002 and REL-003 only, authenticated `lab-admin` can submit JSON to `POST /lab/diagnostic-incidents/{device}/{incident}/lifecycle`. All fields required: `expected_revision` (integer, first revision 0), `action`, `note` (nonempty, max 512 UTF-8 bytes, no control characters). Obtain IDs and revision from `GET /lab/diagnostic-incidents`. Use the lab server CA and existing admin authentication; do not disable TLS verification. Browser-origin mutations are rejected; API/CLI only. Do not put secrets or personal information in notes.

| Starting state | Action | Next state |
|---|---|---|
| open | acknowledge | acknowledged |
| acknowledged | investigate | investigating |
| investigating | record_action | awaiting_verification |
| awaiting_verification | resume_investigation | investigating |
| awaiting_verification | close_unverified | closed_unverified |

A successful transition records server time, fixed authenticated lab actor, action, note and incremented revision in the same JSON commit. Stale revisions and invalid transitions are rejected (409); invalid inputs return 400. Missing resource 404, unauthorized 401, browser origin 403, save error 503. Audit entries are displayed in existing authenticated HTML/JSON. The log is application-level history, not cryptographically tamper-proof or per-user audit. No lifecycle mutation invokes an endpoint action or alters root cause, original evidence or notification history.

A closed-unverified episode is historical, not a resolved/healthy claim. A new repeated candidate opens a separate incident with new opening notification only when every selected event has a timestamp strictly later than every preceding closed episode of the same rule and source; mixed old/new patterns are conservatively suppressed, as are stale/incomplete/ambiguous candidates by existing rules. Clock integrity, event identity and coverage remain unverified. No automatic closure or verified recovery, no automatic fix, no close/reopen notification other than existing new opening. Capacity warning lifecycle unchanged. Max 32 lifecycle entries per episode and 64 diagnostic episodes per device, rejecting further writes rather than deleting history; limit-induced telemetry backpressure is a known lab limitation. Admin identity is shared Basic Auth, not RBAC; assignment, escalation, remediation verification, real SMTP and external integrations pending. Notes are not sent to notification receiver.

## Executed checks

- `go test -count=1 -v ./...`: 85 top-level tests passed (81 existing + 4 new).
- `go test -race -count=1 ./...` passed; `go vet ./...` passed.
- `GOOS=windows GOARCH=amd64 go build -o /tmp/nexvanta-s45.exe ./cmd/eop` passed (cross-compilation only).
- Linux `go build -o /tmp/nexvanta-s45 ./cmd/eop` and `python3 tools/diagnostic_incident_smoke.py /tmp/nexvanta-s45` passed. Existing local notification retry/restart evidence; lifecycle itself exercised through authenticated TLS httptest and store reload, not a separate CLI smoke.
- New tests cover state transitions, invalid action/note/revision, audit cap, authenticated TLS requests and stale/duplicate fields, browser-origin rejection, persisted lifecycle and opening evidence, new episode after manual unverified closure without replay of old evidence.

Actual Windows runtime, production DB, per-user identity, durability under power loss, production security/scalability and S0 approval remain pending.
