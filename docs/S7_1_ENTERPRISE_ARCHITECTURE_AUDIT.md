# S7.1 — Enterprise architecture and scalability audit

Status: proposed production migration design, not a production release approval. Baseline: S6.10 commit 7b0882a50eb896a9267f0d6db00d959f22645120, validated by Actions 47619704745. The canonical Source of Truth v1.0-rc1 is unchanged; any incompatible contract or architectural decision requires review and versioned approval. No additional endpoint agent.

## 1. Evidence-based findings

| ID | Priority | Repository evidence | Production consequence / required change |
| --- | --- | --- | --- |
| A01 | Blocker | cmd/eop/main.go: State, store.save, clone, heartbeat | Each accepted heartbeat clones the device map, encodes the full state, writes and syncs a temporary file, then renames. Work and bytes scale with total state size rather than the changed row. Move durable state to transactional storage. |
| A02 | Blocker | cmd/eop/main.go: store.mu; cmd/eop/performance.go: ingestPerformance; cmd/eop/application.go: ingestApplication | Writes, evaluations, and report reads share one process lock. I/O and CPU under the lock serialize otherwise independent devices. Separate bounded admission from evaluation and query workloads. |
| A03 | Blocker | cmd/eop/application.go: ingestApplication; cmd/eop/fleet.go: scanFleetReport; cmd/eop/operations_center.go: readOperationsCenter | Application ingest scans the fleet and operations center repeats aggregate calculations under the store lock. Incremental/windowed read models and durable asynchronous workers needed. fleetMaxDevices=10000 is a guard, not capacity. |
| A04 | Blocker | cmd/eop/main.go: initLab, enroll, admin, heartbeat | One generated tenant/site, single lab-admin credential and device certificate/fingerprint authorization. No production identity provider, tenant-scoped query enforcement, rotation or cross-tenant tests. |
| A05 | Blocker | cmd/eop/main.go: main, loadStore, store.save; README.md | Loopback-only single-process server and local credentials, not HA. Atomic rename is not a tested multi-host or disaster-recovery protocol. No production deployment or backup/restore evidence. |
| A06 | High | cmd/eop/notification.go; README.md S4.3; cmd/eop/security_sla.go | Bounded local outbox can reject unrelated accepted telemetry when new transitions cannot be stored. Need durable independently scalable delivery and explicit backpressure, retry/dead-letter and idempotency semantics. |
| A07 | Blocker | cmd/eop/monitor.go; .github/workflows/lab-regression.yml | Windows console monitor, local lock, independent periodic jobs; no service installer, signing, renewal, durable acknowledged replay or native runtime validation in CI. Initial jobs start together, no jitter. |
| A08 | High | cmd/eop/ai_gateway.go; cmd/eop/ai_governance.go | Optional loopback index planner, bounded process/day/audit limits; no actual model adapter, enterprise approval, token accounting, or distributed budget. Keep disabled by default. |
| A09 | High | cmd/eop/main.go: State; cmd/eop/performance.go: ingestPerformance; README.md | Latest bounded snapshots and hourly capacity history are not a durable event ledger. Define retention, provenance, deduplication, late events, deletion and data-minimization policy before migration. |

Priorities are engineering judgments, not measured exploitability or production incidents. Audit is static inspection of selected repository files and prior regression evidence, not penetration testing or exhaustive dependency/Windows audit.

## 2. Workload model

Current monitor intervals: heartbeat 30s, performance 60s, System and Application each 300s, hardware/driver/software inventory each 21600s. Ideal successful submissions per device per day = 2880 + 1440 + 288 + 288 + 4 + 4 + 4 = 4908. Average requests/s = N * 4908 / 86400.

| Illustrative endpoints | Average submissions/s | Submissions/day |
| ---: | ---: | ---: |
| 1,000 | 56.8 | 4,908,000 |
| 10,000 | 568.1 | 49,080,000 |
| 50,000 | 2,840.3 | 245,400,000 |
| 100,000 | 5,680.6 | 490,800,000 |

These are theoretical offered-load estimates, not achieved throughput. Scheduling is delay after completion, and retries, reconnect, TLS, enrollment and admin traffic are excluded. Payloads differ by stream; one submission is not one row or one event. Daily volume = sum over streams of accepted submissions * measured payload size, including index/WAL/replication overhead separately. Do not size disks from an invented average. Proposed test tiers 1k/10k/50k and stretch 100k require stakeholder approval; benchmark burst and failure behavior separately.

## 3. Proposed production architecture (decision candidate)

Keep one modular endpoint agent. Agent -> mTLS ingress (tenant/device identity, schema and size checks, request quota) -> durable transactional inbox (accepted receipt and idempotency key) -> bounded worker lanes -> per-device projections, incident transitions and transactional outbox -> tenant-scoped query/read models -> manager console. Outbox delivery is independent of ingestion; AI receives minimized approved evidence through governed interface only. No remote execution in this proposal.

