# S7.10 — Production release readiness assessment

Decision: NO-GO for production and customer pilots. S7 engineering foundation is a lab milestone, not a deployable product release. Source of Truth v1.0-rc1 remains unchanged; no additional endpoint agent. Reviewed baseline c6495dc02077c000c4234d60c718901c50f5209a, Actions 47627855160: regression, postgres-inbox and native-windows all successful. S7.10 candidate itself requires cumulative CI before promotion.

## Evidence register

| Capability | Evidence | Limit |
|---|---|---|
| S6 integrated intelligent operations | 7b0882a, Actions 47619704745 | Existing v1 JSON runtime; rule-based evidence, not proven root cause or predicted failure probability. |
| Transactional storage and mTLS admission | 0fe8369, f343ad8; Actions 47621935926, 47623706930 | Separate v2 disposable loopback service, not native monitor integration. |
| Durable workers | a736444, Actions 47624022384 | Heartbeat/performance validation, latest receipt metadata only; five unsupported streams quarantined. |
| Tenant RLS and restricted services | 112fdb7, Actions 47625411378 | Database roles only; no production user identity or web authorization. |
| Signed update eligibility and spool | 840b5ca, Actions 47626206936 | No automatic executable update, persistent revision, rotation or service installer. |
| Bounded load | 2baa719, Actions 47626693782 | 16 synthetic identities, 256 unique submissions, 48.52 paced accepted/s, 5.57 ms successful p95, 927.86 jobs/s brief drain; not sustained fleet capacity. |
| Native Windows | 66ac99a, Actions 47627142421 | Server 2022 x64 only; six v1 collectors, 42 driver and 100 software tuples incomplete. |
| Operations and recovery | c6495dc, Actions 47627855160 | Synthetic cross-cluster backup/restore, loopback readiness, packaging smoke, not deployed HA or production recovery. |

S7.9 postgres-inbox job 146013326923: RESTORE_RESULT tables=10 backup_bytes=76381 dump_ms=157 drill_ms=2394 receipt_replay=pass tenant_rebind=pass data_comparison=pass. Restore preserves reviewed fixture data including audit and revoked manager; role OIDs intentionally reconciled. No production RPO/RTO or ongoing backup guarantee. Same run LOAD_RESULT: 256 unique/processed, 32 projections, drain 0.404s (633.95 jobs/s); variability vs S7.7 demonstrates short-run benchmark sensitivity. No loss observed in these controlled runs, not a general guarantee. Operational readiness test passed; no full deployed service smoke.

## Architecture gap

Two separate lab implementations coexist. V1 agent and intelligence engine use loopback EOP and JSON store; v2 mTLS ingress, PostgreSQL inbox, worker and RLS are a durable foundation without native agent/manager integration. Do not route customer telemetry to v2 as if full S6 diagnosis and security features were available. S6 functionality must be migrated with source separation, evidence eligibility, explicit unknown root cause, current/historical distinction, audited state transitions, bounded processing and no unsafe remediation. Existing lab CA, tokens and test passwords must not be reused. No external AI provider or production notification pipeline approved.

## Mandatory gates

Machine-readable docs/release_readiness.json records twelve blocking gates, nine partial_lab (some relevant evidence) and three open (no sufficient direct gate evidence). Partial does not mean production cleared. Role labels are proposed responsible functions, not assigned people or sign-offs. Dependencies express proposed engineering sequencing, not project dates.

G01 agent-to-v2; G02 all-stream semantics; G03 diagnostic and management migration; G04 production identity; G05 service and update lifecycle; G06 supported Windows matrix; G07 sustained capacity; G08 data lifecycle/privacy; G09 notifications and AI governance; G10 deployment/DR; G11 independent security assurance; G12 authorized pilot and release decision. Every gate needs independently reviewed evidence against exact release candidate. No percentage completion metric.

tools/release_readiness.py validates the fixed reviewed baseline, schema, complete unique gate IDs, open/partial statuses, existing local evidence files and acyclic dependencies. It deliberately cannot authorize production, even if JSON is edited. Normal exit 0 means valid blocked assessment; invalid data exit 2; --require-production exits 3 for valid blocked assessment. No live GitHub access or independent evidence authentication in validator; it is a consistency/reporting check, not cryptographic release control. CI tests malformed/duplicate/missing fields, unsupported approval, cyclic dependency, invalid references and production denial. Never use normal exit 0 as deploy permission.

    python3 tools/release_readiness.py
    python3 tools/test_release_readiness.py
    python3 tools/release_readiness.py --require-production

## Proposed next engineering phase S8 — Integrated product migration

Start S8.1 by extracting a shared versioned telemetry contract and validators from v1/v2 without changing existing source meanings. Establish native-to-v2 envelope, receipt/replay and parity tests; support one stream end-to-end at a time. Then S8.2 complete remaining five worker streams; S8.3 migrate reliability/correlation/capacity/early warnings; S8.4 migrate security, maintenance, incident/outbox and knowledge; S8.5 tenant-scoped management API and console with production identity; S8.6 service installer, certificate and controlled update lifecycle; S8.7 retention, privacy and delivery/AI governance; S8.8 approved sustained workload and native OS matrix; S8.9 deployment, DR and independent assurance; S8.10 authorized pilot decision after required evidence. Sequencing is provisional and may need revision based on user-approved product/operational requirements. Do not defer security and privacy design until late implementation: G04/G08 constraints govern S8 from first contract.

No production deployment, no release tag, no new agent. Production capacity, supported OS policy, retention, identity provider, hosting, RPO/RTO, budget, pilot scope and accountable release authority require explicit approval. The release decision remains blocked regardless of S7.10 CI result.
