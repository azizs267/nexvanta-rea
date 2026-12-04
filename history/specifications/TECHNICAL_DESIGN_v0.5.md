# Enterprise Observability & Security Platform — Technical Design

**EOP-TDD-001 | v0.5 | 4 December 2026 | Proposed, approval pending**

Companion to EOP-SOT-001 v0.4 (FR-01–34, NFR-01–04, T-01–32). This document refines the contracts, not the scope. It does not imply implemented features, production readiness, confirmed Nexvanta parity or authorized access to proprietary systems. Existing lab evidence is historical and is not rerun here. All numeric defaults are proposed pilot values; record changes by ADR. English is the canonical engineering language.

## 1. System decomposition and deployment profiles

Use Go for the agent, gateway, API, scheduler and deterministic workers. Use React/TypeScript for web UI, PostgreSQL for authoritative control data, VictoriaMetrics for metrics, OpenSearch for searchable evidence, NATS JetStream for durable events, Keycloak for OIDC/AD federation and an Ollama-compatible local model interface. Optional Python ML worker only where justified; no endpoint Python requirement. Prefer simple rules and robust statistics first. No mandatory Kubernetes or cloud subscription. Verify exact versions, supported OS, security advisories, license and image digests before locking dependencies.

| Process/module | Interfaces | Failure boundary |
| --- | --- | --- |
| endpoint-agent | HTTPS client, local native collectors, encrypted spool | No inbound listener; continues bounded collection when offline |
| gateway | agent HTTPS, enrollment, policy, jobs | Stateless except durable queue/registry; rate-limit per identity |
| control-api | user OIDC API, RBAC, asset and case management | No dependency on LLM availability |
| scheduler | PostgreSQL lease/outbox, job routing | Unique job key, lease expiry; retries safe |
| telemetry-worker | queue consumer, metric/log sinks | Independent scale and backpressure |
| inventory-worker | delta snapshots, identity resolver | Versioned inventories; partial data cannot remove assets |
| vulnerability-worker | SBOM/advisory adapter, finding state | Feed freshness and scan coverage visible |
| diagnosis-worker | rule evaluation, evidence retrieval, report revisions | Deterministic fallback; no direct production write |
| forecast-worker | historical metrics and cohorts | Bounded training/query; stale forecasts expire |
| ai-worker | constrained retrieval and model adapter | Circuit breaker; lower priority than critical alerting |
| notification-worker | SMTP, signed webhooks, ticket adapter | Outbox, idempotent delivery, escalation and dead letter |
| site-collector | SNMPv3, TLS probes, scoped vendor APIs | Site-specific identity; cannot act as any enrolled endpoint |
| web-ui | same-origin management API, SSE | No direct database or agent access |

Lab: Compose profile with ephemeral/test PKI and local storage, no live systems. Pilot: single appropriately sized VM possible, persistent volumes and separate credentials; optional OpenSearch, AI and adapters enabled by measured need. If an evidence search store is disabled, pilot event evidence uses a bounded PostgreSQL partitioned store with explicit query limits; production searchable-log feature requires its own storage benchmark. Use a durable PostgreSQL outbox in the earliest lab and switch to JetStream before distributed pilot; never acknowledge in-memory-only telemetry as durable. Enterprise: separately scaled gateways, consumers, data stores and site relays; regional partitioning only after workload qualification. HA and multi-tenancy are not assumed by a single-VM deployment. Store backup copies outside that VM.

## 2. Repository layout and build contract

```text
enterprise-observability/
  agent/cmd/agent/                 # platform service entrypoint
  agent/internal/{core,collectors,platform,spool,policy,updater,transport}/
  server/cmd/{gateway,api,worker,scheduler,collector}/
  server/internal/{identity,assets,telemetry,inventory,findings,incidents}/
  server/internal/{rules,forecast,topology,synthetics,ai,notifications,rbac,audit}/
  contracts/{openapi,agent-jsonschema,event-schema,rule-schema}/
  integrations/{snmp,ad,dns,sqlserver,postgres,hypervisor,cloud,otel,trivy}/
  web/src/{features,components,api,auth,routes}/
  db/migrations/                   # ordered, reviewed SQL
  deploy/{compose,config,offline,packaging}/
  rules/{reliability,capacity,network,security,service}/
  tests/{unit,integration,e2e,fixtures,load,security}/
  docs/{SOURCE_OF_TRUTH.md,TECHNICAL_DESIGN.md,adr,runbooks,traceability}/
```

Monorepo proposed; separate agent release from server release. Pin Go toolchain and dependencies with go.mod/go.sum, UI runtime and package manager plus lockfile; pin images by digest. Generate schemas/OpenAPI client from reviewed contracts, do not hand-edit generated files. CI: formatting, lint, unit, race detector, OS builds, migration checks, dependency/secret scans, SBOM, signed artifacts, lab integration, negative authorization and replay suites. No production credentials in tests. Release artifacts record git commit, compiler version, dependency SBOM, hashes, signer and supported protocol range. Use a compatibility matrix for agent N/N-1 with server; unsupported agent gets explicit upgrade-needed status, not silent data loss.

## 3. Agent service and collector contract (FR-01–05,08,12,18,19)

