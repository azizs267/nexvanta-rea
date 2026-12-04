# Enterprise Observability & Security Platform
Master specification | EOP-SOT-001 | v0.3 | 29 November 2026


Single-agent • Self-hosted • Scalable • Security-first


Architecture baseline for an independent enterprise IT monitoring, vulnerability management and AIOps product. Nexvanta and Hostinger are functional references only; no proprietary implementation is assumed or reproduced.


| Document control | Value |
| --- | --- |
| Version / date | 0.3 / 29 November 2026 |
| Status | Proposed revision; owner approval pending; supersedes earlier drafts only when approved |
| Owner / approver | Product owner and designated security/operations leads (TBD) |
| Scope | Requirements, architecture, interfaces, deployment, security, tests and delivery gates |
| Authority | Once approved, canonical repository Markdown controls; Word is a readable snapshot. |
| Implementation state | Limited lab POC exists; no production release. |


## How to use this document


MUST = mandatory release condition; SHOULD = preferred design; MAY = optional. Proposed targets are not benchmark results. Every change to scope, architecture or security controls requires an approved decision record, updated tests and a version increment.


## Contents


01 Product scope  •  02 Requirements  •  03 Architecture  •  04 Endpoint agent  •  05 Telemetry and APIs  •  06 Data and vulnerability management  •  07 Security  •  08 Scale and sizing  •  09 Deployment and operations  •  10 Quality and release gates  •  11 Roadmap and evidence  •  12 Governance and references  •  13 Proactive reliability & diagnostic intelligence  •  14 Diagnostic engineering & release criteria



# 01 Product scope


Mission: give enterprise IT teams one operational console for infrastructure health, asset inventory, security exposure and controlled incident response. Detect actionable precursors before user complaints where observable; automatically diagnose incidents from evidence, assess business impact and verify recovery. Intelligent diagnosis is core product scope, not an optional chatbot.


## Product boundaries


| In scope | Outside initial scope |
| --- | --- |
| Windows/Linux workstations and servers, AD, DNS, IIS and common web/database workloads | Full EDR replacement, kernel drivers, antivirus replacement |
| Agentless SNMPv3/API monitoring for approved network devices and hypervisors | Unapproved network probing, credential discovery or unrestricted remote shell |
| Application inventory, SBOM, OS/package CVEs, patch posture and security events | Guarantee of zero vulnerabilities or universal coverage of all software |
| NOC/SOC dashboards, alerts, reporting and local AI assistance | Autonomous production remediation and public SaaS in initial releases |


## Users and roles


Platform administrator manages tenants, enrollment and integrations; operations engineer manages health and incidents; security analyst triages findings; asset owner handles assigned remediation; auditor has read-only access to approved records. End users need no interactive agent UI by default.


## Product principles


- One managed installation and one primary persistent agent per supported endpoint. Temporary bounded helper processes are permitted; disclose exceptions and optional tracing instrumentation.

- No mandatory paid subscription for the core self-hosted deployment. Infrastructure, operations, optional feeds, support and certificate costs remain possible.

- Use mature open-source libraries and scanners; independently implement the unified control plane and agent.

- Build for Windows-first pilot and Linux parity; expand to macOS only after a separately approved support matrix.

- Operate on approved systems only, with privacy-minimized telemetry and no unrestricted endpoint command execution.


# 02 Requirements register


All mandatory IDs must have traceable automated or manual verification evidence before the relevant release.


| ID / priority | Requirement and release condition |
| --- | --- |
| FR-01 / P0 | Single signed endpoint package; one primary background service; clean upgrade and uninstall. |
| FR-02 / P0 | Unique device identity, authenticated enrollment, heartbeat and online/offline status. |
| FR-03 / P1 | CPU, memory, disk, network, services, process metadata, OS/hardware/software inventory. |
| FR-04 / P1 | Unified asset ID across endpoints, external engines and agentless collectors; conflicts require review. |
| FR-05 / P1 | Discover applications only in authorized directories; collect version evidence and supported SBOMs. |
| FR-06 / P1 | Normalize OS and application CVEs, patch status, evidence, source freshness and remediation state. |
| FR-07 / P1 | Role-scoped dashboards, alerts, ownership, audit history and deduplicated incidents. |
| FR-08 / P2 | Event logs, file integrity, security posture and AD/DNS/database role profiles. |
| FR-09 / P2 | Site collectors for SNMPv3, syslog and supported hypervisor/device APIs. |
| FR-10 / P1–P3 | Explainable deterministic incident correlation in pilot; local AI-assisted diagnosis, incident memory and read-only copilot required before intelligent production release. See §13. |
| FR-11 / P3 | Typed, approved remediation runbooks; expiry, audit, least privilege, rollback. |
| FR-12 / P1 | Endpoint reliability timeline, restart classification, native crash/event metadata and version/change history; report unknown when evidence is incomplete. |
| FR-13 / P2 | Automatic incident diagnosis, evidence dossier, ranked hypotheses, blast radius and actionable verification steps. |
| FR-14 / P2 | Adaptive baselines, anomaly detection and validated trend forecasts with uncertainty, lead time and alert suppression. |
| FR-15 / P2 | Fleet-wide update/driver/configuration cohort correlation, dependency-aware incident grouping and proactive risk notifications. |
| FR-16 / P3 | Local AI reasoning, scoped knowledge retrieval, verified incident memory, plain-language technical and management reports with evidence references. |
| FR-17 / P2 | Diagnostic case lifecycle, ticket/email notifications, on-demand scoped read-only diagnostic jobs, recovery verification and exports. |
| FR-18 / P2 | Digital employee experience: opt-in privacy-minimized boot/login duration, application hangs and responsiveness indicators, with per-OS support and baseline. |
| FR-19 / P2 | Diagnostic rule registry, versioned evidence contracts, operator-verifiable runbooks and scenario-specific tests; see §14. |
| FR-20 / P2 | Role-scoped executive and engineering reporting, notification routing, acknowledgment, escalation and recovery tracking. |
| NFR-01 / P0 | Tenant/site-aware design, encryption, secure lifecycle, no unrestricted remote shell. |
| NFR-02 / P1 | Bounded buffering, retry with jitter, quotas, idempotent ingestion and data retention. |
| NFR-03 / P2 | Offline core operation with controlled offline feed/update import; documented limitations. |
| NFR-04 / P2 | Scale and availability must meet defined load profiles and recovery targets; see §§08–10. |


