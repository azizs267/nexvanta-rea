# EOP deployment and operations specification — v0.8
Date: 4 December 2026 | Proposed; approval and lab validation pending

## 1. Authority and scope
This chapter extends v0.7, not replaces it. FR-01–34, NFR-01–04, T-01–32, UI-T01–20 and existing DB/API gates remain applicable. Single primary endpoint agent, proactive intelligence, evidence-backed diagnosis, offline core operation and long-term 100,000-endpoint target are unchanged. No commercial subscription is mandatory for core; infrastructure, signing certificates, support and optional model/feed costs may apply. This is a deployment design, not an installed product. Existing Go application builds, signed MSI, runtime migration tests and complete API implementation are prerequisites not supplied here. Deployment shall not change existing production machines without approved change control.

## 2. Profiles and capacity
| Profile | Workload target | Starting resource estimate | Availability |
|---|---|---|---|
| Lab DB only | schema and RLS fixtures | 2 vCPU, 4 GiB RAM, 20 GiB disposable disk | disposable, isolated |
| Starter | 100–500 endpoints | 16 vCPU, 64 GiB RAM, 1 TB SSD as initial budget, adjust after measurement | one VM, no HA |
| Enterprise | 500–5,000 endpoints | separate storage and processing, sizing from observed load | optional redundancy, independent failure domains |
| Regional | 5,000–100,000 distributed endpoints | workload-tested partitioned clusters | HA, DR, regional quotas |

Sizes are estimates not minimum supported hardware or tested throughput. A 300-endpoint example at 100 metrics/minute and 10 MB logs/day/device produces 500 samples/s, 3 GB/day raw logs, 270 GB/90 days before compression/index/replication/backups. Local AI memory/GPU and models require separate measurement; optional model must not starve ingestion. Measure actual log sizes, cardinality, disk IOPS, backlog, retention and concurrent scans in lab and pilot. Disk alert at proposed 70% warning/85% urgent; use hysteresis and capacity forecasts. Split storage or workers before sustained saturation; load testing sets limits. Starter does not guarantee HA and requires external backups. One VM is not a failure-domain redundancy strategy.

## 3. Dependency acquisition and release gates
`dependencies.json` records proposed version families, selected exact release candidates where verified, and upstream references. Versions are NOT an approved lock. Resolve a currently supported security-patched artifact for every component and architecture; record exact version, canonical source, platform, digest/hash, provenance/signature verification method, license/SPDX plus dependencies, compatibility report and approval. Verify independent trust roots and advisory review; no self-asserted signature verification. For images use repository@sha256:... for the target platform or a verified multi-platform manifest. Lock Go modules (go.mod/go.sum), JS lockfiles with reproducible install, build OS/base image and compiler, SBOM and source revision. Keep signed release bundle and prior compatible build. Recheck upstream advisories before every promotion. No `latest`, mutable production tags, unverified scripts downloaded and executed, or default passwords. License review includes dependencies, AGPL implications, commercial redistribution, Docker Engine vs Docker Desktop terms, WiX funding/license terms, model weights and feeds. No license assumption authorizes redistribution. Ubuntu package coverage varies by repository.

| Integration | Compatibility gate |
|---|---|
| PostgreSQL/EOP/Keycloak | supported DB version by both apps; dedicated DBs/owners; migration and restore; pg driver/TLS and pool context |
| NATS/Go SDK | persistent stream, ack/redelivery, dedup, ACL, client/server versions and limits |
| VictoriaMetrics | remote write/read, tenant routing, labels, retention, snapshot/restore |
| OpenSearch | mapping, query DSL, TLS/auth, plugin/JDK compatibility, snapshot format and rollover |
| Trivy | scanner/DB schema and advisory coverage; stale-feed handling and bounded scan execution |
| Ollama/model | model digest/license, supported context, JSON output, evidence evaluation, CPU/GPU quotas |
| Windows build | MSI toolchain, OS/architecture, service privileges, AV/EDR compatibility, signing and uninstall |
| Linux build | target distribution/architecture, systemd, package signing, OS permissions and dependencies |