Start with a modular Go backend and PostgreSQL as the proposed transactional store; do not introduce a separate broker or microservices until measured demand justifies them. Partition high-volume append data by time where validated; index tenant/device/stream/time and unique idempotency identity. Keep current presence separate from retained telemetry; exact partition intervals, compression, retention and replica topology remain design decisions. Raw artifacts such as dumps are outside scope unless explicitly authorized. Do not use production DB as an unbounded raw log archive.

### Transaction and API invariants

- Tenant is derived from authenticated principal/device enrollment, never trusted from arbitrary caller input. All rows, keys, queries and worker jobs carry tenant scope; enforce independently in database policy and application.
- Acknowledge only after durable inbox commit; retry with same idempotency identity and same payload digest returns existing receipt, conflict for same key with different content. Do not equate accepted receipt with processed diagnostic results. Define ordering per tenant/device/stream and distinguish collected, received, evaluated times.
- Worker claims must be leased/fenced, retry bounded, idempotent evaluation/transition, and commit incident state plus outbox atomically. Crash/restart must not silently lose accepted input. At-least-once processing, not blanket exactly-once delivery.
- Query projections expose watermark, staleness, source and unavailable states. No fresh evidence is not health. Keep native/synthetic evidence distinct, and historical/current statuses separate.
- Migration uses versioned schemas, synthetic replay/parity and rollback drills; never copy lab credentials into production. Database unavailable means explicit admission failure/backpressure, not fabricated acknowledgment.

## 4. Migration sequence and evidence gates

| Phase | Proposed scope | Exit evidence |
| --- | --- | --- |
| S7.2 | Storage boundary, schema migrations, transactional inbox/receipt and per-device repositories | Repeatable clean migration and rollback plan, tenant-key uniqueness, transactional rollback/idempotency tests; preserve existing lab regressions. |
| S7.3 | Admission API, size/rate limits, batching and backpressure | Concurrent retry, duplicate/conflict, invalid identity, saturation and recovery tests. |
| S7.4 | Leased workers, projections, outbox delivery | Crash/restart, lease expiry, duplicate processing, queue lag and poison-job tests. |
| S7.5 | Tenant-scoped identities, SSO/RBAC and audit | Negative cross-tenant access tests across reads/writes/jobs/exports; privileged operations audited. |
| S7.6 | Agent service/installer, certificate renewal, signed updates and replay | Authorized disposable VM service install/uninstall, least privilege, offline replay, rollback and key lifecycle tests. |
| S7.7 | Measured capacity, retention, query and burst testing | Repeatable workload parameters and p50/p95/p99, error rate, CPU/RAM, DB I/O, lag, backlog and sustained recovery reports. |
| S7.8 | Native Windows runtime | Actual Windows tests across agreed supported versions with native telemetry, source validation and resource overhead. Cross-compile is insufficient. |
| S7.9 | Deployment, observability, backup/restore and DR | Tested runbooks, alerting, restore and failure drills; approved RPO/RTO and data retention. |
| S7.10 | Release readiness | All approved acceptance gates evidenced, independent security review, pilot and rollback approval; no production release without sign-off. |

Candidate planning targets only: at agreed steady-state load, p95 durable ingestion receipt <=250ms and p99 <=1s; p95 projection lag <=60s, p95 dashboard <=2s for bounded query; no acknowledged receipt lost in defined crash tests; test 3x offered load burst with explicit rejection/backpressure and recovery. These are proposed thresholds, not verified SLAs, and must be reviewed against hardware, network, retention, tenant distribution and business requirements. No capacity guarantee from scan guard or benchmarks.

## 5. Reproducible baseline harness

cmd/eop/architecture_baseline_test.go adds BenchmarkArchitectureBaseline (100, 1000, 10000 devices) using small synthetic fixtures: clone and full-state JSON encode on heartbeat, real temp-file sync/rename storage path, fleet Application scan, integrated operations report. Run from repository root with Go version recorded:

    go test ./cmd/eop -run '^$' -bench '^BenchmarkArchitectureBaseline$' -benchtime=1x -count=3 -benchmem

CI runs a single-iteration sample per case to capture baseline output, not pass a latency threshold. Capture runner/hardware, Go version, elapsed ns/op, B/op, allocs/op and encoded bytes; the clone benchmark also reports MB/s. Fixture shape is intentionally small, not representative of long retained histories or real endpoint distributions. In-process operations exclude network, concurrent clients, OS collection and production storage; do not derive sustained RPS from isolated timing. Benchmark output is pending exact candidate CI; no measured result asserted in this audit.

## 6. Blockers and decisions outstanding

Confirm production fleet target, tenant/site distribution, collection policy, retention and deletion requirements, environment/database hosting, identity provider, RPO/RTO, security review and pilot authorization. PostgreSQL, staged modular backend, workload tiers and provisional latency targets are proposed decisions without explicit approval. No deployment, new production data collection, database dependency or runtime migration in S7.1.
