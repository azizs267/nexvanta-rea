# Enterprise Observability & Security Platform — UI/UX Design Specification
EOP-UI-001 | v0.6 | 4 December 2026 | Proposed; owner approval pending

Companion to EOP-SOT-001 v0.6 and TECHNICAL_DESIGN_v0.5.md. This is a screen and interaction contract, not a deployed frontend. All 34 existing FR, 4 NFR and 32 acceptance tests remain in force. No proprietary Nexvanta interface or source is copied. Examples are synthetic. The owner must approve routes, visual identity, accessibility targets, and new API/schema changes before implementation.

## 1. Experience principles and shell

- Desktop-first React/TypeScript web console, responsive down to 360 CSS px; a single endpoint agent remains unchanged. No end-user desktop application required. Local language-ready resource keys; English default, optional localization after review. Store UTC; display selected site/user timezone with explicit offset in exports and incident timelines.
- Shell: left collapsible navigation, top tenant/site scope selector, asset search, time range, freshness indicator, notifications, profile/help. Breadcrumb, title, description, scope, last refresh and relevant actions on each route. Changing tenant clears caches, subscriptions, draft queries, selected rows and sensitive detail; cancel outstanding requests. Remember non-sensitive preferences only. Never cache tokens or raw evidence in localStorage. OIDC session architecture remains ADR-pending.
- Navigation groups: Intelligence (overview, predictions, incidents, copilot); Infrastructure (assets, network, databases, virtualization, containers, cloud, services, topology, APM, synthetics, logs, power, voice); Security & operations (applications, findings, scans, runbooks, reports); Administration (agents, policies, integrations, rules, users, audit, system). Feature flags hide unsupported modules but permission checks always occur server-side. Wallboard and manager overview are scoped views, not extra privileged applications.
- Proposed visual tokens: neutral surface, blue primary, green recovered, amber warning, red critical, gray unknown, each paired with text/icon. Light/dark theme; 4/8px spacing grid; 14px body default; keyboard focus, skip links, logical tab order, focus restoration after dialogs. Target WCAG 2.2 AA; verify contrast, keyboard, screen reader, reduced motion, accessible tables and chart alternatives. Never encode meaning by color alone. 3D topology optional, 2D accessible list mandatory.
- Layout: >=1280 px sidebar 240 px plus content; 768–1279 collapsible sidebar, stacked grids; smaller screens drawer and single-column cards. Large tables horizontally scroll inside labeled region, preserve identity column and use pagination. Charts include text summary, accessible table, units and visible gaps. No automatic animation that obscures critical evidence.

## 2. Common screen contract

Every screen below inherits: tenant/site/asset authorization; server-side cursor pagination (25 default, 100 maximum proposed), stable sort with unique tiebreaker, search debounce 300 ms (proposed), shareable non-sensitive filters, loading skeleton, true empty vs no matching filters, partial data, stale data, unavailable data, permission denied, retryable error with request ID, cancelled and disabled-feature states. Never replace missing data with zero; distinguish not supported / not configured / no permission / collection failed / stale / observed. Show last successful observation, ingestion lag, source, coverage and applicable freshness policy. Freshness thresholds derive from collector cadence and documented grace; device sleep/maintenance differs from confirmed failure. Connection loss displays a banner; SSE reconnect with cursor or full refresh if expired. No flashing or unbounded automatic refresh. Export respects the same authorization, filter, redaction, retention and row limits; large exports asynchronous; log audit and expire download.

Actions: server validates permission and scope, validates schema, uses revision/If-Match for conflicting mutations and idempotency keys for jobs; errors map to field errors, re-authentication, denied/not found, conflict requiring refresh, retry-after and unavailable. Never automatically retry uncertain side effects. High-risk changes require exact scope preview, approval policy, reason, expiry, payload hash and independent approver; remediation remains disabled before release gate. Destructive actions distinguish deactivate, revoke, delete, retain and rollback. All mutation results show server-confirmed state and audit reference. Do not display unauthorized object names/counts in denial messages. No access-control enforcement solely via UI.

Roles: V scoped viewer; O operations engineer; S security analyst; A platform/tenant administrator within granted scope; P independent approver; M scoped business manager (summaries only); U auditor (read-only scoped records). Roles are shorthand, not hardcoded UI grants. Permission + tenant + site + resource + evidence sensitivity must be checked for each query and mutation. A is not an automatic evidence superuser. V does not imply raw logs. M has no employee-level/raw evidence unless separate approved role; U cannot mutate. All screens have accessible help explaining required data, permission, limits and interpretation.

## 3. Screen registry and interaction contracts

Routes are frontend proposals. API paths under /api/v1 are existing v0.5 contracts where noted; all others are proposed extensions, not existing endpoints. Screen IDs are stable. Each screen includes layout, fields, filters, actions and special states; global states in §2 apply.

### UI-01 — First-time setup wizard

| Contract | Specification |
| --- | --- |
| Route / roles | `/setup` / A |
| Traceability | FR-01,02,07; NFR-01,03 |
| Layout and fields | Step rail, prerequisite cards, scoped form, review and completion checklist; stage status, free disk, TLS, clock, DB, queue, identity and connectivity |
| Filters | Stage and validation result |
| User actions | Validate, save draft, resume, review, apply approved config, retry failed stage |
| Screen-specific states | Blocked prerequisite stops dependent stage; interrupted setup resumes safely; recovery access remains available |
| API resource(s) | NEW setup/status, setup/validate, setup/apply |

### UI-02 — Command center

| Contract | Specification |
| --- | --- |
| Route / roles | `/overview` / V,O,S,A,M |
| Traceability | FR-07,10,13–16,20,32 |
| Layout and fields | KPI strip, incident/risk feed, service health, exposure and freshness charts; affected services, owner, severity and evidence quality |
| Filters | Tenant/site, time, criticality, service, department if allowed |
| User actions | Drill into incidents/predictions/assets; acknowledge with grant; save view |
| Screen-specific states | Show denominator/coverage, stale vs unknown, no artificial health score; role-specific aggregate |
| API resource(s) | dashboard; NEW health-summary |

