# EOP architecture audit — v1.0-rc1
Date: 4 December 2026. Scope: focused static review of the supplied v0.9 baseline, archived SQL, OpenAPI, telemetry, references and dependency register; no live systems or external version verification. P0 = block affected foundational work or its acceptance; P1 = block affected feature/pilot acceptance; P2 = block relevant later release. Findings remain open until objective evidence and accountable approval exist. Owners below are roles, not assigned individuals.

## A-01 | P0 | Baseline authority
**Evidence:** v0.9 §12; §20 S0.
**Finding:** Multiple cumulative roadmap labels and historical statuses; no signed owner approval.
**Resolution / decision:** Use S0–S6 work packages as delivery sequence; FR/NFR and applicable tests remain normative. Only current §21 status applies.
**Owner and exit gate:** Product owner. Signed baseline and scoped pilot authorization.

## A-02 | P0 | Endpoint architecture
**Evidence:** §03–04; ADR-001,006,009.
**Finding:** One managed service is a target; optional bridge agents and tracing can add processes.
**Resolution / decision:** Custom Go agent final; no permanent Zabbix/Wazuh dependency; disclose temporary helpers and optional workload instrumentation.
**Owner and exit gate:** Agent lead. T-01, OPS-T agent lifecycle, inventory of installed services.

## A-03 | P0 | Identity and enrollment
**Evidence:** §05,16; v0.7 OpenAPI.
**Finding:** Bootstrap, certificate revocation and trust boundaries specified but no verified production implementation.
**Resolution / decision:** Separate admin OIDC from agent mTLS; key generated per device; scoped expiring enrollment; negative identity tests.
**Owner and exit gate:** Security lead. T-01, T-07; verified enrollment/renew/revoke/replay.

## A-04 | P0 | Tenant isolation
**Evidence:** 001_core.sql current_tenant(); rls_smoke.sql.
**Finding:** RLS uses application-set eop.tenant_id; smoke test switches tenant on one role. It is not proof of isolation against arbitrary SQL or stolen service credentials.
**Resolution / decision:** Trusted context set only in authorized transactions; no user SQL; parameterize queries; no owner/BYPASSRLS runtime role; test pool reuse, site scope, worker and cross-store isolation.
**Owner and exit gate:** DB/security leads. DB-02, T-04, T-07; write/negative tests and review.

## A-05 | P0 | Persistence and grants
**Evidence:** 001_core.sql; v0.7 §5–6.
**Finding:** Candidate migration has deliberately restricted/no grants for several entities; migration and write paths not executed.
**Resolution / decision:** Define role-specific grants and provisioning/migration ledger; execute on disposable PostgreSQL; restore and concurrent dedup before persistence claims.
**Owner and exit gate:** DB lead. DB-01–05 and T-08 with actual runtime logs.

## A-06 | P0 | Telemetry/API coverage
**Evidence:** openapi.yaml POST /agent/v1/batches; telemetry-extension.schema.json.
**Finding:** OpenAPI accepts MetricBatch only. Seven nonmetric kinds are standalone. UI extensions are not implemented.
**Resolution / decision:** Versioned union and source-specific credentials; validate typed data, quotas and replay; extend UI contracts by slice; do not expose unsupported kinds.
**Owner and exit gate:** API lead. API-01–05 and T-07/08; generated clients and integration tests.

## A-07 | P0 | Durability
**Evidence:** §05,16,20.
**Finding:** Queue and idempotent receipt are designs; offline schedule does not exercise persistent acceptance.
**Resolution / decision:** Choose transactional outbox or durable queue commit with explicit ACK contract; enforce same ID/hash dedup, conflicting digest rejection, retry and backpressure.
**Owner and exit gate:** Data lead. T-08; crash between commit/ACK, queue outage and replay tests.

## A-08 | P1 | RCA accuracy
**Evidence:** reference/diagnostics.py; Q-T01/02/08.
**Finding:** Restart classifiers intentionally return unknown root cause; no real crash dump analysis. Fallback does not run an LLM.
**Resolution / decision:** Native evidence adapters, boot normalization, supported and contrary evidence, safe next check and verification. Do not map Event 41 to power fault.
**Owner and exit gate:** Reliability lead. T-11/12/17; labeled OS lab scenarios and report review.