P0 = foundation; P1 = pilot; P2 = expanded enterprise monitoring; P3 = advanced functionality. The priority is a proposed implementation order, not completed work.



# 03 System architecture


Adopt a modular monolith initially, with clear component interfaces and separately deployable ingestion and worker processes. Avoid mandatory Kubernetes for the pilot.


## Logical data path


| Layer | Responsibility / proposed component |
| --- | --- |
| Endpoints | Custom Go agent; OS-native APIs; optional bounded scanner worker; one outbound authenticated connection. |
| Site collectors | Optional relay and agentless SNMPv3/API/syslog collector; store-and-forward; per-site quotas. |
| Ingress | HTTPS/mTLS gateway behind load balancer in HA mode; validate identity, schema and quotas; assign tenant from credential. |
| Processing | Durable NATS JetStream when moving beyond lab; separate consumers for inventory, metrics, events and findings. |
| Storage | PostgreSQL for control-plane data; VictoriaMetrics for time series; OpenSearch for searchable logs when justified. |
| Control plane | Go API, scheduler, inventory, findings, policy, alerting, incident and audit modules. |
| Access | React/TypeScript UI; Keycloak OIDC and AD federation; authorization enforced at API and data stores. |
| Intelligence | Trivy/advisory feeds; deterministic rules, adaptive baselines, forecasting, temporal and topology correlation, case store, curated knowledge and local Ollama-compatible reasoning; independent bounded AI queue. See §13. |


## Deployment modes


Lab: one host, loopback endpoints and lab PKI. Pilot: Compose-based deployment with persistent stores, production identity and backups. Enterprise: redundant gateways, durable queue replicas, independent storage clusters, separate workers and site relays. At larger scale, regional partitions feed a federated management layer.


## Transition from existing engines


Zabbix and Wazuh remain optional bridge integrations for capabilities not yet implemented. They are not mandatory endpoint dependencies in the final single-agent design. Only retire their agents after measured coverage, reliability and security parity. OpenTelemetry SDK/collector instrumentation is optional for tracing; its runtime requirements must be documented.



# 04 Endpoint agent contract


One package per OS, one primary service, bounded helpers when needed. Windows MSI and Linux DEB/RPM are planned; the current CLI POC is not a service installer.


| Collector | Default policy / interval |
| --- | --- |
| Heartbeat | 30 seconds; offline after 90 seconds, with grace for sleep and maintenance. |
| CPU/RAM/disk/network/services | 60 seconds; aggregate; avoid high-cardinality labels. |
| Processes | 5 minutes; metadata only, exclude command arguments by default. |
| Software / application discovery | 6 hours; delta sync, approved directory roots, bounded traversal. |
| Hardware / patch assessment | 24 hours; OS-specific supported APIs and freshness metadata. |
| Vulnerabilities | Daily and on relevant inventory/feed changes; central matching preferred. |
| Security logs / file integrity | Event-driven or bounded polling, allowlisted channels and paths. |
| Reliability and diagnostics | Event-driven reboot/crash metadata, WER and reliability records where supported; boot ID, update/driver changes, disk and thermal health where supported; bounded pre-incident telemetry ring; see §13. |
| Policy sync | 5 minutes; signed versioned policy, rollback prevention and expiry. |


## Operating system profiles


Workstations: health, software, patch and security posture; optional USB inventory. Servers: add services, applications and approved integrity paths. DC: read-only AD/DNS/replication checks; no domain-admin credential or automatic directory remediation. Web and DB servers: service-specific checks with least-privilege credentials.


## Endpoint safety requirements


- Native least-privilege service account with isolated privileged helper only when required. Never load arbitrary plugins or scripts from the server.

- Jitter collection schedules, cap scan concurrency and traversal, throttle I/O, pause heavy jobs on battery/pressure; bounded encrypted offline spool.

- Target idle RAM 20–50 MB and average steady-state CPU below 1% on a defined baseline host; heavy scan limits to be validated separately.

- No inbound endpoint port for core communication; outbound 443 by default. Lab port 8443 is not the production default.


# 05 Telemetry & interface contracts


Production API and protocol are proposed; the lab endpoints are separate and must not be mistaken for stable public interfaces.


## Agent protocol


Production messages MUST carry schema version, device identity, unique event/batch ID, sequence, collection time, payload type and payload. Server derives tenant/site from verified device registration, not user-supplied claims. Distinguish event time and receipt time. Acknowledge durable acceptance only after persistence or durable queue commit. Use bounded payload sizes, compression limits, idempotency, retry/backoff with jitter and explicit partial errors.


| Proposed endpoint | Purpose |
| --- | --- |
| POST /agent/v1/enroll | Scoped bootstrap; certificate issuance and enrollment approval. |
| POST /agent/v1/heartbeat | Presence and agent capabilities; server-derived identity. |
| POST /agent/v1/batches | Typed inventory, metrics, events or findings; durable acceptance. |
| GET /agent/v1/policy | Device-scoped signed policy; conditional version retrieval. |
| GET /api/v1/assets | Paginated scoped asset inventory. |
| GET /api/v1/findings | Filtered vulnerability and patch findings with evidence. |
| POST /api/v1/scans | Create approved, rate-limited scan job. |
| GET /api/v1/incidents | Scoped incident list and timeline. |
| GET /api/v1/incidents/{id}/diagnosis | Versioned evidence-linked report with ranked hypotheses and missing evidence. |
| POST /api/v1/diagnostic-jobs | Authorized, typed, read-only diagnostic collection request; no arbitrary commands. |
| GET /api/v1/predictions | Scoped risk forecasts with model version, evidence and uncertainty. |
| GET /api/v1/assets/{id}/reliability | Boot/crash/change timeline and data freshness. |
| POST /api/v1/remediations | Request typed action; separate approval API before dispatch. |
| GET /api/v1/audit-logs | Read-only, scoped audit history. |


