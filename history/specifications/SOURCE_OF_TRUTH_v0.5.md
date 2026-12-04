# Enterprise Observability & Security Platform
Master specification | EOP-SOT-001 | v0.5 | 4 December 2026


Single-agent • Self-hosted • Scalable • Security-first


Architecture baseline for an independent enterprise IT monitoring, vulnerability management and AIOps product. Nexvanta and Hostinger are functional references only; no proprietary implementation is assumed or reproduced.


| Document control | Value |
| --- | --- |
| Version / date | 0.5 / 4 December 2026 |
| Status | Proposed revision; owner approval pending; supersedes earlier drafts only when approved |
| Owner / approver | Product owner and designated security/operations leads (TBD) |
| Scope | Requirements, architecture, interfaces, deployment, security, tests and delivery gates |
| Authority | Once approved, canonical repository Markdown controls; Word is a readable snapshot. |
| Implementation state | Limited lab POC exists; no production release. |


## How to use this document


MUST = mandatory release condition; SHOULD = preferred design; MAY = optional. Proposed targets are not benchmark results. Every change to scope, architecture or security controls requires an approved decision record, updated tests and a version increment.


## Contents


01 Product scope  •  02 Requirements  •  03 Architecture  •  04 Endpoint agent  •  05 Telemetry and APIs  •  06 Data and vulnerability management  •  07 Security  •  08 Scale and sizing  •  09 Deployment and operations  •  10 Quality and release gates  •  11 Roadmap and evidence  •  12 Governance and references  •  13 Proactive reliability & diagnostic intelligence  •  14 Diagnostic engineering & release criteria  •  15 Feature parity, service observability & integration contracts  •  16 Technical design and implementation contracts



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
| FR-21 / P2 | Business service registry and dependency graph; explicit owners, criticality, observed/manual edges, freshness and blast radius. Interactive 2D topology first; optional 3D visualization after scale testing. See §15. |
| FR-22 / P2 | Multi-site synthetic checks for HTTP/API, DNS, TCP, TLS and approved test-account transactions. Availability and latency objectives, error budget and maintenance-aware status. See §15. |
| FR-23 / P2 | Network discovery, SNMPv3 interface errors/utilization, traps, reachability, jitter/loss, flap suppression and device dependency diagnostics. See §15. |
| FR-24 / P2 | Read-only database adapters with query fingerprints, connection saturation, waits, locks, replication and capacity where supported; redact query parameters and sensitive content. See §15. |
| FR-25 / P2 | Log normalization, signature clustering, new-pattern detection, scoped search, saved filters and evidence links; preserve counts and retention-limited source references. See §15. |
| FR-26 / P2 | Incident collaboration workspace, service ownership, timeline, deduplication, assignment, escalation, postmortem, status communication and verified closure. See §15. |
| FR-27 / P3 | Application observability via supported OpenTelemetry instrumentation; trace/span correlation, latency/error rates, service map, database linkage when present. See §15. |
| FR-28 / P3 | Container and orchestration adapters for Docker and Kubernetes, workload/host mapping, restart and OOM evidence, rollout comparison and saturation. See §15. |
| FR-29 / P3 | Hypervisor and cloud read-only inventory/health/cost adapters; VMware, Hyper-V and Proxmox prioritized, AWS/Azure/GCP incremental. Right-sizing recommendations only. See §15. |
| FR-30 / P3 | Power/UPS/PDU and environmental telemetry through supported vendor interfaces; measured vs estimated energy, PUE and carbon data clearly distinguished. See §15. |
| FR-31 / P3 | VoIP/SIP service monitoring via authorized quality statistics and synthetic probes; latency, jitter, packet loss and estimated MOS where inputs suffice; no call content capture. See §15. |
| FR-32 / P2 | NOC wallboard and management service views with live incident feed, scoped status, stale markers, accessible visual severity and optional muted audible notifications. See §15. |
| FR-33 / P3 | AI copilot structured read-only investigation actions: evidence search, scoped filters, draft incident and approved runbook proposal. Local provider abstraction and health-based fallback. See §15. |
| FR-34 / P2 | AD/DNS and Windows service dependency packs: replication, DNS SRV resolution, time sync, Kerberos error evidence, service health and approved synthetic auth checks. See §15. |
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