### UI-03 — Asset explorer

| Contract | Specification |
| --- | --- |
| Route / roles | `/assets` / V,O,S,A |
| Traceability | FR-02–04,07 |
| Layout and fields | Inventory grid; asset ID, hostname, kind, OS, site, owner, criticality, status, agent version, last seen, coverage |
| Filters | OS, site, kind, lifecycle, owner, health, agent, tags |
| User actions | Open asset, compare, export, request identity review |
| Screen-specific states | Duplicate conflict, pending enrollment, agentless, stale, sleeping, maintenance |
| API resource(s) | assets; NEW asset-identity-conflicts |

### UI-04 — Asset overview

| Contract | Specification |
| --- | --- |
| Route / roles | `/assets/:id` / V,O,S,A |
| Traceability | FR-03,04,08,12,18 |
| Layout and fields | Header and status; tabs Overview, Performance, Reliability, Changes, Logs, Software, Vulnerabilities, Services, Policy, Jobs; active alerts, inventory snapshot and linked services |
| Filters | Time range and collector |
| User actions | Open related evidence, request read-only diagnostics if authorized, assign owner with grant |
| Screen-specific states | Unsupported sensors, stale agent, clock skew and data gaps displayed separately |
| API resource(s) | assets/{id}, assets/{id}/metrics, assets/{id}/reliability; NEW asset-tabs |

### UI-05 — Performance explorer

| Contract | Specification |
| --- | --- |
| Route / roles | `/assets/:id/performance` / O |
| Traceability | FR-03,14,18 |
| Layout and fields | CPU/RAM/disk/network charts, percentile and sampling resolution, process resource top table; metric unit, baseline and coverage |
| Filters | Time, process, metric, granularity |
| User actions | Zoom, compare baseline, link evidence, create case draft |
| Screen-specific states | Missing samples not interpolated as fact; high-cardinality limits; no command-line secrets |
| API resource(s) | assets/{id}/metrics |

### UI-06 — Reliability & restart diagnosis

| Contract | Specification |
| --- | --- |
| Route / roles | `/assets/:id/reliability` / O |
| Traceability | FR-12,13,17–19 |
| Layout and fields | Boot sessions, restart counts by classification, crash signatures, reliability timeline, updates, drivers, pre-incident history, confidence and diagnosis history |
| Filters | Time, boot, failure type, signature, provider |
| User actions | Open case, request typed evidence collection, compare related devices, generate report |
| Screen-specific states | Event 41 alone => unexpected shutdown/unknown cause; missing dump, sensor and log gaps explicit |
| API resource(s) | assets/{id}/reliability; diagnostic-jobs; incidents/{id}/diagnosis |

### UI-07 — Change intelligence

| Contract | Specification |
| --- | --- |
| Route / roles | `/assets/:id/changes` / O,S |
| Traceability | FR-12,15 |
| Layout and fields | Change timeline; installed package/driver/update, before/after version, source, observed timestamp, uncertainty |
| Filters | Change type, time, source, version |
| User actions | Compare cohorts, link change to incident as hypothesis |
| Screen-specific states | Unknown installation time and partial inventory distinguished; temporal association not proof |
| API resource(s) | NEW assets/{id}/changes |

### UI-08 — Employee experience

| Contract | Specification |
| --- | --- |
| Route / roles | `/assets/:id/experience` / O,M scoped aggregate |
| Traceability | FR-18,20 |
| Layout and fields | Boot/login percentile, hangs, responsiveness trend, coverage and device health; management aggregate |
| Filters | Time, OS, site, approved department |
| User actions | Investigate slow boot/login, export permitted summary |
| Screen-specific states | No user content, keystrokes, screen capture, browser history or productivity scoring; opt-in policy and cohort minimum |
| API resource(s) | NEW experience |

### UI-09 — Proactive warnings

| Contract | Specification |
| --- | --- |
| Route / roles | `/predictions` / O,M summary |
| Traceability | FR-14,15,20 |
| Layout and fields | Current metric, threshold, forecast horizon, range, model/rule version, confidence rationale, evidence coverage, lead time, impact, action |
| Filters | Risk, site, horizon, service, metric, state |
| User actions | Open forecast, acknowledge, create incident, dismiss with reason, monitor after fix |
| Screen-specific states | Insufficient baseline, drift, expired prediction, unknown confidence; warning is not an incident |
| API resource(s) | predictions; NEW predictions/{id}, prediction-actions |

### UI-10 — Forecast detail

| Contract | Specification |
| --- | --- |
| Route / roles | `/predictions/:id` / O |
| Traceability | FR-14,17 |
| Layout and fields | Historical/forecast chart with uncertainty band and gaps, inputs, baseline window, method, validation and alternatives |
| Filters | Metric resolution and observed time window |
| User actions | Inspect source, approve preventive investigation, mark outcome |
| Screen-specific states | No unsupported exact failure date; retain original forecast and eventual outcome |
| API resource(s) | predictions; NEW predictions/{id}, forecast-outcomes |

### UI-11 — Incident center

| Contract | Specification |
| --- | --- |
| Route / roles | `/incidents` / O,S,M summary |
| Traceability | FR-07,13,17,20,26 |
| Layout and fields | Queue grid; severity, status, incident ID, affected asset/service, owner, age, recurrence, evidence quality, SLA clock |
| Filters | Severity, state, owner, service, site, time |
| User actions | Acknowledge, assign, open, export; bounded bulk acknowledgment with preview |
| Screen-specific states | Deduped cases retain linked events; maintenance suppressed notifications remain auditable |
| API resource(s) | incidents; incidents/{id}/acknowledge, assign |

### UI-12 — Incident war room

| Contract | Specification |
| --- | --- |
| Route / roles | `/incidents/:id` / O,S,P scoped |
| Traceability | FR-13,15–17,19,26 |
| Layout and fields | Summary, impact, timeline, hypotheses, evidence drawer, related incidents, owner, discussion, diagnostic jobs, approvals, verification and postmortem tabs |
| Filters | Timeline kind, source, event time, evidence confidence |
| User actions | Assign, annotate, request typed diagnostics, propose runbook, review, resolve after verification, reopen |
| Screen-specific states | Unverified cause, conflicting evidence, expired raw evidence, jobs pending, verification fails |
| API resource(s) | incidents/{id}, incidents/{id}/diagnosis, diagnostic-jobs; NEW incident-transition/comments/postmortem |

