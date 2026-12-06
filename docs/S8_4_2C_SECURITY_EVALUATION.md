# S8.4.2c — Durable security evaluation and potential-match incidents (candidate)

Parent S8.4.2b 8e698e39a09c18d895f91f221b750550ea6c9346 passed cumulative CI 47638200021. Real PostgreSQL synthetic cohort: 8 registered, 3 assessed, 2 potential matching, 1 no exact match, distinct groups, coverage partition, tenant/source and overflow protection. Restore 19 tables, 199782 bytes, 142ms dump, 3499ms drill. Main fast-forwarded. Source of Truth v1.0-rc1 unchanged. Production NO-GO.

## Schema 14

Stop disposable lab services before applying migration 0014. Four RLS executor-only tables: security_catalog_head, security_work, security_report, security_incident. Seed catalog heads from existing immutable ledger; publication trigger advances head in same transaction as publication. Seed work from existing latest software projections; a new software projection or endpoint enable/disable increments scope generation and resets attempts. Older software receipts that do not update projection do not enqueue. No missing-inventory work scope before first software projection; fleet coverage remains the separate S8.4.2b report.

Claim one tenant/device/source scope if generation or catalog revision is incomplete, catalog exists, attempts remain and lease available. Catalog publication does not fan out writes to every endpoint: claim lazily detects mismatched revision. 30s lease, three attempts per generation/revision, new evidence/revision enables new attempts. No automatic exhausted redrive. Claim scan/index and fairness at scale not benchmarked. Publication and finish serialize via catalog-head row; finish locks endpoint and work, fences lease token, expiry, generation and catalog revision, checks exact current inventory receipt and immutable bundle digest. A concurrent update invalidates prior generation/revision; stale completion clears its own lease without publishing. Compact report includes original as-of, scope, revision, digest, inventory receipt, status and prioritized CVE associations. No raw software tuples. SQL validates trusted evaluator envelope and scope, not independently computed semantic truth. Report and incident upserts commit atomically. Current reports need generation/revision/freshness checks before future manager presentation; time-based aging alone does not requeue yet.

One latched incident per tenant/device/source/CVE, opening and last qualifying receipt/catalog revision, opening and last qualifying timestamps and latest qualifying review queue. Maximum 128 historical distinct CVEs per scope, exceed -> rollback finish, no eviction. Repeated matches update last evidence not new incident. No-match, stale, incomplete or disabled assessment does not close incidents or prove remediation. Last qualifying priority historical, not live current severity. No security notification outbox yet, no manager workflow or direct table grants. Review of operator-curated assertions is not verified vulnerability, exploitability or patch compliance.

## Lab evaluator

    eop v2-security-evaluate once
    eop v2-security-evaluate loop

Existing trusted evaluator role and protected disposable loopback DSN. Reuses stored advisory review, fixed claim/finish functions; separate opt-in backend process, one evaluation at a time, 10s deadline, 1s idle/failure delay, SIGTERM. Diagnostics-only/publisher cannot claim. No customer role, no extra endpoint agent, no external requests. Must explicitly start process, not deployed.

## Validation

Real PostgreSQL test uses synthetic reviewed catalog and software, advances inventory during lease, then publishes newer catalog during next lease; stale finishes denied, no report or incident. Lease expiry/new token, valid finish, double finish denial, subsequent qualifying receipt dedup, no exact match and disabled report retain historical incident. Test checks role separation, exact opening and last receipt, reported priority. Prior fixtures preserved and backlog left outstanding; test prioritizes own scope. Cross-cluster restore compares 23 tables, catalog heads and historical incident, restricted grants. Exact candidate CI pending. No production throughput, retention, severity approval, live feed, external notification, automatic remediation, independent security assurance or cleared release gates.

Next: tenant-scoped security manager review with freshness/failed work visibility, post-maintenance workflow and separately designed notification integration; paged fleet assessment and time-based refresh before any scale claims.
