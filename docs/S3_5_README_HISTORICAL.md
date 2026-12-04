# EOP S3.5 — continuous monitoring scheduler lab

**Disposable loopback prototype only. Not approved for deployment.** Cumulative source code from S3.4; canonical Source of Truth v1.0-rc1 unchanged. See `docs/S3_5_IMPLEMENTATION_STATUS.md` for scope, limitations and evidence. Previous README retained at `docs/S3_4_README_HISTORICAL.md`.

## Run reproducible synthetic Linux tests

Use unprivileged disposable lab and free TCP 8443 loopback port. Go 1.23.2 available (not an approved release lock), Python 3 for smoke tests.

```sh
go test -v -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go build -o eop ./cmd/eop
python3 tools/smoke.py ./eop
python3 tools/performance_smoke.py ./eop
```

The smoke scripts generate temporary credentials, enroll one device, send synthetic observations, verify authenticated reports and restart persistence; they terminate processes and remove lab directories. Do not run against an existing production server.

Manual lab commands (separate terminals):

```sh
./eop init ./lab-server
./eop serve ./lab-server
```

```sh
./eop enroll ./lab-server ./lab-agent
./eop heartbeat ./lab-agent
python3 tools/make_fixture.py ./system.xml
./eop import-reliability-fixture ./lab-agent ./system.xml
python3 tools/make_application_fixture.py ./application.xml
./eop import-application-fixture ./lab-agent ./application.xml
```

Dashboard: https://127.0.0.1:8443/ (trust generated lab CA only in isolated profile; never disable TLS). Username `lab-admin`, private password in `lab-server/admin-password`. Use performance report link after performance ingestion. One token enrolls one device, 24-hour cert without renewal. Stop lab and dispose of files when finished.

## Windows candidate (not runtime tested)

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o eop-lab.exe ./cmd/eop
```

On an authorized disposable Windows VM only, with a separately initialized local lab and pre-enrolled agent, `eop-lab.exe collect-performance AGENT_DIR` performs a single sample using native read-only APIs, writes `performance-history.json` in agent directory, and attempts authenticated upload. The previous `run` command still only sends heartbeat. Use `monitor` for periodic native collection (see below). Do not mix native and fixture performance sources on a single enrolled device. `import-performance-fixture AGENT JSON` takes a JSON array of samples (`at`, `cpu_bp`, `ram_bp`, `os_volume_used_bp`), e.g. see smoke script. Source cannot switch after first accepted snapshot. Non-Windows native collection fails closed. Do not run on employee endpoints or install lab CA system-wide.

## New lab contract (not canonical OpenAPI)

`POST /lab/agent/performance`: envelope `{device_id, source, collected_at, samples}`. All fields required, source `synthetic_fixture` or `windows_performance_snapshot`; sample timestamp RFC3339, values integer basis points 0–10000; up to 60 samples, last 30 minutes. `GET /lab/performance/{id}` admin JSON; `/lab/performance-report/{id}` admin HTML. No verified crash cause, hardware condition, health score, predictive forecast or notification. Latest bounded snapshot only. Local recorder prunes when collection occurs, persists before send, no guaranteed delivery or crash durability. No full historical storage.

See `tests/` for actual validation logs. Prior S1–S3.3 capabilities retained, all phase exit gates remain open.

## Periodic Windows collection candidate (not runtime tested)

On an authorized disposable Windows VM only, after local lab enrollment, run in a console:

```powershell
.\eop-lab.exe monitor .\lab-agent
```

Four jobs start immediately: heartbeat every 30 seconds, performance every 60 seconds, System and Application snapshots each every 5 minutes (delays from completion). Failed jobs retry independently with capped backoff; no catch-up burst. Ctrl+C stops scheduling and waits for active jobs. This is not a Windows service or installer. The command refuses non-Windows hosts. A collection lock blocks parallel writers for the same directory; if killed abruptly, verify all writers have exited before removing stale `collection.lock`. Do not use older binaries alongside it. No arbitrary remote actions, no production rollout, no guaranteed offline replay, and no forecast yet. Use an isolated VM and approved lab-only trust. See current implementation ledger for exact tests and limitations.