### UI-13 — Technical diagnosis report

| Contract | Specification |
| --- | --- |
| Route / roles | `/incidents/:id/diagnosis` / O,S |
| Traceability | FR-10,13,16,17,19 |
| Layout and fields | Immutable revision; symptom, coverage, timeline, ranked hypotheses, supporting/contrary evidence, unknowns, tests, recommendation, rollback, verification, rule/model/version |
| Filters | Report revision, evidence category |
| User actions | Open scoped source, request refresh, correct via new revision, export |
| Screen-specific states | LLM unavailable deterministic report; citations invalid => draft not verified; no invented percentages |
| API resource(s) | incidents/{id}/diagnosis; NEW diagnosis-revisions |

### UI-14 — Fleet-wide correlation

| Contract | Specification |
| --- | --- |
| Route / roles | `/fleet` / O,S |
| Traceability | FR-15 |
| Layout and fields | Cohort comparison by update/driver/config; affected/eligible counts, exposed/unexposed rates, time window, confounders, missing data |
| Filters | Change, OS, hardware family, site, time |
| User actions | Inspect cohorts, create investigation, recommend pause (not execute) |
| Screen-specific states | No suitable control group, low samples, association not causation; no automatic rollout stop |
| API resource(s) | NEW fleet/cohorts, fleet/correlations |

### UI-15 — AI Copilot

| Contract | Specification |
| --- | --- |
| Route / roles | `/copilot` / O,S,M restricted |
| Traceability | FR-10,16,33 |
| Layout and fields | Scope selector, question composer, structured answer, references, uncertainty, model health, evidence time range, draft action panel |
| Filters | Authorized sites, assets, case and time |
| User actions | Ask, inspect evidence, cancel, draft case/runbook (separate confirmation) |
| Screen-specific states | No model, timeout, insufficient evidence, hostile log text, denied source; no raw unrestricted prompt/tool execution |
| API resource(s) | copilot/queries; NEW copilot/queries/{id}, cancel |

### UI-16 — Business service catalog

| Contract | Specification |
| --- | --- |
| Route / roles | `/services` / V,O,M |
| Traceability | FR-21,22,26 |
| Layout and fields | Service owner, criticality, status, objectives, dependencies, current incidents and availability denominator |
| Filters | Site, owner, criticality, state |
| User actions | Open, configure service with grant, inspect objective |
| Screen-specific states | Unknown dependency and insufficient probe coverage do not count as healthy |
| API resource(s) | services; NEW service-config |

### UI-17 — Service health & SLO

| Contract | Specification |
| --- | --- |
| Route / roles | `/services/:id` / V,O,M |
| Traceability | FR-21,22,26 |
| Layout and fields | Availability, latency, error budget, eligible window, probes, dependency health, impact and incident timeline |
| Filters | Objective, time, site |
| User actions | Open probe/incident, propose maintenance, configure objectives with grant |
| Screen-specific states | Maintenance exclusion shown; unknown measurement not success; SLO policy version visible |
| API resource(s) | services; NEW services/{id}/slo, probes |

### UI-18 — Dependency topology

| Contract | Specification |
| --- | --- |
| Route / roles | `/topology` / O,V scoped |
| Traceability | FR-21,23,27 |
| Layout and fields | 2D graph, accessible dependency table, node health, edge type/source/confidence/freshness, impact pane |
| Filters | Service, site, hop count, relation, freshness |
| User actions | Expand bounded neighbors, filter, propose manual edge, inspect source |
| Screen-specific states | Cycle, stale edge, unknown relationships, truncated graph; no inferred edge treated as certain |
| API resource(s) | topology; NEW topology/edges |

### UI-19 — Synthetic monitoring

| Contract | Specification |
| --- | --- |
| Route / roles | `/synthetics` / O,A |
| Traceability | FR-22 |
| Layout and fields | Probe list, approved target alias, site, cadence, last outcome, latency, eligibility, expiry, next run |
| Filters | Probe type, site, health, service |
| User actions | Create/edit with permission, validate approved target, run scoped check, pause |
| Screen-specific states | Credential references only; SSRF blocks, unsupported probe, maintenance, timeout |
| API resource(s) | NEW probes, probes/{id}/results, probe-jobs |

### UI-20 — Network intelligence

| Contract | Specification |
| --- | --- |
| Route / roles | `/network` / O |
| Traceability | FR-09,23 |
| Layout and fields | Device list, interfaces, reachability, utilization/errors, loss/jitter, discovery provenance and topology |
| Filters | Site, device, interface, health, time |
| User actions | Inspect device, create discovery request for approved scope, diagnose flap |
| Screen-specific states | Unreachable collector vs device; SNMP auth failure, estimated/unsupported metric |
| API resource(s) | NEW network/devices, network/interfaces, discovery-jobs |

### UI-21 — Database intelligence

| Contract | Specification |
| --- | --- |
| Route / roles | `/databases` / O |
| Traceability | FR-08,24 |
| Layout and fields | Engine/instance, connections, waits, locks, deadlocks, query fingerprints, latency, replication and capacity |
| Filters | Engine, instance, time, wait type |
| User actions | Inspect blocking chain, link evidence, request approved read-only snapshot |
| Screen-specific states | Restricted query text and parameters redacted; no query termination by default |
| API resource(s) | NEW databases, databases/{id}/diagnostics |

### UI-22 — Log intelligence

| Contract | Specification |
| --- | --- |
| Route / roles | `/logs` / O,S |
| Traceability | FR-08,25 |
| Layout and fields | Search and time filter, normalized events, signature groups, frequency trend, source and evidence drawer |
| Filters | Time, asset, provider, severity, signature |
| User actions | Search bounded syntax, save view, attach redacted evidence |
| Screen-specific states | Partial source/index unavailable, dropped records, retention expiry, query limit |
| API resource(s) | NEW logs/search, logs/signatures |