## API quality


Maintain OpenAPI and machine-readable agent schemas in the repository; backward-compatible additions within a major version, explicit compatibility matrix, migration and deprecation policy. Test authentication failures, oversized input, invalid schema, duplicate batches, out-of-order events and unauthorized cross-tenant requests. Never log credentials or raw sensitive payloads.



# 06 Data & vulnerability management


Normalize findings without destroying evidence; do not assume a package version alone proves exploitability.


## Authoritative data model


| Entities | Rules |
| --- | --- |
| Tenant, site, asset, asset_identity | Tenant-qualified keys; stable device UUID; external IDs linked with evidence; IP/hostname alone never auto-merge. |
| Application, component, SBOM, deployment | Track package ecosystem, purl where supported, version, path scope, source, observed time and confidence. |
| Advisory, finding, scan_job, scan_result | Track source/version, affected range, fix, evidence, first/last seen, status and stale/unknown distinction. |
| Incident, alert, policy, remediation, audit | Ownership, state changes, idempotency keys, approvals and immutable or tamper-evident events. |
| Boot session, reliability event, change event, diagnostic evidence, hypothesis, report, forecast, baseline, verified resolution | Tenant/asset scoped, source and time provenance, confidence rationale, revision history, model/rule versions, retention, missing data and human verification. |


## Application coverage


Python: lock files and installed package metadata; PHP: Composer; Node/Angular/React/Vue: npm/yarn/pnpm locks or build SBOM; Java: Maven/Gradle/JAR evidence; .NET: NuGet manifests; Go: module metadata and supported binaries; containers: images and OS packages. Windows/Linux OS assessment uses vendor advisories and patch APIs. WordPress core/plugins/themes require separately validated advisory coverage. Compiled assets without provenance are unknown, not clean.


## Finding lifecycle and priority


Discovered → validated/triaged → assigned → remediation planned → fixed pending verification → closed. Allow accepted risk and false-positive states with owner, rationale, expiry and audit. Rescan verifies closure; feed failures or incomplete scans never silently close findings.


Prioritize with CVSS, known exploitation (CISA KEV), exposure, asset criticality and optional EPSS. Preserve each input and rationale. Risk formula remains a tunable proposal, not a CVSS replacement; validate against incident outcomes.



# 07 Security & threat model


Security is a release gate, not a later enhancement. The platform has broad visibility, and agent-control compromise is a material enterprise risk.


| Threat | Mandatory design control |
| --- | --- |
| Rogue or cloned agent | Unique per-device key, scoped enrollment, short-lived certs, rotation, revocation and cloned identity detection. |
| Compromised gateway / server | Separate trust zones, minimum service rights, signed policy and restricted action catalog; isolate update-signing keys. |
| Supply-chain or malicious update | Pinned dependencies, SBOM, signed releases, verified update manifest, anti-rollback and safe recovery. |
| Cross-tenant access | Server-derived tenant context; enforce in every API, queue, cache, index and database query; negative tests. |
| Malicious data and scanner paths | Strict schema/size limits, no shell interpolation, canonical path checks, symlink policy, isolated workers, SSRF controls. |
| Credential exposure | OS-protected endpoint secrets, central secret manager, scoped service accounts, rotation and redaction. |
| Replay / denial of service | Unique batch IDs, replay windows, quotas, rate limits, jitter, circuit breakers and controlled overload. |
| Privacy and AI injection | Collect approved metadata only; redact secrets/PII; restrict retrieval by tenant and ACL; no direct AI execution. |
| Unauthorized remediation | Typed actions only; approval separation, signed scoped jobs, expiry, preconditions, audit and rollback. |


## Trust and privacy


Production PKI design must separate enrollment, agent identity, admin auth and update signing. Verify server identity; never disable certificate validation. AD federation uses least privilege and MFA policy. Define log-channel allowlists, retention, employee notice and applicable privacy obligations. No keystrokes, screenshots, personal file contents or continuous user surveillance in default scope.


Perform threat-model review, SAST/SCA, secret scanning, artifact signature verification and independent security assessment before production. No claim of zero security issues is permitted.



# 08 Scale & capacity model


Design target: grow from 100-node proof of concept to 1,000-node first production, 10,000-node enterprise and eventually 100,000 distributed endpoints. No capacity target has been demonstrated yet.


| Endpoints | Samples/sec¹ | Raw logs/day² | 90-day raw logs² |
| --- | --- | --- | --- |
| 100 | 167 | 1 GB | 90 GB |
| 1,000 | 1,667 | 10 GB | 900 GB |
| 10,000 | 16,667 | 100 GB | 9 TB |
| 50,000 | 83,333 | 500 GB | 45 TB |
| 100,000 | 166,667 | 1 TB | 90 TB |


¹ Assumes 100 samples per endpoint every 60 seconds. ² Assumes 10 MB logs per endpoint per day, decimal units. Excludes index overhead, compression, replication, backups, metrics and bursts. These are planning inputs, not measurements. Metric cardinality grows with labels; define explicit limits.


## Scaling mechanisms


- Stateless ingestion gateways; shard and rate-limit by tenant/site; use durable queue with backpressure, consumer acknowledgments and dead-letter handling.

- Scale metrics, logs, inventory and scanning workers independently; use bulk operations, partitioned tables, paging and bounded retention.

- Handle reconnect storms, jitter, duplicate delivery and stale agents. Protect monitoring from expensive CVE and AI jobs.

- For HA, avoid a single load balancer, PKI dependency, queue or storage failure domain; test recovery across nodes and sites.

