# S8.4.3c — Security notification integration (candidate)

Parent S8.4.3b 4e60d0afc08f27266200fdf4f2f798b8181c3ec1 passed cumulative CI 47641465111 (Linux, PostgreSQL, native Windows). PostgreSQL confirmed post-action full-window gate and baseline audit, four audited reliability transitions. Restore 24 tables, 259243 bytes, 178ms dump, 2613ms drill. Main fast-forwarded. Source of Truth v1.0-rc1 unchanged. Production NO-GO.

## Schema 17

Stop disposable lab services and migrate 0017. Three new RLS executor-only tables: security_outbox, security_delivery, security_delivery_attempt. Opening event created in same transaction as security incident insertion, one per tenant/device/source/CVE; existing incidents seeded. Stable delivery UUID per opening event/sequence, max three sequences (opening plus two reminders). Existing security incident upsert does not create a duplicate opening. Opening and reminder claims BOTH require enabled endpoint, proposed incident, current completed inventory generation and catalog head revision, report age under 60 seconds and matching CVE priority in current report. No match or stale evidence leaves pending, not delivered. Acknowledged/assigned or disabled pending notices suppressed permanently in bounded batches. A claim is a point-in-time decision; after claim, concurrent changes cannot recall an in-flight request. No automatic redrive.

Reuse the restricted notifier role with fixed security claim/finish/reminder functions. 30s lease, up to three attempts per delivery, 5s/30s retry delays, expired lease recovery in batches of 16, stale token denial, transactional attempt ledger. Manager can read only own-tenant delivery metadata by device and source/CVE/sequence cursor (50 rows); no raw tables or lease credentials. Previous reliability queue unchanged. Provisional reminders at least 15 minutes after accepted opening and 45 minutes after accepted first reminder; current evidence required at enqueue and claim. No business-impact severity or routing policy; all potential match priority categories use same lab intervals. A receiver acceptance is not manager acknowledgement.

## Isolated sender

    eop v2-security-notify once
    eop v2-security-notify loop

Protected loopback disposable DB, dedicated notifier login and NEXVANTA_LAB_NOTICE_TOKEN. Explicit backend command, no extra endpoint agent, no deployment. Reuse no-proxy/no-redirect bounded HTTP client, fixed 127.0.0.1:8447/lab/security-notice. Typed envelope contains tenant/device/source/CVE/delivery UUID/sequence, no raw software inventory or report. Stable idempotency key, exact matching accepted response, 3s timeout, 1024-byte response bound. 10s reminder scan cadence, at most 16 new reminders per scan, one attempt at a time per process. Test receiver only, not durable external receiver or exactly-once guarantee. No real email/SMS/webhook or external destination. No actual CVE applicability proof or patch execution.

## Validation

New real PostgreSQL integration creates a separate synthetic tenant/incident, checks stale opening denial during inventory update, one opening despite repeated qualification, simulated lost receiver acknowledgement and stable key replay, stale token denial, stale reminder claim denial, first reminder acceptance and real manager acknowledgement suppressing second reminder; prior disabled incident also suppressed. Manager review and role boundaries verified, fixture binding restored. Reminder/retry times advanced through disposable owner fixture edits, not real elapsed-time SLA. Cumulative restore compares 27 tables and security delivery grants, two incidents/outboxes, two delivered and two suppressed notices, three attempt rows across fixtures. Exact CI pending. No production load, external delivery, verified remediation, severity approval or release gate clearance.

Next: historical incident knowledge with baseline/observed outcome provenance and bounded same-tenant peer issue correlation. Keep unverified actions distinct from proven solutions. Manager API/SSO, fleet capacity, retention and independent assurance remain blocked.