### UI-23 — Application performance

| Contract | Specification |
| --- | --- |
| Route / roles | `/apm` / O |
| Traceability | FR-27 |
| Layout and fields | Service map, request rate/error/latency, trace list, span waterfall, dependency timing and sampling |
| Filters | Service, endpoint template, status, duration, trace ID |
| User actions | Open trace, correlate with case, compare deployments |
| Screen-specific states | Missing instrumentation, sampling gaps, unsupported runtime; secrets redacted |
| API resource(s) | NEW apm/services, apm/traces |

### UI-24 — Container intelligence

| Contract | Specification |
| --- | --- |
| Route / roles | `/containers` / O |
| Traceability | FR-28 |
| Layout and fields | Cluster/namespace/workload, pod restarts, OOM, scheduling, rollout revision, saturation, evidence |
| Filters | Cluster, namespace, workload, state |
| User actions | Inspect rollout, link incident, read-only diagnostics |
| Screen-specific states | RBAC restricted namespace, partial telemetry, deleted pod history |
| API resource(s) | NEW containers/workloads, containers/events |

### UI-25 — Virtualization intelligence

| Contract | Specification |
| --- | --- |
| Route / roles | `/virtualization` / O |
| Traceability | FR-29 |
| Layout and fields | Hypervisor, cluster, guest mapping, datastore, contention, capacity, health |
| Filters | Platform, host, cluster, site |
| User actions | Inspect host/VM, compare guest/host, recommend capacity change |
| Screen-specific states | Unmapped guest, unsupported vendor counter; no power actions |
| API resource(s) | NEW virtualization/hosts, virtualization/vms |

### UI-26 — Cloud intelligence

| Contract | Specification |
| --- | --- |
| Route / roles | `/cloud` / O,M summary |
| Traceability | FR-29 |
| Layout and fields | Account/project, resource, health, cost period/currency, cost evidence and right-sizing recommendations |
| Filters | Provider, region, service, billing period |
| User actions | Inspect resource, export scoped report, recommend optimization |
| Screen-specific states | Missing billing grants, estimated vs invoiced cost, delayed data; no provisioning |
| API resource(s) | NEW cloud/resources, cloud/costs |

### UI-27 — Power & environmental health

| Contract | Specification |
| --- | --- |
| Route / roles | `/power` / O |
| Traceability | FR-30 |
| Layout and fields | UPS/PDU, battery status, runtime estimate, power load, temperature, data source and freshness |
| Filters | Site, device, sensor, risk |
| User actions | Open evidence, correlate with outages, recommend check |
| Screen-specific states | Sensor unsupported, estimated energy/PUE vs measured; no power control |
| API resource(s) | NEW power/devices, power/metrics |

### UI-28 — VoIP quality

| Contract | Specification |
| --- | --- |
| Route / roles | `/voice` / O |
| Traceability | FR-31 |
| Layout and fields | SIP service, jitter, latency, packet loss, estimated MOS, sample coverage and site |
| Filters | Site, trunk, time, quality state |
| User actions | Investigate quality trend, open correlated incident |
| Screen-specific states | No call audio/content; no identity-level call inspection by default; model input missing => MOS unknown |
| API resource(s) | NEW voice/quality |

### UI-29 — Application & software inventory

| Contract | Specification |
| --- | --- |
| Route / roles | `/applications` / O,S |
| Traceability | FR-03,05,06 |
| Layout and fields | Ecosystem, application, deployed version, component count, asset, approved root alias, SBOM digest, scan coverage |
| Filters | Ecosystem, version, site, asset, freshness |
| User actions | Open deployment/SBOM, request approved scan |
| Screen-specific states | Incomplete manifest, compiled bundle without SBOM, unsupported ecosystem |
| API resource(s) | NEW applications, applications/{id}/sbom |

### UI-30 — Vulnerability center

| Contract | Specification |
| --- | --- |
| Route / roles | `/vulnerabilities` / S,O scoped |
| Traceability | FR-05,06,07 |
| Layout and fields | Findings grid, CVE, affected asset/component/version, fix, CVSS source/version, known exploited status, priority rationale, scan/feed freshness |
| Filters | Severity, priority, status, ecosystem, owner, asset |
| User actions | Triage, assign, propose exception with expiry, request rescan, export |
| Screen-specific states | No fix, feed stale, partial scan, disputed match; not scanned is not safe |
| API resource(s) | findings; NEW findings/{id}, finding-actions |

### UI-31 — Finding detail

| Contract | Specification |
| --- | --- |
| Route / roles | `/vulnerabilities/:id` / S,O scoped |
| Traceability | FR-06,17 |
| Layout and fields | Advisory references, affected version range, match evidence, impact, remediation alternatives, history and exception expiry |
| Filters | Evidence/source revision |
| User actions | Open advisory, request verification scan, propose exception, attach ticket |
| Screen-specific states | Unsupported version comparison, withdrawn advisory, stale evidence; closure only with valid verification |
| API resource(s) | findings; NEW findings/{id}, finding-exceptions |

### UI-32 — Scan jobs

| Contract | Specification |
| --- | --- |
| Route / roles | `/scans` / S,A |
| Traceability | FR-05,06,17 |
| Layout and fields | Job ID, approved root/profile, target, state, progress (known or indeterminate), start/end, coverage, errors, resource budget |
| Filters | Status, target, type, time |
| User actions | Request, cancel where supported, review result and rerun authorized scope |
| Screen-specific states | Queued/offline target, partial result, timeout, expired job; no arbitrary path input |
| API resource(s) | scans, scans/{id}; NEW scans/{id}/cancel |

### UI-33 — Runbooks & remediation

| Contract | Specification |
| --- | --- |
| Route / roles | `/runbooks` / O,P,A scoped |
| Traceability | FR-11,17,19 |
| Layout and fields | Versioned approved catalog, typed inputs, target eligibility, risks, rollback, expiry and execution status |
| Filters | Type, state, target, approver |
| User actions | Propose action, dry-run if supported, cancel before execution, verify |
| Screen-specific states | Feature disabled until gate; unknown outcome requires reconcile; no unrestricted shell |
| API resource(s) | remediations; NEW runbooks, remediation-status |

