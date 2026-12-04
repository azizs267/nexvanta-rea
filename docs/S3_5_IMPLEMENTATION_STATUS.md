# S3.5 lab.5 — periodic collection scheduler

Baseline: S3.4, canonical Source of Truth v1.0-rc1 unchanged. No production approval. This slice is deliberately focused on scheduling; no new prediction algorithm, native service or database added.

## Implementation
- `monitor AGENT` is an explicit Windows-only foreground command with four independent goroutines: heartbeat (30 s), CPU/RAM/OS-volume history (60 s), System event snapshot and Application event snapshot (each 5 min). Initial execution is immediate; subsequent delays are measured after completion. No overlapping executions per job or catch-up burst. Heartbeat execution UUID is not the OS boot identity.
- Failed jobs retry after 15, 30, 60, 120 seconds, capped at their own regular interval; success resets the backoff. Error logs identify job without including response contents. Current operations are not canceled mid-call; Ctrl-C prevents further scheduled work and waits for active operations. HTTP client timeout is 10 s, event subprocess timeout 15 s; native OS API latency is not guaranteed.
- Same agent directory is protected by exclusive `collection.lock` for monitor, legacy run/heartbeat, one-shot and fixture commands. A crash can leave a stale lock; verify every process using that directory is stopped before manually removing it. This is not a hardened OS-wide mutex, does not protect copied directories or earlier executable versions, and is not a security boundary. Use a protected lab directory.
- Closes idle HTTP connections for repeated one-shot collectors. Existing TLS/certificate validation and loopback-only origin unchanged. No startup persistence, service installation, remote commands or additional executable/agent.
- Performance recorder retains at most 60 samples / 30 minutes locally before upload. Retries collect a fresh snapshot; not a durable acknowledged event queue. Events can be lost if aged out, truncated or unavailable; snapshots overwrite earlier central snapshots. No complete outage replay. No multi-day history or prediction; do not extrapolate a 30-minute recorder as a reliable disk forecast.

## Executed verification
- `go test -v -count=1 ./...`: 56 top-level tests passed (49 previous + 7 new).
- `go test -race -count=1 ./...`: passed; `go vet ./...`: exit 0.
- Linux build and Windows amd64 cross-build: passed. Windows binaries not executed.
- New tests: capped exponential delay, retry and success, independent heartbeat during slow collector, cancellation before execution, directory lock and cleanup, unsupported OS rejection, scheduler heartbeat rejection followed by accepted mTLS request in a local TLS server. The latter deliberately changes from unauthenticated client to enrolled client in the fixture; it is not a real outage or credential renewal test.
- Existing CLI and performance smoke scripts executed on Linux with synthetic evidence; authenticated reports survive server restart. No native monitoring scheduler was run on Windows. See current `tests/*.log`; prior logs under `tests/prior-s34/`.

## Open gates
Windows runtime and service lifecycle, real telemetry accuracy, continuous long-duration collection and crash recovery, durable spool with acknowledgments, protected credentials and local encryption, OS boot identity, staggered fleet scheduling, database and tenant isolation, hardware and driver collection, multi-day capacity history, forecasts, alerting, AI, load testing and production approval. A 24-hour lab certificate still expires without renewal. No live system changed.