One MSI per Windows architecture; one primary Windows Service. Linux DEB/RPM and systemd service after Windows pilot. Privileged native operations require narrow, documented permissions; isolated temporary helper only when justified. Service account cannot accept shell strings, execute downloaded plugins or impersonate arbitrary users. Job definitions compiled or schema-validated and allowlisted. No endpoint inbound firewall rule required for core operation. Per-module health, supported capability flags, last success, reason code and coverage. Distinguish sleeping/maintenance/offline and stale observations.

| Collector ID | Windows source candidate | Linux source candidate | Default cadence / guard |
| --- | --- | --- | --- |
| host.identity | OS version, machine/firmware identifiers, service-generated UUID | os-release, machine-id (not sole identity), DMI | enroll + daily; detect cloning; no auto-merge on hostname/IP |
| host.cpu_mem | PDH/native APIs, gopsutil | procfs, cgroups, gopsutil | 60s; normalized units, aggregate CPU and memory pressure |
| host.disk | volume and filesystem APIs, performance counters | statfs, diskstats | 60s; filesystem UUID/mount labels bounded |
| host.network | adapter counters, link state | netlink/sysfs | 60s; counter reset/wrap detection; no packet payload |
| host.process | native process counters | procfs | 5m; top-N resource consumers; executable metadata only; no arguments by default |
| host.services | Service Control Manager | systemd D-Bus or supported init | 60s; configured service allowlist |
| inventory.software | registry uninstall entries, approved package metadata | dpkg/rpm package DB | 6h; delta/hash; avoid Win32_Product consistency checks |
| inventory.hardware | CIM/WMI, native APIs | sysfs/DMI | 24h; bounded WMI timeout and permission failure |
| patch.assessment | WUA read-only history/search respecting WSUS policy | installed packages + distro advisories | 24h; no install/download/change; validate WUA side effects and policy |
| events.system | Windows Event Log API + bookmarks | journal cursor, approved logs | subscription/bounded polling; per-channel allowlist; dropped-count signal |
| reliability.boot | OS boot identifiers and uptime, event timeline | journal boot IDs and uptime | on start/resume; reconcile with prior boot; one event per boot transition |
| reliability.crash | WER metadata, bugcheck event, reliability records when available | journal, coredump metadata where enabled | event-driven; raw dumps remain local; no memory collection by default |
| reliability.change | update history, approved driver/software inventory diffs | package transaction logs and inventory diff | 6h + incident; record observed vs effective change time |
| reliability.storage | supported SMART/NVMe/vendor API, event data | SMART/NVMe via bounded approved helper | 6h; never destructive test; unsupported = unknown |
| reliability.thermal | supported sensors/OEM API | hwmon | 60s when available; no universal sensor guarantee |
| dex.boot_login | approved native duration events, no user activity content | supported boot/session timings | event-driven; opt-in, aggregate; no employee productivity scoring |
| app.discovery | allowlisted manifest paths and install metadata | same | 6h; path boundary, symlink escape checks, no full-disk crawl |
| security.integrity | native change notification and baseline hashes | inotify/hash | event-driven; approved paths; rate limits and overflow reconciliation |
| security.posture | approved OS security/AV/firewall state | approved host security configuration | 6h; read-only, no security setting changes |

Collector API: `Describe() -> {id,version,supported,privileges,outputs}`; `Collect(ctx, validatedConfig, checkpoint) -> {observations,checkpoint,coverage,warnings}`. Cancellation, deadlines, concurrency limits and sanitized structured error required. Checkpoint advances only after durable local spool write. Event log bookmark invalidation or truncation yields coverage gap + bounded replay. Slow or failing collector backs off independently. Native collectors run within primary service where privilege/resource budget allows; heavy scans run as controlled subprocesses with fixed arguments and time/output limits, no network egress unless approved.

Proposed endpoint policy: heartbeat 30s, offline threshold 90s plus maintenance/sleep handling, policy pull 5m with randomized offset; 30m pre-incident metric ring, initial 128 MiB total spool cap, critical evidence reserved quota, local encrypted persistence, explicit drop accounting when capacity exhausted. Heavy scan concurrency 1, timeout and resource budget per profile; pause on battery/pressure or outside approved window. Agent idle RAM 20–50 MB and steady average CPU below 1% on defined baseline are design targets, not measured. Benchmark on real laptop with typical workload and under event storm. Use OS-protected keys (DPAPI/key storage or permission-protected Linux key); implement authenticated encryption for spool, not merely SQLite file permissions. Data loss on abrupt failure possible; surface gaps rather than invent history.

## 4. Enrollment, authentication, update and first-time setup

Wizard steps: (1) choose local-only or routed site topology, server FQDN, TLS certificate/CA and data volumes; (2) bootstrap administrator via temporary one-time secret and MFA, remove bootstrap credential; (3) configure OIDC, optional AD read-only federation, test mapping, break-glass recovery; (4) create tenant/site, access groups and device profiles; (5) generate scoped short-lived, single-use enrollment token and signed installer with CA trust; (6) approve test device CSR and verify heartbeat, clock and capabilities; (7) choose approved data collection, retention, alert recipients and scan roots; (8) load verified vulnerability feeds, configure optional local model; (9) verify backup/restore and alert test; (10) review privacy, security, configuration summary and owner approval before rollout. No default production credentials or internet exposure of database/queue/model/admin internals.

