# S7.7 — Bounded enterprise load validation foundation (candidate)

Parent S7.6 840b5caa336509333cc006f7d608439a509c263a passed cumulative CI 47626206936. Canonical Source of Truth v1.0-rc1 unchanged. No runtime or endpoint agent changes.

## Reproducible workload
internal/loadlab/load_test.go runs only when explicitly given NEXVANTA_TEST_PG_DSN. It requires disposable PostgreSQL schema 4, loopback nexvanta_test database, restricted CI ingress/worker logins from tenant_rbac.sql and a drained prior fixture queue. Owner is used only for synthetic provisioning and verification; never run against customer data. Generates 16 distinct synthetic endpoint certificates under an ephemeral CA and starts in-process HTTPS/mTLS listener with real admission handler, lib/pq connection pool and PostgreSQL transactions. No external target, real Windows collection or production data. All payloads are valid candidate heartbeat/performance fixtures only, one performance sample each. Eight clients for paced waves, four workers for backlog drain.

Test sequence:
1. Hold sole ingress connection and submit one request, require 503 with no receipt; release connection and restore 16 connection limit.
2. 160 distinct submissions paced at up to 50 requests/s (20 ms dispatch interval).
3. Replay 32 prior submissions, identical metadata and exact bytes; verify original receipt.
4. Burst 96 distinct submissions with up to 48 concurrent client goroutines; record observed 429/503, not assume they must occur.
5. Retry unacknowledged submissions with the same IDs and bytes up to three paced waves after one-second delay; any other HTTP/network/invalid response error fails this controlled harness. A first observed duplicate after uncertain 503 is legitimate; final database cardinality and known-receipt equality are checked.
6. Require 256 distinct acknowledged identities, 256 inbox rows and 256 pending jobs for test tenant. Run four independent worker goroutines until drained. Require 256 newly processed jobs, no outstanding jobs, 32 device/stream projections. No unsupported streams included.
7. Record acceptance-to-finish distribution including deliberate backlog dwell, not concurrent steady-state projection latency.

Run after cumulative PostgreSQL fixture steps using disposable CI database only:
    go test -count=1 -v ./internal/loadlab -run TestPostgresBoundedLoad

## Measurements and interpretation
LOAD_POOL_SATURATION: HTTP result and elapsed milliseconds. LOAD_WAVE: attempted, created, duplicate, backpressure, other error counts; elapsed time, accepted responses/s (includes duplicates), success-only p50/p95/p99 nearest-rank client latency. LOAD_RESULT: unique/processed/projection counts, drain duration and processed jobs/s, outstanding age before drain, PostgreSQL acceptance-to-finish continuous percentiles, pool wait counts/durations, test process allocation volume delta and ending heap, Go version/logical CPUs/GOMAXPROCS. CI additionally records runner CPU model and /usr/bin/time -v for the entire go test command (includes tool/build overhead; not isolated service/DB resource usage). No latency threshold enforced; strict data/authorization/recovery invariants are pass/fail. No result is asserted before exact CI completes.

This is a short synthetic shared-runner workload of 16 identities, 256 unique submissions, not a 1k/10k/50k endpoint capacity test. Pacing caps offered load, burst concurrency does not guarantee saturation, pool starvation is deliberately induced. Worker drain follows ingestion; not simultaneous steady-state workers/ingestion. No sustained load, all-seven-stream mix, native Windows, independent DB CPU/RSS/IO/WAL, network latency, failure of DB host, failover, tenant fairness or retention benchmark. Existing S7.1 whole-state JSON operation measured 780.59 ms at 10k fixtures; not comparable to these HTTP round trips on a different workload. No numerical speedup, guaranteed production endpoint capacity or SLA claim. Future capacity test must approve environment and traffic tiers, record CPU/RAM/DB I/O and repeat measured saturation/recovery and concurrent query/worker workloads with real payload distributions. S7.8 native Windows runtime validation remains mandatory.
