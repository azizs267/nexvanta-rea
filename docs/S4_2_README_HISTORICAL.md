# EOP S4.1 — capacity prediction lab

**Disposable loopback prototype only. Not approved for deployment.** Cumulative source code from S3.5; canonical Source of Truth v1.0-rc1 unchanged. See `docs/S4_1_IMPLEMENTATION_STATUS.md` for scope, limitations and evidence. Previous README retained at `docs/S3_5_README_HISTORICAL.md`.

## Run reproducible synthetic Linux tests

Use unprivileged disposable lab and free TCP 8443 loopback port. Go 1.23.2 available (not an approved release lock), Python 3 for smoke tests.

```sh
go test -v -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go build -o eop ./cmd/eop
python3 tools/smoke.py ./eop
python3 tools/performance_smoke.py ./eop
python3 tools/capacity_smoke.py ./eop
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

`POST /lab/agent/performance`: envelope `{device_id, source, collected_at, samples}`. All fields required, source `synthetic_fixture` or `windows_performance_snapshot`; sample timestamp RFC3339, values integer basis points 0–10000; up to 60 samples, last 30 minutes. `GET /lab/performance/{id}` admin JSON; `/lab/performance-report/{id}` admin HTML. No verified crash cause, hardware condition, health score or notification. The performance endpoint returns the latest bounded snapshot; a separate capacity report uses hourly summaries. Local recorder prunes when collection occurs, persists before send, no guaranteed delivery or crash durability. No full raw historical storage.

See `tests/` for actual validation logs. Prior S1–S3.3 capabilities retained, all phase exit gates remain open.

## Periodic Windows collection candidate (not runtime tested)

On an authorized disposable Windows VM only, after local lab enrollment, run in a console:

```powershell
.\eop-lab.exe monitor .\lab-agent
```

Four jobs start immediately: heartbeat every 30 seconds, performance every 60 seconds, System and Application snapshots each every 5 minutes (delays from completion). Failed jobs retry independently with capped backoff; no catch-up burst. Ctrl+C stops scheduling and waits for active jobs. This is not a Windows service or installer. The command refuses non-Windows hosts. A collection lock blocks parallel writers for the same directory; if killed abruptly, verify all writers have exited before removing stale `collection.lock`. Do not use older binaries alongside it. No arbitrary remote actions, no production rollout, no guaranteed offline replay, and no push notifications yet. Use an isolated VM and approved lab-only trust. See current implementation ledger for exact tests and limitations.

## S4.1 capacity forecast

The existing authenticated performance endpoint now retains at most 337 samples per device, the latest per UTC hour from the previous 14 days. Pruning is on accepted ingestion (not a background deletion guarantee). Current capacity and candidate forecasts are available through the admin-only `GET /lab/capacity/{id}` JSON and `GET /lab/capacity-report/{id}` HTML routes; the dashboard links to the report. No agent-side installation changes.

A fresh observation at or above 95% yields an observed threshold warning. Below threshold, forecasting requires at least 36 hourly observations across 72 hours, no gaps over six hours, a latest sample no older than two minutes, positive slope >=10 basis points/day, R² >=0.8, and latest residual <=300 basis points. Ordinary least squares estimates growth; days to threshold are computed from current usage. A forecast warning appears only within a seven-day horizon. Flat, noisy, stale, sparse or inconsistent histories do not produce a forecast warning. In S4.1 the flag was computed on report request, not delivered as an incident or email; see S4.2 below. No calibrated confidence interval; not a physical drive failure prediction. OS-volume identity and total bytes are not collected, so volume replacement/resizing can distort the trend. All settings are provisional engineering choices.

`TestCapacityRising` exercises 73 synthetic hourly observations, latest 88%, growth 4.8 percentage points/day, conditional time to 95% ~1.458 days. This is an in-process algorithm test, not multi-day live collection. The TLS smoke verifies insufficient-history suppression, a fresh 97% threshold warning, authentication and restart persistence. See implementation ledger.

## S4.2 automatic capacity incident lifecycle

This supersedes the S4.1 description of request-time-only warnings. Each **new latest** observation in an accepted mTLS performance snapshot triggers capacity evaluation before the same atomic JSON store commit. No agent installation changes. A qualifying forecast or observed threshold opens one capacity incident per enrolled device. Subsequent warnings update the same ID and latest severity. Existing S4.1 records are not backfilled until new evidence arrives. A regressing latest sample is rejected; an equal latest sample does not advance incident evaluation.

The authenticated incident JSON view is `GET /lab/incidents`; HTML is `GET /lab/incidents-report`, linked from `/`. Both are read-only and return `Cache-Control: no-store`. An incident retains source, last evidence timestamp, last observed utilization, forecast state and latest severity. Stale/missing/inconclusive evidence is not a resolution. A warning clears only after fresh observations at or below 90%, no eligible near-term forecast (flat/adequately fitted non-rising trend or outside the warning horizon), at least one minute apart from the first qualifying observation and no gap exceeding five minutes between qualifying observations. A subsequent qualifying risk creates a new ID. Up to 32 closed episodes per device are retained; no immutable audit trail is implied. Closing means **warning cleared**, not a verified fix. No email, webhook, ticket assignment, acknowledgements, escalation, or automatic remediation. No volume identity, real forecast confidence interval, or production delivery guarantee.

Reproduce new smoke test on disposable Linux loopback lab:

```sh
go test -v -count=1 ./...
go build -o eop ./cmd/eop
python3 tools/incident_smoke.py ./eop
```

Historical README sections describe earlier versions; see `docs/S4_2_IMPLEMENTATION_STATUS.md` for current gates. The Source of Truth remains unapproved and unchanged.
