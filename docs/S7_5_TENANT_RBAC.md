# S7.5 — Tenant isolation and RBAC foundation (candidate)

Parent S7.4 a73644478e195f3182ad8e4f884d7217bf5ca390 passed cumulative CI 47624022384. Canonical Source of Truth v1.0-rc1 unchanged. No new endpoint agent or deployment.

## Database trust boundary

Apply migration 0004 only to a fresh dedicated PostgreSQL lab cluster after versions 1–3; stop ingress/workers during migration. Roles are cluster-global. Migration owner and database administrators remain trusted and can bypass RLS; no claim of isolation from DB superusers. Six NOLOGIN group/executor roles: ingress, worker, manager, technician, viewer, internal executor. No login receives executor membership. The migration creates no real login credentials. Provision separate login roles and grant only the intended group, no direct grants, ownership or other memberships. Ingress/worker startup requires schema version 4 and checks dedicated role membership plus obvious elevated/mixed-role attributes; this is not a comprehensive privilege auditor. Database login and certificate lifecycle are manually provisioned in this lab.

Authenticated ingress can execute only certificate-bound acceptance plus schema-version read (not arbitrary tenant acceptance, raw inbox SELECT or worker calls). Worker can execute claim, fenced finish and aggregate worker_stats plus schema-version read, but no arbitrary inbox read or ingestion call. Workers intentionally process jobs across tenants; trusted backend service, not tenant-user access. Fixed SQL SECURITY DEFINER routines owned by isolated NOLOGIN executor use explicit search_path with pg_temp last, scoped table grants and RLS executor policies. The executor has cross-tenant privileges required by these routines and must never be granted to other roles. Owner-only direct acceptance remains for disposable testing/provisioning, not service login. No dynamic SQL.

## Tenant scope

Trusted tenant_principal binding matches current database session_user role name AND role OID, enabled flag, intended access_role and membership. A custom session variable, request tenant ID or SET ROLE does not select another tenant. OID is cluster-local; restore/reprovision bindings, revoke before role deletion/recreation. One principal maps to one tenant; no multi-tenant membership or SSO yet. RLS enabled on all nine tenant-related tables; no tenant read grants to raw inbox, endpoint certificate mapping, principal map or lease tokens. No FORCE RLS; trusted owner bypass explicitly outside this boundary.

| Permission | Viewer | Technician | Manager |
| --- | --- | --- | --- |
| Own tenant endpoint and projection metadata | yes | yes | yes |
| Own tenant job metadata, processing outbox | no | yes | yes |
| Own tenant endpoint enable/disable audit | no | no | yes |
| Audited endpoint enable/disable | no | no | yes |
| Raw payload, lease tokens, cert/principal map | no | no | no |

Manager function takes device ID and expected/new enabled booleans only, derives tenant from bound session_user, locks active binding, conditionally changes exactly one endpoint and inserts audit row in same transaction. Foreign device or stale expected state returns false. Disabled/revoked principals fail closed. Audit stores actor role name, tenant/device, old/new state and timestamp; no append-only guarantee against trusted DB admins; not a full security audit ledger. Disable blocks future admission; previously accepted jobs may still process. No remote command or remediation.

## Verification and limits

SQL CI fixture creates disposable roles and two tenants sharing a device UUID, verifies authorized own reads, cross-tenant endpoint/projection/job/outbox suppression, manager mutation and audit, stale/foreign write denial, unbound/revoked denial, GUC and SET ROLE non-bypass, forbidden raw/lease/principal access, restricted ingress and worker functions. Additional Go test connects using dedicated disposable service logins and rejects wrong-role and privileged owner login. Existing worker recovery integration runs after migration 0004 (new worker_stats function). Full regression pending. Test fixtures use known disposable credentials only.

No application/web SSO or login UI, production identity federation, complete audit of arbitrary DB grants, restore security validation, independent penetration test, tenant quota, or existing EOP JSON dashboard migration. Tenant-facing database roles are a lab foundation, not direct database access recommended for customers. Production query API must derive verified identity and enforce the same access boundaries. Next S7.6: agent lifecycle and controlled updates foundation; plan for actual native Windows VM validation before release. Full diagnostic engine migration, remaining telemetry semantic validation, retention, HA and measured production capacity still pending.