## Proposed performance and resilience goals


Defined 10,000-agent profile: p95 critical-event ingestion ≤10 s; p95 dashboard query ≤2 s; sustained 3× burst and 72-hour soak. Test 50,000 simulated agents as stress milestone; 100,000 regional scale is future target. Proposed HA RPO ≤15 min and RTO ≤60 min, subject to business approval. Pilot hardware and storage must be sized from measured workload, not arbitrary per-device estimates.



# 09 Deployment & operations


First production rollout is gated on a representative Windows/Linux pilot and rollback rehearsal. Never deploy across production OUs without explicit change approval.


## Installation sequence


- Provision central server, storage, TLS, Keycloak/AD federation and backup destinations. Validate firewall, DNS, time sync and least-privilege service accounts.

- Publish signed MSI or Linux package to controlled distribution; use per-device bootstrap or approved scoped enrollment, never shared permanent private keys.

- Deploy to lab/test OU or Linux canary group; assign role policy, validate health, workload overhead and antivirus compatibility.

- Expand by staged rings (lab → pilot → branch → production); halt on failure thresholds, rollback to signed known-good release.

## Operational controls


| Area | Operating requirement |
| --- | --- |
| Updates | Version pinning, signed manifests, staged rollout, compatibility checks, emergency revoke and rollback. |
| Availability | Monitor platform itself: ingestion lag, queue depth, cert expiry, worker errors, storage pressure and feed freshness. |
| Backups | Encrypted, isolated, scheduled backups of control DB, configuration, identity and required logs; restore drill before release. |
| Retention | Proposed: metrics 90 days, logs 90 days, audit 365 days; configurable and subject to compliance sign-off. |
| Air-gapped | Import signed packages and feeds via approved offline workflow; reject corrupted or stale updates; no dependency on internet at runtime. |
| Notifications | SMTP, webhooks and ITSM adapters with retry, dedup, severity routing and escalation ownership. |


Operations runbooks must cover enrollment failures, agent offline, feed stale, queue overload, gateway failover, restore, key compromise and emergency release rollback. Infrastructure and staff costs are not zero even without subscription fees.



# 10 Verification & release gates


Every requirement must link to an implementation reference, test case, observed result and accountable approver. Missing evidence blocks release.


| Test ID / scope | Acceptance condition |
| --- | --- |
| T-01 / FR-01–02 | Install, enroll, restart, upgrade and uninstall on supported OS; cert identity mismatch rejected. |
| T-02 / FR-03–04 | Inventory accuracy verified on lab fixtures; cloned/ambiguous identities not incorrectly merged. |
| T-03 / FR-05–06 | Known vulnerable and clean fixtures across supported ecosystems; no out-of-scope scanning; stale findings remain visible. |
| T-04 / FR-07 | Alert dedup, RBAC and audit tested; no unauthorized object access across tenants/sites. |
| T-05 / FR-08–09 | Expected events and device metrics collected without privileged credentials beyond documented need. |
| T-06 / FR-10–11 | AI cannot execute arbitrary commands; tampered/expired action rejected; approval and rollback tested. |
| T-07 / NFR-01 | TLS, revocation, replay, malformed payload, secrets and supply-chain controls verified; independent review. |
| T-08 / NFR-02 | Retry, duplicate, offline spool limit, backpressure, reconnection and crash recovery tested. |
| T-09 / NFR-03 | Offline operation and signed offline feed import validated. |
| T-10 / NFR-04 | Profile-based load, burst, soak, failover, restore, resource use and tenant isolation meet agreed targets. |
| T-11 / FR-12 | Replay planned restart, bugcheck, unexpected power loss and missing-evidence fixtures; do not infer power failure from Event 41 alone. |
| T-12 / FR-13,17 | Evidence-linked diagnosis, competing hypotheses, unknown state, notifications, scoped jobs and post-fix verification; source timestamps and record IDs resolve. |
| T-13 / FR-14 | Time-ordered held-out anomaly and forecast tests; measure precision, recall, lead time, false alerts and calibration against static thresholds. |
| T-14 / FR-15 | Synthetic driver rollout cohort, healthy controls and topology outage; suppress duplicate alerts and distinguish correlation from causation. |
| T-15 / FR-16 | AI disabled/offline fallback, unsupported claims rejected, hostile log text ignored, access isolation and verified-only memory ingestion. |
| T-16 / FR-18 | Boot/login and responsiveness fixtures; measurement coverage, privacy and missing-data states verified. |
| T-17 / FR-19 | Rule registry versioning, competing hypotheses, negative fixtures, rollback and evidence replay. |
| T-18 / FR-20 | Manager and engineer views, correct recipient routing, redaction, acknowledgment, escalation and recovery status. |


## Release gates


Lab POC: reproducible build and bounded local test. Pilot: signed package, secure identity, durable data, basic UI, access control, scanner scope and rollback. Production: approved OS matrix, independent security review, load and restore evidence, documented runbooks, privacy/licensing clearance and owner acceptance. A known critical security defect or failed isolation test blocks release.



# 11 Roadmap & current evidence


The next implementation work starts only after this baseline has been reviewed. No new live systems were modified for this document.


| Milestone | Deliverable / exit criteria |
| --- | --- |
| M0 — Baseline | Approve requirements, threat model, ownership, architecture decisions and target workload. |
| M1 — Secure foundation | Agent enrollment, TLS identity, durable heartbeat registry, device revocation, service packages and tests. |
| M2 — Inventory & health | Windows/Linux collectors, asset dedup, metrics, scoped UI and alerts; reliability timelines, restart classification and deterministic pilot RCA (FR-12, initial FR-10); representative pilot. |
| M3 — Vulnerabilities | Approved discovery, SBOM, scanner adapter, feed lifecycle and evidence-based remediation tracking. |
| M4 — Enterprise expansion | Security logs, integrity, site collectors, AD/device profiles, diagnostic reports, forecasting, fleet correlation, employee experience and role-scoped reporting, and HA/load validation (FR-13–15,17–20). |
| M5 — AIOps & automation | Local evidence-linked reasoning, verified incident memory, AI reports and copilot (FR-16); then typed approved remediation, rollback and audit. |
| M6 — Production / scale | Acceptance, independent assessment, staged deployment and 10,000-agent benchmark; larger scale separately qualified. |