### UI-34 — Independent approvals

| Contract | Specification |
| --- | --- |
| Route / roles | `/approvals` / P |
| Traceability | FR-11,17; NFR-01 |
| Layout and fields | Requestor, target, exact payload/hash, action version, risk, expiry, preconditions and rollback |
| Filters | State, risk, site, time |
| User actions | Approve or deny with reason after re-auth when required |
| Screen-specific states | Self-approval blocked; changed hash/expired request invalid; permission revoked |
| API resource(s) | remediations/{id}/approve; NEW approvals, reject |

### UI-35 — Report center

| Contract | Specification |
| --- | --- |
| Route / roles | `/reports` / O,S,M,U scoped |
| Traceability | FR-16,17,20 |
| Layout and fields | Template, audience, scope, time range, status, data freshness, owner, artifact expiry |
| Filters | Report type, period, audience, state |
| User actions | Preview, generate async, export, schedule with grant, revoke link |
| Screen-specific states | Partial coverage stated; revoked or expired export denied; manager redaction |
| API resource(s) | NEW reports, report-jobs, report-schedules |

### UI-36 — Executive overview

| Contract | Specification |
| --- | --- |
| Route / roles | `/management` / M |
| Traceability | FR-20,21,32 |
| Layout and fields | Business service health, affected departments, incident age, expected recovery range if supported, trends and verified fixes |
| Filters | Authorized service/site, time |
| User actions | Open summary, export authorized aggregate |
| Screen-specific states | No raw event logs, employee rankings or exact unsupported ETA; small cohort suppression |
| API resource(s) | dashboard, services; NEW management-summary |

### UI-37 — NOC wallboard

| Contract | Specification |
| --- | --- |
| Route / roles | `/wallboard` / V,O |
| Traceability | FR-32 |
| Layout and fields | Full-screen high contrast status, critical incidents, service state, predictive risk, freshness and last refresh |
| Filters | Scope, board preset |
| User actions | Select permitted board, mute optional audio, pause refresh |
| Screen-specific states | No secrets/employee identities; reconnect banner; no auto-acknowledgment |
| API resource(s) | dashboard, stream; NEW wallboard-presets |

### UI-38 — Agent management

| Contract | Specification |
| --- | --- |
| Route / roles | `/agents` / A,O read |
| Traceability | FR-01,02,04 |
| Layout and fields | Device, asset, OS, certificate status, enrollment, version, policy rev, last seen, spool lag, health, capability |
| Filters | OS, version, site, state, policy |
| User actions | Generate scoped enrollment, revoke, approve staged rollout, quarantine, inspect health |
| Screen-specific states | Clone conflict, expired cert, disconnected agent, rollout failure; never reveal private key |
| API resource(s) | NEW agents, enrollments, agent-rollouts, agent-revoke |

### UI-39 — Monitoring policies

| Contract | Specification |
| --- | --- |
| Route / roles | `/policies` / A |
| Traceability | FR-01,03,08,19 |
| Layout and fields | Version, assignment, precedence, cadence, enabled collectors, scan roots, privacy, resource limits and signature state |
| Filters | Role/site, revision, state |
| User actions | Draft, validate impact, publish with grant, canary, revert via new version |
| Screen-specific states | Conflicting scope, unsupported module, stale policy, signature failure |
| API resource(s) | NEW policies, policy-assignments, policy-publish |

### UI-40 — Integration manager

| Contract | Specification |
| --- | --- |
| Route / roles | `/integrations` / A |
| Traceability | FR-09,24,27–31,34 |
| Layout and fields | Adapter, approved scope, version, credential reference, capability, health, lag and last test |
| Filters | Type, site, state |
| User actions | Configure, validate, test connectivity within scope, disable |
| Screen-specific states | Secret redaction, failed test, incompatible version, no unauthorized network scan |
| API resource(s) | NEW integrations, integration-test |

### UI-41 — Diagnostic rule registry

| Contract | Specification |
| --- | --- |
| Route / roles | `/rules` / A,O read |
| Traceability | FR-19 |
| Layout and fields | Rule ID, version, trigger, prerequisites, supported OS, fixture status, severity, confidence and rollout |
| Filters | Rule domain, version, enabled |
| User actions | Draft parameters, test fixtures, publish approved version, disable with audit |
| Screen-specific states | No executable script editing; failed test blocks release; model unavailable not rule failure |
| API resource(s) | NEW rules, rule-tests, rule-publish |

### UI-42 — Identity and permissions

| Contract | Specification |
| --- | --- |
| Route / roles | `/admin/access` / A,U read |
| Traceability | FR-07; NFR-01 |
| Layout and fields | Users, groups, IdP mapping, roles, site/tenant grants, effective permission preview and expiry |
| Filters | Role, group, scope, state |
| User actions | Grant/revoke permitted rights, test mapping, review break-glass |
| Screen-specific states | Prevent lockout; no self-escalation or tenant crossing; revoke active sessions |
| API resource(s) | NEW access/users, access/role-bindings |

### UI-43 — Audit explorer

| Contract | Specification |
| --- | --- |
| Route / roles | `/admin/audit` / U,A scoped |
| Traceability | FR-07; NFR-01 |
| Layout and fields | Actor, action, target, result, time, revision, request ID, integrity status |
| Filters | Actor, action, scope, outcome, time |
| User actions | Inspect redacted record, export allowed subset |
| Screen-specific states | Integrity check failure prominently shown; append-only, no edits |
| API resource(s) | audit-logs |

### UI-44 — Platform operations

| Contract | Specification |
| --- | --- |
| Route / roles | `/admin/system` / A |
| Traceability | NFR-01–04 |
| Layout and fields | Storage, ingestion lag, queue depth, backups, feed age, certificates, AI health, service status, clock, release version |
| Filters | Component, site, time |
| User actions | Configure retention with review, test backup/restore in lab, import verified offline feeds, inspect job health |
| Screen-specific states | Disk saturation, failed backup, stale feed, degraded AI; monitoring independent of AI |
| API resource(s) | NEW system/health, retention, backups, feeds, imports |