Enrollment uses server-authenticated TLS, bootstrap token scoped to tenant/site and approved enrollment, on-device keypair + CSR, proof of possession, server-generated device UUID, certificate bound to registry identity. Token not stored in MSI or shared long-lived across fleet; GPO rollout obtains scoped token through approved provisioning flow. Certificate rotation while authenticated, short expiry selected by PKI owner, revocation checked by gateway (including existing sessions), lost key requires approved re-enrollment; never accept client-supplied tenant or role as authoritative. Device identity distinct from human OIDC. Gateway trust termination in HA must preserve verified identity via trusted internal mTLS channel; reject forged forwarding headers. Signed policy includes tenant/device scope, monotonically increasing revision, expiry, module limits and signer; reject replay/rollback. Last-known safe collection during expiry grace, disable new privileged jobs after expiry. Update manifests include platform/version/hash/signature, minimum compatible server and rollout ring. Verify offline trust root, staged canary, health check and rollback only to authorized safe version; protect against downgrade. Central approval for rollout; no silent self-update from public URL.

## 5. Transport and API contract (FR-02,07,17; NFR-01–02)

HTTPS TCP 443 proposed for endpoint and admin, logically separated hostnames/routes and trust. Agent sends telemetry batched, compressed with bounded decompressed size; mTLS required except enrollment. Suggested batch cap 1 MiB decompressed, heartbeat 8 KiB, max 500 observations, max 10 concurrent requests per device subject to load tests. Gateway resolves identity from certificate registry, compares payload device ID, validates schema, time bounds, types, size and quota. Never log raw request bodies. UTC RFC3339 timestamps, retain server receipt and monotonic boot elapsed separately; out-of-order and future clock skew explicitly flagged. UUIDs opaque and stable. Every event has unique ID, boot/session ID and per-stream sequence. Inventory delta carries base revision; mismatch requests full snapshot, never assumes removed packages.

Example proposed envelope (synthetic data):

```json
{
  "schema_version": 1,
  "device_id": "11111111-1111-4111-8111-111111111111",
  "batch_id": "22222222-2222-4222-8222-222222222222",
  "boot_id": "33333333-3333-4333-8333-333333333333",
  "sequence": 42,
  "collected_at": "2026-12-04T01:40:00Z",
  "kind": "metric",
  "observations": [{"id":"44444444-4444-4444-8444-444444444444","collector":"host.cpu_mem","name":"cpu.utilization","value":34.2,"unit":"percent","quality":"observed"}]
}
```

| Route | Caller | Contract |
| --- | --- | --- |
| POST /agent/v1/enroll | bootstrap | CSR, token, proof; 201 cert/device; no renewal by token |
| POST /agent/v1/heartbeat | device | version, boot, capabilities, policy rev, spool depth; 200 durable presence |
| POST /agent/v1/batches | device | typed batch; 202 after durable queue/transaction acceptance; same ID/hash retry same receipt |
| GET /agent/v1/policy | device | signed policy; ETag/304; server-derived scope |
| POST /agent/v1/cert/renew | device | CSR and proof; rotated credential |
| GET /agent/v1/jobs | device | bounded leased typed jobs scoped to device; no arbitrary commands |
| POST /agent/v1/jobs/{id}/result | device | result schema, evidence, unique attempt; reject expired/foreign lease |
| GET /api/v1/assets[/{id}] | viewer | scoped paginated inventory and capability/freshness |
| GET /api/v1/assets/{id}/reliability | operator | timeline of boot/crash/change with coverage |
| GET /api/v1/assets/{id}/metrics | operator | allowlisted metric/time range, resolution, quota |
| GET /api/v1/findings | security | filter status, severity, asset, evidence, feed age |
| POST /api/v1/scans | security | approved root/profile only; idempotency; 202 job |
| GET /api/v1/scans/{id} | security | state and coverage |
| GET /api/v1/incidents[/{id}] | operator | cases with cursor pagination and version |
| GET /api/v1/incidents/{id}/diagnosis | operator | report revision and authorized evidence links |
| POST /api/v1/diagnostic-jobs | operator | typed collector/target/expiry; policy checks; 202 |
| POST /api/v1/incidents/{id}/acknowledge | operator | revision precondition and audit |
| POST /api/v1/incidents/{id}/assign | operator | permitted owner/group, audit |
| GET /api/v1/predictions | operator | active forecasts, method, horizon, uncertainty |
| GET /api/v1/services | viewer | service registry, SLO and health |
| GET /api/v1/topology | operator | bounded graph query, freshness |
| POST /api/v1/copilot/queries | operator | scoped read-only question, async result with sources |
| POST /api/v1/remediations | operator | proposal only; disabled until release gate |
| POST /api/v1/remediations/{id}/approve | approver | independent approval, payload hash, expiry |
| GET /api/v1/audit-logs | auditor | scoped read-only audit |
| GET /api/v1/dashboard | viewer | scoped summaries with stale state |
| GET /api/v1/stream | viewer | authenticated SSE, bounded subscriptions and reconnect cursor |