| T-19 / FR-21 | Replay upstream outage, independent faults, stale edges and redundant routes; blast radius remains qualified and tenant-scoped. |
| T-20 / FR-22 | Simulate regional DNS, TLS expiry, HTTP failure, healthy host with failed transaction and maintenance; distinguish probe failure from service failure. |
| T-21 / FR-23 | Replay link failure and flapping, upstream switch loss and stale counters; verify authenticated scoped discovery and deduplicated alerts. |
| T-22 / FR-24 | SQL Server and PostgreSQL fixtures for blocking, slow query and replication lag; verify minimal privileges, query budget and no sensitive literals in central logs. |
| T-23 / FR-25 | Replay distinct error signatures, repeats and hostile strings; verify redaction, group counts, scoped search and no prompt execution. |
| T-24 / FR-26 | Correlate outage alerts, acknowledge and assign, escalate, export postmortem, reopen on recurrence and publish redacted status only to intended audience. |
| T-25 / FR-27 | Instrument synthetic multi-service app; trace slow downstream call with sampling and missing span states; prove attribute redaction and bounded cardinality. |
| T-26 / FR-28 | Replay crash loop, OOM, rollout and normal restart; verify read-only API permissions and distinguish exit code from confirmed cause. |
| T-27 / FR-29 | Lab hypervisor contention and cloud mock fixtures; verify credential scope, rate limits, unknown cost states and no automatic resource mutation. |
| T-28 / FR-30 | Replay UPS low battery and temperature evidence; missing sensors yield unknown; verify measurement boundary and no device control. |
| T-29 / FR-31 | Inject controlled loss/jitter in lab; report impairment with methodology and missing data; verify no call recording. |
| T-30 / FR-32 | Verify reconnect, stale state, scoped wallboard and accessibility; audio off by default; no sensitive details on shared display. |
| T-31 / FR-33 | Reject unauthorized tool calls and malicious evidence instructions; provider outage leaves rules and alerts active; action previews, confirmations and audits verified. |
| T-32 / FR-34 | Isolated AD lab with DNS resolution failure, replication issue and normal operation; verify alternatives, credential safety and no configuration changes. |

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
| M4 — Enterprise expansion | Security logs, integrity, site collectors, AD/device profiles, diagnostic reports, forecasting, fleet correlation, employee experience and role-scoped reporting, and HA/load validation (FR-13–15,17–20); service graph, synthetics, network/database/log intelligence, incident workspace, wallboard and AD/DNS packs (FR-21–26,32,34). |
| M5 — AIOps & automation | Local evidence-linked reasoning, verified incident memory, AI reports and copilot (FR-16); then typed approved remediation, rollback and audit; scoped copilot actions and advanced integrations (FR-27–31,33), enabled individually after acceptance. |
| M6 — Production / scale | Acceptance, independent assessment, staged deployment and 10,000-agent benchmark; larger scale separately qualified. |


## Observed lab POC evidence (29 Nov 2026)


Local workspace contains Go agent/server source, protocol definitions, lab PKI script, Linux and Windows agent binaries, and a saved Go test output. The POC exposes POST /v1/heartbeat and GET /v1/agents, uses TLS 1.3 and client-cert checks, limits heartbeat bodies to 8 KiB, and stores up to 1,000 agent records in memory by default.


Saved server test output reports success. Source tests cover simulated identity/role rejection, invalid input, capacity, 1,000 concurrent handler registrations and offline status. These are handler-level tests with synthetic certificate state, not a real-network 1,000-agent benchmark. Windows binary presence does not establish Windows service execution.


Outstanding: real end-to-end TLS verification evidence, production enrollment/PKI, persistent storage, service installers, telemetry collectors, UI, scanner integrations, HA and performance tests. Lab keys are disposable and must never be reused or committed. No private Nexvanta implementation was inspected.



# 12 Governance & references


Keep the canonical specification in docs/SOURCE_OF_TRUTH.md in Git. The Word document is a readable snapshot, not a competing authority; check its version against the canonical Markdown before use. Repository placement has not yet been performed.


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
| ADR-012 | Proposed: evidence-backed service graph and synthetic service checks are core enterprise scope; distinguish endpoint and service health. |
| ADR-013 | Proposed: advanced adapters are centrally deployed, read-only by default, with optional instrumentation and per-adapter release gates. |
| ADR-014 | Proposed: 2D topology first; optional 3D and specialist modules do not block initial pilot. |