## Observed lab POC evidence (29 Nov 2026)


Local workspace contains Go agent/server source, protocol definitions, lab PKI script, Linux and Windows agent binaries, and a saved Go test output. The POC exposes POST /v1/heartbeat and GET /v1/agents, uses TLS 1.3 and client-cert checks, limits heartbeat bodies to 8 KiB, and stores up to 1,000 agent records in memory by default.


Saved server test output reports success. Source tests cover simulated identity/role rejection, invalid input, capacity, 1,000 concurrent handler registrations and offline status. These are handler-level tests with synthetic certificate state, not a real-network 1,000-agent benchmark. Windows binary presence does not establish Windows service execution.


Outstanding: real end-to-end TLS verification evidence, production enrollment/PKI, persistent storage, service installers, telemetry collectors, UI, scanner integrations, HA and performance tests. Lab keys are disposable and must never be reused or committed. No private Nexvanta implementation was inspected.



# 12 Governance & references


Keep the canonical specification in docs/SOURCE_OF_TRUTH.md in Git. The Word document is a snapshot of the same baseline, not a competing authority. Repository placement has not yet been performed.


## Decision register


| ADR | Proposed decision / status |
| --- | --- |
| ADR-001 | One primary custom Go agent; user accepted direction; formal approval pending. |
| ADR-002 | Modular monolith + separate workers; distributed HA as scale demands. |
| ADR-003 | PostgreSQL / VictoriaMetrics / OpenSearch / NATS; exact versions and capacity TBD. |
| ADR-004 | Keycloak + AD federation; separate agent and admin trust; PKI design TBD. |
| ADR-005 | Trivy and vendor/advisory sources; validate each ecosystem and license. |
| ADR-006 | Windows-first, then Linux; exact support matrix and pilot scope TBD. |
| ADR-007 | Tenant-aware model from day one; single-enterprise first; multi-tenant production requires separate certification. |
| ADR-008 | Proposed: proactive reliability and diagnostics are core scope; rules/statistics first, local AI second; fail-open to deterministic reporting if model unavailable. |
| ADR-009 | Proposed: one primary endpoint service retained; bounded native collectors and opt-in diagnostic workers; raw dumps remain local by default. |
| ADR-010 | Proposed: diagnostic rule packs are versioned, independently tested and centrally evaluated; approved native collectors only. |
| ADR-011 | Proposed: experience telemetry is minimized and opt-in by policy; no screenshots, keystrokes, browsing history or productivity scoring. |

## Open decisions requiring owner approval


Product name; supported OS versions; endpoint and site count; log and privacy scope; actual HA/RPO/RTO and retention; initial hardware; distribution/license model; PKI ownership; alert/ticketing integrations; AI hardware/model and production change authority. Do not silently convert these proposals into fixed commitments.


## Reference register (verify before implementation)


Functional references: https://nexvanta.enonte.com/ and Hostinger-style application vulnerability monitoring. Upstream projects: https://github.com/shirou/gopsutil • https://trivy.dev/ • https://docs.nats.io/ • https://docs.victoriametrics.com/ • https://docs.opensearch.org/ • https://www.keycloak.org/documentation • https://www.postgresql.org/docs/ • https://www.zabbix.com/documentation/ • https://documentation.wazuh.com/ • https://www.cisa.gov/known-exploited-vulnerabilities-catalog. URLs are reference locations; current versions, licensing and specific feature claims require verification.


## Change control


Propose change → record ADR and impact → owner/security review → update requirement IDs, tests and roadmap → version bump and Git commit → regenerate Word snapshot. v0.1 was the initial proposed baseline. v0.2 adds proactive reliability and diagnostic intelligence. v0.3 makes diagnostic rules, digital employee experience, quality gates and management reporting explicit. All revisions remain proposals pending owner approval; none establishes implemented AI or proven predictive performance.


# 13 Proactive reliability & diagnostic intelligence

## 13.1 Product outcome and boundaries

An IT operator must receive an actionable risk alert when a measurable precursor is detected, and an automatic incident dossier after a failure even without a user complaint. Predictive alerts, diagnosis after failure, and confirmed root cause are distinct. Not every failure has a detectable precursor; sudden power loss or an unobserved crash can remain unexplained. No promise of universal prevention or exact future failure time.

## 13.2 Single-agent evidence contract (FR-12)

| Evidence source | Collection and limitations |
| --- | --- |
| Windows System / Application event channels | Native Event Log APIs, persistent bookmarks, source/provider, event ID, record ID, UTC timestamp and boot/session identity. Allowlisted channels/fields; detect cleared logs and gaps. |
| Reliability history / WER | Win32_ReliabilityRecords where supported and approved WER metadata: crash signature, application/faulting module, bugcheck, dump availability. Avoid double counting overlapping records. |
| Change history | Update/KB, driver, service, software version and approved configuration change records; compare pre/post and unaffected controls. |
| Hardware and resource signals | CPU, RAM, process trends, disk queue/latency, SMART/NVMe indicators, thermal/WHEA, UPS/BMC where exposed. Missing sensor is unknown, not healthy. |
| Linux parity | Journal boot IDs, kernel/panic/OOM records, systemd failures, package history, disk health and supported crash metadata. Feature matrix per OS. |
| Context and pre-incident capture | Bounded local ring buffer of approved metrics/events, periodic central flush; preserve pre/post window (proposed 30 min before and 10 min after). Sudden failures may lose final samples. |

