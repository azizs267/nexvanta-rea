# S8.3.4a — Durable notification delivery and bounded reminders (candidate)

Parent S8.3.3b eee32f50de4e3f766c2ecb50ffa0bf724ad55ae8 passed cumulative CI 47635358016. PostgreSQL confirmed four audited transitions, tenant scope, revision fencing, assignment, unverified post-action reassessment, freshness refresh and exhausted/disabled visibility. Restore 16 tables, 158677 bytes, 150ms dump, 3908ms drill. Main fast-forwarded. Source of Truth v1.0-rc1 unchanged. Production NO-GO remains.

## Delivery contract

Stop disposable lab services and migrate 0011 from schema 10. Two new RLS-protected tables: warning_delivery and warning_delivery_attempt. Original opening outbox remains immutable. Insert trigger creates one sequence-zero delivery in the same transaction as opening outbox; backfill existing opening events. Each delivery has stable UUID, unique opening event/sequence, pending/leased/delivered/exhausted/suppressed status. Claim with SKIP LOCKED, 30s lease, maximum three attempts. Record attempt start and finish transactionally. Retry after 5s or 30s following negative/uncertain acknowledgement; expired leases reaped in batches of 16 with 5s delay or terminal exhaustion. Old tokens cannot finish a new lease. Pending acknowledged/assigned or disabled incidents suppressed permanently in bounded batches. An already in-flight notice cannot be recalled. Delivered means matching receiver acknowledgement only, not human acknowledgement, reading, or resolution. Exhausted/suppressed remain historical; no automated redrive.

Dedicated NOLOGIN nexvanta_notifier role executes fixed claim/finish/reminder functions, schema check only; no direct raw/report/queue table reads or other service membership intended. Manager review_warning_deliveries(device_uuid) exposes own-tenant status metadata (max 24 rows); no lease credentials or arbitrary tenant choice. Technician/viewer not granted this function.

## Provisional reminder policy

Maximum two reminders following acknowledged opening delivery: first at least 15 minutes after opening delivery acknowledgement; second at least 45 minutes after first reminder acknowledgement. Not absolute incident-age SLA. Both require enabled endpoint, still proposed incident, matching completed generation and report less than 60s old with qualifying signal. Recheck at claim; stale/no-signal reminder stays pending, acknowledgement/disable suppresses it. Initial opening notice is historical, not proof of current signal. Scan every ten seconds per running notifier, at most 16 new reminders per call; unique key prevents repeat insertion. No severity ranking, email, SMS, real manager routing or approved escalation policy. No cross-tenant external destination. A separate review of reminder fairness/scan cost is required at fleet scale.

## Sender

Existing eop executable has explicit backend command:
    eop v2-notify once
    eop v2-notify loop
Protected disposable loopback NEXVANTA_LAB_DB_DSN with dedicated notifier login and separate NEXVANTA_LAB_NOTICE_TOKEN (64 lowercase hex). Fixed HTTP 127.0.0.1:8447/lab/warning-notice; no proxy or redirect. Trusted local lab only; no public network binding or production transport. Envelope contains tenant/device UUID, asserted source class, rule, sequence, stable delivery UUID; no raw telemetry, report or lease token. Idempotency-Key is delivery UUID. Timeout 3s, response cap 1024 bytes, only HTTP 200/201 with exact matching delivery_id and status accepted counts. Retry same immutable envelope and key after failure. Receiver must deduplicate durably for external side effects; test receiver is in-memory only, not a deployed receiver or exactly-once guarantee. No token/identifier payload logs. One delivery attempt at a time per process; loop has 1s idle/failure wait and SIGTERM handling. No new endpoint agent.

## Validation

Exact cumulative candidate CI pending. Real PostgreSQL restricted notifier test reuses manager lifecycle fixture, refreshes qualifying synthetic pressure evidence, starts ephemeral fixed loopback test receiver. Simulated HTTP 503 after receiver records opening; retry same ID and deduplicated receipt. Verify two bounded reminders, three delivered notices, one exhausted notice, two suppressed notices, expired lease recovery and stale token denial. Clock progression for reminder/retry uses test-owner timestamp updates; not a real elapsed-time or production delivery test. Restore compares 18 tables and verifies delivery attempt ledger and grants. No production deployment, receiver durability, failover, severity/escalation approval, delivery SLA or production gate clearance.

Next: manager API/console and controlled external delivery adapter with independently approved routing, durable receiver idempotency, severity policy, retention and security. S8.4 security/maintenance/knowledge migration remains pending.

## Regression correction

Initial candidate 0abd0f43522c6138472f9b71d8c36c343c835fad (run 47635932924) failed compilation in all three jobs due to duplicate notificationClient name in the existing eop package. Renamed v2 helper and its calls to v2WarningNotificationClient; no delivery policy change. Corrected cumulative CI required before promotion.