Use 400 for malformed, 401 missing/invalid auth, 403 unauthorized (404 for non-disclosable object), 409 conflicting ID/hash or revision, 413 oversized, 422 valid but unsupported payload, 429 quota and Retry-After, 503 unavailable with backoff. Entire batch rejected on invalid member in pilot; no partial-success ambiguity. Durable acceptance != processing success: receipt records pending/processed/quarantined; expose scoped status in admin UI. Dedup by tenant/device/batch and payload digest; same ID different digest = conflict and alert. Retry transport errors/429/503 with jitter; no endless retry permanent schema errors; quarantine with reason. Transactional outbox to publish case notifications. At-least-once consumers commit effect and processed-ID atomically where possible; external time-series/index writes use deterministic keys and replay-safe semantics. Never promise cross-store exactly-once. Job leases expire and delivery repeats safely; mutations require a verified execution ledger and cannot blindly retry uncertain side effects.

## 6. Data model and migrations

All tenant-owned tables include tenant_id UUID NOT NULL. Use composite primary/foreign keys (tenant_id,id) and tenant-scoped unique keys to prevent foreign-tenant links; tenant context derived from server auth, not request. PostgreSQL RLS as defense in depth, non-owner/non-BYPASSRLS application roles, transaction-local tenant context, audited maintenance role; do not rely on RLS alone for other stores. Every mutable entity stores created_at, updated_at, revision, actor/source where relevant. UUID PK, timestamptz UTC, constrained enum/status values; JSONB only for bounded typed extension payload, not arbitrary unvalidated data. Big append-only records partition by time; indexes include tenant, asset/service, time and state. Raw logs/metrics not duplicated indefinitely. Explicit deletion cascades and retention; tombstone identity records, avoid accidental evidence loss in active cases.

| Table | Required fields beyond tenant/id | Key / lifecycle |
| --- | --- | --- |
| tenants | name, status, retention_policy_id | global root; owner-controlled |
| sites | name, timezone, region | unique tenant/name |
| users, groups, memberships | oidc_subject, group_id, status, role | identity provider mapping; no AD passwords |
| roles, role_bindings | subject, permission, scope_type, scope_id | deny by default |
| assets | site_id, kind, name, OS, criticality, owner, status, last_seen | index site/status; ambiguous identity review |
| asset_identities | asset_id, source, external_id, confidence, observed_at | unique tenant/source/external_id; conflict review |
| devices | asset_id, enrollment_state, cert_fingerprint, version, capability_set, last_seen, policy_revision | unique certificate; revocation history separate |
| enrollment_tokens, device_certificates | token_digest/serial, scope, expiry, used_at/revoked_at | never plaintext token or private key |
| policies, policy_assignments | version, signed_document, digest, scope, priority | immutable published revisions |
| ingest_receipts, processed_events, outbox | device_id, batch_id, hash, status, expiry, event_kind, attempts | dedup retention >= replay horizon |
| inventories, inventory_items | asset_id, kind, snapshot_rev, coverage, item_key, observed_at | full/delta; explicit removals only on complete observation |
| applications, deployments | asset_id, ecosystem, root_id, version, service_id | approved roots; no secret paths in views |
| sboms, software_components | deployment_id, digest, format, purl, version, source | content-addressed SBOM, ecosystem identity |
| advisories, feed_revisions | provider, external_id, affected_ranges, fix, published_at, digest, feed_age | versioned advisory/source snapshot |
| findings, scan_jobs, scan_results | asset/deployment/component, advisory_id, evidence_id, status, first/last_seen, coverage, fix | unique finding fingerprint; stale/unknown not closed |
| boot_sessions, reliability_events, change_events | asset_id, boot_id, kind, provider, record_ref, observed_at, signature | immutable observations; tenant+asset+time index |
| evidence | asset/service_id, source_kind, source_ref, digest, time_range, quality, sensitivity, expires_at | references scoped store; redacted summary retained per policy |
| incidents, incident_events | service/asset_id, dedup_key, severity, status, owner, opened_at, last_seen | active dedup key, append-only state history |
| hypotheses, diagnostic_reports | incident_id, report_rev, rule/model_version, claim, evidence_refs, confidence_rationale, alternatives, missing_evidence | immutable report revisions, verified-by actor |
| baselines, forecasts, resolutions | metric, asset/cohort, algorithm_ver, training_window, horizon, bounds, expiry, outcome | separate risk from present health |
| services, service_edges | owner, criticality, health_policy, from_id, to_id, source, observed_at, expires_at | typed graph; stale edges excluded by policy |
| probes, probe_results, slo_windows | service_id, approved_target, type, cadence, latency, outcome, eligibility | no credentials/body by default |
| rules, rule_versions, evaluations | version, digest, trigger, evidence_contract, output, fixture_set | versioned, no executable scripts |
| diagnostic_jobs, remediation_jobs, approvals | target, job_type, validated_params, request_hash, lease, state, expiry, actor, result_ref | approval bound to exact payload, single-use |
| integrations, secret_refs | adapter_type, scope, credential_ref, capability, last_health | secret store handles only |
| notifications, delivery_attempts | incident_id, route, dedup_key, status, attempts, next_attempt_at | durable outbox, dead letter |
| audit_events | actor_type, actor_id, action, object, outcome, time, request_id, hash_chain | append-only to restricted sink; external checkpoint if required |

