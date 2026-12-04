# EOP S1 isolated lab — s1-lab.1

Status: executable prototype, not approved product release. Source of Truth v1.0-rc1 remains unchanged and unapproved. This package implements a small local slice of S1, not all S1 exit gates. The development request does not authorize deployment to real user systems.

## What runs

One Go executable, with `init`, `serve`, `enroll`, `heartbeat`, and `run` commands. The server listens only on 127.0.0.1:8443; the agent also connects only to that address. Separate disposable server and device CAs, 24-hour leaf certificates, one-time 1-hour enrollment token, Ed25519 CSR proof bound to token and CSR, device-owned key, TLS 1.3, per-request verified client identity and registered certificate fingerprint. Heartbeat receives a server timestamp and records device presence. A read-only HTML dashboard and JSON endpoint require a separate randomly generated Basic authentication password over TLS. No external services, scanning, arbitrary commands, auto updates, user activity monitoring, AD rollout, or AI execution.

## Reproduce in a disposable Linux lab

Use a supported, approved Go toolchain for any real development. These checks used the preinstalled Go 1.23.2, which is **not** an approved release dependency. No third-party dependencies are needed for this slice. Review the source before running it. Use an unprivileged account, a new private directory and a free loopback port. Do not point this at a production host. The commands below generate lab-only credentials; never commit/share them.

```sh
go test -count=1 -v ./...
go vet ./...
go test -count=1 -race ./...
go build -o eop ./cmd/eop
./eop init ./lab-server
./eop serve ./lab-server
```

In a second terminal in the same directory:

```sh
./eop enroll ./lab-server ./lab-agent
./eop heartbeat ./lab-agent
# Optional continuous foreground heartbeat (every 30 seconds; stop with Ctrl+C)
./eop run ./lab-agent
```

Open `https://127.0.0.1:8443/` only in an isolated lab browser configured to trust **only** the generated lab server CA for this test. Do not bypass certificate validation or install this CA system-wide. Username `lab-admin`; password is stored in `lab-server/admin-password`. Alternatively inspect the read-only API using a trusted TLS client with `lab-server/server-ca.pem` and Basic authentication (avoid credentials in shell history). Dashboard refresh is manual. Online means a heartbeat received in the last 90 seconds, not that the endpoint is healthy. Unknown means no heartbeat has arrived. The stale status does not prove the endpoint is powered off.

To test persistence, stop only this local server, start it again with the same directory, and refresh the dashboard. To stop, press Ctrl+C in each terminal. Delete only the disposable lab directories when done; there is no production uninstall or certificate renewal workflow. One token enrolls one endpoint. If enrollment consumes the token but the agent loses its response, create a fresh disposable lab (do not attempt to recover with a production CA).

## Windows compile check only

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o eop-lab.exe ./cmd/eop
```

This cross-compiles the combined CLI. It was not executed on Windows. It does not install a Windows service, does not collect Windows Event Log or Reliability Monitor data, and uses file permissions which are not a replacement for Windows ACL/DPAPI protection. Server is tested on Linux only. Do not distribute this executable to endpoints. Native Windows service and separate agent/server binaries are later work.

## Known deviations and blockers

- Lab-only JSON persistence uses process mutex + temp-file sync + rename. It is not a PostgreSQL migration/RLS implementation, does not guarantee power-loss durability (directory fsync absent), does not coordinate multiple server processes, and has no backups, HA or scale claim. Run one server per directory.
- Lab accepts one pre-created single-tenant token; no provisioning API, site-scoped RBAC, OIDC, Keycloak, separate admin listener or production PKI/HSM, revocation list or renewal. The disabled-device/fingerprint check is a local allowlist; tests manipulate it internally, no admin mutation API. Lab CA private key is on the server; secrets are generated at runtime and stored locally, not OS-protected.
- Dashboard uses separate lab-only `/lab/assets` route and HTTP Basic auth, not the approved browser API or JWT. It only displays device identity/presence, not hardware inventory. No pagination, quotas, production rate limiting, audit trail, or health-score calculation.
- Enrollment and heartbeat request/response fields match the candidate OpenAPI shapes in `contracts/baseline-openapi.yaml` by inspection; proof encoding is a new lab convention, not a frozen protocol. Full OpenAPI conformance not run. Heartbeat boot_id is a generated process-session placeholder, not OS boot identity, and capabilities/policy/spool are placeholders. No replay protection; repeat heartbeat updates presence, no event deduplication or trusted boot history. No telemetry ingestion beyond heartbeat.
- TLS uses optional client cert at handshake to support bootstrap/admin paths; device route explicitly requires a verified client cert and matching registered fingerprint. Production should separate trust boundaries and validate certificate lifecycle/replay controls. Request size and HTTP timeouts are bounded, but this is not a hardened public server.
- S0 owner decisions remain open; exact dependency lock, privacy policy, real endpoint scope, signed installation, OS runtime tests, PostgreSQL migration/tenant isolation, production security and scale all pending. No live environment modified.

See `docs/S1_IMPLEMENTATION_STATUS.md` and `tests/` for evidence. Source of Truth is unchanged; do not mark S1 complete.