### UI-45 — Notification routing

| Contract | Specification |
| --- | --- |
| Route / roles | `/admin/notifications` / A,O scoped |
| Traceability | FR-07,17,20 |
| Layout and fields | Route, severity, audience, maintenance, escalation, dedup, delivery status, channel credential alias |
| Filters | Channel, site, state |
| User actions | Validate, test authorized destination, configure routing, acknowledge delivery failure |
| Screen-specific states | Retry exhausted, destination disabled, privacy redaction; no secret in UI |
| API resource(s) | NEW notifications/routes, notifications/deliveries |

### UI-46 — Personal notifications

| Contract | Specification |
| --- | --- |
| Route / roles | `/notifications` / V,O,S,A,M,U scoped |
| Traceability | FR-07,17,20 |
| Layout and fields | Notification, linked scoped case, status, time, severity, delivery state |
| Filters | Unread, time, severity |
| User actions | Mark read, open case, adjust personal preferences within policy |
| Screen-specific states | Access revoked hides target; reading does not acknowledge incident |
| API resource(s) | NEW notifications/inbox, notification-read |

### UI-47 — Global authorized search

| Contract | Specification |
| --- | --- |
| Route / roles | `/search` / V,O,S,A,M,U scoped |
| Traceability | FR-04,07,25,33 |
| Layout and fields | Results grouped by assets/services/cases/findings/docs within permissions; entity type, title, freshness |
| Filters | Type, time, tenant/site |
| User actions | Open allowed result, refine query |
| Screen-specific states | No cross-tenant counts or autocomplete leakage; search unavailable fallback to scoped lists |
| API resource(s) | NEW search |

### UI-48 — Asset identity review

| Contract | Specification |
| --- | --- |
| Route / roles | `/admin/identity-conflicts` / A,O scoped |
| Traceability | FR-04 |
| Layout and fields | Candidate records, conflicting identifiers, source, observation, confidence, linked cases and proposed merge |
| Filters | Source, site, state |
| User actions | Approve merge with audit or keep separate, resolve alias conflict |
| Screen-specific states | IP alone not sufficient; prevent cross-tenant merge; retain identity history |
| API resource(s) | NEW asset-identity-conflicts, identity-resolution |

## 4. Critical screen wireframes (text; desktop)

```text
COMMAND CENTER [tenant/site] [time] [freshness] [search] [profile]
+--------------------+-------------------------------------------+
| Navigation         | Incident count | Predictive warnings      |
| Intelligence       | Service health | Exposure | Coverage     |
| Infrastructure     +-------------------------------------------+
| Security           | Actionable feed: priority / why / impact  |
| Operations         | [open case] [open prediction]             |
| Admin              +-------------------------------------------+
|                    | Health trend | Site/service risk matrix   |
+--------------------+-------------------------------------------+
ASSET DETAIL [hostname] [status] [last seen] [policy] [scope]
Tabs: Overview / Performance / Reliability / Changes / Experience
      Software / Vulnerabilities / Logs / Services / Jobs
+-----------------------+----------------------------------------+
| Current resource use  | Active incidents and predicted risks   |
| Inventory + coverage  | Restart timeline and change events     |
| Missing collectors    | Latest diagnosis and evidence links    |
+-----------------------+----------------------------------------+
INCIDENT WAR ROOM [case] [severity] [owner] [state] [revision]
Impact banner | current hypothesis | confidence rationale | gaps
+----------------------+--------------------+-------------------+
| Timeline             | Hypotheses         | Evidence drawer   |
| boot, crash, change  | supporting/against | source/time/hash  |
| comments, jobs       | verification plan  | redacted excerpt  |
+----------------------+--------------------+-------------------+
Actions: acknowledge / assign / diagnose / propose / verify / close
```

## 5. End-to-end interaction flows

### 5.1 Repeated unexpected restart
1. Agent heartbeat resumes after boot; central rule ingests boot session + event 41/6008 where available; dedup by asset/boot and source record. Proposed threshold two unexpected restarts in 24 hours, configurable and validated.
2. Create case and notify owner without waiting for complaint. Command center links incident and reliability timeline. Show unexpected shutdown as observed, not cause.
3. Incident detail displays preceding metrics, WER/bugcheck data, driver and update changes, storage/thermal evidence, data gaps and comparable cohort if available. If required data missing, authorized O requests a typed, bounded read-only collector; no raw command field.
4. Rule engine ranks hypotheses using evidence and counterevidence, then optional local model drafts report referencing valid scoped evidence IDs. Report states unknown if insufficient. Show prior report immutable, revision pending review, method, model version and time.
5. Engineer reviews recommended verification (e.g. dump metadata and vendor driver validation). Any change requires approved runbook and release gate; IT can record external approved fix and evidence without executing from console.
6. Verification window proposed 72h; monitor actual powered-on observation coverage. Offline laptop does not prove recovery. Case closes with owner approval, verification evidence and audit. Recurrence links/reopens according to rule. Manager sees summary of impact and recovery only.

### 5.2 Predictive disk exhaustion
Forecast card includes current value, trend window, threshold, estimated crossing range, method, quality, data gaps, lead time, expiry and suggested investigation. User opens detail, compares historical and forecast series, examines growth and retention. Engineer opens preventive case or dismisses with reason; model records later actual crossing or prevented/unknown outcome separately. No definite failure date. Forecast is distinct from current severity and health.

### 5.3 Fleet regression
Show eligible updated and comparison groups, affected count, numerator/denominator, observation window, change version, comparable hardware/OS and confounding factors. If comparison missing label association uncertain. Create one parent case and child evidence, not repeated notification per device. Pause rollout is recommendation only, unless separate approved feature. No employee ranking.

### 5.4 ERP latency with normal CPU
From business service status open failed synthetic probe, inspect graph path and trace sampling coverage; correlate database wait/lock evidence. Show suspected blocking and missing evidence. Do not kill session or restart database without approval. Verify with improved eligible synthetic latency and database metrics over defined observation window.