Time-series names and labels bounded; no raw SQL, user IDs, URLs or process command lines as labels. Every VictoriaMetrics query passes authorized tenant namespace via backend, not browser. OpenSearch uses tenant-scoped index/permissions, bounded filters and query timeouts; never trust an index name from user input. Tenant tests cover exports, caches, search, streams and AI retrieval. Migration pattern expand/backfill/verify/contract with rollback plan; take tested backups before destructive migration. Secrets via external vault or protected deployment secret mechanism; not JSON config in DB. Retention proposals: metrics raw 30d and aggregated 180d, logs 30d, incidents 365d, local spool 128 MiB; owner/privacy sign-off and measured cost required; preserve case summaries and mark expired evidence.

## 7. Intelligent diagnostic pipeline — core product behavior

1. Normalize typed evidence and source freshness. Create boot/change/metric/event timeline with event time and receipt time; do not collapse unknown into healthy.
2. Deterministic detection uses rule packs with trigger, minimum inputs, contraindications, clear condition, severity, fingerprint and fixture IDs. Create or update case transactionally; dedup by tenant, rule, asset/service and episode. Do not count every reboot event as a separate reboot.
3. Evidence enrichment queries authorized sources and optionally sends a bounded typed read-only diagnostic job. One concurrent job/device, default 30s, output <=1 MiB; timeout displays partial status. Raw dumps require separate explicit approval and secure workflow; default metadata only.
4. Rank competing hypotheses from evidence: direct observation, supporting, contrary, missing. Ordinal confidence low/medium/high with reason; calibrated probabilities only after validation. Correlation is not causality. Human verification or strong direct evidence required to mark confirmed.
5. Forecast independent of LLM: robust median/MAD baseline, day-of-week/time-of-day bins where sufficient, persistence/hysteresis, trend regression with prediction interval for capacity; require enough non-stale history and positive slope, otherwise insufficient history. Reset/segment baseline after approved change; monitor drift. Never claim all hardware failures predictable.
6. Fleet correlation: compare affected vs matched healthy controls by OS/build, hardware, workload, site and exposure time. Record denominator, observation window, missingness, confounders; suppress notification storms and maintain separate independent incidents if evidence supports. Service graph links symptoms to upstream only when corroborated.
7. Local model optional enrichment consumes structured scoped evidence, curated vendor guidance and verified historical fixes; schema-constrained output. LLM does not decide access, run rules, invent telemetry or invoke shell. If model unavailable or output invalid, deterministic report remains available. Validate source IDs, evidence scope and factual consistency; unsupported claims rejected or shown as unknown. Strip secrets and hostile instructions from logs, separate evidence from instructions. No cross-tenant embeddings/retrieval; no internet egress in local-only mode.
8. Publish report revision, notify IT before complaint when detectable, provide management summary and track acknowledgment, ownership and escalation. After approved fix compare same signals during observation window (default 72h for recurring reboot); insufficient telemetry cannot close case. Reopen on recurrence. Store only human-verified or independently validated outcomes in incident memory.

### 7.1 Restart diagnosis worked example (synthetic)

Windows provider/channel + event ID, record ID and boot window must all match. Microsoft documents 1074 as initiated restart evidence and 41/6008 as indicators of improper shutdown, not proof of a PSU fault. Check 1001 bugcheck evidence where present; WER or reliability metadata may be absent. Detect clock changes separately.

| Fixture | Input | Expected output |
| --- | --- | --- |
| R01 planned | boot change, User32 1074, consistent shutdown history | planned/initiated, no recurring unplanned alert unless contradictory evidence |
| R02 bugcheck | boot change, Kernel-Power 41 + bugcheck/WER record | bugcheck-associated restart; code and evidence, driver/hardware cause unconfirmed |
| R03 abrupt unknown | 41/6008, no usable dump or independent power sensor | unexpected shutdown, cause unknown; check power/thermal/hardware/crash evidence |
| R04 regression | >=2 distinct unplanned boots within 24h, matching crash signatures, driver change, cohort evidence | one case, suspected driver regression; show alternatives, propose authorized local dump review |
| R05 missing history | log truncation/disabled reliability provider | coverage gap, cause unknown, no fabricated evidence |
| R06 late/out-of-order | duplicate records delivered after recovery | reconcile boot, no duplicate cases; revise report with audit |

Diagnosis output shape (schema proposal, synthetic):

```json
{
  "report_version": 1,
  "incident_id": "demo-restart-01",
  "status": "investigating",
  "observations": [{"claim":"Two distinct unplanned boots in 24h","evidence_ids":["E1","E2"]}],
  "hypotheses": [{"cause":"Driver regression suspected","confidence":"medium","support":["E3","E4"],"against":[],"missing":["Local dump analysis"]}],
  "alternatives": ["Hardware fault", "Thermal or power instability"],
  "next_checks": [{"type":"crash_metadata_review","requires_approval":true}],
  "recommended_action": "Review approved driver version and verify cause before controlled rollback",
  "verification": {"window_hours":72,"status":"pending"},
  "rule_version":"REL-002@1",
  "model_version":null,
  "coverage":"partial"
}
```