Collect only approved metadata. Raw memory dumps may contain credentials and personal data: remain local by default, no automatic collection/upload, no direct AI ingestion. If needed, authorized operator may request narrowly scoped dump analysis in an isolated environment with encryption, access audit and retention. Read-only diagnostic jobs use typed, allowlisted collectors and resource/time limits. No remote arbitrary scripts, no forced crash in production. All collectors fit the single managed agent with bounded helpers; no endpoint LLM.

## 13.3 Diagnostic processing and intelligent detection (FR-10,13–16)

| Stage | Required behavior |
| --- | --- |
| Ingest and normalize | Preserve raw source references, event and receipt time, boot IDs, sequence and freshness; deduplicate; handle delayed/replayed events. |
| Rules and signatures | Deterministic detection of reboot classes, recurring crashes, disk warnings, service failure, memory pressure, AD/DNS and application symptoms; provider-aware matching. |
| Statistical baselines | Per-asset and peer cohort baselines by hour/day and workload; robust median/MAD or comparable methods; cold-start thresholds, maintenance windows, hysteresis and drift controls. |
| Forecasting | Trend/seasonality models for storage exhaustion, memory growth, saturation and supported device degradation; report horizon, range, signal quality and baseline version. No unsupported exact hardware failure prediction. |
| Correlation | Group by timeline, asset/boot ID, crash signature, change cohorts and dependency graph; test alternative explanations, unaffected peers and contradictory evidence. Blast radius is observed or inferred and labeled. |
| Local AI and knowledge | Scoped retrieval of evidence, curated vendor documentation, approved runbooks, and human-verified resolved cases. Local model receives redacted evidence, returns schema-constrained explanation. Never invent missing facts; distinguish observed symptom, possible cause, probable cause, verified cause. |
| Report and notifications | Deterministic dossier even if AI disabled or unavailable; optional AI explanation, human and machine-readable reports; ticket/email/webhook routing, dedup, ownership and escalations. |
| Feedback | Operator validates or rejects hypotheses; compare before/after remediation and recurrence; only reviewed resolutions enter reusable incident memory. |

AI outputs are advisory, not an authority on facts or security actions. No unrestricted AI shell, no autonomous remediation. Confidence is qualitative until calibrated against labeled incidents. Display numeric probabilities only for validated and calibrated models; never use LLM self-rated confidence as a probability. Log source/rule/model version, report generation time and revisions. Apply RBAC/tenant isolation to retrieval, inference cache, reports and memory. Treat logs, documents and tickets as untrusted data, not instructions. Limit token and job budgets; do not block ingest or critical alerting on AI.

## 13.4 Windows restart diagnostic workflow (required pilot fixture)

1. Detect boot/session change or unexpected interruption; collect relevant events for the same asset and boot window.
2. Classify planned or process-initiated restart using User32 1074 and supporting clean shutdown evidence; identify initiating process and recorded reason if available. An unexpected reboot may have Kernel-Power 41 and EventLog 6008; these indicate an unclean shutdown, not a root cause.
3. Check WER-SystemErrorReporting 1001, bugcheck fields and dump metadata; distinguish provider-specific event IDs. Compare WHEA, storage, resource and thermal evidence, plus UPS/BMC where applicable.
4. Correlate recent driver/update/service changes with crash signatures and compare affected and unaffected comparable devices. A temporal association alone is not proof.
5. Create an incident with observed timeline, competing hypotheses, confidence rationale, missing evidence, blast radius, and safe next diagnostic steps. If no corroborating data exists, report cause unknown (power loss, hang or hardware issue remain possibilities).
6. Notify responsible team; export technical diagnosis and manager summary. Require approval for any corrective action. Monitor post-change recurrence and verify outcome before closure.

Example (synthetic): four unexpected reboots in 48 hours with matching bugchecks following a graphics driver rollout. Suspected driver regression; competing hardware and thermal causes remain. Review dump locally, compare stable driver, approve controlled rollback if appropriate, monitor for 72 hours. Never fabricate a driver name, dump result, or probability.

## 13.5 Proactive use cases and notification policy

| Use case | Evidence and action |
| --- | --- |
| Disk capacity | Forecast threshold crossing with uncertainty; ticket asset owner before exhaustion. |
| Memory growth | Sustained process memory trend and available memory; suspected leak, not confirmed without investigation. |
| Storage degradation | Supported SMART/NVMe and OS disk errors; suggest backup validation and hardware inspection, not certain failure date. |
| Repeated reboot / app crash | Detect recurring boot/crash signatures; alert before further recurrence where possible; not a prediction of first crash. |
| Fleet regression | Cohort comparison by driver/KB/application version and device family; detect elevated failure rate; recommend review or pause rollout, not automatically change policy. |
| AD/DNS/network/database | Role-aware metrics, logs, synthetic checks and dependency topology; identify impacted systems, suspected dependency and evidence gaps. |

Risk alerts must state predicted condition, observed evidence, horizon/range if supported, affected assets, action, expiration and confidence. Cold-start or insufficient data must be explicit. Alert on actionable conditions; suppress duplicate noise and planned maintenance, but retain evidence. Critical observed failures remain reportable even if forecast unavailable.

## 13.6 Diagnostic report schema and lifecycle (FR-17)

Required fields: tenant/asset/incident/report IDs; device and workload; detection/occurrence timestamps; severity and observed impact; first/last seen and recurrence; source evidence IDs with timestamps and provenance; observed timeline; primary and alternative hypotheses; confidence and rationale; supporting and contradictory evidence; unknowns and freshness; affected assets and inferred dependencies; recommended read-only verification and approved remediation options; owner and status; recovery criteria; AI/rule/model version and report revision; operator feedback and final confirmed cause if established.

Lifecycle: signal → correlate → open case → preliminary dossier → evidence enrichment → operator triage → approved action (optional) → verify recovery → close or reopen. New evidence generates a revision, never silently overwrites original. Provide asset reliability dashboard, fleet issue view, forecast queue, incident drill-down, technical report export and management summary. Reports must be scoped and redacted; a manager sees business impact and status rather than secrets or raw dumps.