## 4. Network and trust topology
Distinct DNS names such as `console.example.invalid` and `agent.example.invalid` represent placeholders. Console HTTPS and agent mTLS are different trust contexts; use separate names/listeners. Direct mTLS termination at trusted ingestion gateway or L4 TLS passthrough to it; enrollment uses a separate server-authenticated TLS listener/route and scoped short-lived bootstrap proof; no untrusted certificate forwarding headers. Agent identity and tenant derived from verified credential; endpoints do not need inbound ports. Reverse proxy validates host and overwrites trusted forwarded headers. Browser OIDC uses authorization code + PKCE or BFF session (ADR pending), no direct database/query access.

| Source | Destination | Port/protocol | Scope |
|---|---|---|---|
| Endpoints | agent gateway | TCP 443 HTTPS/mTLS | outbound only, allowlisted |
| IT users | console gateway | TCP 443 HTTPS | authorized IT network/VPN |
| Enrollment clients | bootstrap endpoint | TCP 443 HTTPS | short-lived credential, separate trust policy |
| Gateway/API/workers | PostgreSQL | TCP 5432 TLS | private app network |
| Gateway/workers | NATS | TCP 4222 TLS | authenticated subject ACL; no public listener |
| Workers/API | VictoriaMetrics | TCP 8428 HTTP API behind private authenticated TLS proxy | no client direct access |
| Workers/API | OpenSearch | TCP 9200 HTTPS | tenant-authorized service accounts; private |
| Keycloak proxy | Keycloak | TCP 8443 HTTPS or private 8080 per approved TLS design | never public management interfaces |
| Keycloak | AD | TCP 636 LDAPS or approved LDAP StartTLS | validate CA, scoped read-only bind |
| Collector | monitored devices | UDP 161 SNMPv3, approved HTTPS APIs | scoped IPs and read-only credentials |
| Devices | collector | UDP 162 traps or approved syslog TLS TCP 6514 | optional, restricted sources |
| API/AI worker | local model | TCP 11434 via private authenticated boundary | never expose raw Ollama API |
| Server | internal DNS/NTP | TCP/UDP 53, UDP 123 | approved infrastructure, verify sync |
| Feed/update relay | approved upstream | TCP 443 | optional, allowlisted proxy; offline alternative |

Storage/admin/metrics ports are private. DNS, internal NTP, certificate renewal and system time drift monitored; do not modify host firewall/time configuration without authorization. Remote laptops outside LAN use approved VPN or explicitly approved hardened ingress; no mandatory public IP. Separate host management access, restrict SSH and require change controls. SNMPv3 authPriv where supported; legacy protocols exceptions require explicit risk review.

## 5. Unified installer and setup wizard (proposed implementation)
One `eopctl` release tool, not a script that silently installs everything. Commands: `preflight --profile`, `plan --config`, `install --plan-id`, `status`, `backup --plan-id`, `upgrade --plan-id`, `restore --plan-id`, `diagnose`, `uninstall --plan-id`. Only preflight manifest checker is supplied in this revision; remaining commands are design contracts. Plan includes host identity, inputs (redacted), artifact digests, resource changes, affected services, migrations, network rules, backup/rollback, expiration and approval. Apply validates same plan hash and locks installation. No auto host upgrade, reboot, firewall modification, domain changes, or destructive cleanup. Idempotent phase journal stores completed checks, immutable config revision and errors; resume reconciles actual state. Installation uses dedicated non-root service users, restricted file permissions, least capability, no Docker socket mounted into application, no privileged containers, no host root mounts, explicit resource limits and restricted ingress/egress. Persistent volumes separate from release files. Container health is not data readiness; run migrations as separate controlled job after DB is healthy and before API readiness; app retry/backoff required. Never run migrations automatically on container startup or on a live DB without reviewed migration plan. 

Wizard steps: (1) preflight host OS, CPU, RAM, disk, IOPS, ports, DNS/NTP, architecture and dependencies; (2) deployment profile, retention, site names and sizing; (3) DNS/TLS and CA trust; (4) secure bootstrap administrator and recovery access (no default password, expire bootstrap); (5) storage and least-privilege roles; (6) Keycloak realm/client/AD LDAPS read-only federation, test login with scoped test group, no AD write; (7) tenant/site and roles; (8) agent package enrollment policy; (9) telemetry profiles, evidence privacy and budgets; (10) feed sources, freshness and offline policy; (11) notification and optional AI test; (12) backup and restore test, review changes; (13) explicit apply and readiness check. Setup remains recoverable and re-entrant; logs contain no secrets. Secrets provided by protected secret files or vault; environment file only non-secret config. Never place enrollment tokens in GPO/MSI command line or SYSVOL. Provide separate audited break-glass account with MFA and rotation. No setup bypass after initialized.