No invented confidence percentage. Production evidence IDs are opaque authorized references, not demo strings. Management view: service/team, recurrence, observed disruption, suspected/unknown cause, assigned owner, action due and verification status. Technical view: evidence timestamps/provider, rule/model revision, contrary evidence, alternatives, next checks and recovery. Report exports JSON and printable HTML/PDF in a later tested UI release; sanitize output and enforce same ACL. Notifications contain summary and link, not full dump or secrets.

### 7.2 Forecast/rule catalog implementation order

| Pack | Minimum evidence | Proposed trigger / output |
| --- | --- | --- |
| REL-001/002 | boot/session + event evidence | classification; 2 unplanned boots/24h; one grouped case |
| REL-003 | process version + WER/hang evidence | repeated matching crash; compare cohort |
| REL-004 | supported disk health counters + events | degraded signal; verify backup and vendor diagnostics |
| PRE-001 | disk usage history with stable units | projected 95% threshold crossing with range; configurable horizon |
| PRE-002 | process memory trend + pressure/workload | sustained abnormal growth; possible leak, not proof |
| FLEET-001 | change and comparable cohort denominators | increased failure rate; recommend review rollout |
| DEP-001 | fresh graph and independent checks | upstream dependency suspected, qualify blast radius |
| DEX-001 | supported boot/login duration + baseline | abnormal duration; no employee surveillance |
| SEC-001 | inventory version + fresh advisory + coverage | affected package, fix/mitigation and confidence |

Proposed initial forecast minimum 7 days/adequate samples, per-metric quality gate; not universal. Compare chronologically held-out labeled incidents with threshold baseline. Measure precision, recall, false alerts per endpoint-day, lead time distribution, forecast error, interval coverage and drift per use case. Approve numeric production thresholds after representative pilot; do not tune on test data. Acceptance includes missing sensors, data gaps, legitimate workload shifts, maintenance and delayed events. No prediction alert without evidence/horizon/expiry.

## 8. Vulnerability intelligence (FR-05–06)

Discovery only on authorized filesystem roots; traversal limits, symlink containment, no file contents outside manifests/approved metadata, never execute application. Capture package identity (ecosystem, purl where applicable, version, architecture, distro release, source path hash and observation timestamp); collect deployment SBOM via CI where bundled/minified frontend is not identifiable. Trivy adapter accepts supported SBOM/manifest/images; verify supported ecosystem, input format and advisory source by pinned version. Windows missing patches assessed with WUA/vendor advisories, not assume Trivy covers every Windows application. Vendor backports must be matched to distro advisory, not naïve upstream version comparison. WordPress uses separate validated core/plugin/theme source; unsupported package marked unknown. Container image access limited to approved registry and read-only metadata; no privileged Docker socket by default.

Feed import: signed/verified artifact, digest, provenance, schema, timestamp, staged validation, atomic active revision switch, rollback and audit; offline media workflow. Re-evaluate affected inventories on feed or component changes. Prioritization retains CVSS, KEV, exposure, asset criticality, optional EPSS and rationale, not a CVSS substitute. Findings stable across repeat scans; statuses open, triaged, assigned, risk accepted (expiry), false positive (evidence), fix pending verification, closed; partial scan/feed failure cannot close. Explicit unsupported/stale coverage in UI. User cannot trigger arbitrary scanner paths or shell parameters. Scan budgets, maintenance windows and authorized owner required. Tests per ecosystem include vulnerable, patched/backported, unsupported, incomplete inventory, malformed SBOM and stale feed.

## 9. Central adapters and advanced features (FR-09,21–34)

Each adapter implements `Describe`, `ValidateScope`, `Poll(ctx, checkpoint)`, `Health`, and emits normalized observations with source provenance; fixed allowlisted destinations, read-only credentials, per-site scope, timeouts/jitter/quotas and audit. Secrets remain server/collector side. No additional general-purpose endpoint service. Optional workload instrumentation is a disclosed exception.

| Pack | First deliverables | Boundaries / diagnosis |
| --- | --- | --- |
| Network | SNMPv3 authPriv, interface counters, traps, LLDP/CDP if authorized, reachability | approved subnets only; counter wrap/reset; confirm uplink before grouping offline hosts |
| AD/DNS | DC reachability, DNS SRV, time sync, replication status via supported read-only interfaces | no password reset or domain configuration; no domain admin; distinguish resolver/clock/replication |
| SQL Server/Postgres | connections, wait/lock stats, replication lag, query fingerprints | dedicated monitoring role; no query literals, arbitrary SQL or expensive unbounded plans |
| Synthetics/SLO | DNS/TCP/TLS/HTTP checks, latency/status, multiple site vantage | allowlist redirects/egress; opt-in test credentials; explicit unknown/maintenance intervals and denominator |
| Service graph | typed asset/app/service/dependency edges with provenance + expiry | manual edges labeled; 2D first; optional 3D after large graph usability tests |
| Logs | redaction, normalized signatures, count/window, new-pattern alert | no secret/raw personal content by default; scoped search, rate limits |
| APM | OTLP signals, service identity, traces/metrics/logs, sampling | requires SDK/collector or validated auto-instrumentation; no promise of full visibility without instrumentation |
| Containers | Docker/Kubernetes workload/host, OOM and rollout status | approved scoped read-only API, no general root socket, no pod mutation |
| Hypervisor/cloud | VMware/Hyper-V/Proxmox inventory and capacity; AWS/Azure/GCP health/cost later | supported API/version and billing permissions; provider charges possible; no automatic resize |
| Power/voice | UPS/PDU/sensor data, authorized SIP quality statistics | measured vs estimated marked; no call content, no UPS control |
| NOC / incident | scoped wallboard, case timeline, ownership, escalation, postmortem | audio muted default; shared displays hide sensitive details |

