# S4.6 — Post-action recovery observations (partial)

Parent GitHub main: `e74ba020770bec85c16c296722ea793d8f9bf377`. Lab only. Canonical Source of Truth unchanged; no deployment approval. Same endpoint agent and existing mTLS ingestion, no new dependencies.

## Behavior

For REL-002 and REL-003 only, a successful `record_action` lifecycle transition initializes a bounded recovery summary linked to the action revision/time. The incident remains `awaiting_verification`. Accepted System/Application ingestion updates the matching summary in the same store commit as the telemetry. Existing admin-only diagnostic JSON/HTML expose `recovery_state`; JSON includes the recovery summary and selected recurrence record when present. No new API mutation or external delivery.

| Condition | Result |
|---|---|
| New action | awaiting_observations |
| Fresh matching-source snapshot, no selected post-action marker | observing |
| At least 7 qualifying snapshots spanning at least 30 minutes on both collector and server receipt clocks | quiet_window_observed |
| Gap greater than 10 minutes | restart quiet window |
| Snapshot truncated, at cap, future event, source mismatch, pre-action sample, or more than 2 minutes old on receipt | insufficient_evidence; reset |
| Selected post-action failure marker | recurrence_observed, latched until a new action |
| No subsequent receipt for over 10 minutes | stale_observations on read (unless recurrence latched) |
| Device disabled | device_disabled on read (unless recurrence latched) |
| Operator resumes investigation or closes | inactive; status follows existing lifecycle |

Qualifying sample counter saturates at 7. For system incidents selected failure markers are provider-aware 41/6008/1001; for aggregate application incidents any selected crash/hang/WER record blocks quiet evidence, even for another application. This is intentionally conservative; `recurrence_observed` denotes a selected post-action marker, not necessarily the same failure signature or a proven failed fix. Truncated snapshots can still latch observed failure evidence. Source labels are asserted by client, not attested. Pre-action records do not block the quiet window. Future or incomplete data cannot establish quiet evidence. HTTP replay of the same snapshot remains rejected by the existing ingestion guard. Summary is bounded and mutable with subsequent telemetry; original opening evidence and operator audit history remain unchanged. A later corrective action resets/replaces the previous summary (not a full recovery audit archive); pre-S4.6 awaiting-verification episodes need resume and new record_action before observation starts. No automatic close, no verified solution memory, no proof of log continuity/workload/health/causal fix, no verified recovery claim. An operator may still explicitly close unverified; no change to capacity incident recovery. Lab thresholds are provisional; no calibrated observation period. Windows runtime, native service, database, RBAC, offline replay, notification for recurrence, SMTP, production security/scalability and S0 approval remain pending.

## Executed checks

- `go test -count=1 -v ./...`: 90 top-level tests passed (85 existing, 5 new). Simulated time tests exercise both clocks, minimum samples, gap, replay, stale/future/incomplete and mixed source data, recurrence latch and reset. Real local TLS test exercises action API, accepted new telemetry, persisted observation, duplicate rejection and authenticated JSON read. The quiet window uses synthetic time, not a real 30-minute Windows run.
- `go test -race -count=1 ./...` passed; `go vet ./...` passed.
- `GOOS=windows GOARCH=amd64 go build -o /tmp/nexvanta-s46.exe ./cmd/eop` passed; compilation only.
- `go build -o /tmp/nexvanta-s46 ./cmd/eop` and `python3 tools/diagnostic_incident_smoke.py /tmp/nexvanta-s46` passed. Existing diagnostic notification/restart smoke, not a separate recovery CLI test.
- Logs under `tests/s46/`.