## Open decisions requiring owner approval


Product name; supported OS versions; endpoint and site count; log and privacy scope; actual HA/RPO/RTO and retention; initial hardware; distribution/license model; PKI ownership; alert/ticketing integrations; AI hardware/model and production change authority. Do not silently convert these proposals into fixed commitments.


## Reference register (verify before implementation)


Functional references: https://nexvanta.enonte.com/ and Hostinger-style application vulnerability monitoring. Upstream projects: https://github.com/shirou/gopsutil • https://trivy.dev/ • https://docs.nats.io/ • https://docs.victoriametrics.com/ • https://docs.opensearch.org/ • https://www.keycloak.org/documentation • https://www.postgresql.org/docs/ • https://www.zabbix.com/documentation/ • https://documentation.wazuh.com/ • https://www.cisa.gov/known-exploited-vulnerabilities-catalog. URLs are reference locations; current versions, licensing and specific feature claims require verification.


## Change control


Propose change → record ADR and impact → owner/security review → update requirement IDs, tests and roadmap → version bump and Git commit → regenerate Word snapshot. v0.1 was the initial proposed baseline. v0.2 adds proactive reliability and diagnostic intelligence. v0.3 makes diagnostic rules, digital employee experience, quality gates and management reporting explicit. v0.4 adds public-reference gap analysis, service-level monitoring and advanced adapter contracts. All revisions remain proposals pending owner approval; none establishes implemented AI or proven predictive performance.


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


# 15 Feature parity, service observability & integration contracts (v0.4)

## 15.1 Evidence boundary and scope audit

Public functional reference: Nexvanta by Enonte, https://nexvanta.enonte.com/ (reviewed 29 November 2026), sections Why, Platform, NOC command centre, AI engine, Complete platform suite, Security & integrity, Customer experience monitoring, Integrations and Architecture & scale. This is a marketing/documentation comparison, not a hands-on benchmark or reverse engineering of private source, APIs or authenticated systems. Vendor claims are not independent validation. “Defined” means a requirement exists, not that it is implemented. “Partial” means a high-level reference exists without sufficient contracts. “Extension” means a new or substantially expanded requirement. No feature parity percentage is claimed.

| Capability group | v0.3 coverage | v0.4 response |
| --- | --- | --- |
| Host inventory, one agent, health, security integrity, OS/app CVEs | Defined | Retain FR-01–08,12; test per OS and package ecosystem. |
| Anomaly detection, prediction, RCA, evidence dossiers and local AI | Defined | Retain FR-10,13–20; preserve quality gates and unknown states. |
| Service topology and blast radius | Partial | FR-21: service graph, provenance and operator drill-down. |
| User-facing synthetic checks and status portals | Partial | FR-22,26: service checks, objectives and controlled communication. |
| Network inventory and device telemetry | Partial | FR-23: supported discovery, link diagnostics and flap control. |
| Database performance | Partial | FR-24: bounded adapter contracts, query privacy and diagnosis. |
| Log grouping and pattern discovery | Partial | FR-25: signature search and new-pattern detection. |
| Incident collaboration and coordinated escalation | Partial | FR-26: case workspace, postmortem and verified resolution. |
| APM and tracing | Partial / optional instrumentation noted | FR-27: trace-to-service correlation and privacy. |
| Container orchestration | Extension | FR-28: workload and rollout diagnostics. |
| Virtualization and cloud costs | Partial | FR-29: read-only resource and cost evidence. |
| Energy and environment | Extension | FR-30: supported equipment measurements and estimates. |
| VoIP quality | Extension | FR-31: network quality metadata only. |
| Operations wallboard | Extension | FR-32: scoped and accessible NOC view. |
| Interactive copilot investigation | Partial | FR-33: typed read-only actions and local provider fallback. |
| AD/DNS service-specific diagnosis | Partial | FR-34: role-aware rule pack and synthetic verification. |

Reference product coverage for advanced endpoint black-box telemetry, detailed Windows reliability diagnostics and dependency-level application CVEs is not established from the public site. These remain independent requirements; do not assert that the reference product lacks them or that our design is superior before testing. The expanded scope is long-term, not a promise to ship all adapters at once.

