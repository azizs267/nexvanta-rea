# Developer handover — EOP v1.0-rc1

Status: release candidate, not owner-approved. Start with the smallest vertical slice. The canonical Markdown governs requirements, not the archived code. All production acceptance tests are pending. Do not automatically connect to, scan or modify live systems.

## 1. Repository layout and sources

Place SOURCE_OF_TRUTH_v1.0-rc1.md at docs/SOURCE_OF_TRUTH.md after owner approval. Put ARCHITECTURE_AUDIT.md and APPROVAL_REGISTER.md under docs/decisions, and copy the approved work-package and traceability records into docs/qa. Extract the immutable v0.9 archive into a review directory; move only reviewed migration/contracts into database/migrations and contracts. Keep offline Python references under tests/reference, not agent dependencies. Preserve license and provenance notices. No keys, passwords, live endpoint data or disposable lab private keys in Git.

## 2. Ordered implementation work packages

| Slice | Build scope | Exit evidence | Dependencies |
|---|---|---|---|
| S0 | Approve baseline, lab scope, OS matrix, privacy, PKI, dependency lock and threat model | signed decisions, immutable manifest, approved test scope | none |
| S1 | Agent service, per-device enrollment, heartbeat and mTLS; minimal asset view; durable presence in PostgreSQL | T-01/02/04/07 relevant checks; actual cert-negative and migration/RLS checks | S0 |
| S2 | Typed boot, event, change, capability and inventory ingestion; receipt, queue and evidence API | T-07/08, API-01–05 as applicable; replay and failure tests | S1 |
| S3 | Windows reliability vertical slice: classify, correlate repeated restart, create incident, generate deterministic report, notify and verify | T-11/12/17/18 and relevant UI-T tests; real Windows lab evidence | S2 |
| S4 | Hardware/metric profiles, application inventory, scanner and CVE matching, forecasts and cohort detection | T-03/05/09/13/14/16; scope, privacy, held-out accuracy | S3 |
| S5 | Network/AD/database/service observability, reports, local AI and verified memory; advanced adapters staged | T-15 and T-19–32 as applicable; no unsupported claim; adapter support matrix | S4 |
| S6 | Signed packaging, unified setup, upgrades, independent watchdog, backup, scale, security review | relevant T-01–32, UI-T01–20, OPS-T01–18, full gate inventory; release sign-off | S1–S5 |

S3 is the first differentiating demo, not production. S1 does not require all optional central components; use approved minimal lab dependencies and preserve interfaces. S5 can split by adapter and plan; all mandatory scope remains tracked. No later slice completion implies earlier gates passed. Separate project document version from application build version; use actual commit and artifact digest in run records.

## 3. First milestone: secure Windows-first vertical slice

1. Review the proposed architecture and close A-01, A-03–07, A-13 as applicable before claiming foundation acceptance. Approve a disposable test VM, synthetic data, lab-only TLS and explicit access scope.
2. Create a Go workspace with agent and gateway entry points, shared typed contracts, persistence interface, and tests; do not treat earlier CLI POC as service-ready.
3. Implement device-bound enrollment and mTLS; handle heartbeat with server-owned device identity. Negative test wrong certificate, disabled device, expired/revoked credential, malformed body, excess size and duplicate requests.
4. Run the actual PostgreSQL migration in a disposable instance with explicit least-privilege roles. Test no tenant context, cross-tenant and site-level access, pooled-connection cleanup, transaction rollback and backup restoration.
5. Establish repeatable test build and scoped console. Record observed evidence with OS/version, fixture, expected/actual, test status and commit. Stop on failed security tests; do not call the feature done until relevant acceptance is met.
6. For S2/S3, ingest synthetic and real lab reboot evidence, classify unexpected vs planned vs bugcheck-associated vs unknown, deduplicate boot transitions, alert on configured repeated restart threshold, attach evidence, display ranked alternatives, request approved read-only verification, and track recovery. No automatic rollback or forced restart.

## 4. Definition of done for each change

- Requirements and affected ADRs linked to PR; user/tenant/site boundaries verified.
- Exact contracts/migrations updated together with backward compatibility and rollback assessment.
- Unit, negative, integration and scenario tests pass in documented environment; unsupported and stale states tested.
- No secrets, arbitrary remote shell, unsafe scanning, false root cause or unsupported capacity claims.
- Evidence captured in release ledger; reviewer approves; canonical docs updated with version and change log.
- Feature may be labelled implemented only after applicable evidence; production release requires complete signed gate review.

## 5. Offline reproduction

Extract history/EOP_Implementation_Readiness_v0.9.zip into a new local review directory. Review code and fixtures first. With a compatible Python environment and jsonschema already installed, run `python ci/check.py` from the extracted root. The command executes only offline synthetic reference tests. To reproduce earlier lab config validator tests, inspect prior_v0.8/README.md and tests; no Docker start is required for the validator. Do not execute migrations on existing databases. Full runtime checks require approved isolated resources and locked dependency artifacts.

## 6. AI coding agent instructions

Use the canonical SOT and audit, inspect the actual repository, and work on one approved slice. Record changes as ADRs instead of silently replacing technology. Reuse supported upstream interfaces and independently implement features, not proprietary code. Enforce tenant identity, device trust, least privilege, bounded input, redaction and evidence-backed reasoning. No production mutations or tool invocations outside explicit scope. Report actual tests and failures; distinguish fixtures from production evidence. Do not install packages, deploy agents, sign releases or apply irreversible changes without approval. Stop at each slice gate and provide commit-level handover.