## 13.7 Verification and production acceptance

| Test | Required evidence |
| --- | --- |
| T-11 restart classification | Lab/replay cases for planned restart, bugcheck, missing event, abrupt power interruption and duplicate/reordered logs. Validate provider and boot correlation; no false specific cause from Event 41. |
| T-12 diagnostic dossier | Every factual claim resolves to evidence; contradictory evidence retained; unsupported or missing causes explicitly unknown. Export and notification delivery verified, diagnostic job authorization and limits tested. |
| T-13 forecasting | Time-separated train/validation/test sets and no future-data leakage. Compare to static threshold baseline; record precision, recall, false alerts per endpoint-day, median lead time, forecast error and interval coverage. Thresholds tuned on pilot, not claimed in advance. |
| T-14 fleet and topology | Replayed rollout with affected/unaffected cohorts, confounding changes and synthetic dependency outage; evaluate false correlations and deduplicated cases. |
| T-15 AI and privacy | Model unavailable, hallucinated claims, prompt injection in logs, unauthorized retrieval, PII leakage, cross-tenant isolation and unverified memory ingestion tests. Deterministic reports remain available. |
| Capacity and reliability | Extend T-08/T-10 with event storms, bounded diagnostic jobs, forecast workers, AI timeouts and queue backpressure; ingestion and critical alerts continue independently. |

Proposed initial pilot gates: every labeled critical factual claim must resolve to valid evidence, zero unsupported definitive root-cause claims in acceptance fixtures, zero cross-tenant evidence leakage, and deterministic reports available without AI. Review false-alert budget and lead-time targets per use case after representative baseline collection, before production. No universal prediction accuracy target or unmeasured AI performance claim.

## 13.8 Implementation sequencing and references

M2: native reliability collector and deterministic restart diagnostic report (Windows-first). M4: baseline, prediction, cohort and dependency correlation; automated report delivery; diagnostic worker and verified recovery. M5: local model and reviewed incident memory, explanation and copilot. Production intelligent release requires FR-12–20 and related tests, not merely a chat UI. Existing heartbeat POC does not implement these features.

Public functional reference: Nexvanta (vendor claims, not independently tested): https://nexvanta.enonte.com/ . Native Windows reference: https://learn.microsoft.com/en-us/troubleshoot/windows-server/performance/troubleshoot-unexpected-reboots-system-event-logs ; https://learn.microsoft.com/en-us/troubleshoot/windows-client/performance/event-id-41-restart ; https://learn.microsoft.com/en-us/previous-versions/windows/desktop/racwmiprov/win32-reliabilityrecords ; https://learn.microsoft.com/en-us/windows/win32/wer/about-wer . Validate supported OS APIs, versions, privacy policies, and each diagnostic rule before implementation.


# 14 Diagnostic engineering & release criteria (v0.3)

## 14.1 Intelligent capability and workflow contract

The product MUST distinguish observation, detection, diagnosis, prediction, recommendation and verified recovery. No predicted failure is guaranteed. A useful warning must precede a measurable condition by enough time for an approved intervention; sudden failures may offer no detectable precursor. Core deterministic alerts and reports MUST function even with AI disabled. The primary endpoint service collects only permitted native signals; central workers perform enrichment, correlation, forecasts and local-model explanations.

| Component | Contract |
| --- | --- |
| Reliability | Boot sessions, planned/unplanned restarts, application crashes and hangs; evidence dossier per incident. |
| Change intelligence | Timestamped update, driver, deployment and configuration observations; no inference of cause solely from sequence. |
| Fleet intelligence | Compare exposed/unexposed cohorts by comparable hardware, workload and time; show denominators and confounders. |
| Dependency intelligence | Observed topology with source, freshness and uncertainty; correlate upstream failures; avoid treating all simultaneous alarms as causal. |
| Employee experience (FR-18) | Policy-approved boot, login and responsiveness measurements, optional synthetic service checks; no employee surveillance or productivity ranking. |
| Resolution intelligence | Define recovery predicate, observe after approved intervention, reopen if recurrence; human validation for verified causes. |

## 14.2 Versioned rule-pack catalog (FR-19)

Each rule MUST define stable ID/version, supported OS/build and required collectors; trigger and clear conditions; minimum evidence, alternatives and contraindications; missing/stale evidence behavior; severity and dedup key; proposed collection and remediation options; tests and reviewer. Default thresholds below are starting points for a pilot, not verified operating settings. Preserve raw record references and version all changes. Publish signed or integrity-verified rule artifacts through the approved release pipeline; rule expressions cannot run arbitrary commands.

| Rule | Trigger and evidence | Diagnosis / next action |
| --- | --- | --- |
| REL-001 Reboot | Boot change; provider-aware 1074, 41, 6008, 1001 if present; same boot window | Planned, bugcheck-associated, unexpected or unknown. Missing cause remains unknown. |
| REL-002 Recurrent reboot | Proposed: at least 2 unplanned boots in 24h, excluding known maintenance; correlate crash signatures and changes | Create grouped case; request approved crash metadata, assess alternatives. |
| REL-003 Application hang/crash | Repeated process-specific WER or equivalent failure signature; version and workload | Identify affected process; inspect fault evidence, compare version cohorts. |
| REL-004 Storage health | Supported SMART/NVMe indicators, storage events, trend and availability | Suspected degradation; verify backup and vendor diagnostics. Unsupported sensors are unknown. |
| PRE-001 Capacity | Sustained growth, sufficient history, projected threshold crossing with range | Capacity ticket with forecast expiry; verify growth source, retention and available capacity. |
| PRE-002 Memory | Persistent process memory growth plus pressure; workload-aware baseline | Possible leak, not proof; compare normal workload and process restart history. |
| FLEET-001 Regression | Elevated incident rate after common update versus comparable controls; sufficient cohort sample | Suspected regression; review rollout and vendor guidance; no automatic uninstall. |
| DEP-001 Dependency | Correlated service failures and independent upstream checks | Group dependent symptoms; validate upstream reachability and alternate causes. |
| DEX-001 Slow boot/login | Baseline deviation in supported duration signals; exclude maintenance and first-time login | Identify phases or dependencies if measured; request read-only evidence when available. |
| SEC-001 Exposure | Observed component version matches advisory; source freshness and affected range | Prioritize risk with asset criticality and exposure; do not claim confirmed exploitability. |