## 15.2 Business service observability: graph and service health

Represent assets, applications, network links, identity services, databases, synthetic probes and business services as distinct typed entities. Every relationship stores tenant/site, source, last observation, direction, relationship type and confidence rationale. Manual relationships require owner attribution. Expire stale edges; do not infer causality or service impact solely from temporal proximity. An impacted service can have multiple dependencies and redundant paths. Service status is derived from configured health signals and independent probes; online agent status alone is not evidence of healthy service.

Service registry: service_id, tenant_id, owner, approved business criticality, dependency IDs, objectives, measurement window, maintenance policy, notification group and visibility. Health states: healthy, degraded, unavailable, unknown, maintenance; missing/stale telemetry is not healthy. Keep observation timestamp, source, expected cadence, last successful check and coverage. Provide 2D topology with drill-down and filtering for large fleets. 3D is an optional rendering layer, not a prerequisite for dependency-aware diagnosis.

## 15.3 Synthetic checks and business service objectives

Deploy probes at approved sites or central collectors; no additional general-purpose endpoint agent required. Schedule checks with jitter, timeout, concurrency cap and allowlisted destinations. DNS resolution, TCP connectivity, TLS chain/expiry, HTTP/API status and response latency are initial checks. Browser/login flows use designated test accounts, scoped credentials, non-destructive test data and explicit approval. No production purchase or real user account impersonation. Store metadata and redacted outcomes, not session cookies, passwords or response bodies by default. Control DNS rebinding, redirect targets and private-network reachability according to approved scope. Distinguish probe outage from target failure using independent observations where available.

Define availability numerator/denominator and eligibility before measuring. Record planned maintenance, unknown intervals and excluded samples explicitly; unknown data must not inflate availability. SLO and error budget are service-specific and owner-approved. Public status pages require explicit opt-in and an allowlisted public schema; no internal hostnames, raw logs or confidential details. Internal pages authenticate users. Alert after configured corroboration, not every transient failure.

## 15.4 Common adapter contract and deployment

| Contract field | Required behavior |
| --- | --- |
| Identity and scope | Versioned connector, tenant/site, allowlisted targets, supported platform and capability flags. |
| Credentials | Separate read-only account, vault reference, encrypted transport; audit access; rotate/revoke. Never include credentials in events. |
| Scheduling | Jitter, per-target timeout, bounded concurrency, quotas, retry/backoff and circuit breaker. |
| Data | Normalized telemetry envelope, source timestamp, freshness, original evidence reference, units and schema version. |
| Privacy | Minimize collection, redact before central indexing, deny sensitive fields by default; role-scoped access and retention. |
| Diagnostics | Typed read-only jobs, no arbitrary SQL/scripts/commands; report unsupported evidence and failure reasons. |
| Lifecycle | Health check, config validation, versioned migration, signed packages, staged rollout and rollback. |
| Verification | Mock fixtures, supported-version lab test, negative access tests, resource budget and failure-mode replay before enabling in production. |

Network uses site collectors for authenticated SNMPv3 and approved polling/traps/syslog; legacy protocols disabled by default, exceptions isolated and approved. Database adapter order: SQL Server and PostgreSQL, then MySQL/MariaDB and other engines as required. Capture normalized query fingerprints and aggregated wait/lock statistics, not SQL literals or customer records. Oracle and other commercial database monitoring features may require separately licensed database options; verify before enabling. Cloud usage/cost APIs can incur provider charges. OpenTelemetry tracing requires supported workload instrumentation/collector, not a guarantee of zero-code visibility from one endpoint agent. Container/hypervisor APIs use least privilege and do not expose a general-purpose privileged socket to the agent.

Power and voice packs require compatible sensors or authorized metadata and remain optional until a representative use case is approved. Estimated energy or MOS is not direct measurement. Never claim comprehensive hardware failure prediction or record employee calls. The one-agent contract remains unchanged; specialized centrally located collectors and opt-in workload instrumentation are disclosed exceptions to one-package deployment.

## 15.5 Cross-domain diagnostic examples (synthetic fixtures, not observed incidents)