## 6. Release layout and storage
Proposed Linux layout: `/opt/eop/releases/<release-id>` immutable binaries/config templates; `/etc/eop` restricted active config; `/var/lib/eop` persistent state; `/var/log/eop` bounded operational logs; `/srv/eop-backup` staging only, external encrypted repository authoritative. Use volumes per component and dedicated mount for data; enforce disk quotas. Do not bind a whole host filesystem. Secrets under `/etc/eop/secrets` root-owned, service-specific read access, not committed or logged. Separate CA root offline, intermediate protected, issuing keys scoped. Maintain inventory of encryption keys, recovery and revocation; backups encrypted with separately escrowed keys. Site collectors share protocol and per-site credentials; optional relay buffers bounded data, no tenant mixing. For container deployments use private networks per trust domain; only approved reverse proxy/gateway publishes ports. Metrics read APIs routed through scope-enforcing backend. Do not use demo OpenSearch security certificates/configuration in production. Keycloak production mode only, dedicated DB role, private management and proper proxy hostname. Compose alone does not supply HA or reliable backup. 

## 7. Endpoint distribution and lifecycle
One primary agent per Windows/Linux endpoint. MSI computer-assigned through test OU/GPO or existing endpoint management; laptop VPN/connectivity and startup policy behavior tested. MSI signed, versioned, per-machine package with stable UpgradeCode, proper product/package versions and upgrade/uninstall tests. Installer creates service with least supported rights and ACLs; no forced restart, AV exclusions or broad SYSTEM privilege unless documented collector requires it and independently approved; isolate privileged native helpers. Signed config carries only endpoint URL, CA trust and policy, no shared long-lived secret. Device enrollment proof from one-time device-bound token delivered by approved secure management channel or verified enterprise machine identity (design gate); not a shared bearer in MSI/SYSVOL. Generate private key locally, OS-protected non-exportable where supported, bind CSR to device enrollment proof; clones must re-enroll, never bake keys into image. Linux DEB/RPM signed package, dedicated systemd service, no arbitrary postinstall network download. Canary rings: lab 5–10 representative systems, pilot 5–10% of scoped estate, staged 25%, 50%, 100% after approval; pause on crash, CPU/RAM, boot/login or AV regression. For 300 endpoints use example 10 lab, 30 pilot, incremental batches with evidence; numbers are adjustable. No forced reboot. Uninstall stops service, revokes cert, securely removes secrets and follows approved local telemetry retention; server-side evidence retained per policy. Offline endpoint shown as unknown until confirmed; do not treat no heartbeat as successful upgrade/uninstall.

## 8. Agent and server update/rollback
Release metadata contains version, platform, protocol/schema compatibility window, artifact hash, signer key ID, expiry, rollout group, minimum permitted version, size and release notes. Signature verified using pretrusted update root; independent package signing (Authenticode/MSI, signed Linux package). Signed metadata and monotonic anti-rollback state prevent arbitrary downgrades; authorized rollback uses explicitly signed rollback authorization and permitted prior safe build, never disable checks. Stage to restricted path, verify hash, signature, size and free disk before execution. Stop only own service during approved window; preserve enrollment and config; atomic switch or transactional MSI upgrade. Health checks include service heartbeat, policy/cert validation, collector coverage, local queue compatibility and actual server acknowledgement. If upgrade fails, restore compatible previous binary/config/data; quarantine if unsafe; report when online. Keep at least N and N-1 protocol compatibility during rollouts (test with real agents); incompatible changes gated by negotiation. Server upgrades: maintenance notice, backup/checkpoint, test on restored clone, additive expand-contract migrations, drain workers, deploy compatible API/gateway, smoke tests, then gradual contraction only after old clients retired. Down migrations are not universal rollback; restore and replay or forward fix after data loss assessment. Keep migration checksum ledger, advisory locks and explicit DBA review. Rollback plan includes expected data loss/RPO; never automatically restore over live data. Revoke compromised signing keys with independently authenticated rotation; emergency stop/pause not arbitrary remote command.