### 5.5 Vulnerability lifecycle
Discover approved app deployment -> show component/version evidence -> finding -> review advisory match and fix -> assign/exception with expiry -> authorized remediation outside or inside gated runbook -> complete rescan -> verified fixed only if affected component observed and no longer vulnerable. Partial scans retain unresolved/stale status. Expired exception reopens triage; preserve evidence and audit.

### 5.6 Setup wizard stage contract
| Stage | Required inputs and validation | Exit / failure behavior |
| --- | --- | --- |
| 1 Environment | hostname, timezone, network bind, storage, clock, resource checks | prerequisites report; no production modification before review |
| 2 Storage and transport | approved connection references, TLS trust, queue/storage health, retention proposal | secret write-only; test with bounded timeout |
| 3 Identity | IdP mode, AD federation settings/secret reference, admin group, emergency recovery plan | test OIDC/admin mapping before enabling; protect against lockout |
| 4 Agent trust | CA custody, enrollment scope/expiry, signed package reference, approved site | no plaintext device private key; show certificate metadata |
| 5 Monitoring | asset profile, cadence, approved scan roots, data/CPU limits, privacy | policy validation and canary plan |
| 6 Intelligence | feed source/freshness, offline import, local AI endpoint/model and quotas | optional AI cannot block core telemetry; verify approved source |
| 7 Notifications | approved channels, escalation, quiet/maintenance routing | test redacted delivery to authorized destination |
| 8 Operations | retention, backup location, RPO/RTO proposal, restore test | show missing requirements before production release |
| 9 Review/apply | diff, owner, audit reason, scope, approval | staged apply; resumable operation, compensate safely or mark manual recovery |
| 10 Pilot | download signed package, enroll test device, verify heartbeat, metrics, reliability | explicit pilot status; no automatic production GPO rollout |

## 6. Shared design components and data contract

| Component | Required behavior |
| --- | --- |
| HealthStatus | observed health, online/maintenance/unknown state separate; reason, time, coverage; no binary red/green inference |
| EvidenceLink/Drawer | scoped evidence ID, source/provider, timestamps, digest, redacted excerpt, retention expiry, permissions; fetch on open |
| ConfidenceIndicator | label and rationale, supporting and contrary evidence; no percentage without validated calibration |
| TrendChart | units, aggregation, gaps, sampling, baseline, forecast band, accessible table, data freshness |
| ScopeSelector | authorized tenant/site/service IDs; server validates every request; clear old state on change |
| JobStatus | queued/leased/running/succeeded/failed/cancelled/expired/unknown; known progress or indeterminate; receipt != execution |
| PolicyDiff/ApprovalDialog | old/new revision, affected scope, signed version, risk, reason, expiry, approval, preconditions, rollback |
| DataGrid | server paging/filter/sort, stable IDs, keyboard navigation, scoped bulk operation preview, export limits |
| Timeline | observed_at, received_at, uncertainty/clock skew, event kind, source and case reference; stable order, no causal inference from order |
| ReportViewer | immutable revision, evidence coverage, audience, technical or management mode, generated time, reviewed/verified status and expiry |
| ErrorBoundary | no stack trace/secrets, request ID, retry for safe reads, typed state; isolate failed widgets |

Frontend API standard response proposal: `{data, meta:{request_id, generated_at, data_as_of, coverage, partial, stale, next_cursor}}`; coverage is a typed field per resource with known/unknown counts and source freshness, not a fabricated percentage. Errors follow v0.5 status semantics; include safe code and message. Server computes aggregates and role redaction; browser never queries storage directly. Live updates use authenticated SSE /api/v1/stream with scope and bounded event types; updates invalidate relevant queries, not arbitrary UI instructions. For async requests use accepted job ID, status URL, safe polling/backoff or stream. Initial UI state no data until authorized server response. Query caches keyed by scope, user permission revision, time/filter; no sensitive offline caching.

## 7. Proposed API extension register (implementation pending)

Screen API column names without NEW refer to existing v0.5 endpoint families only where exact operation is present in TDD §5. All NEW labels denote resource families; shorthand does not grant endpoint implementation or authorization. Before frontend integration write exact OpenAPI methods, schema, response/errors, authorization matrix, rate limits, fixture and tests. Use GET for scoped reads; POST for async jobs/typed transitions; PATCH with revision for editable metadata; never mutate on GET. Map gaps to TDD data model first; avoid duplicate stores.

| Family | Primary scope / storage | Contract work |
| --- | --- | --- |
| health-summary, management, wallboard, search, inbox | scoped aggregates, reports, notifications | denominators, small cohort policy, authorization-aware search, presets and read states |
| asset-tabs, changes, experience, identity conflicts | asset/inventory/reliability/identity | capability, confidence, conflict merge ledger, privacy aggregation |
| predictions, fleet, diagnosis revisions, incident transitions, comments, postmortem | forecasts, resolutions, case evidence | versioning, cohort definitions, state transitions, verified closure and immutable reports |
| service/probe/topology/network/database/log/APM/container/hypervisor/cloud/power/voice | adapter and time-series data | adapter version/capabilities, allowlisted query, bounded graph and probe targets, source freshness |
| applications/SBOM, finding exceptions, scan cancellation | SBOM/findings/scans | typed transitions, expiry, partial coverage, digest and cancel semantics |
| runbooks, approvals, remediation-status | typed jobs/approvals | exact hash and approval/expiry, no shell, unknown outcome reconciliation |
| copilot query lifecycle, reports, exports, schedules | diagnostic reports and job metadata | evidence authorization at retrieval and export, cancellation, retention/redaction, audit |
| agents, enrollment, policy, rules, integrations | device/policy/rule/secret refs | signed version, scope, validation, rollout and rollback, secrets write-only |
| setup, access, system, backups, feeds, notification routes | tenant config, access, audits, jobs | resumability, revision, grants, lockout prevention, recovery, offline import integrity, routing tests |

