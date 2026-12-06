# S8.5f — Investigation and maintenance history HTTP routes (candidate)

Base: validated S8.5e 141de4e51d6c33539c7ae05c28ebb070aecfe16e, cumulative CI 47666093328 all three jobs passed. Enabled and disabled populated security history tests passed (0.03s/0.04s), 29-table restore passed (302703 bytes, 119ms dump, 2022ms disposable lab drill). Main fast-forwarded without force. Schema remains 18. Independent schema 19 PR #1 remains unmerged and its cumulative validation blocked.

## HTTP routes
- GET /v2/management/incidents?device=DEVICE_UUID&kind=reliability
- GET /v2/management/incidents?device=DEVICE_UUID&kind=security&after_source=native&after_issue=CVE-2099-90001
- GET /v2/management/maintenance-history?device=DEVICE_UUID&kind=reliability&source=native&issue=EW-RESTART

NewInvestigationHandler requires a trusted SessionResolver. Uses existing ReadIncidents/ReadHistory adapters, tenant-bound database role authorization, read-only repeatable-read transactions and request-scoped five-second context. Exact fixed paths, GET only, no body, 512-byte query bound, closed parameter names, strict UUID/kind/source/rule/cursor validation before resolver. Security page max 50; reliability max 8; history max 64. Cache-Control no-store, nosniff, JSON; generic 400/401/404/405/503 responses, no backend error details. Missing/foreign targets and backend denial use the same 503 response. Resolver release called on all returned-resource paths. No tenant/role/DSN parameter, raw receipt, actor or raw report output. No listener, public route registration, production SSO or session broker. Resolver must be trusted and must honor context; a context deadline is not a hard execution kill.

## Validation
New unit tests exercise method/path/query/body rejection, unauthenticated access, deadline propagation, release and denied DB binding. Existing enabled/disabled real PostgreSQL security maintenance fixture now invokes handler in-process via httptest, using a fixture resolver returning the already authenticated tenant manager pool. Tests one populated security incident, two historical observations, disabled state, no-store, forbidden field exclusion, generic missing-scope error and three releases. No network listener or production authentication tested. Populated reliability history HTTP integration remains pending. New tests are committed, not yet executed. Require exact cumulative CI and 29-table restore before promotion.

No workflow edit, migration, additional endpoint agent, automatic remediation, external AI request or production deployment. Source of Truth v1.0-rc1 unchanged. Production NO-GO.
