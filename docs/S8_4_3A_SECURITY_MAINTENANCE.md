# S8.4.3a — Security maintenance workflow (candidate)

Parent S8.4.2c dc5acc6118dc89ae72c4ca57bfc7b17967db6d34 passed cumulative CI 47639550674. PostgreSQL verified inventory/catalog fencing, lease recovery, one latched incident, duplicate suppression, no-match/disabled retention and role separation. Restore 23 tables, 228337 bytes, 112ms dump, 3296ms drill. Main fast-forwarded. Source of Truth v1.0-rc1 unchanged. Production NO-GO.

## Schema 15

Stop disposable lab services and migrate 0015. Existing incidents start proposed/revision zero. New security_maintenance_audit table with RLS, immutable append-only executor grants, own-tenant manager read policy; action baseline generation/catalog/receipt retained in audit even after reassignment or resume. Workflow on each tenant/device/source/CVE: manager acknowledges, assigns/reassigns enabled same-tenant technician with matching PostgreSQL role OID/name and group. Assigned technician starts, records action or resumes. Compare-and-swap revision, 32 transitions maximum, atomic audit and state update. Locks principal, catalog head, endpoint, work and incident. Disabled mutations rejected. No commands/free text/patch execution or automatic closure. Assignee OID cluster-local; restore never silently remaps assignment, manager must reassign after identity change.

## Review

    SELECT * FROM nexvanta.review_security_queue(NULL,NULL);
    SELECT * FROM nexvanta.review_security_incidents(device_uuid,NULL,NULL);
    SELECT nexvanta.transition_security_incident(device_uuid,'synthetic','CVE-2099-90001',0,'acknowledge',NULL);

Fixed database-role functions, tenant bound to session_user. Queue max 50 scope rows using device/source cursor; per-device incident page max 50 using source/CVE cursor. No lease tokens, raw inventory or full reports. Viewer has no access; manager and technician read own tenant; only assigned technician mutates investigation, manager audit reads only. Current status checks endpoint enablement, catalog head, completed generation/revision, attempt revision/lease and report freshness. Historical priority distinct from current match. Missing/stale/incomplete/unassessed evidence never safety. Review guidance is fixed investigation categories, not verified patch recommendations or approved change authorization.

record_action requires current qualifying CVE report (less than 60s old), retains baseline inventory receipt/generation/catalog revision and requests newer evaluation. Reassessment requires newer evaluated generation, same catalog revision, distinct receipt collected AND accepted after recorded action; reports potential_match_persists, no_current_match_unverified, evidence_unavailable, awaiting_post_action_inventory or catalog_changed_review_required. Catalog change cannot establish same-rule comparison. No-current-match does not prove patch installed, exposure removed or fix verified. Workflow remains open. Recording action is an operator assertion; no remote action executed.

## Periodic refresh

Existing v2-security-evaluate once/loop invokes refresh_security_reviews at startup and every ten seconds in loop, max 16 completed enabled scopes per call with reports at least 60s old, SKIP LOCKED. Outstanding/exhausted work is not repeatedly incremented. No SLA or fleet-scale query bound claim. Explicit lab backend process only. No additional endpoint agents.

## Tests and gates

Real PostgreSQL integration reuses synthetic incident from prior test, checks cross-tenant denial, unassigned and stale transition denial, manager assignment, four audit rows and baseline receipt, pending/new inventory gate, match persists, no match unverified, catalog revision changed, stale report refresh/dedup, exhausted and disabled states. Restore fixture role bindings and disabled state before 24-table restore; retain historical assignee identity. Cumulative CI pending. No deployment, production SSO/web UI, external notification, verified maintenance outcome, live advisory feed, retention approval or release gate clearance. No automated patching.

Next: reliability preventive-maintenance parity, security notification integration and historical incident knowledge with evidence and verified-outcome boundaries. Large fleet paging and capacity measurement remain separate gates.

## Regression correction

Initial candidate d875c51f35f018ce80bd1661ef1818425449db13 (CI 47640705497) passed Linux and native Windows but failed schema 15 migration: a catalog-head JOIN ON introduced duplicate tenant_id names before subsequent LEFT JOIN USING. Explicitly qualify security report joins by work tenant/device/source in both review functions. No tenant scope or evidence policy relaxed. Full corrected exact CI required before promotion.
