# S8.5c — Read-only management HTTP boundary (candidate)

Base: S8.5b commit 7164571115a5d2066ebde261b2d0c729c91e429a validated on all three jobs in run 47663523591. Real PostgreSQL management subtest passed (0.19s); 29-table restore passed (302956 bytes, 153ms dump, 3688ms drill). Main fast-forwarded without force. Schema remains 18. S8.4 schema 19 PR #1 is independent and still blocked by the missing authorized migration/test workflow configuration.

## HTTP contract
GET /v2/management/review-queue?kind=reliability
GET /v2/management/review-queue?kind=security&after_device=DEVICE_UUID&after_source=native

NewQueueHandler requires a non-nil trusted SessionResolver. The resolver is an integration contract, not a real authentication implementation. It must validate the session, acquire a pool exclusively bound to that principal, and supply a resource release function. The existing Read adapter independently checks the bound database login and queries fixed tenant-scoped functions. No tenant/role/DSN input accepted. Never use a shared owner connection. A real session broker, authorization lifecycle, revocation behavior, TLS, CSRF policy, server timeouts, rate limits and deployment are separate gates; the handler alone cannot enforce them. No listener or publicly accessible route is registered.

Exact path and GET only. No body or transfer encoding; max raw query 512 bytes. Unknown/duplicate/empty parameters, invalid kind and incomplete or malformed cursor fail before resolver. JSON response, Cache-Control no-store, nosniff, generic failures (400/401/404/405/503), no backend error text or CORS permission. Resource release deferred on all resolver-return paths when provided. Success is the existing max-50 source-specific review page, not endpoint health or total fleet counts. No mutation, raw telemetry, provider request or automatic remediation.

## Tests and release
New httptest tests exercise path/method/query/body rejection, required resolver, unauthenticated response, scoped successful response, denied database authorization and release. They use existing simulated database/sql driver; not SSO or live network authentication. Tests committed, not yet executed on this candidate. Existing cumulative CI and real PostgreSQL integration must pass before promotion. No workflow file edits, migration or new agent. Main retains validated S8.5b. Source of Truth v1.0-rc1 unchanged. Production NO-GO.
