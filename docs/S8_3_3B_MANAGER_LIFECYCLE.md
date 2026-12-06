# S8.3.3b — Tenant-scoped manager incident lifecycle (candidate)

Parent S8.3.3a 55df38f97222c1970da995495713ec11f1a162de passed exact cumulative CI 47634557749. PostgreSQL log verified generation coalescing, stale fencing, lease recovery, four latched incidents, four outbox events, dedup and disabled suppression. Restore 15 tables, 138750 bytes, 167ms dump, 2498ms drill. Main fast-forwarded. Source of Truth v1.0-rc1 unchanged. Production NO-GO remains.

## Schema 10 and workflow

Stop disposable lab services and apply 0010 after 0009. Existing warning incidents start proposed/revision zero. One bounded workflow per latched incident, no extra endpoint agent. Manager acknowledges, assigns/reassigns to an enabled same-tenant technician with matching role OID and name and group membership. Assigned technician starts investigation, records that an action was taken (no command, free text, remediation or automatic endpoint change), or resumes investigation. Revision compare-and-swap, max 32 transitions, audit row in same transaction. Lock caller binding, endpoint, work and incident; deny disabled endpoint mutations, invalid stages and stale revisions. Technician only mutates assigned incident; manager may reassign to reset investigation. Tenant derived exclusively from session_user binding, not supplied tenant/GUC. Viewer, unbound/revoked principals and other-tenant users cannot operate. No automatic closure. Historical assignment OID retained across restore; restored role OIDs are cluster-local, so reassignment is required if old assignment does not match approved current identity. Never automatically remap assignee. No real customer identity or SSO.

## Scoped review interfaces

Fixed SQL functions for existing database-bound manager/technician roles (not web routes):
    SELECT * FROM nexvanta.review_diagnostic_queue(NULL,NULL);
    SELECT * FROM nexvanta.review_diagnostic_queue(last_device_uuid,last_source_class);
    SELECT * FROM nexvanta.review_warning_incidents(device_uuid);
    SELECT nexvanta.transition_warning(device_uuid,'native','EW-RESTART',0,'acknowledge',NULL);

Queue is max 50 ordered device/source rows with keyset cursor; includes no-incident scopes. Per-device incident view max 8. Review states: device_disabled, evaluating, evaluation_exhausted, evaluation_pending, report_unavailable, report_stale, evaluated_recently. No raw payload, lease token or full diagnostic JSON granted. Current signal is explicitly at evaluation, not live truth; only same current generation report less than 60s old eligible. Absence unverified, missing evidence distinguished. Manager can read own-tenant workflow audit, technician cannot read audit table. Direct incident/report mutation not granted. No frontend or API identity yet.

record_action stores time and prior generation and increments work generation to request reassessment. Require a newer recently evaluated report plus relevant stream collection timestamp after action; eligible coverage and signal present -> signal_persists; eligible coverage and no signal -> no_current_signal_unverified; unavailable evidence remains unavailable. Not proof of remediation, no closing or verified fix; no full post-action observation-window requirement or sustained recovery verification yet. Disabled endpoints and exhausted evaluations remain visible as historical review states. No direct notification delivery.

## Periodic freshness

Evaluator once/loop now invokes refresh_diagnostics on startup and loop at most every ten seconds per process. Enqueue at most 16 completed enabled scopes with reports at least 60s old, generation/lease checks and SKIP LOCKED. Do not increment outstanding generation repeatedly or reset exhausted generation. New telemetry or endpoint enablement can reset work; no manager retry button yet. Scope freshness changes even with no new telemetry. No guarantee of 60s report SLA or bounded scan cost at fleet scale; thresholds and audit cap provisional. Existing evaluator must be explicitly started.

## Validation

CI retains previous checks then schema 10, manager/technician real PostgreSQL session-role test: temporarily bind known fixture roles to prior evaluation tenant, deny cross-tenant and unassigned actions, exercise acknowledge/assign/start/record, stale revision and invalid assignee denial, four audit rows, pending evaluation, post-action evidence gate, no-current-signal-unverified, freshness refresh/dedup, exhausted state, disable suppression and restore fixture bindings. Restore 16 tables, workflow audit and role grants, revoked manager/viewer denial; historical assignee is not silently rebound. Exact cumulative CI pending. No live deployment, notification channel, verified resolution, production release or cleared gates.

Next: scoped manager API/console with production identity design, controlled outbox delivery/retry/escalation and fuller post-action review. Keep severity policy and external delivery approval separate. Existing security intelligence migration remains pending.
