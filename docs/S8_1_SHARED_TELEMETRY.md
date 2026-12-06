# S8.1 — Shared telemetry contract and explicit agent integration (candidate)

Parent S7.10 8d54396f5d21799dbfc0e9e61007ab5ccf38f757 passed cumulative CI 47629205725 (Linux, PostgreSQL, Windows). Main fast-forwarded. Canonical Source of Truth v1.0-rc1 unchanged. Production assessment remains NO-GO; no gates cleared, no customer deployment.

## Shared contract

internal/telemetry owns the common heartbeat field validation, strict performance sample decoder, sample window/range/source validation, structural JSON object validation and 32 KiB v2 payload limit. V1 heartbeat and performance handlers retain their existing JSON envelope, authentication, source rules, receipt-time freshness and state transitions; use shared semantic validation. V1 local named PerformanceSample retains existing JSON API and delegates strict decoding to shared type. V2 worker uses exact body fields, rejects null/unknown/duplicate fields and invokes the same semantic validators. V2 validates performance relative to collection time, not current time; delayed replay is not fresh evidence. Ingress still performs structural admission and stores exact bytes, not semantic processing. Identity stays in certificate binding; v2 body has no tenant_id/device_id. Version boundary remains /lab/v2/telemetry with existing schema 4; no migration or incompatible wire format intended. Native and synthetic source labels remain assertions; no provenance or health upgrade.

## Explicit capture and replay

Existing eop binary gains:
    eop v2-capture AGENT heartbeat
    eop v2-capture AGENT performance
    eop spool-replay AGENT

The capture command uses enrolled local certificate and device ID (matching certificate CN and valid time), existing collection lock, certificate-bound v2-spool and generated submission UUID. Heartbeat invocation ID is not OS boot identity; reserved policy_revision/spool_depth remain zero, not live spool count. Performance calls existing native collector, converts its sample timestamp to microsecond precision matching PostgreSQL, stores one observation with windows_performance_snapshot. No parallel collector implementation. Native performance unsupported off Windows. No v1 dual write, no modification to performance-history.json. Capture only retains local submission; replay separately invokes existing fixed loopback mTLS client, removes entry only after valid durable acceptance. Re-running capture creates new observation/UUID; retry existing transmission with spool-replay, not capture. Prior lab spool limits, exclusive writer, private directory, hard-link and crash limitations remain. No automatic monitor scheduling, new enrollment flow or certificate rotation, rolling sample window, multi-stream migration, production endpoint or automatic spool eviction.

Operator must provision same enrolled certificate fingerprint to intended disposable v2 tenant/device via trusted DB operator; no automatic cross-tenant mapping. V1 and v2 are distinct environments; do not run dual collection against production. User must explicitly choose capture and replay; five other v2 streams still unsupported. V2 receipt means accepted_not_processed; worker projection is latest metadata, not S6 intelligence result.

## Evidence gates

TestSharedPerformanceParity tests valid/invalid payload consistency and intentional v1 freshness vs v2 delayed replay difference. Existing v1 regression and worker tests continue. TestV2NativeCapture in actual Windows CI uses real existing native performance collector and enrolled temporary agent credential, validates two local spool entries; no PostgreSQL connection on Windows. TestPostgresV2AgentReplay on Linux after previous isolated restore drill uses enrolled temporary agent credential, synthetic performance fixture explicitly labeled synthetic, actual fixed loopback HTTPS/mTLS handler and restricted PostgreSQL ingress/worker roles. Simulates first committed receipt response as HTTP 503, requires retained spool, retry returning duplicate receipt, second independent receipt, exact stored bytes/times/IDs, two processed jobs and projection references, no extra job. Owner only for fixture provisioning and verification. No raw telemetry output or credentials published. Full cumulative CI pending; no actual native-to-PostgreSQL live Windows round-trip claim.

## Next

S8.2 complete remaining five semantic stream contracts and projection support with migration/restore tests, preserving event/inventory limits and source semantics. S8.3 integrate actual reliability, correlation, capacity and early warning rules; metadata projection alone is not diagnosis. Automatic monitor/spool scheduling, persistent release state, supported client OS/service/installer, SSO, retention, independent security assurance, sustained load and approved deployment/pilot remain blockers. S7.10 gate ledger stays blocked.