## A-09 | P1 | Predictive accuracy
**Evidence:** reference/diagnostics.py capacity_forecast/cohort_signal.
**Finding:** Simple OLS lacks calibrated intervals; cohort heuristic assumes comparable groups.
**Resolution / decision:** Time-ordered validation, control cohort eligibility, false alert budgets, calibrated uncertainty and drift; no causal claims from association.
**Owner and exit gate:** Data science lead. T-13/14; owner-approved scorecard and holdout evidence.

## A-10 | P1 | AI and incident memory
**Evidence:** §13,16,20; Q-T08.
**Finding:** No actual model integration or model prompt-injection tests; prototype rejects out-of-scope IDs only.
**Resolution / decision:** Central bounded inference; server-authorized retrieval, evidence entailment checks, redact sensitive data, verified resolutions only; unavailable model fallback.
**Owner and exit gate:** AI/security leads. T-15/31; actual model and adversarial evaluation.

## A-11 | P1 | Privacy and reporting
**Evidence:** §07,14,17; ADR-011.
**Finding:** Telemetry policy and retention not approved; manager vs engineer data separation untested.
**Resolution / decision:** Opt-in minimized DEX, no screenshots/keystrokes/private contents; raw dumps local by default; scoped reports and notifications; audit exports.
**Owner and exit gate:** Privacy/operations leads. T-16/18; policy approval and access/redaction tests.

## A-12 | P1 | Vulnerability coverage
**Evidence:** §06,16,19.
**Finding:** Trivy/advisory plan not an integration test; ecosystem and freshness coverage uncertain.
**Resolution / decision:** Define per-ecosystem evidence and support matrix; offline feed validation, partial scans and false-positive workflows.
**Owner and exit gate:** Security lead. T-03/09; vulnerable/clean fixtures and stale feeds.

## A-13 | P0 | Dependency lock
**Evidence:** v0.8 dependencies.json.
**Finding:** 18 candidate records; no approved versions/digests or compatibility evidence.
**Resolution / decision:** Select exact supported artifacts at build start, review advisories/licenses/model terms and record hashes, provenance, compatibility; no floating tags.
**Owner and exit gate:** Build lead. Approved release manifest and reproducible lab build.

## A-14 | P1 | UI and reporting
**Evidence:** v0.6 48 screen registry; API extension register.
**Finding:** Screen contracts are not runnable frontend; API and DB additions pending.
**Resolution / decision:** Build first diagnostic vertical slice and role views before advanced modules; test keyboard access, stale/empty/unknown states.
**Owner and exit gate:** UI lead. Applicable UI-T and T-04/12/18.

## A-15 | P1 | Capacity and reliability
**Evidence:** §08,19,20; reference/load_model.py.
**Finding:** 100k figure is arithmetic, not real throughput; retention and RPO/RTO provisional.
**Resolution / decision:** Measure 100→1k→10k→50k→100k on isolated load harness, independent watchdog, failover and restore; publish hardware and limits.
**Owner and exit gate:** SRE lead. T-10 and applicable OPS gates, measured results.

## A-16 | P1 | Installer and releases
**Evidence:** v0.8 compose.lab.yaml and check_lab.py.
**Finding:** Isolated DB lab template only; no full installer or signed agent MSI.
**Resolution / decision:** Build signed packages, approvals, canary ring and recovery; no automatic host or firewall changes.
**Owner and exit gate:** Release lead. T-01, OPS-T01–18 as applicable, actual rollout/rollback lab.

## A-17 | P2 | Reference parity
**Evidence:** §15.
**Finding:** Nexvanta public product claims and requirements only; actual parity unknown.
**Resolution / decision:** Treat specialist modules as staged coverage, never copy proprietary code; run adapter-specific acceptance and document exclusions.
**Owner and exit gate:** Product/integration leads. T-19–32 and relevant UI gates.
