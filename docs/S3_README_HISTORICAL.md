# EOP S3 diagnostic correlation lab — s3-lab.1

**Status: local engineering prototype, not approved for deployment.** Extends the S2 package; Source of Truth v1.0-rc1 is unchanged. S0 and S1 exit gates remain open. This is a partial S3 vertical slice, not full FR-12/FR-13 acceptance.

## What changed

- Same Go executable and S1 TLS enrollment/heartbeat; no additional endpoint agent.
- Windows-only collector candidate uses the OS `wevtutil.exe` read-only System query, resolved via GetSystemDirectoryW; no shell, network targets, arbitrary command execution or installation. Fixed filter, 48-hour window, newest 100 records, 15-second timeout, 1 MiB XML limit. Raw event XML is transient; only allowlisted provider/ID, record ID, UTC timestamp and optional Event 41 decimal bugcheck code are submitted. No event message, user name, computer name, dump, or process arguments are intentionally sent.
- Lab-only authenticated snapshot ingestion; server validates certificate fingerprint, device ID, provider+event ID, timestamps, sizes and duplicate records. Rejects non-newer snapshots. Admin-only JSON and HTML evidence report. Latest snapshot per device is persisted in the existing JSON state file. No append-only history, no spool, no guaranteed delivery.
- Report displays repeated Event 41 **markers**, not distinct verified boot counts. S3 adds provisional Event 12 anchor correlation and a 24-hour candidate-pattern flag. Event 6008/1001 may refer to the same underlying failure. Root cause remains unknown; no AI model or unverified driver/power diagnosis. Empty or stale data is not proof of good health. Fixture source is labeled explicitly; provenance is client-reported, not independently attested.

## Reproduce in a disposable Linux lab

Review source; use unprivileged account, private directory, free loopback port. Do not use real enterprise data. Go 1.23.2 was available for the build, not an approved release lock. Python 3 is needed only for the synthetic fixture and smoke script.

```sh
go test -count=1 -v ./...
go test -race -count=1 ./...
go vet ./...
go build -o eop ./cmd/eop
python3 tools/smoke.py ./eop
```

Or use the interactive lab (first terminal):

```sh
./eop init ./lab-server
./eop serve ./lab-server
```

Second terminal:

```sh
./eop enroll ./lab-server ./lab-agent
./eop heartbeat ./lab-agent
python3 tools/make_fixture.py ./synthetic-events.xml
./eop import-reliability-fixture ./lab-agent ./synthetic-events.xml
```

Open https://127.0.0.1:8443/ in an isolated lab browser with the lab CA trusted only in that browser/profile (do not disable TLS verification or install CA system-wide). Username `lab-admin`; password in `lab-server/admin-password`, do not share. Click **Reliability report** next to the device ID. The JSON report is at `/lab/reliability/{device_id}`. Stop local processes with Ctrl+C and dispose of generated lab directories when done. One token enrolls one device. Leaf certificates expire in 24 hours; no renewal. Do not expose this prototype to a LAN/internet.

## Windows build and next lab validation

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o eop-lab.exe ./cmd/eop
```

The Windows collector was cross-compiled only, never executed on Windows. The `collect-reliability AGENT` command is an explicit one-shot candidate for future authorized local Windows lab validation; it requires preexisting local lab enrollment and authorized System log access. It fails closed on a non-Windows host. The server is Linux-tested only; the combined binary's Windows server persistence semantics are not verified. No MSI, native Windows service, separate binaries, secure Windows key storage, or automatic event collection is provided. Do not deploy to employee systems. Actual Windows test should verify wevtutil XML encoding/root, query compatibility, permission failures, timestamps, OS support, missing data, and privacy. Use synthetic isolated fixtures first; do not deliberately induce a crash on production devices.

## Contracts and limitations

`POST /lab/agent/reliability` uses mTLS on the agent path and strict JSON with device_id (UUID), source (`synthetic_fixture` or `windows_system_snapshot`), collected_at (RFC3339), events (0–100 array), truncated (bool). Each event requires provider, event_id, record_id (positive integer), at (RFC3339), optional bugcheck (uint32, Event 41 only). Collection timestamps accepted up to 10 minutes old or 2 minutes ahead; event times within the selected window plus clock tolerance. HTTP 200 accepted, 400 malformed, 401 missing verified certificate, 403 identity/authorization failure, 409 older/equal snapshot, 413 oversized, 422 invalid metadata, 503 persistence unavailable. A retry of identical snapshot returns 409; no durable idempotent receipt. This is an explicitly separate lab path, not the canonical OpenAPI ingestion merge.

- Current report checks counts across 48-hour selected window and adds time-window boot candidate associations and a provisional 24-hour repeated-pattern flag; no trusted boot-session identity, no full REL-002 acceptance, no full RCA, no alerts or notifications. No Reliability Monitor/WER detail API, minidump analysis or driver history. No continuous telemetry, metrics or prediction.
- File persistence remains single-process, single-tenant, temporary lab storage; PostgreSQL/RLS, immutable evidence, RBAC, OIDC, production certificate lifecycle, Windows ACL/DPAPI, scaling and signed installation are pending. All previous S1 caveats in `docs/S1_README_HISTORICAL.md` apply unless this README explicitly updates a feature.
- No real endpoint was contacted or modified in validation. Sources: Microsoft [wevtutil](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/wevtutil), [unexpected reboot troubleshooting](https://learn.microsoft.com/en-us/troubleshoot/windows-server/performance/troubleshoot-unexpected-reboots-system-event-logs), [Event 41](https://learn.microsoft.com/en-us/troubleshoot/windows-client/performance/event-id-41-restart).

See `docs/S3_IMPLEMENTATION_STATUS.md`, `docs/S2_IMPLEMENTATION_STATUS.md`, `tests/`, and the unchanged master specification. Do not mark S1, S2 or S3 complete.