## 10. UI pages and role contracts

React pages, reusable charts, server-paginated grids, UTC stored/local display, accessible severity and freshness, responsive layouts. Every page must provide loading, empty, error, stale, partial and forbidden states. Filters saved server-side by owner; no sensitive tokens in browser local storage. OIDC auth code + PKCE or same-origin BFF with secure HttpOnly session and CSRF protections; choose via ADR before coding. No client-only RBAC.

| Route/page | Required fields / operations |
| --- | --- |
| /setup | wizard stages, prerequisite checks, owner review, resumable safe state |
| /overview | health, incident count, predicted risk, security exposure separate; freshness, links |
| /assets | host/site/role/OS, online status, last seen, version, coverage, search/filter |
| /assets/:id | metrics, hardware/software, services, logs, vulnerabilities, reliability, change timeline, policy |
| /incidents | severity, owner, affected service/asset, recurrence, evidence quality, age, status |
| /incidents/:id | chronology, hypotheses, evidence links, contrary evidence, diagnostic jobs, approvals, verification |
| /predictions | metric, horizon/range, baseline, method, freshness, suggested preventive action |
| /vulnerabilities | CVE/source, impacted component/asset, priority rationale, fixed version, coverage, state |
| /services | objectives, eligible window, current health, dependency graph, probe status |
| /network /databases | scoped adapter views and diagnostic findings |
| /logs | time/query filters, signature counts, scoped evidence, saved views |
| /copilot | question, authorized evidence selection, sources, model health, report draft |
| /reports | IT technical reports, management summaries, delivery and export history |
| /agents /policies | enrollment, revocation, rollout, capability/health, versioned policy |
| /integrations /admin | scopes, health, secret handles, users/roles, retention, backups, audit |

Role matrix: platform admin manages enrollment/config but cannot automatically view all restricted evidence unless assigned; operator views assigned sites/assets and requests read-only diagnosis; security analyst triages findings/scans approved scope; approver authorizes typed remediation independently; manager receives scoped summary only; auditor reads allowed immutable records; tenant admin has no cross-tenant access. Break-glass use explicit MFA, time-limited audited grants. All mutations audit actor, target, scope, before/after revision, result and request ID. No self-approval for high-risk actions.

## 11. Scalability, observability and disaster recovery

At 100 metrics/device/minute and 10 MB raw logs/device/day, 1,000 endpoints produce ~1,667 samples/s, 144M samples/day and 10 GB logs/day; 10,000 -> ~16,667/s, 1.44B/day, 100 GB/day; 100,000 -> ~166,667/s, 14.4B/day, 1 TB/day. These are arithmetic assumptions not validated capacity. At 90-day retention raw logs alone at 100k = 90 TB before index overhead, replicas or compression. Reduce labels, sample, tier storage and measure representative costs. Heartbeats at 30s produce 3,333/s average at 100k; test reconnect burst separately. Avoid global scans/queries; partition by region/tenant/site, bounded graph traversal, per-tenant quotas, worker scaling by queue lag and oldest age, not endpoint count alone. Durable acceptance, retry jitter, disk caps, explicit backpressure, dead letters; never silently drop critical events. Scale API/gateway horizontally; isolate AI workers, query workloads and ingest. Queue acknowledgments after durable processing; measure cross-store replays and restore consistency.

Benchmark tiers 100, 1k, 10k, 50k simulated and 100k aspirational multi-region. Proposed gates at qualified workload: p95 scoped dashboard <2s, p95 ordinary event-to-case <60s, preliminary diagnosis <2m with evidence available, 3x burst, 72h soak, controlled reconnect storm, no cross-tenant leaks, report data loss and recovery. Simulator does not replace OS endpoint tests. Track service health: ingestion rate/error, queue depth/age/redelivery, storage capacity/latency, DB connections, tenant quotas, agent version/coverage, clock drift, scan duration, stale feeds, alert delivery, forecast drift, AI backlog/timeouts. Monitoring platform monitors itself via independent heartbeat/alert destination. RPO/RTO owner-defined; test restores incl PostgreSQL, metrics/log snapshots, PKI/config and rule/model metadata, reconcile queue/inventory, restore in isolated network. Single VM has single failure domain; no HA claim. Backup encryption, off-host copies, key recovery, retention and restoration drill required.

## 12. Security & privacy threat checklist

