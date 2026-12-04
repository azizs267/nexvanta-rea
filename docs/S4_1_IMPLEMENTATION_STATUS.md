# S4.1 implementation ledger — s4-lab.1

Status: isolated lab candidate; not a production release or approval. Source of Truth v1.0-rc1 unchanged (byte comparison passed).

## Scope and evidence

- Extends S3.5 performance ingestion and existing identity checks. One agent, no new dependencies. `Device.CapacityHistory` stores bounded hourly summaries, persisted transactionally with the existing JSON snapshot through the lab store save operation. Existing JSON files without history remain readable; no backfill beyond new accepted samples.
- `capacity.go`: per-hour latest observation, retention on ingestion, timestamp conflict rejection for overlapping retained observations, linear trend report, admin JSON and HTML routes. Report generation is on demand. No background incident creation or notification.
- `capacity_test.go`: six top-level tests covering rising trend, sparse/gapped data, flat/falling/noisy/long-horizon histories, threshold and stale/future data, merge bound and conflict, authentication/persistence. Synthetic rising example: 73 hourly observations, 88% current, 4.8 percentage points/day, ~1.458 days until 95%. R² is fit quality, not probability/confidence.
- `tools/capacity_smoke.py`: real Linux loopback CLI enrollment, mTLS ingest of synthetic snapshots, admin report and HTML, insufficient data handling, observed 97% warning, unauthorized read rejection, report persistence after server restart. Multi-day forecast evaluated in-process, not via a multi-day live endpoint run.
- `tests/go-test.log`: 62/62 top-level tests passed (prior 56 plus six new). `go-race.log`, `go-vet.log`, `windows-build.log`, `cli-smoke.log`, `performance-smoke.log`, `capacity-smoke.log`: passed. Go 1.23.2 linux/amd64; Windows amd64 cross-compilation only.

## Provisional decisions and limits

14-day rolling retention, latest per UTC hour, 337 cap, 95% threshold, 36 observations/72-hour span, maximum six-hour gap, two-minute freshness, minimum growth 0.1 percentage points/day, R² 0.8, maximum latest residual 3 percentage points, seven-day warning horizon. No calibrated uncertainty interval or seasonality model; no stable volume identity/total capacity or resize detection. Do not treat conditional estimates as guarantees. Sampling gaps are not healthy observations. Retention is enforced on writes/report computation, not deletion of inactive devices' persisted history. JSON store rewrites whole state under one lock; not scalable or production-secure. Existing certificate lifecycle and tenant approval gates remain open. No changes to live systems; no real Windows execution, PostgreSQL, native service, durable spool, AI, fleet model, memory leak diagnosis, proactive notifications, or load benchmarking. Core contract remains candidate; new routes are lab-only. S4 exit gates remain pending.

Next priority: durable telemetry storage, stable volume identity and capacity totals, automatic incident lifecycle with deduplication and recovery; then calibrated forecast evaluation and memory/fleet intelligence.