## 9. Offline / air-gapped deployment
Connected staging station retrieves approved artifacts from allowlisted publishers, verifies provenance, scans and records SBOM, imports signed image manifests/packages/models and feed snapshots to controlled media or internal registry; verify again inside isolated environment. Include all OS/build dependencies needed for offline deployment; pin bundle manifest and trust root out of band. Test network denied operation with zero unexpected egress. No requirement for cloud LLM, telemetry analytics, public DNS or outbound internet for core. Feed snapshot records source, created/imported times, checksum, database version and expiry; stale or missing feeds show limited coverage, never clear existing vulnerabilities merely on scan failure. Proposed daily connected feed refresh, weekly offline import or owner-defined stricter cadence. Disable automatic update download in offline scanner according to pinned version docs. AI model failure or disabled profile leaves deterministic rules/reports, notifications and critical alerts operational. Time synchronization and certificate renewals need internal services. 

## 10. Backup, restoration and disaster recovery
| Data | Candidate backup method | Restore validation |
|---|---|---|
| PostgreSQL incl Keycloak DB | encrypted logical backup for starter; physical backup + WAL/PITR for tighter targets; separate roles/config | restore into isolated DB, schema checks, RLS and auth tests |
| VictoriaMetrics | native vmbackup snapshot and vmrestore | range query coverage, timestamps, tenant labels |
| OpenSearch | native snapshots to external repository plus reviewed security settings | index mappings, evidence queries, access controls; no unsafe security index overwrite |
| NATS JetStream | supported stream/account backup and restore or validated replay from authoritative outbox; record durable offsets | reconcile accepted receipts, pending messages, dedup and ordering; no blind action replay |
| Artifacts | encrypted external versioned storage; integrity manifest | hash and incident link verification, legal holds |
| Configuration/PKI | protected config, separate encrypted CA and key escrow, role mapping | cert trust, revocation, MFA/break-glass; restrict access |
| Agent software | immutable signed release bundle plus compatible metadata | validate signatures and protocol compatibility |

Proposed starter RPO <=24h, RTO <=8h; enterprise RPO <=1h, RTO <=4h only after architecture and drill prove them. Owner approval required, separate definitions for metrics/logs/identity/control state. Nightly backup starter, external failure domain, encrypted immutable/offline copy; monthly restore drill in isolated network; backup retention 30 daily copies and 3 monthly copies proposed, subject to privacy and storage policy. Never rely on crash-consistent VM snapshot alone or copy a running database directory. Cross-store backup manifest captures release, schema, times, queue checkpoint, outbox and evidence high-water marks; pause writes/drain if necessary for consistent recovery; ensure no false claim of atomic multi-store snapshot. Restore steps: declare incident and freeze destructive operations, choose trusted recovery point, provision isolated replacement, restore identities/config/DB, restore metrics/logs/artifacts and queue, reconcile outbox/receipts, test tenant isolation/agent certificate trust and verify health; disable remediation/notifications until reconcile, confirm DNS cutover with owner approval, monitor. Record actual RPO/RTO, missing evidence and replay gaps. Never run restore against production without explicit approval. 

## 11. Platform self-monitoring
Monitor gateway auth failures, ingest p95/p99, accepted/rejected events, queue lag/oldest message, disk, CPU/RAM, DB connection saturation, replication lag, slow queries, metrics cardinality, index health, search latency, worker error/dead-letter counts, certificate expiry, time drift, feed age, backup age, restore verification date, agent version/coverage, AI inference latency, model queue and output validation failures. Each metric has owner, threshold/hysteresis and freshness. Liveness verifies process; readiness verifies dependencies and ability to accept safe work; degraded mode distinguishes unavailable AI/log search from actual healthy endpoints. External watchdog outside main failure domain (optional for lab, required for production alerting) sends platform-down alert; same server cannot reliably alert when offline. Alert routing by incident owner/site, rate limits, dedup and escalation; emergency contact tested. Audit logs for installer plans, releases, rollback, changes, backup and restore; redact secrets. Proposed warning on oldest unprocessed event >120 sec sustained 5 minutes, cert expiry <30 days, backup overdue >26h in daily profile; calibrate using pilot. No automatic service restarts or destructive cleanup in response to alarms without reviewed policy.