| Risk | Required mitigation and negative test |
| --- | --- |
| Stolen bootstrap token / cloned machine | scoped one-time token, proof, approval, unique cert, clone conflict and revocation tests |
| Forged identity or replay | mTLS trust, exact scope matching, monotonic revisions, idempotency and digest conflict tests |
| Compromised control plane / update | narrow agent actions, signed policy/update, independent trust root, canary, rollback protection |
| Malicious telemetry / prompt injection | bounded parse/schema, treat logs as data, no AI tool authority, evidence validation and hostile fixtures |
| Cross-tenant access | server scope, composite FK/RLS, separate metric/log scope, cache/export/SSE/AI tests |
| Scanner path escape or SSRF | approved paths, symlink containment, allowlisted destinations, safe redirects, fixed typed args |
| Secrets and employee privacy | minimal telemetry, redaction, retention, no screen/keys/browser/call contents, raw dumps local |
| DoS or disk exhaustion | payload/decompression bounds, per-identity quotas, spool/queue/storage caps, backpressure and load tests |
| Unsafe remediation | off by default; typed runbook, independent approval, expiry/hash, precondition, dry-run where feasible, rollback and verify |
| Supply chain | pinned versions/digests, SBOM, CVE/license review, signing, isolated build/test keys |

No automatic production system changes during diagnosis; only explicitly approved actions under dedicated policy. Production infrastructure testing requires explicit scope and authorization.

## 13. Delivery work packages and traceability

| WP | Exit deliverable | Baseline requirements / tests |
| --- | --- | --- |
| WP0 contracts | ADRs, threat model, OS matrix, schema, CI, lab PKI | NFR-01–04, T-07–10 |
| WP1 secure foundation | service install, enrollment, durable heartbeat, policy and revocation, minimal UI | FR-01–02,04,07; T-01,02,04,07,08 |
| WP2 Windows reliability | collectors, evidence timeline, reboot rules, case report, alerts, resource benchmarks | FR-03,08,10,12–13,17–20; T-02,05,11,12,16–18 |
| WP3 vulnerability | discovery, SBOM, advisory import and findings | FR-05–06; T-03,09 |
| WP4 prediction and fleet | baselines, forecasts, regression cohorts, recovery | FR-14–15; T-13,14 |
| WP5 service intelligence | topology, synthetics, network/DB/log, incident war room, wallboard, AD | FR-09,21–26,32,34; T-05,19–24,30,32 |
| WP6 local AI | constrained retrieval, evidence-backed reports and copilot, fallback | FR-10,16,33; T-06,15,31 |
| WP7 advanced adapters | traces, containers, hypervisor/cloud, power and voice | FR-27–31; T-25–29 |
| WP8 approved remediation | typed jobs, approval and verification, rollback | FR-11,17; T-06,12 |
| WP9 release qualification | independent security, representative benchmark, restore, support matrix, license | all applicable FR/NFR and T-01–32 |

Every work package needs code reference, automated/manual test results, measured environment, known limitations and approver. A feature is not complete because a UI or architecture document exists. Start with one Windows lab device and known synthetic fixtures; migrate from lab POC endpoints /v1/heartbeat and /v1/agents to production routes only after reviewing existing code. Then expand to approved 10–20-device pilot and validate 100-device simulation; no live changes without approval. Existing Zabbix/Wazuh optional bridge agents must not be removed until replacement coverage and safety validated. No implementation/test execution was performed in this revision.

## 14. Open decisions and dependency register

Approval needed: product name; exact OS builds/architectures; first pilot scope and hardware; network routes and PKI custody; retention/privacy and manager reporting access; initial DB/search/queue deployment; OIDC session design; exact versions and licenses; code-signing certificate; required adapters and credentials; AI model/hardware and offline feed update mechanism; forecast thresholds and resource budgets; RPO/RTO; notification integrations; distribution/commercial model. Keep these as explicit proposed ADRs, not silent commitments. Dependency review checks upstream security support, transitive licenses, offline availability, architecture compatibility and upgrade test. No claim of permanently free hosting or signing. Nexvanta and Hostinger are functional references only.

## 15. Reference register

Reviewed public documentation for specific implementation semantics (4 December 2026); verify again against selected versions. Other platform choices remain design proposals.

- Microsoft unexpected reboot event correlation: https://learn.microsoft.com/en-us/troubleshoot/windows-server/performance/troubleshoot-unexpected-reboots-system-event-logs
- Microsoft Kernel-Power Event 41 limitations: https://learn.microsoft.com/en-us/troubleshoot/windows-client/performance/event-id-41-restart
- Windows Update Agent API: https://learn.microsoft.com/en-us/windows/win32/api/_wua/
- JetStream durability/delivery: https://docs.nats.io/concepts/jetstream
- OpenTelemetry signals and tracing: https://opentelemetry.io/docs/concepts/signals/ ; https://opentelemetry.io/docs/concepts/signals/traces/
- Trivy SBOM and vulnerability scanning: https://trivy.dev/docs/latest/target/sbom/ ; https://trivy.dev/docs/latest/guide/scanner/vulnerability/
- Upstream reference locations (version validation pending): https://www.postgresql.org/docs/ ; https://docs.victoriametrics.com/ ; https://docs.opensearch.org/ ; https://www.keycloak.org/documentation ; https://github.com/shirou/gopsutil ; https://ollama.com/ ; https://www.cisa.gov/known-exploited-vulnerabilities-catalog
