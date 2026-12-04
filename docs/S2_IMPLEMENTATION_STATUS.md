# S2 lab implementation ledger — s2-lab.1

| Requirement / gate | Evidence | Status |
|---|---|---|
| FR-12 / T-11 | Selected System XML metadata parser; synthetic fixtures; Windows x64 cross-build | Partial; actual Windows query and OS boot correlation pending |
| FR-13 / T-12 | Admin-only deterministic report, record references, unknown cause and next checks | Partial; ranked hypotheses, business impact, incident lifecycle and real evidence pending |
| FR-17 / T-12 | HTML and JSON diagnostic report | Partial; alert delivery, approvals, export and verification pending |
| FR-16 / T-15 | No LLM dependency for the current report | Partial; no model integration or model security tests |
| S1 regression | Existing 13 Go tests retained; TLS CLI flow | Lab pass only |
| New tests | 7 Go tests: allowlist/privacy, malformed XML, identity and persistence, invalid snapshots, absent/stale evidence, admin report access, nested JSON validation | Pass on Linux |
| Windows native service / credential protection | Cross-build only; no service or DPAPI code | Open |
| PostgreSQL and multi-tenancy | Existing JSON lab store | Open |

## Reproducible results

- Go 1.23.2 linux/amd64: 20/20 top-level tests passed (`tests/go-test.log`). Initial new test failed because a null events array was correctly rejected at the decoder with 400 rather than the expected 422; test expectation corrected, rerun passed.
- Race detector and go vet passed (`tests/go-race.log`, `tests/go-vet.log`).
- Windows amd64 cross-build passed (`tests/windows-build.log`); no Windows execution.
- Actual local TLS CLI smoke passed: enroll, heartbeat, upload synthetic XML, authenticated report with two Event 41 markers and unknown cause, restart server and retrieve same report (`tests/cli-smoke.log`).
- Canonical Source of Truth compared byte-for-byte against v1.0-rc1; unchanged.

## Next scoped milestone

Close remaining S1 gates in disposable lab: Windows service lifecycle, real OS boot identity, secure local key storage, database runtime and migration tests. Then validate native event collection on authorized Windows lab machines, correlate distinct boot transitions and add incident generation with conservative evidence-backed hypotheses. Do not use event marker counts as actual reboot counts. No live endpoint rollout until owner approval and acceptance tests.