Candidate schema additions (not migrations): setup_runs/steps, saved_views, report_jobs/artifacts/schedules, case_comments/postmortems, finding_exceptions, notification_inbox/preferences, wallboard_presets, identity_resolution_events. Review existing TDD schema first and add tenant-scoped keys, retention, permission and audit fields. UI design does not override the existing source-of-truth transport or schema. No new endpoint automatically approved.

## 8. UI-specific security and privacy

Render event/log/model strings as untrusted text; never raw HTML or arbitrary Markdown links without sanitization. Protect against XSS, CSRF according to chosen session ADR, clickjacking, mixed content, token exposure, SSRF in backend probe/adapter requests, and export formula injection. No sensitive evidence in URL, browser logs or telemetry. Use server-enforced permissions for deep links, exports, cached responses, query parameters, SSE, reports and copilot retrieval; test direct API calls as well as visible UI. Evidence attachment content type/size limits; no executable attachments. Confirm target and action; prohibit unrestricted scripts. Management reports aggregate business impact, not individual employee productivity. Data retention and minimum cohort size require privacy-owner approval. Local AI cannot execute actions or alter evidence. Show provider health and deterministic fallback. Secrets never echoed; device credentials handled by trusted backend/agent, not browser.

## 9. Frontend repository contract and implementation order

```text
web/src/
  app/               # router, auth, scope, feature gates, shell
  features/          # overview, assets, reliability, predictions, fleet,
                     # incidents, copilot, services, topology, adapters,
                     # findings, scans, runbooks, reports, admin
  components/        # shared data grid, status, evidence, timeline, charts
  api/               # generated typed client from approved OpenAPI
  state/             # scoped server cache and transient UI state
  i18n/              # language resources
  styles/            # tokens/themes
  mocks/             # synthetic fixture contracts; explicitly labeled
  tests/             # unit, component, browser workflow, accessibility
```

UI-WP1 shell/setup/basic assets/agents/dashboard, auth and scope; WP2 reliability, case timeline, evidence and reports; WP3 application inventory/findings/scans; WP4 predictions/fleet; WP5 service health/network/database/log/topology/war room/wallboard; WP6 copilot/management reports; WP7 advanced adapters; WP8 gated approvals/remediation; WP9 accessibility, isolation, performance, degraded states and release qualification. Align backend work packages in TDD v0.5. No claim of live UI from mock fixture or screenshot.

## 10. UI acceptance and traceability (additive to T-01–32)

| ID | Test | Expected result | Screens |
| --- | --- | --- | --- |
| UI-T01 | cross-tenant deep link, search, cache, export, SSE, AI | denied/no data or count leakage; switch clears prior scope | all |
| UI-T02 | keyboard/screen reader, contrast, reduced motion, mobile | accessible navigation, forms, grid and chart alternatives; WCAG target review | all |
| UI-T03 | loading, empty, stale, partial, forbidden, timeout | correct distinct state and freshness; never misleading zero | all |
| UI-T04 | setup interruption and bad prerequisite | resumable, no duplicate config, lockout prevented, reviewed apply | UI-01 |
| UI-T05 | event 41 only / repeated crashes / confirmed driver evidence | observed symptom vs hypotheses; evidence gaps; no unsupported definitive cause | UI-06,12,13 |
| UI-T06 | forecast missing baseline and expired risk | unknown/expired, bounds and method; no exact unsupported date | UI-09,10 |
| UI-T07 | regression control group absent | clear association limitation and denominators | UI-14 |
| UI-T08 | AI outage or injected log text | deterministic report works; no unauthorized action, unsafe link or evidence | UI-13,15 |
| UI-T09 | unknown SLO and stale edge | coverage/denominator visible, no green default, graph bounded | UI-16–19 |
| UI-T10 | vulnerability scan partial/stale feed | unresolved/stale, no false closure; exception expiry visible | UI-29–32 |
| UI-T11 | self-approve, altered payload, expiry, unknown execution | reject; reconcile uncertain action, no blind retry | UI-33,34 |
| UI-T12 | manager access/raw evidence/export | only authorized summaries, no raw identifiers/logs | UI-02,08,35–37 |
| UI-T13 | agent revocation/clone/rollback and policy conflict | accurate confirmed status; auditable, no secret display | UI-38,39,48 |
| UI-T14 | offline, expired source and reopened case | gaps visible; closure requires covered verification period | UI-06,11–13 |
| UI-T15 | 100k inventory fixture, bounded queries and graph | server paging; no full dataset load; quota/timeout state | UI-03,18,47 |
| UI-T16 | role grant revoke and session expiry | refresh authorization, stop live stream, no stale sensitive screen | UI-42, all |
| UI-T17 | duplicate job submission/revision conflict | idempotency, refresh/review conflict, confirmed server state | UI-01,32–34,39 |
| UI-T18 | export XSS/formula/secret redaction | safe render and export; scoped artifact expiry | UI-13,22,35,43 |
| UI-T19 | adapter disabled/no sensor/no instrumentation | supported capability/freshness, no fabricated values | UI-20–28,40 |
| UI-T20 | platform unavailable or overloaded | partial dashboard, backoff, no false recovery or endless retries | UI-02,37,44 |

For each test record fixture, role/scope, browser/OS, version, expected and actual result, artifacts, timestamp and reviewer. No UI test has been executed in this revision. Proposed performance target: p95 <=2 seconds for defined standard dashboard queries in measured pilot environment; page interactive and chart render targets need separate baseline; 100k fixture does not establish 100k live endpoint support.

## 11. Open decisions and release gates

Product name, branding, exact frontend library versions, chart/grid licenses, accessibility audit tools, session ADR, locale support, minimum cohort size, health-score formula/denominators, retention, manager grants, report templates, exact OpenAPI, SQL migrations, event schemas and browser support matrix remain pending. UI priority is Windows reliability and actionable diagnostics, then proactive warnings and service intelligence, not decoration. Approved roles and requirements prevail over screen suggestions. Sign-off from product owner, operations, security/privacy and QA required before production. No source code, screenshots of deployed application, dependency installation, live system changes, implementation or benchmark claims are made here.