## 12. Release acceptance gates
| ID | Test | Expected result |
|---|---|---|
| OPS-T01 | clean lab preflight, invalid config, missing resources | fail closed, no mutations before approval |
| OPS-T02 | manifest missing digest, unsupported build, altered signature | release blocked; independent signature and advisory review |
| OPS-T03 | first install, interruption and rerun | idempotent phase reconciliation; no duplicate identities |
| OPS-T04 | internal/remote agent TLS and enrollment | untrusted CA, replay, clone, revoked cert rejected |
| OPS-T05 | GPO test OU, offsite laptop, MSI upgrade/uninstall | one primary service, signed package, no forced reboot or exposed token |
| OPS-T06 | Linux install/upgrade/uninstall | restricted service; verified package; bounded resources |
| OPS-T07 | pilot load and scan concurrency | CPU/RAM/network budget measured; no user-facing regression |
| OPS-T08 | corrupt, expired, downgraded, revoked update | blocked; audit evidence |
| OPS-T09 | failed update, interrupted network, compatible rollback | recover and report correct status; no blind downgrade |
| OPS-T10 | server upgrade N-1 agents and migration failure | preserve ingestion or explicit maintenance; compatible rollback/restore |
| OPS-T11 | air gap with stale feeds/AI down | deterministic alerts work; stale/unknown clearly visible; no egress |
| OPS-T12 | offsite backup restore and queue replay | measured RPO/RTO, integrity, dedup and no unauthorized action |
| OPS-T13 | power loss / single VM outage | agent buffer bounded, external outage alert; recover honestly |
| OPS-T14 | tenant isolation and private port exposure | negative access tests pass; no public storage/admin interfaces |
| OPS-T15 | platform saturation and AI failure | backpressure, bounded queues, no silent drop or false healthy |
| OPS-T16 | uninstall, decommission and cert revoke | only own components removed, retention and revocation audited |
| OPS-T17 | license/SBOM review | each artifact, model and feed approved; reproducible release |
| OPS-T18 | expired NTP/cert, missed backup and disk alarms | actionable platform alerts, correct degraded state |

All gates pending full runtime execution. Offline manifest tests are partial OPS-T01/T02 checks only, not production acceptance. Prior tests still mandatory. Production release additionally requires signed approvals for OS compatibility, resource budgets, RPO/RTO, privacy, exact version lock, vulnerability/advisory review and staged deployment results.

## 13. Implementation backlog and next milestone
Build real `eopctl` plan/apply state machine; migration runner, role grants, typed telemetry and remaining UI APIs; signed Go agents and MSI/DEB/RPM pipeline; container builds and secrets integration; NATS, search, metrics and Keycloak secure configurations; native backup/restore adapters; external watchdog; model evaluation and load harness. v0.8 provides a deliberately minimal isolated PostgreSQL lab Compose template (requires real verified digest and secret file), manifest schema and local offline validator. It is not the full installer, no custom application images exist in this pack, and Docker/PG runtime not available in authoring environment. The previous SQL/API drafts remain unchanged. Next milestone: close contracts and build reproducible lab integration tests, then actual agent + gateway implementation and working diagnosis vertical slice.

## 14. References (consulted 4 December 2026)
- Ubuntu 24.04 release notes: https://documentation.ubuntu.com/release-notes/24.04/
- PostgreSQL support: https://www.postgresql.org/support/versioning/
- Go release history and artifacts: https://go.dev/doc/devel/release ; https://go.dev/dl/
- Node.js support: https://nodejs.org/en/about/previous-releases
- Compose service definitions and health checks: https://docs.docker.com/reference/compose-file/services/ ; https://docs.docker.com/compose/how-tos/startup-order/
- Keycloak production: https://www.keycloak.org/server/configuration-production ; https://www.keycloak.org/server/reverseproxy
- GPO MSI deployment: https://learn.microsoft.com/en-us/troubleshoot/windows-server/group-policy/use-group-policy-to-install-software
- VictoriaMetrics backup/restore: https://docs.victoriametrics.com/victoriametrics/vmbackup/ ; https://docs.victoriametrics.com/victoriametrics/vmrestore/
- OpenSearch Docker and snapshot docs: https://docs.opensearch.org/latest/install-and-configure/install-opensearch/docker/ ; https://docs.opensearch.org/latest/tuning-your-cluster/availability-and-recovery/snapshots/snapshot-restore/
- Trivy offline operation: https://trivy.dev/docs/latest/guide/advanced/air-gap/
