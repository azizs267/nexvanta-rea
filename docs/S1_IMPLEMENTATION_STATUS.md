# S1 implementation ledger — s1-lab.1 (2026-12-04)

## Baseline
Canonical `SOURCE_OF_TRUTH_v1.0-rc1.md` and handover/audit/approval register copied unchanged. S0 remains open. Lab-only implementation decisions do not supersede the approved-target architecture. No external infrastructure touched.

| Scope | Evidence | State |
|---|---|---|
| Local TLS and certificate identity | Go HTTP TLS integration tests, distinct lab CAs; real CLI flow | Lab verified |
| One-time enrollment and proof | Wrong token, bad proof, consumed and expired token tests | Lab verified |
| Heartbeat | No cert, ID mismatch, disabled ID, unregistered fingerprint, expired cert, malformed body, oversized body, null/missing/duplicate fields | Lab verified |
| Persistent presence | Save failure test, reload and actual server restart CLI smoke | Lab verified (JSON only) |
| Read-only console | Authenticated HTML response, rejection of unauthenticated and device-only clients | Lab verified (no browser rendering test) |
| Windows CLI | GOOS=windows GOARCH=amd64 compile | Build only |
| Linux foreground CLI | init/serve/enroll/heartbeat + restart | Lab verified |
| PostgreSQL and RLS | No psql or Docker runtime available | Blocked/unverified |
| Windows native service/OS identity | Not implemented | Pending |
| Production enrollment / rotation / revocation / replay | Not implemented | Pending |
| S0/S1 acceptance gates | Refer to baseline handover | Open |

## Validation commands and results
- `go test -count=1 -v ./...`: 13 named test functions passed, multiple assertions; see tests/go-test.log. TLS tests use loopback HTTPS with ephemeral CA material generated in test temporary directories.
- `go vet ./...`: passed.
- `go test -count=1 -race ./...`: passed; see tests/go-race.log. This is not proof of concurrency under load.
- `go build -o /tmp/eop-s1-linux ./cmd/eop`: passed.
- `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/eop-s1-windows.exe ./cmd/eop`: passed; PE32+ x86-64 console executable, not run.
- CLI smoke: Linux loopback init/enroll/heartbeat, stop/start server, read authenticated device record and dashboard HTML; passed. See tests/cli-smoke.log. Disposable credentials/state removed; binaries not bundled.

Environment: Linux amd64, Go 1.23.2. No benchmark, external scanner, production system or LLM used. Prior reference test results are not re-counted as current validation.

## Next work package
1. Confirm disposable Windows VM, supported OS and security/privacy decisions with owner; approve Go toolchain and dependencies.
2. Split agent/server commands; implement Windows service lifecycle, protected key store and real boot session identity; validate service start/stop and reboot.
3. Run v0.7 PostgreSQL migration against disposable PostgreSQL and least-privilege RLS tests; replace lab file store with transactional persistence and tenant-scoped enrollment.
4. Implement certificate rotation, revocation, replay/idempotency, rate limits, audit records, integration and access tests; adopt browser OIDC/RBAC contract.
5. Close relevant S1 gates with actual evidence before S2 typed event ingestion. S3 remains first real restart diagnosis demonstration.
