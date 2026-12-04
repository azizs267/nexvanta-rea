# Owner approval register — v1.0-rc1
All decisions OPEN; proposed defaults are not approval. Record approver, date, scope, evidence and change reference.
| ID | Accountable role | Decision | Proposed default | Due | Status |
|---|---|---|---|---|---|
| D-01 | Product owner | Product name, license/distribution and intended tenant model | EOP working name; single-enterprise pilot; tenant-aware design | S0 | OPEN |
| D-02 | IT operations | Pilot endpoint scope and supported OS builds | Windows-first, then Linux; disposable lab; no domain-wide rollout | S0 | OPEN |
| D-03 | Security | Privacy, collected channels, data residency and retention | Minimal telemetry, DEX opt-in, raw dumps local, proposed 90/90/365-day metric/log/audit retention | S0 | OPEN |
| D-04 | Security/PKI | Certificate ownership and enrollment/revocation policy | Per-device keys, scoped token, separate agent/admin trust | S0 | OPEN |
| D-05 | Build/architecture | Exact dependency versions, licenses and artifact digest lock | Go/React/PostgreSQL 16 candidate; approved supported versions only | S0 | OPEN |
| D-06 | IT operations/SRE | Starter resources, load profiles, RPO/RTO, backup location | Single VM starter, 100→1k→10k→50k→100k test stages; proposed HA RPO 15 min/RTO 60 min | Before affected build/rollout | OPEN |
| D-07 | Data/AI | Local model, hardware, forecast precision/recall and false-alert budget | Deterministic fallback, centralized inference, calibrated holdout evaluation | Before S4/S5 acceptance | OPEN |
| D-08 | IT operations | Notification recipients, ticketing, escalation and change approval | Scoped internal routing; no auto remediation | Before S3 notification / S6 rollout | OPEN |
| D-09 | Security/operations | Release authority and rollout permissions | Lab → pilot → staged rings; separate production authorization | Before S6 | OPEN |
| D-10 | Product owner | Scope of later specialist modules | 2D topology first; VoIP/cloud/power/3D staged, tracked not silently removed | Before S5 planning | OPEN |

## Approval statement
Baseline approval: [ ] approved for stated development scope [ ] changes required
Authorized lab scope: __________________
Owner / date: __________________
Security reviewer / date: __________________
Operations reviewer / date: __________________
Approval evidence / commit: __________________
Production authorization: separately required; not granted by this form.