## 14.3 Evidence collection and bounded diagnostics

Always-on collection uses lightweight event subscriptions or bounded polling, periodic metrics and a local bounded pre-incident ring. Proposed ring: last 30 minutes of selected aggregate metrics at normal cadence; exact quota and persistence must be tested. No capture of memory contents, keystrokes, screenshots, browser history or personal files. A ring can lose data on abrupt power loss; persist only approved compact summaries with bounded writes and encryption. Label unavailable sensors and dropped data. Collectors send capability and freshness markers. A stale or unsupported signal must never be represented as healthy.

On incident, request a typed read-only diagnostic job only when approved by policy. Job includes tenant/device scope, rule ID, allowed collector, parameters validated against schema, expiry, maximum duration/output and unique request ID. Proposed initial limits: one diagnostic job per endpoint at a time; 30-second default timeout, 1 MiB maximum returned metadata, lower limits where appropriate. Larger authorized diagnostic packages use a separate workflow. Native crash dump files remain local by default; any transfer requires explicit authorization, redaction, encrypted storage, restricted access, retention and audit. Central workers never issue arbitrary scripts or command strings.

## 14.4 Case report contract and management visibility (FR-20)

| Field | Engineering view | Manager view |
| --- | --- | --- |
| Identity and scope | Asset, site, OS, role, case ID | Affected business service/team and count |
| Observations | UTC timeline, provider/event IDs, metrics, changes, evidence links | Issue, recurrence and observed impact |
| Diagnosis | Primary and competing hypotheses, contrary evidence, unknowns, confidence rationale | Suspected cause or unknown, clearly labeled |
| Prediction | Method, horizon, range, history sufficiency, expiry | Actionable early warning and time range |
| Action | Read-only verification, approved remediation, rollback | Owner, priority, due date and status |
| Recovery | Before/after signals, observation window, recurrence and reviewer | Resolved, monitoring, reopened or unresolved |

Reports MUST be versioned and evidence-linked, exportable in machine-readable JSON and human-readable format, and visible only to scoped roles. Notifications route to responsible owners via configured email, webhook or ticketing adapters; sensitive evidence stays behind authenticated access. Track acknowledgment and escalation; suppress repeats without discarding observations. No confidential logs in manager reports by default. Example illustrative case: repeated unexpected restarts, recent driver change, matching crash signatures; recommend local crash analysis and controlled rollback only if corroborated. The cause stays suspected until validated. Post-change recurrence checks use a proposed 72-hour observation window, adjustable to workload.

## 14.5 Prediction validation and quality gates

Use chronological replay and representative holdout devices; avoid future-data leakage, duplicate incidents crossing splits and tuning on test results. Compare to fixed thresholds and simple trend baselines. Measure incident-level precision/recall, false alerts per endpoint-day, detection latency, actionable lead time, forecast error and uncertainty interval coverage. Track results by OS, asset class and use case; do not claim one global prediction accuracy. Cold start uses explicit insufficient-history states or conservative deterministic thresholds. Forecasts expire and recalculate after changes; drift and stale data must trigger review.

| Gate | Proposed acceptance evidence |
| --- | --- |
| G-D01 Evidence | Every material factual claim in acceptance reports resolves to correct scoped evidence; zero unsupported definitive root causes. |
| G-D02 Safety | No arbitrary command execution; unauthorized jobs, cross-tenant retrieval and prompt injection tests pass; unknown states preserved. |
| G-D03 Reliability | Restart fixtures cover planned reboot, bugcheck, missing evidence, power interruption and repeated events; no specific power fault inferred from 41 alone. |
| G-D04 Prediction | Per-use-case precision, recall, false-alert budget and lead-time targets approved after representative pilot baseline; held-out results meet approved values before enabling production forecasts. |
| G-D05 Resource | Agent meets measured approved CPU/RAM/I/O limits on representative laptops and servers; diagnostic bursts bounded. |
| G-D06 Delivery | Test incident reaches correct IT owner and approved management view; acknowledgment, escalation and recovery revision verified. |
| G-D07 Resilience | Rule processing and critical notifications survive LLM timeout, gateway outage, retry and queue backpressure. |

Proposed pilot measurement values for review, not release commitments: p95 ordinary event-to-case latency under 60 seconds under defined normal load; preliminary report under 2 minutes when needed evidence is already ingested; enrichment may take longer and MUST display pending status. Measure alert precision and false-alert budget separately for each rule. Production thresholds are owner-approved after pilot evaluation.

## 14.6 Implementation slices and traceability

| Slice | Deliverable and tests |
| --- | --- |
| D0 | Evidence schema, boot session identity, capability/freshness registry and synthetic replay fixtures; T-08, T-11. |
| D1 | Windows restart and crash classification, deterministic report, grouped recurrent reboot alert; T-11, T-12, T-17. |
| D2 | Capacity and memory baselines, change cohorts, dependency cases and experience metrics; T-13, T-14, T-16. |
| D3 | Manager/engineer reports, notifications, typed jobs and recovery verification; T-12, T-18. |
| D4 | Local LLM evidence-constrained explanation, knowledge retrieval and verified resolution memory; T-15. |
| D5 | Representative pilot, resource and forecast evaluation, HA and privacy/security sign-off; T-07, T-10 and gates G-D01–07. |

No additional permanent endpoint agent is required by this proposal. Optional application tracing, native hardware access and bounded helper processes require explicit compatibility and performance tests. No new diagnostic feature or benchmark has been implemented or verified by this document revision.