| Situation | Evidence and intelligent output | Verification |
| --- | --- | --- |
| ERP application slow while server CPU normal | Synthetic transaction delay, APM trace showing downstream SQL wait, database blocking evidence; suspected blocking chain; affected service and site. | Verify trace coverage and wait/lock records; obtain DBA approval before changes. |
| Multiple systems report login delay | DNS probe failures, domain controller reachability, auth event context and service graph; suspected DNS dependency, not confirmed AD fault. | Check resolver and SRV results from affected site; compare healthy controls. |
| Forty hosts suddenly unreachable | Site collector health, uplink trap, independent reachability and topology; suspected switch/uplink failure; one incident with 40 symptoms. | Validate network route redundancy and alternative collector before confirming. |
| Docker workload repeatedly exits | Container restart status, exit reason, OOM metadata, limits and deployment timeline; suspected memory pressure if corroborated. | Confirm runtime OOM evidence; exit code alone is insufficient. |
| Site UPS battery degrades | Supported UPS telemetry trend plus vendor warning; maintenance risk advisory. | Verify battery self-test results and maintenance window. |

Reports retain competing hypotheses, evidence pointers and next steps; no model-generated definitive cause or unsupported confidence percentage. Numeric confidence requires calibration against labeled outcomes, otherwise use ordinal confidence with rationale. Service health, endpoint health, security exposure and forecast risk remain separate signals rather than one opaque score.

## 15.6 Incident collaboration and operator actions

A case links source events, service scope, dependency graph snapshot, ranked hypotheses, assignment, acknowledgment, escalation, maintenance context, proposed action, approvals, recovery check and final postmortem. Lifecycle: detected, investigating, acknowledged, assigned, mitigation proposed, approved (if needed), monitoring, resolved or reopened. Explicitly distinguish an alert cleared by metrics from a verified incident resolution. Audit all state changes; merge and split cases with history. Notifications are idempotent, retryable, role-scoped and configured per tenant. Start with SMTP and generic signed webhooks; ticketing and collaboration adapters follow owner demand and supported API/license checks. Keep a dead-letter queue and failed delivery alert; avoid raw log content in external messages. Manager summaries use approved business-service names and affected counts, not speculative financial losses.

Copilot can select an approved search filter, query allowed telemetry and prepare a case or runbook draft. Validate every tool request against role, target and typed schema; display preview and require appropriate confirmation before writes. LLM output is untrusted and never directly executes commands. Local model provider selection is admin-controlled and allowlisted; local-only mode blocks egress. Provider outages leave deterministic rules, ingestion and alerting active. All AI outputs include evidence, data freshness, model/rule versions and clear limitations.

## 15.7 Release sequencing and evidence gates

| Increment | Required before exit |
| --- | --- |
| Pilot (M1–M3) | Windows-first reliability and deterministic diagnosis, inventory, CVE coverage; no dependency on advanced collectors. |
| Enterprise core (M4) | FR-21–26,32,34; T-19–24,30,32; supported profiles, service graph, synthetic checks, alert routing and evidence replay. |
| Advanced observability (M5) | FR-27–31,33; T-25–29,31; enable each independently only after compatibility, privacy, licenses and load verification. |
| Production (M6) | Existing §§10,14 gates plus scoped adapter validation, service objective measurement, restore and load evidence; no claim of parity without scenario-based comparison. |

Extend the scale model to include trace sampling, distinct log signatures, synthetic probe concurrency, graph size and query cost, per-tenant limits, AI queue saturation and notification storms. Test each independently and together; benchmark a defined workload, not merely connected device count. Pilot priorities, supported adapters, service objectives, integrations, instrumentation, retention and optional features require owner approval. Do not require Kubernetes, cloud or paid SaaS for the core on-premises deployment.

All newly added requirements are design proposals, not completed code. No additional tests were executed or production deployments performed in this revision. The next implementation milestone remains the secure agent foundation and Windows reliability pilot, not the entire expanded feature set.


# 16 Technical design and implementation contracts (v0.5)

This appendix adds implementation detail without retiring any v0.4 requirement. EOP-TDD-001 v0.5 is a standalone copy of this appendix for engineering use; if inconsistent, approved canonical Source of Truth controls. Proposed ADR-015: durable ingestion and typed versioned contracts; ADR-016: deterministic diagnostic pipeline with isolated optional ML/AI; ADR-017: tenant-scoped data model and versioned migrations. Approval pending.

## Technical design — EOP-TDD-001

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
